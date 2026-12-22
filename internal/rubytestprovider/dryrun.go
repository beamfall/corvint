package rubytestprovider

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxOptionsFileBytes bounds the read of one RSpec options file.
const maxOptionsFileBytes = 1 << 20

var (
	// dryRunOption is --dry-run or a spelling OptionParser accepts for it: an
	// abbreviation, any case, "_" for "-". It takes no value, so the
	// --dry-run=client of another program in an exec prefix is not one. RSpec has
	// no short form: it refuses -D as an invalid option.
	dryRunOption = regexp.MustCompile(`(?im)(?:^|[^\w-])--dry(?:[-_](?:r(?:un?)?)?)?(?:$|[^\w=-])`)
	// optionsFileFlag is RSpec's -O, alone or after short options that take no
	// value, or --options, with the text up to its value.
	optionsFileFlag = regexp.MustCompile(`^(?:-[bcnwX]*O|(?i:--o(?:p(?:t(?:i(?:o(?:ns?)?)?)?)?)?)(?:=|$))`)
	// textOption is an RSpec option whose value is free text, alone or with
	// that value attached.
	textOption = regexp.MustCompile(`^(?:(?i:--(?:example(?:[-_]matches)?|tag|(?:exclude[-_])?pattern))(?:=|$)|-[bcnwX]*[eEtP])`)
	// assignment is the start of an environment assignment.
	assignment = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	// shellEscape is a backslash and the character it applies to.
	shellEscape = regexp.MustCompile(`(?s)\\.`)
	unquote     = strings.NewReplacer(`"`, "", `'`, "", `\`, "")
)

// dryRunRequested names the place that asks RSpec for a dry run, "" for none.
// RSpec's stock JSON report does not say that it is one, so the option is
// looked for wherever RSpec reads it: the command, SPEC_OPTS, and either the
// --options file the command names or the project and home files that such a
// file replaces. Where the option cannot be told from text that merely holds it,
// the answer is a dry run: a missed one would prove tests that never ran. A dry
// run that spec code configures, that an options file's ERB computes, or that
// only a container's own files or environment ask for is not visible here; the
// Corvint formatter reports those from inside the run.
func dryRunRequested(dir string, argv []string) string {
	if commandAsksDryRun(argv) {
		return "the command"
	}
	if wordsAskDryRun(shellWords(os.Getenv("SPEC_OPTS"))) {
		return "SPEC_OPTS"
	}
	asks, replaced := namedOptionsFiles(dir, argv)
	if asks {
		return "the --options file"
	}
	if replaced {
		return ""
	}
	home, config := os.Getenv("HOME"), os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	for _, file := range [][2]string{
		{".rspec", filepath.Join(dir, ".rspec")},
		{".rspec-local", filepath.Join(dir, ".rspec-local")},
		{"~/.rspec", filepath.Join(home, ".rspec")},
		{"the user's rspec/options", filepath.Join(config, "rspec", "options")},
	} {
		if filepath.IsAbs(file[1]) && optionsFileAsksDryRun(file[1]) {
			return file[0]
		}
	}
	return ""
}

// OptionsAskDryRun reports whether the command line argv, an options file it
// names relative to dir, or the options file RSpec then reads asks for a dry run.
// That file is config, given after argv, or else the project's own files unless
// argv replaces them. A file that cannot be read asks for none.
func OptionsAskDryRun(dir string, argv []string, config string) bool {
	if commandAsksDryRun(argv) {
		return true
	}
	asks, replaced := namedOptionsFiles(dir, argv)
	if asks || config != "" {
		return asks || optionsFileAsksDryRun(config)
	}
	return !replaced && (optionsFileAsksDryRun(filepath.Join(dir, ".rspec")) ||
		optionsFileAsksDryRun(filepath.Join(dir, ".rspec-local")))
}

// namedOptionsFiles reports whether an options file that argv names, itself or
// in a command line it holds (sh -c "rspec -O ci.rspec"), asks for a dry run, and
// whether one replaces the project and home files. Only RSpec's own option does,
// and a file this host cannot see may not be RSpec's. The text of another of its
// options (--example "--options=x") names no file; where it may be another
// program's, it may name one but replaces none.
func namedOptionsFiles(dir string, argv []string) (asks, replaced bool) {
	own, certain := rspecArguments(argv)
	read := map[string]bool{}
	text := freeText(argv, own)
	look := func(words []string, own int, text map[int]bool) {
		for index, word := range words {
			if certain && text[index] {
				continue
			}
			flag := optionsFileFlag.FindString(word)
			if flag == "" {
				continue
			}
			path := word[len(flag):]
			if path == "" && index+1 < len(words) {
				path = words[index+1]
			}
			if !filepath.IsAbs(path) {
				path = filepath.Join(dir, path)
			}
			if !read[path] {
				read[path] = true
				asks = asks || optionsFileAsksDryRun(path)
			}
			info, err := os.Stat(path)
			replaced = replaced || index >= own && !text[index] && err == nil && info.Mode().IsRegular()
		}
	}
	look(argv, own, text)
	for index, word := range argv {
		if inner := strings.FieldsFunc(word, endsShellWord); len(inner) > 1 && !(certain && text[index]) {
			look(inner, len(inner), nil)
		}
	}
	return asks, replaced
}

// freeText holds the index of each word of argv from own on that is or carries
// the text of an RSpec option.
func freeText(argv []string, own int) map[int]bool {
	text := map[int]bool{}
	for index := own; index < len(argv); index++ {
		option := textOption.FindString(argv[index])
		if option == "" {
			continue
		}
		text[index] = true
		if option == argv[index] && !strings.HasSuffix(option, "=") && index+1 < len(argv) {
			index++
			text[index] = true
		}
	}
	return text
}

// endsShellWord reports whether r can end a word of a shell command line, or
// the name in an assignment.
func endsShellWord(r rune) bool { return strings.ContainsRune(" \t\r\n;&|()<>=`'\"", r) }

func optionsFileAsksDryRun(path string) bool {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() { //nolint:gosec // G703: an options file RSpec itself reads as this user; only its type is read
		return false
	}
	file, err := os.Open(path) //nolint:gosec // G304: the same file, read up to maxOptionsFileBytes and never printed
	if err != nil {
		return false // RSpec reads it as the same user
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxOptionsFileBytes+1))
	if err != nil {
		return false
	}
	if len(data) > maxOptionsFileBytes {
		return true // what the rest asks for is unknown
	}
	template := strings.Contains(string(data), "<%")
	var words []string
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") && !strings.Contains(line, "<%") {
			continue
		}
		if template && mentionsDryRun(line) {
			return true // ERB can build or place a word in ways splitting does not show
		}
		words = append(words, shellWords(line)...)
	}
	return !template && wordsAskDryRun(words)
}

