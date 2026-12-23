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
# coverage under that test at exit.
#
# A launch is observed only when its own process is: a fork, or a spawn or
# system of this Ruby by program and arguments, without a shell and without a
# redirection. It carries a token that the completed dump of the process this
# one started must join; a process further down cannot. Every other launch is
# an unobserved child, whatever Ruby processes run beneath it.
#
# A process that replaces itself through exec (bundle exec, a wrapper script)
# writes its dump first, since exec skips at_exit. An exec that fails (a
# missing command) drops the dump's closing lines and keeps collecting. The
# dump of a process that replaced itself with the suite is kept as a child's:
# what it ran and read counts as load-time code.
#
# Coverage proves execution, not filesystem reads (LPCV-V0-952), so each
# window also reports the repository files it opened ("reads") and the
# directories it listed ("listings"): File and IO opens and reads, Dir
# listings and globs, and the parsers that read a path themselves. A read no
# hook can name keeps its test whole instead: a command opened as a pipe is an
# unobserved child, and any use of ARGF, a directory opened by descriptor, a
# method of Kernel reached around its hook and a started Ractor, whose calls no
# hook may note, are unobserved reads.
#
# It writes JSON lines by hand rather than requiring json, so it never
# activates a gem version the project's bundle pins differently.
require 'coverage'
require 'rbconfig'

