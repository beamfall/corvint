# frozen_string_literal: true
# SPDX-License-Identifier: Apache-2.0

# Corvint per-test Ruby line coverage (LPCV-V0-950, LPCV-V0-954, LPCV-V0-955).
# Collect loads this file through RUBYOPT into every Ruby process of one suite
# run; the project never loads it otherwise.
#
# The process that first loads it (and keeps its pid across a `bundle exec`
# exec) is the suite process: it starts Coverage, hooks the first test
# framework whose base class opens (RSpec, Minitest, test-unit; Rails tests
# are Minitest), and around each test takes Coverage.result(stop: false,
# clear: true), so every test of one process gets its own counters. Coverage
# outside any test (loading, before(:all) hooks) is the "load" bucket. Every
# other process, a subprocess or a fork, inherits CORVINT_LINECOV_TEST, the
# sequence number of the test running when it started, and dumps its whole
# coverage under that test at exit. A fork, spawn or system launch carries a
# token the child's completed dump must join.
#
# A process that replaces itself through exec (bundle exec, a wrapper script)
# writes its dump first, since exec skips at_exit. An exec that fails (a
# missing command) drops the dump's closing lines and keeps collecting.
#
# Coverage proves execution, not filesystem reads (LPCV-V0-952), so each
# window also reports the repository files it opened ("reads") and the
# directories it listed ("listings"): File and IO opens and reads, Dir
# listings and globs, and the parsers that read a path themselves. A read no
# hook can see keeps its test whole instead: a command opened as a pipe is an
# unobserved child, and Prism loaded inside a test is an unobserved read.
#
# It writes JSON lines by hand rather than requiring json, so it never
# activates a gem version the project's bundle pins differently.
require 'coverage'

