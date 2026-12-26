// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// The uses here carry a vouched path on, or end it, only in the form that each
// comment gives (GMS-V0-020). Any other form stays lost.
var (
	// trims names the functions that only drop white space from the ends of a
	// text, called without arguments: the path is the same one.
	trims = regexp.MustCompile(`^(?:trim|trimStart|trimEnd)$`)
	// otherwise names a provider's fallback. What it gives is the value it is
	// called on or the one it takes.
	otherwise = regexp.MustCompile(`^(?:orElse|getOrElse)$`)
	// keyedLookup ends where the key of a lookup starts, which is no path.
	keyedLookup = regexp.MustCompile(`\b(?:environmentVariable|gradleProperty|systemProperty)\s*\(\s*$`)
	// repositoryBlock is a repository, whose url is a path or an address.
	repositoryBlock = regexp.MustCompile(`(?:^|[^\w])(?:maven|ivy)$`)
	// blockParams is the header of a lambda, with its brackets emptied.
	blockParams = regexp.MustCompile(`^\s*\(?[\w\s,:.<>?]*\)?\s*->`)

	// writeCall names a call that writes the file one argument names, reads
	// nothing from it and gives back no path. imageWrite takes it last, the
	// others first.
	writeCall  = regexp.MustCompile(`^(?:(?:javax\.imageio\.)?ImageIO\.write|(?:java\.io\.)?(?:FileOutputStream|FileWriter))$`)
	imageWrite = regexp.MustCompile(`ImageIO\.write$`)
	// readingMember and unreadCall sort the uses that end a path: the members
	// that read the file, and the calls that take the path and read nothing.
	readingMember = regexp.MustCompile(`^(?:read\w*|forEachLine|useLines|eachLine|text|getText|inputStream|bufferedReader|reader|newReader|newInputStream|withReader)$`)
	unreadCall    = regexp.MustCompile(`^(?:println|print|error|check|require|GradleException|lifecycle|info|warn|quiet|debug)$|\bFiles\.(?:delete\w*|exists|notExists|is\w+|new(?:BufferedWriter|OutputStream))$|\boutputs\s*\.\s*\w+$`)

	// buildFolder is the project's own build directory, or a task's folder in
	// it, and movedFolder a build that may set another one.
	buildFolder = regexp.MustCompile(`^(?:(?:project\s*\.\s*)?(?:layout\s*\.\s*buildDirectory|buildDir)|temporaryDir)$`)
	movedFolder = regexp.MustCompile(`\bbuildDirectory\s*(?:=|\.\s*(?:set|value|convention|fileValue|fileProvider)\b)|\b(?:buildDir\s*=[^=]|setBuildDir\b)`)
	// sameFolder is a member that keeps a file the same file.
	sameFolder = regexp.MustCompile(`(?:!!|\.\s*(?:get\s*\(\s*\)|asFile|absoluteFile|(?:apply\s*\{|also\s*\{\s*it\s*\.)\s*mkdirs\s*\(\s*\)\s*\}))$`)
	// belowFolder names a child by a literal, and childOf by a literal or by
	// the name of another file.
	belowFolder = regexp.MustCompile(`^(?s:(.+?))\s*\.\s*(?:dir|file|resolve)\s*\(\s*"([^"$\\]+)"\s*\)$`)
	childOf     = regexp.MustCompile(`^(?:java\.io\.)?File\s*\(\s*([\w.() ]+?)\s*,\s*(?:"([^"$\\]+)"|\w+\s*\.\s*name)\s*,?\s*\)$`)

	// checkoutName names the directory of the build itself, or one from which
	// it can be reached.
	checkoutName = regexp.MustCompile(`\b(?:rootDir|settingsDir|rootProject|projectDir|settingsDirectory|rootDirectory|projectDirectory|getRootDir|getSettingsDir|getProjectDir|startParameter)\b|\bgradle\s*\.`)
	// workingFolder is the key of a lookup that gives such a directory.
	workingFolder = regexp.MustCompile(`\buser\.dir\b|\bPWD\b`)
	// partOfMessage is what may follow a file in the template of a message.
	partOfMessage = regexp.MustCompile(`^\s*(?:\.\s*(?:relativeTo\s*\(\s*[\w.]+\s*\)|path|name|absolutePath|absoluteFile|invariantSeparatorsPath)\s*)*$`)
)

// namesCheckout reports whether the included build that argument names can be
// the checkout, a directory in it or one above it. The entry that vouches for
// it promises that it is none of them (GMS-V0-004), and every literal in the
// settings selects Full for a change below it, so what is left to refuse is a
// path made from the build's own directory, or of steps up alone.
func namesCheckout(argument string, literals *literalScan) bool {
	text := boundText(argument, literals)
	if checkoutName.MatchString(blankStrings(text)) || workingFolder.MatchString(text) {
		return true
	}
	for _, span := range scanLiterals(text).spans {
		literal := strings.Trim(text[span[0]:span[1]], `"'`)
		if clean := path.Clean(literal); literal != "" && strings.Trim(clean, "./") == "" {
			return true
		}
	}
	return false
}