module CorvintLinecov
  DIR = ENV['CORVINT_LINECOV_DIR']
  # The root as given and as resolved: a require_relative path is resolved,
  # a -I one is not.
  ROOTS = [ENV['CORVINT_LINECOV_ROOT'].to_s].flat_map do |root|
    [root, (File.realpath(root) rescue root)].map { |r| File.join(r, '').freeze }
  end.uniq.freeze
  OWNER = ENV['CORVINT_LINECOV_OWNER']
  # What decides which code runs before this file in a process launched below.
  SETTINGS = ENV.values_at('RUBYOPT', 'RUBYLIB').freeze
  SUITE = OWNER.nil? || OWNER == Process.pid.to_s
  MAIN = defined?(Ractor) ? Ractor.current : nil
  # Its own generator, so collecting never moves the sequence a test seeded.
  IDS = Random.new

  # Prism's file entry points, hooked when its module opens, before it defines
  # them; observe_prism reports any other.
  PRISM = %i[parse_file parse_file_comments parse_file_success? parse_file_failure? parse_lex_file lex_file dump_file profile_file].freeze
  # The launch options that open no file.
  PLAIN = %i[chdir close_others exception new_pgroup pgroup umask unsetenv_others].freeze
  KERNEL = [Kernel, Kernel.singleton_class, Process.singleton_class, IO.singleton_class].freeze
  # What the call trace acts on, by method name.
  TRACED = {
    **(ARGF.class.instance_methods(false) - %i[argv inspect to_s]).to_h { |name| [name, :argf] },
    **%i[load eval class_eval module_eval instance_eval].to_h { |name| [name, :load] },
    **%i[spawn system exec fork _fork popen getpty ` open].to_h { |name| [name, :kernel] },
    new: :new, trace: :trace, set_trace_func: :trace
  }.freeze
  # What Ruby itself loads before any -r file: its own library, RubyGems, and
  # the gems RubyGems starts with, which may be newer than the library's.
  LIBRARY = RbConfig::CONFIG.values_at('rubylibdir', 'rubyarchdir').compact.map { |dir| File.join(dir, '').freeze }.freeze
  PRELUDE = %r{/(?:rubygems|did_you_mean|error_highlight|syntax_suggest)(?:/|\.rb\z)}.freeze
  # The options a launched Ruby may have; none loads a file.
  OPTION = /\A-(?:w|W[0-2]?|W:[a-z_-]+|I.+)\z/.freeze
  # Encodings whose strings hold a file name byte for byte.
  BYTES = [Encoding::UTF_8, Encoding::US_ASCII, Encoding::BINARY].freeze
  NAME = Module.instance_method(:name)
  INSPECT = Module.instance_method(:inspect)

  @files = {}
  @relatives = {}
  @seq = 0
  @current = nil
  @framework = nil
  @hook = nil
  @forked = false
  @reads = {}
  @listings = {}
  @prism = []
  @notes = []
  @expected = {}.compare_by_identity
  @unnamed = false

  class << self
    attr_reader :framework

    def start
      ENV['CORVINT_LINECOV_OWNER'] = Process.pid.to_s if SUITE
      ENV['CORVINT_LINECOV_TEST'] ||= 'load'
      suite = File.join(DIR, 'suite.jsonl')
      File.rename(suite, child_dump) if SUITE && OWNER && File.exist?(suite)
      @out = File.open(SUITE ? suite : child_dump, 'w')
      @out.sync = true
      @pid = Process.pid
      emit('kind' => 'start', 'ruby' => RUBY_VERSION, 'pid' => Process.pid, 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => launched)
      unobserved('load') if preloaded?
      skip_outside
      Coverage.start(lines: true, methods: true)
      at_exit { finish }
      observe_launches
      observe_reads
      noting { note_read($PROGRAM_NAME) } unless SUITE
      @trace = TracePoint.new(:call, :c_call) { |tp| (kind = TRACED[tp.method_id]) && traced(kind, tp) }
      @trace.enable
      watch if SUITE
    end

    def child_dump
      File.join(DIR, "child-#{Process.pid}-#{IDS.rand(1 << 48)}.jsonl")
    end

    # launched is the token of the launch that started this process. The token
    # names the process that launched it, so a process further down, which only
    # inherited the variable, has none.
    def launched
      token = ENV['CORVINT_LINECOV_LAUNCH']
      token if token && token[/\d+/] == Process.ppid.to_s
    end

    # preloaded? says whether a file that is not part of a plain start was
    # loaded before this one, by a -r option or by a library directory put in
    # front of Ruby's own: what it ran and read is lost. Ruby's own library
    # reads no project file, except Bundler, which evaluates the Gemfile.
    def preloaded?
      $LOADED_FEATURES.any? do |file|
        next false unless file.include?('/')
        next true if file.match?(%r{/bundler(?:/|\.rb\z)})

        !file.start_with?(*LIBRARY) && (!PRELUDE.match?(file) || !relative(file).nil?)
      end
    end

    # foreign is true in a Ractor other than the main one, where no hook may
    # touch the collector's state; the trace reported the Ractor when it began.
    def foreign
      MAIN && !MAIN.equal?(Ractor.current)
    end

    # window names the test running now, or "load".
    def window
      @current ? @current.first.to_s : ENV['CORVINT_LINECOV_TEST']
    end

    def unobserved(kind)
      emit('kind' => "unobserved-#{kind}", 'test' => window)
    end

    # traced acts on a call the trace saw: one that may run load-time code, a
    # use of ARGF, whose current file has no name that can be asked for without
    # opening it, a new Ractor, a trace a test starts, in whose handler this
    # one is silent, or a launch or open that no hook announced through expect
    # (a version of Kernel's method that the suite defines on Kernel itself). PTY has no
    # hook: each of its launches is unobserved.
    def traced(kind, call)
      owner = call.defined_class
      case kind
      when :load
        @dynamic_load = true if @current
      when :argf
        unobserved('read') if owner.equal?(ARGF.class)
      when :new
        unobserved('read') if MAIN && owner.equal?(Ractor.singleton_class)
        traced(:trace, call) if owner.equal?(TracePoint.singleton_class)
      when :trace
        unobserved('read') if window != 'load' && [TracePoint.singleton_class, Kernel].include?(owner)
      when :kernel
        return if call.event == :call && call.path == __FILE__ # a hook itself
        return unobserved('child') if %w[PTY #<Class:PTY>].include?(INSPECT.bind_call(owner))
        # IO.open takes a descriptor, and File.open goes through File#initialize.
        return if call.method_id == :open ? !KERNEL.first(2).include?(owner) : !KERNEL.include?(owner)
        if @expected[Thread.current] == call.method_id
          # A library that overrides Process._fork makes fork call it (Ruby 3.1).
          return expect(call.method_id == :fork && forks_through_ruby? ? :_fork : nil)
        end

        unobserved(call.method_id == :open ? 'read' : 'child')
      end
    end

    # expect tells the trace that a hook has dealt with the call to come.
    def expect(name)
      name ? @expected[Thread.current] = name : @expected.delete(Thread.current)
    end

    def forks_through_ruby?
      Process.respond_to?(:_fork) && !Process.method(:_fork).source_location.nil?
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
      own_dump
      unobserved('read') if observe_prism
      take('load') if @current.nil?
      @dynamic_load = false
      # A Ractor an earlier test started may read during this one.
      @shared = MAIN && Ractor.count > 1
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
      package = relative(package.to_s) || package.to_s
      unnamed = exact(package).nil? || exact(name.to_s).nil?
      emit('kind' => 'unobserved-read', 'test' => seq.to_s) if observe_prism || @shared || unnamed
      take('test', 'seq' => seq, 'package' => package, 'name' => name.to_s,
                   'status' => status, 'loaded' => @dynamic_load || ($LOADED_FEATURES[features..] || []).any? { |f| relative(f) },
                   'elapsed_ns' => Process.clock_gettime(Process::CLOCK_MONOTONIC, :nanosecond) - began)
    end

    def take(kind, fields = {})
      lines, methods = executed(Coverage.result(stop: false, clear: true))
      emit('kind' => 'unobserved-read', 'test' => (fields['seq'] || window).to_s) if @unnamed
      event = { 'kind' => kind }.merge(fields).merge('lines' => lines, 'methods' => methods)
      event['reads'] = @reads.keys unless @reads.empty?
      event['listings'] = @listings.keys unless @listings.empty?
      @reads = {}
      @listings = {}
      emit(event)
    end

    # observe_launches puts the launch hooks on the modules that own Ruby's
    # methods. In front of Kernel, on Object say, a hook would hide the version
    # that a suite defines on Kernel or includes into Object: a fake would not
    # be called, and the real command would run.
    def observe_launches
      [Kernel, Process, IO].each { |m| hook_launches(m.singleton_class, m.public_methods) }
      hook_launches(Kernel, Kernel.private_instance_methods(false))
    end

    def hook_launches(target, names)
      (ExecHook.instance_methods & names).each do |name|
        hidden = target.private_method_defined?(name)
        keep(target, name, "corvint_linecov_#{name == :` ? 'backtick' : name}")
        target.send(:define_method, name, ExecHook.instance_method(name))
        target.send(:private, name) if hidden
      end
    end

    # keep gives Ruby's own method a private second name for its hook to call.
    # The hook then takes the method's place instead of standing in front of it
    # in a prepended module, where a library that aliases the method and later
    # restores the alias (Minitest's stub) would make the hook call itself.
    def keep(target, name, own)
      target.send(:alias_method, own, name)
      target.send(:private, own)
    end

    # observe_reads hooks the calls that open a file or list a directory by
    # name. File#initialize serves File.new, File.open, Kernel#open and every
    # library that opens through them (Pathname, YAML, CSV, FileUtils); the
    # IO class methods, IO#reopen and the parsers open in C without it.
    def observe_reads
      read = ->(args) { note_read(args.first) }
      list = ->(args) { note_listing(args.first) }
      source = ->(args) { name = path_name(args.first) and (piped(name) || note_read(name)) }
      pipe = lambda do |args|
        name = path_name(args.first) and piped(name)
      ensure
        expect(:open)
      end
      # Any other source is a reader whose own methods copy_stream calls.
      copy = ->(args) { source.call(args) if args.first.is_a?(String) || args.first.respond_to?(:to_path) }
      observe(IO.singleton_class, %i[read binread readlines foreach sysopen], source)
      observe(IO.singleton_class, %i[copy_stream], copy)
      observe(File, %i[initialize], read)
      # A tracked file linked or moved to another name is read through it.
      observe(File.singleton_class, %i[link], read)
      observe(File.singleton_class, %i[rename], ->(args) { note_rename(args.first) })
      observe(IO, %i[reopen], read)
      observe(Dir.singleton_class, %i[glob []], ->(args) { note_glob(args) })
      observe(Dir.singleton_class, %i[open children entries each_child foreach empty?], list)
      observe(Dir.singleton_class, %i[for_fd fchdir], ->(_) { unobserved('read') })
      observe(Dir, %i[initialize], list)
      observe(Kernel.singleton_class, %i[open], pipe)
      observe(Kernel, %i[open], pipe)
      if defined?(RubyVM::AbstractSyntaxTree)
        observe(RubyVM::AbstractSyntaxTree.singleton_class, %i[parse_file], read)
        observe(RubyVM::AbstractSyntaxTree.singleton_class, %i[of], ->(args) { note_source(args.first) })
      end
      if defined?(RubyVM::InstructionSequence)
        observe(RubyVM::InstructionSequence.singleton_class, %i[compile_file compile_file_prism compile_file_parsey], read)
      end
      observe_prism
      @modules = TracePoint.new(:class) { |tp| hook_prism(PRISM) if NAME.bind_call(tp.self) == 'Prism' && @prism.empty? }
      @modules.enable
    end

    # hook_prism works before Prism defines its methods, so its hooks stand in
    # front of them in a prepended module.
    def hook_prism(names)
      @prism += names
      id = noted(->(args) { note_read(args.first) })
      hooks = Module.new
      names.each { |name| define(hooks, ::Prism.singleton_class, name, id, 'super') }
      ::Prism.singleton_class.prepend(hooks)
    end

    # observe_prism hooks each file entry point of a loaded Prism that is not
    # hooked yet, and reports whether there was one: the window may have read
    # through it unseen.
    def observe_prism
      return false if Object.autoload?(:Prism) || !defined?(::Prism) || !::Prism.respond_to?(:parse_file)

      names = ::Prism.singleton_methods.grep(/_file/) - @prism
      hook_prism(names) unless names.empty?
      !names.empty?
    end

    # observe hooks those of names that target defines.
    def observe(target, names, note)
      id = noted(note)
      names.each_with_index do |name, i|
        next unless target.method_defined?(name) || target.private_method_defined?(name)

        own = "corvint_linecov_#{id}_#{i}"
        keep(target, name, own)
        define(target, target, name, id, own)
      end
    end

    def noted(note)
      @notes << note
      @notes.size - 1
    end

    # define gives into a method that notes its arguments and passes the call
    # on unchanged through own, with the visibility and the number of required
    # arguments the target's method has. It is defined from text: a method
    # defined from a block may not be called in another Ractor.
    def define(into, target, name, id, own)
      hidden = target.private_method_defined?(name)
      kinds = hidden || target.method_defined?(name) ? target.instance_method(name).parameters.map(&:first) : [:rest]
      args = kinds.count(:req).times.map { |i| "arg#{i}" }
      rest = kinds.any? { |kind| kind != :req }
      args << '*rest' if rest
      args = args.join(', ')
      into.module_eval("def #{name}(#{args}, &block); CorvintLinecov.note(#{id}, [#{args}]); #{own}(#{args}, &block); end", __FILE__, __LINE__)
      into.send(:ruby2_keywords, name) if rest
      into.send(:private, name) if hidden
    end

    def note(id, args)
      noting { @notes[id].call(args) } unless foreign
    end

    # noting never lets a note fail the call it observes: a name it cannot
    # resolve is an unobserved read of the running window.
    def noting
      yield
    rescue StandardError
      unobserved('read')
    end

    # piped reports a command opened as a pipe ("|command"), which Ruby
    # starts without calling popen.
    def piped(name)
      return false unless name.start_with?('|')

      unobserved('child')
      true
    end

    # note_source records the file a method, a proc or a backtrace location
    # was compiled from; one without a file has no source to read.
    def note_source(body)
      path = body.respond_to?(:absolute_path) ? body.absolute_path || body.path : body.source_location&.first
      note_read(path) if path
    end

    # Every open counts as a read, whatever its mode.
    def note_read(path)
      resolutions(path).each do |full|
        rel = relative(full)
        @reads[recorded(rel)] = true if rel
      end
    end

    # A directory of the repository that gets another name takes the files in
    # it along, unnamed.
    def note_rename(path)
      note_read(path)
      moved = resolutions(path).any? { |full| directory(full) && File.directory?(full) }
      raise ArgumentError, 'a directory was renamed' if moved
    end

    def note_listing(path)
      resolutions(path).each do |full|
        rel = directory(full)
        @listings[recorded(rel)] = true if rel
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

    # recorded returns the name to record, or raises where there is none.
    def recorded(rel)
      exact(rel) || raise(ArgumentError, 'a name that is not UTF-8')
    end

    # exact returns a name as the UTF-8 string Git knows it by, its bytes
    # unchanged whatever the locale calls them, or nil when there is none.
    def exact(name)
      bytes = name.dup.force_encoding(Encoding::UTF_8)
      bytes if bytes.valid_encoding? && (name.ascii_only? || BYTES.include?(name.encoding))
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
    # the same as walking every counter. @unnamed says that a file ran whose
    # name cannot be recorded.
    def executed(result)
      lines = {}
      methods = {}
      @unnamed = false
      result.each do |abs, cov|
        rel, name = (@relatives[abs] ||= relative(abs).then { |path| [path, path && exact(path)] })
        next unless rel

        counts = cov[:lines]
        next @unnamed ||= counts.any? { |n| n&.positive? } unless (rel = name)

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
        # result (a coverage report reads every source at exit). What it read
        # before an exec may reach the suite that replaces it.
        unless keep_open
          @reads = {}
          @listings = {}
        end
        take('load')
        dry = @framework&.first == 'rspec' && ::RSpec.configuration.dry_run?
        emit('kind' => 'framework', 'name' => @framework&.first, 'version' => @framework && version, 'dry_run' => dry)
      else
        unobserved('read') if observe_prism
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

      @out = File.open(child_dump, 'w')
      @out.sync = true
      @pid = Process.pid
      @forked = true
      emit('kind' => 'start', 'ruby' => RUBY_VERSION, 'pid' => Process.pid, 'test' => ENV['CORVINT_LINECOV_TEST'], 'launch' => launched)
    end

    # launch reports a launch and returns its arguments: with a token in the
    # environment when it starts this Ruby itself, as given otherwise.
    def launch(name, args, options)
      return args if foreign

      env, *rest = args.first.is_a?(Hash) ? args : [{}, *args]
      if direct?(env, rest, options) && ENV.values_at('RUBYOPT', 'RUBYLIB') == SETTINGS
        token = "#{Process.pid}-#{IDS.rand(1 << 48)}"
        emit('kind' => 'launch', 'test' => window, 'launch' => token)
        args = [env.merge('CORVINT_LINECOV_LAUNCH' => token), *rest]
      else
        unobserved('child')
      end
      expect(name)
      args
    end

    # replaced names an exec. Only the suite process, outside every test, may
    # replace itself observed, with this Ruby launched directly: the new suite
    # process keeps this dump, which joins the token. No process joins the
    # token of any other exec, so one that succeeds leaves its window
    # incomplete.
    def replaced(args)
      env, *rest = args.first.is_a?(Hash) ? args : [{}, *args]
      suite = Process.pid.to_s == ENV['CORVINT_LINECOV_OWNER'] && window == 'load' && direct?(env, rest, {})
      "#{suite ? 'suite' : 'exec'}-#{Process.pid}-#{IDS.rand(1 << 48)}"
    end

    # first changes the environment so that the process that replaces this one
    # loads this file before Bundler's setup, which evaluates the Gemfile. bundle
    # exec asks for that setup twice: in front of RUBYOPT, and in BUNDLER_SETUP,
    # which RubyGems loads before any option. It returns what to restore.
    def first
      was = %w[RUBYOPT BUNDLER_SETUP].to_h { |name| [name, ENV[name]] }
      own, rest = was['RUBYOPT'].to_s.split.partition { |option| option.end_with?('/corvint_linecov.rb') }
      ENV['RUBYOPT'] = [*own, *rest].join(' ')
      ENV.delete('BUNDLER_SETUP') if rest.any? { |option| option.end_with?('bundler/setup') }
      was
    end

    # direct? says whether a launch names this Ruby as its program and passes
    # it only arguments that load nothing before this file, so no shell or
    # other program runs, and redirects nothing. Whatever it cannot read is not
    # direct.
    def direct?(env, args, options)
      *args, last = args if args.last.is_a?(Hash)
      program, *rest = args
      program, = program if program.is_a?(Array) && program.size == 2
      return false if (options.keys + (last || {}).keys - PLAIN).any? || env.key?('RUBYOPT') || env.key?('RUBYLIB')
      return false unless [program, *rest].all?(String) && plain?(rest)

      file = program_file(program, env, options[:chdir] || last&.fetch(:chdir, nil))
      !file.nil? && File.realpath(file) == File.realpath(RbConfig.ruby)
    rescue StandardError
      false
    end

    # plain? reads a Ruby command line up to its script. Only the forms it knows
    # are plain: -e with its code, -I with its directory, warning options, and a
    # script or code to run, so none is read from standard input.
    def plain?(args)
      code = false
      until args.empty?
        arg, *args = args
        case arg
        when '-e', '-I'
          return false if args.empty?

          code ||= arg == '-e'
          args = args.drop(1)
        when OPTION then next
        when '--' then return code || (!args.empty? && args.first != '-')
        else return !arg.start_with?('-')
        end
      end
      code
    end

    # program_file finds the file a launch runs. A search the child's own
    # environment or directory would decide finds none.
    def program_file(program, env, dir)
      return File.expand_path(literal(program), dir || '.') if program.include?('/')
      return if env.key?('PATH')

      ENV['PATH'].to_s.split(File::PATH_SEPARATOR, -1).each do |entry|
        return nil unless File.absolute_path?(entry)

        file = File.join(entry, program)
        found = [file, file + RbConfig::CONFIG['EXEEXT'].to_s].find { |f| File.file?(f) && File.executable?(f) }
        return found if found
      end
      nil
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
      s = exact(s) || s.encode('UTF-8', invalid: :replace, undef: :replace)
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

  # ExecHook reports every launch (LPCV-V0-7643). A command line and a pipe
  # may run any program, so popen and a backtick are always unobserved. Each
  # hook calls the method it took the place of by its second name (keep).
  module ExecHook
    def popen(*args, **kwargs, &block)
      CorvintLinecov.launch(:popen, [], {})
      corvint_linecov_popen(*args, **kwargs, &block)
    end

    def spawn(*args, **kwargs, &block)
      corvint_linecov_spawn(*CorvintLinecov.launch(:spawn, args, kwargs), **kwargs, &block)
    end

    def system(*args, **kwargs, &block)
      corvint_linecov_system(*CorvintLinecov.launch(:system, args, kwargs), **kwargs, &block)
    end

    def `(command)
      CorvintLinecov.launch(:`, [], {})
      corvint_linecov_backtick(command)
    end

    # A fork carries a launch token like spawn: a child that completes its
    # dump joins it, and one that ends abruptly (exit!, a kill) leaves it
    # unjoined, so the test's record stays incomplete.
    def fork(*args, &block)
      return corvint_linecov_fork(*args, &block) if CorvintLinecov.foreign

      token = "fork-#{Process.pid}-#{IDS.rand(1 << 48)}"
      CorvintLinecov.emit('kind' => 'launch', 'test' => CorvintLinecov.window, 'launch' => token)
      parent = Process.pid
      previous = ENV['CORVINT_LINECOV_LAUNCH']
      ENV['CORVINT_LINECOV_LAUNCH'] = token
      begin
        CorvintLinecov.expect(:fork)
        corvint_linecov_fork(*args, &block)
      ensure
        CorvintLinecov.expect(nil)
        ENV['CORVINT_LINECOV_LAUNCH'] = previous if Process.pid == parent
      end
    end

    def exec(*args)
      return corvint_linecov_exec(*args) if CorvintLinecov.foreign

      begin
        token = CorvintLinecov.replaced(args)
        CorvintLinecov.emit('kind' => 'launch', 'test' => CorvintLinecov.window, 'launch' => token)
        mark = CorvintLinecov.finish(keep_open: true)
        CorvintLinecov.expect(:exec)
        was = CorvintLinecov.first if token.start_with?('suite-')
        corvint_linecov_exec(*args)
      ensure # reached only when exec failed
        ENV.update(was) if was
        CorvintLinecov.resume(mark)
        CorvintLinecov.emit('kind' => 'launch-cancel', 'launch' => token)
      end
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