module CorvintLinecov
  DIR = ENV['CORVINT_LINECOV_DIR']
  # The root as given and as resolved: a require_relative path is resolved,
  # a -I one is not.
  ROOTS = [ENV['CORVINT_LINECOV_ROOT'].to_s].flat_map do |root|
    [root, (File.realpath(root) rescue root)].map { |r| File.join(r, '') }
  end.uniq
  OWNER = ENV['CORVINT_LINECOV_OWNER']
  SUITE = OWNER.nil? || OWNER == Process.pid.to_s

  @files = {}
  @relatives = {}
  @seq = 0
  @current = nil
  @framework = nil
  @hook = nil
  @forked = false
  @reads = {}
  @listings = {}
  @prism = false

  class << self
    attr_reader :framework

    def start
      ENV['CORVINT_LINECOV_OWNER'] = Process.pid.to_s if SUITE
      ENV['CORVINT_LINECOV_TEST'] ||= 'load'
      name = SUITE ? 'suite' : "child-#{Process.pid}-#{rand(1 << 32)}"
      @out = File.open(File.join(DIR, "#{name}.jsonl"), 'w')
      @out.sync = true
      @pid = Process.pid
      emit('kind' => 'start', 'ruby' => RUBY_VERSION, 'pid' => Process.pid, 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => ENV['CORVINT_LINECOV_LAUNCH'])
      skip_outside
      Coverage.start(lines: true, methods: true)
      at_exit { finish }
      [Object, Kernel.singleton_class, Process.singleton_class, IO.singleton_class].each { |m| m.prepend(ExecHook) }
      observe_reads
      @loads = TracePoint.new(:call, :c_call) do |tp|
        if [:load, :eval, :class_eval, :module_eval, :instance_eval].include?(tp.method_id) && @current
          @dynamic_load = true
        end
      end
      @loads.enable
      watch if SUITE
    end

    # skip_outside compiles each required file outside the root without
    # coverage, so every per-test Coverage.result copies only the counters a
    # dump keeps (relative drops the others): the result is unchanged and a
    # suite loading many gems is not slowed by them (LPCV-V0-7609). It stays
    # off when Ruby lacks the compile option or another load_iseq hook (a
    # compile cache) is already installed.
    def skip_outside
      return unless defined?(RubyVM::InstructionSequence) && RubyVM::InstructionSequence.compile_option.key?(:coverage_enabled)
      return if RubyVM::InstructionSequence.respond_to?(:load_iseq)

      RubyVM::InstructionSequence.singleton_class.prepend(SkipOutside)
    end

    # watch hooks the first framework base class that opens.
    def watch
      @hook = TracePoint.new(:class) do |tp|
        case tp.self.name
        when 'RSpec::Core::Example'
          tp.self.prepend(IsolatedRSpecHook)
          @hook.disable if @framework
        when 'RSpec::Core::Reporter'
          tp.self.prepend(RSpecHook)
          hooked('rspec', 'rspec-core') { RSpec::Core::Version::STRING }
        when 'Minitest::Test'
          tp.self.prepend(MinitestHook)
          hooked('minitest', 'minitest') { Minitest::VERSION }
        when 'Test::Unit::TestCase'
          tp.self.prepend(TestUnitHook)
          hooked('test-unit', 'test-unit') { Test::Unit::VERSION }
        end
      end
      @hook.enable
      if defined?(RSpec::Core::Reporter)
        RSpec::Core::Reporter.prepend(RSpecHook)
        hooked('rspec', 'rspec-core') { RSpec::Core::Version::STRING }
      elsif defined?(Minitest::Test)
        Minitest::Test.prepend(MinitestHook)
        hooked('minitest', 'minitest') { Minitest::VERSION }
      elsif defined?(Test::Unit::TestCase)
        Test::Unit::TestCase.prepend(TestUnitHook)
        hooked('test-unit', 'test-unit') { Test::Unit::VERSION }
      end
    end

    def hooked(name, gem, &version)
      RSpec::Core::Example.prepend(IsolatedRSpecHook) if name == 'rspec' && defined?(RSpec::Core::Example)
      @hook.disable unless name == 'rspec' && !defined?(RSpec::Core::Example)
      @framework = [name, gem, version]
    end

    # version names the framework version: its constant when loaded, else the
    # activated gem's.
    def version
      @framework[2].call.to_s
    rescue NameError
      defined?(Gem) && Gem.loaded_specs[@framework[1]]&.version.to_s || 'unknown'
    end

    def wanted(package, name)
      only = ENV['CORVINT_LINECOV_ONLY']
      only.nil? || only.empty? || (only == name && ENV['CORVINT_LINECOV_PACKAGE'] == relative(package.to_s))
    end

    def unit_name(test)
      basic = "#{test.class.name}##{test.method_name}"
      test.name == "#{test.method_name}(#{test.class.name})" ? basic : "#{basic}[#{test.name}]"
    end

    def begin_test
      observe_prism
      take('load') if @current.nil?
      @dynamic_load = false
      @seq += 1
      ENV['CORVINT_LINECOV_TEST'] = @seq.to_s
      @current = [@seq, $LOADED_FEATURES.size, Process.clock_gettime(Process::CLOCK_MONOTONIC, :nanosecond)]
    end

    # end_test records the test just run. loaded marks a test during which a
    # repository file was required: its window also ran load-time code. A gem
    # a test loads lazily (an RSpec matcher, a diff formatter) does not.
    def end_test(package, name, status)
      return if @current.nil?

      seq, features, began = @current
      @current = nil
      ENV['CORVINT_LINECOV_TEST'] = 'load'
      emit('kind' => 'unobserved-read', 'test' => seq.to_s) if observe_prism
      take('test', 'seq' => seq, 'package' => relative(package.to_s) || package.to_s, 'name' => name.to_s,
                   'status' => status, 'loaded' => @dynamic_load || ($LOADED_FEATURES[features..] || []).any? { |f| relative(f) },
                   'elapsed_ns' => Process.clock_gettime(Process::CLOCK_MONOTONIC, :nanosecond) - began)
    end

    def take(kind, fields = {})
      lines, methods = executed(Coverage.result(stop: false, clear: true))
      event = { 'kind' => kind }.merge(fields).merge('lines' => lines, 'methods' => methods)
      event['reads'] = @reads.keys unless @reads.empty?
      event['listings'] = @listings.keys unless @listings.empty?
      @reads = {}
      @listings = {}
      emit(event)
    end

    # observe_reads hooks the calls that open a file or list a directory by
    # name. File#initialize serves File.new, File.open, Kernel#open and every
    # library that opens through them (Pathname, YAML, CSV, FileUtils); the
    # IO class methods, IO#reopen and the parsers open in C without it.
    def observe_reads
      read = ->(args) { note_read(args.first) }
      list = ->(args) { note_listing(args.first) }
      source = ->(args) { name = path_name(args.first) and (piped(name) || note_read(name)) }
      pipe = ->(args) { path_name(args.first) and piped(args.first) }
      # Any other source is a reader whose own methods copy_stream calls.
      copy = ->(args) { source.call(args) if args.first.is_a?(String) || args.first.respond_to?(:to_path) }
      IO.singleton_class.prepend(observer(%i[read binread readlines foreach sysopen], source))
      IO.singleton_class.prepend(observer(%i[copy_stream], copy))
      File.prepend(observer(%i[initialize], read))
      IO.prepend(observer(%i[reopen], read))
      Dir.singleton_class.prepend(observer(%i[glob []], ->(args) { note_glob(args) }))
      Dir.singleton_class.prepend(observer(%i[open children entries each_child foreach empty?], list))
      Dir.prepend(observer(%i[initialize], list))
      Kernel.singleton_class.prepend(observer(%i[open], pipe))
      # Private as Kernel#open is, so no object starts to respond to open.
      Object.prepend(observer(%i[open], pipe).tap { |m| m.send(:private, :open) })
      if defined?(RubyVM::AbstractSyntaxTree)
        RubyVM::AbstractSyntaxTree.singleton_class.prepend(observer(%i[parse_file], read))
      end
      if defined?(RubyVM::InstructionSequence)
        RubyVM::InstructionSequence.singleton_class.prepend(observer(%i[compile_file], read))
      end
    end

    # observe_prism hooks Prism's file entry points, which read in C, once
    # Prism is loaded, and reports whether this call hooked them: a test
    # during which Prism loaded may have read through it unseen.
    def observe_prism
      return false if @prism || !defined?(::Prism) || !::Prism.respond_to?(:parse_file)

      @prism = true
      ::Prism.singleton_class.prepend(observer(::Prism.singleton_methods.grep(/_file/), ->(args) { note_read(args.first) }))
      true
    end

    # observer returns a module whose methods note their arguments and pass
    # the call on unchanged.
    def observer(names, note)
      Module.new do
        names.each do |name|
          define_method(name) do |*args, &block|
            CorvintLinecov.noting { note.call(args) }
            super(*args, &block)
          end
          ruby2_keywords(name) if respond_to?(:ruby2_keywords, true)
        end
      end
    end

    # noting never lets a note fail the call it observes: a name it cannot
    # resolve is an unobserved read of the running window.
    def noting
      yield
    rescue StandardError
      emit('kind' => 'unobserved-read', 'test' => ENV['CORVINT_LINECOV_TEST'])
    end

    # piped reports a command opened as a pipe ("|command"), which Ruby
    # starts without calling popen.
    def piped(name)
      name = name.to_str if !name.is_a?(String) && name.respond_to?(:to_str)
      return false unless name.is_a?(String) && name.start_with?('|')

      emit('kind' => 'unobserved-child', 'test' => ENV['CORVINT_LINECOV_TEST'])
      true
    end

    # Every open counts as a read, whatever its mode.
    def note_read(path)
      resolutions(path).each do |full|
        rel = relative(full)
        @reads[rel] = true if rel
      end
    end

    def note_listing(path)
      resolutions(path).each do |full|
        rel = directory(full)
        @listings[rel] = true if rel
      end
    end

    # note_glob records the directory above each pattern's first wildcard;
    # the index treats a listing as covering everything beneath it.
    def note_glob(args)
      base = args.last.is_a?(Hash) ? args.last[:base] : nil
      args.flatten.each do |pattern|
        next if pattern.is_a?(Hash)

        pattern = path_name(pattern) or next
        pattern.split("\0").each do |one|
          parts = one.split('/', -1)
          fixed = parts.take_while { |part| part !~ /[*?\[{\\]/ }
          fixed.pop if fixed.size == parts.size
          dir = File.join(*fixed, *parts.drop(fixed.size).select { |part| part == '..' })
          dir = one.start_with?('/') ? '/' : '.' if dir.empty?
          note_listing(base ? File.expand_path(literal(dir), literal(path_name(base).to_s)) : dir)
        end
      end
    end

    # path_name converts a path argument as Ruby's own calls do (to_path, then
    # to_str). A descriptor, an open stream and nil name no file; any other
    # object raises, since Ruby may still find a name in it that this cannot.
    def path_name(path)
      name = path.respond_to?(:to_path) ? path.to_path : path
      return name if name.is_a?(String)
      return name.to_str if name.respond_to?(:to_str)
      return if path.nil? || path.respond_to?(:to_int) || path.respond_to?(:to_io)

      raise TypeError, 'no path name'
    end

    # literal keeps a leading "~" a name, as opening it does; File.expand_path
    # alone would read a home directory.
    def literal(path)
      path.start_with?('~') ? "./#{path}" : path
    end

    # resolutions returns a path as written and as resolved, so a read
    # through a symlink is recorded under both names.
    def resolutions(path)
      path = path_name(path) or return []
      full = File.expand_path(literal(path))
      real = begin
        File.realpath(full)
      rescue SystemCallError
        full
      end
      [full, real].uniq
    rescue ArgumentError
      []
    end

    # directory names a directory relative to the root: "." for the root
    # itself and for a directory the root lies in.
    def directory(full)
      full = File.join(full, '')
      root = ROOTS.find { |r| full.start_with?(r) }
      if root
        rel = full[root.size..].chomp('/')
        rel.empty? ? '.' : rel
      elsif ROOTS.any? { |r| r.start_with?(full) }
        '.'
      end
    end

    # executed keeps the repository files of one result, notes each file's
    # executable lines and methods once, and returns what ran.
    # A file none of whose counters is positive is skipped by one C-level
    # maximum, since a test reaches few of the files loaded; the output is
    # the same as walking every counter.
    def executed(result)
      lines = {}
      methods = {}
      result.each do |abs, cov|
        rel = (@relatives[abs] ||= [relative(abs)]).first
        next unless rel

        counts = cov[:lines]
        @files[rel] ||= [counts.each_index.reject { |i| counts[i].nil? }.map { |i| i + 1 },
                         cov[:methods].keys.map { |k| k[2, 4] }.uniq]
        if (counts.compact.max || 0).positive?
          ran = []
          counts.each_with_index { |n, i| ran << (i + 1) if n&.positive? }
          lines[rel] = ran
        end
        calls = cov[:methods]
        next unless (calls.values.max || 0).positive?

        methods[rel] = calls.select { |_, n| n.positive? }.keys.map { |k| k[2, 4] }.uniq
      end
      [lines, methods]
    end

    def relative(path)
      path = File.expand_path(path)
      root = ROOTS.find { |r| path.start_with?(r) }
      root && path[root.size..]
    rescue ArgumentError
      nil
    end

    # finish writes the closing dump and returns the offset where its closing
    # lines begin, or nil when there is nothing to write.
    def finish(keep_open: false)
      return unless @out

      own_dump
      if SUITE && !@forked
        # What the suite process reads after its last test changes no test's
        # result (a coverage report reads every source at exit).
        @reads = {}
        @listings = {}
        take('load')
        dry = @framework&.first == 'rspec' && ::RSpec.configuration.dry_run?
        emit('kind' => 'framework', 'name' => @framework&.first, 'version' => @framework && version, 'dry_run' => dry)
      else
        take('child', 'test' => ENV['CORVINT_LINECOV_TEST'])
      end
      mark = @out.pos
      emit('kind' => 'files', 'files' => @files.transform_values { |l, m| { 'lines' => l, 'methods' => m } })
      emit('kind' => 'done')
      return mark if keep_open

      @out.close
      @out = nil
    end

    # resume reopens a dump whose exec failed: the coverage taken before it
    # stays, and the closing lines from mark on are dropped.
    def resume(mark)
      return unless mark && @out

      @out.truncate(mark)
      @out.seek(mark)
    end

    def emit(value)
      own_dump
      @out.write(encode(value) << "\n")
    end

    # own_dump gives a forked process its own dump from its first event,
    # headed by the test running at fork and the fork's launch token, so
    # nothing it writes lands in its parent's dump.
    def own_dump
      return if Process.pid == @pid

      @out = File.open(File.join(DIR, "child-#{Process.pid}-#{rand(1 << 32)}.jsonl"), 'w')
      @out.sync = true
      @pid = Process.pid
      @forked = true
      emit('kind' => 'start', 'ruby' => RUBY_VERSION, 'pid' => Process.pid, 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => ENV['CORVINT_LINECOV_LAUNCH'])
    end

    def encode(value)
      case value
      when Hash then +'{' << value.map { |k, v| "#{encode(k.to_s)}:#{encode(v)}" }.join(',') << '}'
      when Array then +'[' << value.map { |v| encode(v) }.join(',') << ']'
      when String then string(value)
      when Integer then value.to_s
      when true, false then value.to_s
      when nil then 'null'
      else string(value.to_s)
      end
    end

    def string(s)
      s = s.encode('UTF-8', invalid: :replace, undef: :replace)
      +'"' << s.gsub(/["\\\u0000-\u001f]/) { |c| format('\\u%04x', c.ord) } << '"'
    end
  end

  # SkipOutside never defers to a later load_iseq hook: a cached
  # instruction sequence of a repository file would carry no coverage.
  module SkipOutside
    def load_iseq(path)
      return nil if CorvintLinecov.relative(path)

      compile_file(path, coverage_enabled: false)
    rescue SyntaxError
      nil
    end
  end

  module ExecHook
    def popen(*args, **kwargs, &block)
      CorvintLinecov.emit('kind' => 'unobserved-child', 'test' => ENV['CORVINT_LINECOV_TEST'])
      super
    end

    def spawn(*args, **kwargs, &block)
      token = "#{Process.pid}-#{rand(1 << 48)}"
      CorvintLinecov.emit('kind' => 'launch', 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => token)
      env = args.first.is_a?(Hash) ? args.shift.dup : {}
      env['CORVINT_LINECOV_LAUNCH'] = token
      super(env, *args, **kwargs, &block)
    end

    def system(*args, **kwargs, &block)
      token = "#{Process.pid}-#{rand(1 << 48)}"
      CorvintLinecov.emit('kind' => 'launch', 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => token)
      env = args.first.is_a?(Hash) ? args.shift.dup : {}
      env['CORVINT_LINECOV_LAUNCH'] = token
      super(env, *args, **kwargs, &block)
    end

    def `(command)
      CorvintLinecov.emit('kind' => 'unobserved-child', 'test' => ENV['CORVINT_LINECOV_TEST'])
      super
    end

    # A fork carries a launch token like spawn: a child that completes its
    # dump joins it, and one that ends abruptly (exit!, a kill) leaves it
    # unjoined, so the test's record stays incomplete.
    def fork(*args, &block)
      token = "fork-#{Process.pid}-#{rand(1 << 48)}"
      CorvintLinecov.emit('kind' => 'launch', 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => token)
      parent = Process.pid
      previous = ENV['CORVINT_LINECOV_LAUNCH']
      ENV['CORVINT_LINECOV_LAUNCH'] = token
      begin
        super
      ensure
        ENV['CORVINT_LINECOV_LAUNCH'] = previous if Process.pid == parent
      end
    end

    def exec(*args)
      token = "exec-#{Process.pid}-#{rand(1 << 48)}"
      CorvintLinecov.emit('kind' => 'launch', 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => token) if ENV['CORVINT_LINECOV_TEST'] != 'load'
      mark = CorvintLinecov.finish(keep_open: true)
      super
    ensure # reached only when exec failed
      CorvintLinecov.resume(mark)
      CorvintLinecov.emit('kind' => 'launch-cancel', 'launch' => token) if token
    end
  end

  module RSpecHook
    def example_started(example)
      CorvintLinecov.begin_test
      super
    end

    def example_passed(example)
      CorvintLinecov.end_test(example.metadata[:rerun_file_path], example.id, 'passed')
      super
    end

    def example_failed(example)
      CorvintLinecov.end_test(example.metadata[:rerun_file_path], example.id, 'failed')
      super
    end

    def example_pending(example)
      CorvintLinecov.end_test(example.metadata[:rerun_file_path], example.id, 'pending')
      super
    end
  end

  module IsolatedRSpecHook
    def run(*args)
      return false unless CorvintLinecov.wanted(metadata[:rerun_file_path], id)
      super
    end
  end

  module MinitestHook
    def run
      return Minitest::Result.from(self) unless CorvintLinecov.wanted(method(name).source_location&.first, "#{self.class.name}##{name}")
      CorvintLinecov.begin_test
      result = super
      status = if result.skipped? then 'pending'
               elsif result.passed? then 'passed'
               else 'failed'
               end
      file = method(name).source_location&.first
      CorvintLinecov.end_test(file, "#{self.class.name}##{name}", status)
      result
    end
  end

  module TestUnitHook
    def run(result)
      selected = CorvintLinecov.wanted(method(method_name).source_location&.first, CorvintLinecov.unit_name(self))
      return unless selected
      CorvintLinecov.begin_test
      super
    ensure
      if selected
        file = method(method_name).source_location&.first
        CorvintLinecov.end_test(file, CorvintLinecov.unit_name(self), passed? ? 'passed' : 'failed')
      end
    end
  end
end

# A process whose environment lost the collector's settings is not collected.
CorvintLinecov.start if CorvintLinecov::DIR && ENV['CORVINT_LINECOV_ROOT']
