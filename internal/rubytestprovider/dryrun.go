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
	// --dry-run=client of another program in an exec prefix is not one.
	dryRunOption = regexp.MustCompile(`(?i)^--dry(?:[-_](?:r(?:un?)?)?)?$`)
	// dryRunInTemplate is that option anywhere in an options file that holds ERB,
	// whose code can build or place a word in ways splitting does not show.
	dryRunInTemplate = regexp.MustCompile(`(?im)(?:^|[^\w-])--dry(?:[-_](?:r(?:un?)?)?)?(?:$|[^\w=-])`)
	optionsFileFlag  = regexp.MustCompile(`^(?:-O|(?i:--o(?:p(?:t(?:i(?:o(?:ns?)?)?)?)?)?))(?:=|$)|^-O`)
	// textOption is an RSpec option whose value is free text, alone or with
	// that value attached.
	textOption = regexp.MustCompile(`^(?:(?i:--(?:example(?:[-_]matches)?|tag|(?:exclude[-_])?pattern))(?:=|$)|-[eEtP])`)
	// specOptsWord sets SPEC_OPTS: an assignment, or a container option such as
	// --env=SPEC_OPTS=... that holds one.
	specOptsWord = regexp.MustCompile(`(?s)^(?:-[\w-]*=?)?SPEC_OPTS=(.*)$`)
)

// dryRunRequested names the place that asks RSpec for a dry run, "" for none.
// RSpec's stock JSON report does not say that it is one, so the option is
// looked for wherever RSpec reads it: the command, SPEC_OPTS, and either the
// --options file the command names or the project and home files that such a
// file replaces. A dry run that spec code configures, or that only
// a container's own files or environment ask for, is not visible here; the
// Corvint formatter reports those from inside the run.
func dryRunRequested(dir string, argv []string) string {
	if commandAsksDryRun(argv) {
		return "the command"
	}
	if optionsAskDryRun(shellWords(os.Getenv("SPEC_OPTS"))) {
		return "SPEC_OPTS"
	}
	rspecArguments := rspecArgumentsStart(argv)
	replaced := false
	for index, word := range argv {
		flag := optionsFileFlag.FindString(word)
		if flag == "" {
			continue
		}
		path := word[len(flag):]
		if path == "" && index+1 < len(argv) {
			path = argv[index+1]
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		if optionsFileAsksDryRun(path) {
			return "the --options file"
		}
		// Only RSpec's own option replaces the other files, and a file this host
		// cannot see may not be RSpec's.
		info, err := os.Stat(path)
		replaced = replaced || index >= rspecArguments && err == nil && info.Mode().IsRegular()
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

// OptionsAskDryRun reports whether the command line argv, or any RSpec options
// file in files, asks RSpec for a dry run. A file that cannot be read asks for
// none.
func OptionsAskDryRun(argv, files []string) bool {
	return commandAsksDryRun(argv) || slices.ContainsFunc(files, optionsFileAsksDryRun)
}

func optionsFileAsksDryRun(path string) bool {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false // RSpec reads it as the same user
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxOptionsFileBytes))
	if err != nil {
		return false
	}
	template := strings.Contains(string(data), "<%")
	var words []string
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if template && dryRunInTemplate.MatchString(line) {
			return true
		}
		words = append(words, shellWords(line)...)
	}
	return !template && optionsAskDryRun(words)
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

func namesRSpec(word string) bool { return filepath.Base(word) == "rspec" }

// rspecArgumentsStart is the index in argv from which every word is RSpec's:
// after the last word that names rspec, or without one after the last "--".
// It is len(argv) when neither shows where RSpec's own arguments start.
func rspecArgumentsStart(argv []string) int {
	if slices.ContainsFunc(argv, namesRSpec) {
		return afterLast(argv, namesRSpec)
	}
	return afterLast(argv, func(word string) bool { return word == "--" })
}

// commandAsksDryRun reports whether the command line argv asks RSpec for a dry
// run. Only the words after the one that names rspec are known to be RSpec's:
// before it, -t and -e belong to another program, whose next word may be the
// command that runs RSpec.
func commandAsksDryRun(argv []string) bool {
	return wordsAskDryRun(argv, afterLast(argv, namesRSpec))
}

// optionsAskDryRun is commandAsksDryRun for words that are all RSpec's.
func optionsAskDryRun(words []string) bool { return wordsAskDryRun(words, 0) }

// wordsAskDryRun reports whether one of words, which are RSpec's own from index
// own, is the dry-run option. A word may itself be a command line
// (sh -c "rspec --dry-run") or set SPEC_OPTS, so it is split and looked through
// too, unless it is the text of an RSpec option: --example "supports --dry-run"
// asks for no dry run, and neither does --example --dry-run.
func wordsAskDryRun(words []string, own int) bool {
	isText := false
	for index, word := range words {
		if set := specOptsWord.FindStringSubmatch(word); set != nil {
			if optionsAskDryRun(shellWords(set[1])) {
				return true
			}
			isText = false
			continue
		}
		if isText {
			isText = false
			continue
		}
		if index >= own {
			if option := textOption.FindString(word); option != "" {
				isText = option == word && !strings.HasSuffix(option, "=")
				continue
			}
		}
		if dryRunOption.MatchString(word) {
			return true
		}
		// Splitting drops at least one byte or changes nothing, so this ends.
		if inner := shellWords(word); !slices.Equal(inner, []string{word}) && commandAsksDryRun(inner) {
			return true
		}
	}
	return false
}

// shellWords splits text as a POSIX shell, and RSpec for its options files,
// does: quotes and backslashes join a word. Command separators and redirections
// end one too, and
// an unfinished quote runs to the end of text.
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
		case quote == 0 && strings.IndexByte(" \t\r\n;&|()<>`", c) >= 0:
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