// afterLast is the index in argv after the last word that named accepts,
// len(argv) without one.
func afterLast(argv []string, named func(string) bool) int {
	for index := len(argv) - 1; index >= 0; index-- {
		if named(argv[index]) {
			return index + 1
		}
	}
	return len(argv)
}

// namesRSpec reports whether word can be the rspec command. An assignment whose
// value is a path to something of that name (APP_ROOT=/srv/rspec) is not.
func namesRSpec(word string) bool {
	return filepath.Base(word) == "rspec" && !assignment.MatchString(word)
}

// launcher is a word that can come before rspec and only starts it.
func launcher(word string) bool {
	return slices.Contains([]string{"bundle", "exec", "ruby", "-S", "env"}, filepath.Base(word)) || assignment.MatchString(word)
}

// rspecArguments is the index in argv from which every word is RSpec's, and
// whether that is certain. It is where rspec is the command that argv runs. A
// host, container or path can have that name too (ssh rspec -t "rake spec"), so
// after any other program the last word that names rspec is only a guess, unless
// it follows bundle exec and no ssh, which has the remote shell split the words
// again. When no word names rspec, its arguments follow the last "--" if an option
// comes next, since any other word there may be a command. An assignment there
// makes it a guess, since -e is also how docker sets one. start is len(argv) when
// nothing shows where they are.
func rspecArguments(argv []string) (start int, certain bool) {
	first := slices.IndexFunc(argv, namesRSpec)
	if first < 0 {
		start = afterLast(argv, func(word string) bool { return word == "--" })
		if start < len(argv) && !strings.HasPrefix(argv[start], "-") {
			start = len(argv)
		}
		return start, !slices.ContainsFunc(argv[start:], assignment.MatchString)
	}
	before := argv[:first]
	if !slices.ContainsFunc(before, func(word string) bool { return !launcher(word) }) ||
		first > 1 && filepath.Base(before[first-2]) == "bundle" && before[first-1] == "exec" &&
			!slices.ContainsFunc(before, func(word string) bool { return filepath.Base(word) == "ssh" }) {
		return first + 1, true
	}
	return afterLast(argv, namesRSpec), false
}

// commandAsksDryRun reports whether the command line argv asks RSpec for a dry
// run. Outside what are certainly RSpec's own arguments a word may be a command
// line or an environment assignment, and -t or -e belongs to another program, so
// any mention of the option there counts, even inside text.
func commandAsksDryRun(argv []string) bool {
	own, certain := rspecArguments(argv)
	if !certain {
		own = len(argv)
	}
	return slices.ContainsFunc(argv[:own], mentionsDryRun) || wordsAskDryRun(argv[own:])
}

// wordsAskDryRun reports whether one of words, all of them RSpec's own, is the
// dry-run option. The text of another option is not: --example "supports
// --dry-run" asks for no dry run, and neither does --example --dry-run.
func wordsAskDryRun(words []string) bool {
	isText := false
	for _, word := range words {
		if isText {
			isText = false
			continue
		}
		if option := textOption.FindString(word); option != "" {
			isText = option == word && !strings.HasSuffix(option, "=")
			continue
		}
		if mentionsDryRun(word) {
			return true
		}
	}
	return false
}

// mentionsDryRun reports whether text holds the dry-run option anywhere, as
// written or with its shell quotes and escapes taken out.
func mentionsDryRun(text string) bool {
	return dryRunOption.MatchString(text) || dryRunOption.MatchString(unquote.Replace(text)) ||
		dryRunOption.MatchString(shellEscape.ReplaceAllString(text, " "))
}

// shellWords splits text as RSpec splits SPEC_OPTS and each line of an options
// file: at white space alone, with quotes and backslashes joining a word. An
// unfinished quote, which RSpec refuses, runs to the end of text.
func shellWords(text string) []string {
	var words []string
	var word strings.Builder
	inWord, quote := false, byte(0)
	end := func() {
		if inWord {
			words = append(words, word.String())
		}
		word.Reset()
		inWord = false
	}
	for index := 0; index < len(text); index++ {
		c := text[index]
		switch {
		case quote == 0 && strings.IndexByte(" \t\r\n\f\v", c) >= 0:
			end()
		case quote == 0 && (c == '\'' || c == '"'):
			quote, inWord = c, true
		case quote == c && quote != 0:
			quote = 0
		case c == '\\' && quote != '\'' && index+1 < len(text) && (quote == 0 || strings.IndexByte("$`\"\\\n", text[index+1]) >= 0):
			index++
			word.WriteByte(text[index])
			inWord = true
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	end()
	return words
}
