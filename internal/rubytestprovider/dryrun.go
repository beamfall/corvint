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
	dryRunOption    = regexp.MustCompile(`(?i)(?:^|[^\w-])--dry(?:[-_](?:r(?:un?)?)?)?(?:$|[^\w=-])`)
	optionsFileFlag = regexp.MustCompile(`^(?:-O|--o(?:p(?:t(?:i(?:o(?:ns?)?)?)?)?)?)(?:=|$)|^-O`)
)

// dryRunRequested names the place that asks RSpec for a dry run, "" for none.
// RSpec's stock JSON report does not say that it is one, so the option is
// looked for wherever RSpec reads it: the command, SPEC_OPTS, and either the
// --options file the command names or the project and home files that such a
// file replaces. A dry run that spec code configures, or that only
// a container's own files or environment ask for, is not visible here; the
// Corvint formatter reports those from inside the run.
func dryRunRequested(dir string, argv []string) string {
	words := append(append([]string{}, argv...), strings.Fields(os.Getenv("SPEC_OPTS"))...)
	for index, word := range words {
		if dryRunOption.MatchString(word) {
			if index < len(argv) {
				return "the command"
			}
			return "SPEC_OPTS"
		}
	}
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
		// A file this host cannot see may be some other program's option.
		info, err := os.Stat(path)
		replaced = replaced || err == nil && info.Mode().IsRegular()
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

// OptionsAskDryRun reports whether any of words, or any RSpec options file in
// files, asks RSpec for a dry run. A file that cannot be read asks for none.
func OptionsAskDryRun(words, files []string) bool {
	return slices.ContainsFunc(words, dryRunOption.MatchString) || slices.ContainsFunc(files, optionsFileAsksDryRun)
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
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && dryRunOption.MatchString(line) {
			return true
		}
	}
	return false
}
