// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"strings"
)

// A path is also text, and a text function can make another path of it:
// p.replace("app", "core"). The word core then stands in the build as if it
// named something under the module. These patterns list the functions that put
// text of the build's own into a value (GMS-V0-024).
//
// The others are harmless. trim, trimStart, trimEnd, trimIndent, trimMargin,
// lines, split, lowercase, uppercase and the conversions add nothing.
// removePrefix, removeSuffix, substring, drop, take and the like only cut, and
// ifEmpty, ifBlank and the text substringBefore gives without its delimiter
// stand alone, relative to the module, as any literal does.
var (
	// insertCall puts an argument into its receiver.
	insertCall = regexp.MustCompile("\\??\\.\\s*`?(replace|replaceFirst|replaceAll|replaceRange|replaceBefore|replaceBeforeLast|replaceAfter|replaceAfterLast|replaceFirstChar|replaceIndent|replaceIndentByMargin|prependIndent|padStart|padEnd|padLeft|padRight|center|concat)`?\\s*([({])")
	// keptArgument is an insertCall whose first argument is what it looks for.
	keptArgument = regexp.MustCompile(`^replace(?:First|All|Range|Before|BeforeLast|After|AfterLast)?$`)
	// buildCall puts text together from parts.
	buildCall = regexp.MustCompile(`\b(buildString|StringBuilder|StringBuffer|StringJoiner|StringWriter|MessageFormat\s*\.\s*format|String\s*\.\s*join)\s*[({]`)
	// cutCall drops the end of its receiver, which for a directory leaves one
	// above it.
	cutCall = regexp.MustCompile("\\??\\.\\s*`?(removeSuffix|removeSurrounding|removeRange|substringBefore|substringBeforeLast|dropLast|dropLastWhile|take|takeWhile|substring|slice|trimEnd|replace|replaceFirst|replaceAll|replaceRange|replaceAfter|replaceAfterLast)`?\\s*([({])")
	// directoryText is a directory this reader places, as text.
	directoryText = regexp.MustCompile(`\b(?:projectDir|rootDir|settingsDir|projectDirectory|rootDirectory|settingsDirectory|absolutePath|canonicalPath|absoluteFile|canonicalFile|invariantSeparatorsPath|parentFile|user\.dir)\b|\b(?:file|dir|File)\s*\(`)
	// relativeText is text made from a directory that is none itself.
	relativeText = regexp.MustCompile(`\b(?:relativeTo|relativeToOrSelf|toRelativeString|relativePath|readText|readLines|asText|name|extension|nameWithoutExtension|exists|isFile|isDirectory|length)\b`)

	separatorText = regexp.MustCompile(`^(?:["'](?:/|\\\\|\\)["']|(?:java\.io\.)?File\.(?:separator|separatorChar|pathSeparator)(?:\.toString\(\))?|(?:java\.nio\.file\.)?FileSystems\.getDefault\(\)\.(?:separator|getSeparator\(\)))$`)
	// separatorWord is a separator, or a name that may hold one, in code.
	separatorWord = regexp.MustCompile(`(?:^|[^\w.])((?:java\.io\.)?File\.separator(?:Char)?\b|([A-Za-z_]\w*))`)
	separatorAny  = regexp.MustCompile(`\bseparator(?:Char)?\b`)
	// separatorValue declares a name as text with a separator in it.
	separatorValue = regexp.MustCompile(`\b(?:val|var|def|String|char)\s+([A-Za-z_]\w*)\s*(?::\s*\w+\s*)?=\s*`)
	// templateName is a template at the start of the rest of a string: File's
	// separator, text with a separator in it, or a name.
	templateName = regexp.MustCompile(`^\$\{?\s*(?:["'][^"'\n]*[/\\]|(?:java\.io\.)?File\.separator|([A-Za-z_]\w*))`)
	versionText  = regexp.MustCompile(`^(?:project\s*\.\s*|rootProject\s*\.\s*)?(?:version|group)(?:\s*\.\s*toString\(\s*\))?$`)
)