// holdsText reports whether expression holds a string other than the key of a
// lookup.
func holdsText(expression string) bool {
	return slices.ContainsFunc(scanLiterals(expression).spans, func(span []int) bool {
		return !keyedLookup.MatchString(expression[:span[0]])
	})
}

// inRepository reports whether the block that opens at opener is a repository.
func (c *chains) inRepository(opener int) bool {
	return opener >= 0 && c.code[opener] == '{' && repositoryBlock.MatchString(strings.TrimRight(c.code[:opener], " \t")) &&
		!c.declares("maven") && !c.declares("ivy")
}

// written reports whether the call named text, whose arguments are between
// opener and closer, writes the value at at to a file of the module's own
// build directory that the build does not read as well. Any other output, in
// the sources or in another module's directory, can be what a test reads.
func (c *chains) written(text string, opener, closer, at int) bool {
	list := c.build[opener+1 : closer]
	index, count := argumentAt(list, at-opener-1), len(splitArguments(strings.TrimRight(list, " \t\r\n,")))
	want := 0
	if imageWrite.MatchString(text) {
		want = count - 1
	}
	if index != want || c.origin[1] == 0 {
		return false
	}
	if c.wrote {
		return true
	}
	if c.uses.moved || movedFolder.MatchString(c.code) || !c.builds(c.build[c.origin[0]:c.origin[1]], 0) {
		return false
	}
	c.wrote = true
	return !c.read && !c.readElsewhere()
}

// argumentAt returns the index of the argument of list that starts at at, or
// -1 when at is not known or an argument before it is named.
func argumentAt(list string, at int) int {
	if at < 0 || at > len(list) {
		return -1
	}
	before := splitArguments(list[:at])
	if strings.TrimSpace(before[len(before)-1]) != "" || slices.ContainsFunc(before, func(a string) bool { return namedValue.MatchString(a) }) {
		return -1
	}
	return len(before) - 1
}

// namedValue is an argument with its parameter's name.
var namedValue = regexp.MustCompile(`^\s*\w+\s*=(?:[^=]|$)`)

// builds reports whether expression is a file in the build directory of the
// module: a child that a literal or a file's name gives, step by step, with
// each name on the way bound once.
func (c *chains) builds(expression string, depth int) bool {
	expression = strings.TrimSpace(expression)
	for {
		if buildFolder.MatchString(expression) {
			return true
		}
		m := sameFolder.FindStringIndex(expression)
		if m == nil {
			break
		}
		expression = strings.TrimSpace(expression[:m[0]])
	}
	if depth > 8 {
		return false
	}
	for _, step := range []*regexp.Regexp{childOf, belowFolder} {
		if m := step.FindStringSubmatch(expression); m != nil {
			if m[2] != "" {
				if _, below := relativeDir(".", m[2]); !below {
					return false
				}
			}
			return c.builds(m[1], depth+1)
		}
	}
	if !identifier().MatchString(expression) {
		return false
	}
	declared := compiled(`\bval\s+`+regexp.QuoteMeta(expression)+`\s*(?::\s*[\w.<>?]+\s*)?=`).FindAllStringIndex(c.code, -1)
	if len(declared) != 1 || boundElsewhere(c.code, expression, map[int]bool{declared[0][0]: true}) {
		return false
	}
	start := declared[0][1]
	return c.builds(c.build[start:expressionEnd(c.build, start)], depth+1)
}

// readElsewhere reports whether another expression with the text of the one
// that is followed has a use that reads the file, or one that is lost.
func (c *chains) readElsewhere() bool {
	text := c.uses.text(c.origin[0], c.origin[1])
	for _, s := range c.uses.occurrences(text) {
		start, _ := slices.BinarySearch(c.uses.offsets, s[0])
		end, _ := slices.BinarySearch(c.uses.offsets, s[1])
		if start < len(c.build) && strings.IndexByte(" \t\r\n", c.build[start]) >= 0 {
			start += leading(c.build[start:], " \t\r\n")
		}
		if start == c.origin[0] {
			continue
		}
		other := newChains(c.build, c.vouched, c.literals, c.uses)
		other.origin, other.wrote = c.origin, true
		if whole, ok := spanAt(c.literals.quoted().outer, start); ok {
			// "see ${File(a, b)}" is a message about the file.
			open := strings.LastIndex(c.build[:start], "${")
			size := -1
			if open >= whole[0] {
				size = closerOf(c.build[open+2 : whole[1]])
			}
			if size < 0 || strings.TrimSpace(c.build[open+2:start]) != "" || !partOfMessage.MatchString(c.build[end:open+2+size]) || other.partEscapes(open, open+2+size+1, whole[:]) || other.read {
				return true
			}
			continue
		}
		if other.escapes(start, end) || other.read {
			return true
		}
	}
	return false
}