// separatorNames returns the names declared as text that holds a separator.
func separatorNames(literals *literalScan) map[string]bool {
	names := map[string]bool{}
	for _, m := range separatorValue.FindAllStringSubmatchIndex(literals.code(), -1) {
		value := strings.TrimSpace(literals.text[m[1]:expressionEnd(literals.text, m[1])])
		if separatorText.MatchString(value) || wholeString(value) && strings.ContainsAny(value, `/\`) && !strings.Contains(value, "://") {
			names[literals.text[m[2]:m[3]]] = true
		}
	}
	return names
}

// wholeString reports whether text is one string literal.
func wholeString(text string) bool {
	spans := quotedIn(text).outer
	return len(spans) == 1 && spans[0] == [2]int{0, len(text)}
}

// holdsSeparator reports whether text, and what its names are declared as, can
// hold a path separator.
func holdsSeparator(text string, separators map[string]bool, literals *literalScan) bool {
	all := boundText(text, literals)
	if separatorAny.MatchString(codeOnly(all)) {
		// separator = ", " names the parameter.
		if separatorAny.MatchString(regexp.MustCompile(`\bseparator\s*=`).ReplaceAllString(codeOnly(all), "")) {
			return true
		}
	}
	for _, span := range quotedIn(all).outer {
		if strings.Contains(all[span[0]:span[1]], "/") || strings.Contains(all[span[0]:span[1]], `\\`) {
			return true
		}
	}
	for _, name := range wordPattern().FindAllString(codeOnly(text), -1) {
		if separators[name] {
			return true
		}
	}
	return false
}

// blockAfter returns the block that follows a call ending at end, or "".
func blockAfter(build string, end int) string {
	start := end + leading(build[end:], " \t")
	if !strings.HasPrefix(build[start:], "{") {
		return ""
	}
	size := closerOf(build[start+1:])
	if size < 0 {
		return build[start:]
	}
	return build[start : start+1+size+1]
}

// textCalls returns the text functions that can make another path: the offset
// of each one's name, and where its whole expression starts and ends. An
// expression that cannot be told starts at -1.
func textCalls(build string, literals *literalScan, separators map[string]bool, callEnd func(int) int) [][3]int {
	var found [][3]int
	read := func(pattern *regexp.Regexp, harmful func(name, receiver string, arguments []string, block string) bool) {
		for _, m := range pattern.FindAllStringSubmatchIndex(build, -1) {
			start, end, block := calledOn(build, m[0], literals), m[3], ""
			var arguments []string
			if build[m[4]] == '(' {
				if end = callEnd(m[3]); end < 0 {
					found = append(found, [3]int{m[2], -1, -1})
					continue
				}
				for _, argument := range splitArguments(build[m[5] : end-1]) {
					arguments = append(arguments, strings.TrimSpace(argument))
				}
			}
			if block = blockAfter(build, end); block != "" {
				end += leading(build[end:], " \t") + len(block)
			}
			receiver := ""
			if start >= 0 {
				receiver = strings.TrimSpace(build[start:m[0]])
			}
			if harmful(build[m[2]:m[3]], receiver, arguments, block) {
				found = append(found, [3]int{m[2], start, end})
			}
		}
	}
	read(insertCall, func(name, receiver string, arguments []string, block string) bool {
		if versionText.MatchString(receiver) && !literals.boundAnywhere("version") && !literals.boundAnywhere("group") {
			return false
		}
		// replace(regex) { other } inserts what the block gives.
		if len(quotedIn(block).outer) > 0 || block != "" && keptArgument.MatchString(name) && len(arguments) < 2 {
			return true
		}
		inserted := arguments
		if keptArgument.MatchString(name) && len(arguments) > 0 {
			inserted = arguments[1:]
			if len(inserted) > 0 && separatorText.MatchString(arguments[0]) && separatorText.MatchString(inserted[0]) {
				return false
			}
		}
		for _, argument := range inserted {
			if !plainText(argument) {
				return true
			}
		}
		return false
	})
	read(cutCall, func(name, receiver string, arguments []string, block string) bool {
		if name == "trimEnd" && block == "" && strings.Join(arguments, "") == "" {
			return false // white space only
		}
		if keptArgument.MatchString(name) && len(arguments) > 1 && plainText(arguments[0]) || separatorText.MatchString(strings.Join(arguments, "")) && name == "trimEnd" {
			return false
		}
		if len(arguments) > 0 && separatorText.MatchString(arguments[0]) && keptArgument.MatchString(name) {
			return false
		}
		text := codeOnly(boundText(receiver, literals))
		return directoryText.MatchString(text) && !relativeText.MatchString(codeOnly(receiver))
	})
	for _, m := range buildCall.FindAllStringSubmatchIndex(build, -1) {
		end := callEnd(m[3])
		if build[m[1]-1] == '{' {
			end = m[3]
		}
		if end < 0 {
			found = append(found, [3]int{m[2], -1, -1})
			continue
		}
		if block := blockAfter(build, end); block != "" {
			end += leading(build[end:], " \t") + len(block)
		}
		// A builder can be filled far from where it is made.
		if name := build[m[2]:m[3]]; strings.HasPrefix(name, "String") && !strings.Contains(name, ".") || holdsSeparator(build[m[3]:end], separators, literals) {
			found = append(found, [3]int{m[2], m[2], end})
		}
	}
	return found
}

// plainText reports whether an argument puts nothing into a value that could
// name a file: a number, or a string without a letter, a digit, a dot, a
// separator or a template.
func plainText(argument string) bool {
	if i := strings.Index(argument, "="); i > 0 && wordPattern().FindString(argument) == strings.TrimSpace(argument[:i]) {
		argument = strings.TrimSpace(argument[i+1:]) // a named argument
	}
	if argument != "" && strings.Trim(argument, "0123456789") == "" || argument == "'0'" || argument == "true" || argument == "false" {
		return true
	}
	if !wholeString(argument) {
		return false
	}
	return !strings.ContainsAny(argument, `/\.$`) && !regexp.MustCompile(`[\pL\pN]`).MatchString(argument)
}
