package typescript

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// playwrightRefusedMembers are the global config keys that decide test membership and that the
// static profile refuses even when their value is a literal.
var playwrightRefusedMembers = []string{"grep", "grepInvert", "testMatch", "tsconfig"}

// playwrightMembershipKeys are all the top-level config keys parsePlaywrightConfig reads to decide
// which project owns which test file. A top-level spread may set none of them unless a later
// literal key sets it again (TJAA-V0-1163).
var playwrightMembershipKeys = append([]string{"projects", "testDir", "testIgnore"}, playwrightRefusedMembers...)

const (
	playwrightNoStaticExport = "exported config is not one static object"
	playwrightDynamicExport  = "top-level config object is dynamic"
	playwrightSpreadPrefix   = "top-level spread "
	// playwrightSpreadTextMax bounds the spread text a detail quotes.
	playwrightSpreadTextMax = 80
)

// playwrightModuleExports locates a line that assigns module.exports.
var playwrightModuleExports = regexp.MustCompile(`(?m)^[\t ]*module\.exports[\t ]*=`)

// playwrightExportedProperties is the top-level object of a comment-stripped config. failure is
// empty, or why the object is not read. spread is empty, or the detail of the first top-level
// spread that can decide membership (TJAA-V0-1163), at offset spreadAt; properties then holds the
// literal keys only.
type playwrightExportedProperties struct {
	properties map[string]string
	failure    string
	spread     string
	spreadAt   int
}

// playwrightTopLevelSpread is one top-level spread of the exported object: its item index, offset
// and text, and the members it copies when known.
type playwrightTopLevelSpread struct {
	index, at int
	text      string
	content   map[string]string
	known     bool
}

// playwrightConfigExport returns the offsets of the config's one export and of the code after its
// operator, and whether it is a CommonJS assignment. `export default` is read first; without it
// one top-level `module.exports =` statement is the export, and any other use of `module` or
// `exports`, or an ES export, refuses it (TJAA-V0-1162).
func playwrightConfigExport(source string) (start, end int, commonJS, ok bool) {
	if export := playwrightExportDefault.FindStringIndex(source); export != nil {
		return export[0] + strings.Index(source[export[0]:], "export"), export[1], false, true
	}
	assignment := playwrightModuleExports.FindStringIndex(source)
	if assignment == nil {
		return 0, 0, false, false
	}
	start, end = assignment[0]+strings.Index(source[assignment[0]:], "module"), assignment[1]
	lexed, lexedOK := playwrightLex(source)
	if !lexedOK || !lexed.topLevel(start) || !playwrightStatementStarts(source, lexed, start) {
		return 0, 0, false, false
	}
	// An escaped identifier could spell any of the names below.
	for index := range len(source) {
		if source[index] == '\\' && lexed.code[index] {
			return 0, 0, false, false
		}
	}
	for _, name := range []string{"module", "exports", "export", "eval", "arguments"} {
		for _, at := range playwrightTokenOffsets(source, name) {
			if lexed.code[at] && (at < start || at >= end) {
				return 0, 0, false, false
			}
		}
	}
	return start, end, true, true
}

// playwrightStatementStarts reports whether a statement that always runs starts at the top-level
// offset start: the code before it ends a statement and is not the head of an if, else, for,
// while, with or do.
func playwrightStatementStarts(source string, lexed playwrightLexed, start int) bool {
	previous := playwrightPreviousCode(source, start)
	if previous < 0 || source[previous] == ';' || source[previous] == '}' {
		return true
	}
	if !strings.ContainsAny(source[previous+1:start], "\r\n") {
		return false
	}
	end := previous + 1
	switch {
	case source[previous] == ')':
		for open, closed := range lexed.closes {
			if closed == previous {
				end = playwrightPreviousCode(source, open) + 1
			}
		}
	case !isIdentifier(source[previous]):
		return strings.IndexByte("]'\"`", source[previous]) >= 0
	}
	from := end
	for from > 0 && isIdentifier(source[from-1]) {
		from--
	}
	return !slices.Contains([]string{"if", "else", "for", "await", "while", "with", "do"}, source[from:end])
}

// readPlaywrightExport reads the top-level keys of a comment-stripped config. Every reader of
// those keys goes through it.
func readPlaywrightExport(source string) playwrightExportedProperties {
	_, end, commonJS, ok := playwrightConfigExport(source)
	object := ""
	if ok {
		object, ok = playwrightConfigObject(source[end:])
	}
	if !ok {
		return playwrightExportedProperties{failure: playwrightNoStaticExport}
	}
	dynamic := playwrightExportedProperties{failure: playwrightDynamicExport}
	items, ok := playwrightSplitTopLevel(object[1 : len(object)-1])
	if !ok {
		return dynamic
	}
	merged, literals, literalAt := map[string]string{}, map[string]string{}, map[string]int{}
	spreads := []playwrightTopLevelSpread{}
	cursor := end
	for index, item := range items {
		item = strings.TrimSpace(item)
		// Only punctuation separates the items, so each is the next occurrence of its text.
		at := cursor + max(strings.Index(source[cursor:], item), 0)
		cursor = at + len(item)
		if strings.HasPrefix(item, "...") {
			content, known := playwrightSpreadContent(source, end, strings.TrimSpace(item[3:]))
			spreads = append(spreads, playwrightTopLevelSpread{index: index, at: at, text: item, content: content, known: known})
			maps.Copy(merged, content)
			continue
		}
		property, ok := playwrightObjectProperties("{" + item + "}")
		if !ok {
			return dynamic
		}
		for key, value := range property {
			if _, duplicate := literals[key]; duplicate || commonJS && (key == "default" || key == "__proto__") {
				return dynamic
			}
			merged[key], literals[key], literalAt[key] = value, value, index
		}
	}
	for _, spread := range spreads {
		if detail := spread.decides(literalAt, commonJS); detail != "" {
			return playwrightExportedProperties{properties: literals, spread: detail, spreadAt: spread.at}
		}
	}
	return playwrightExportedProperties{properties: merged}
}

// decides returns why the spread can decide membership, naming it and each membership key it can
// set that no later literal key sets again, or "" when it cannot (TJAA-V0-1163).
func (spread playwrightTopLevelSpread) decides(literalAt map[string]int, commonJS bool) string {
	keys := playwrightMembershipKeys
	if commonJS {
		// Playwright loads the `default` member of a module that has one, instead of the module.
		keys = append(slices.Clip(keys), "default")
	}
	open := []string{}
	for _, key := range keys {
		_, sets := spread.content[key]
		if at, literal := literalAt[key]; (sets || !spread.known) && (!literal || at < spread.index) {
			open = append(open, key)
		}
	}
	if len(open) == 0 {
		return ""
	}
	text := strings.Join(strings.Fields(spread.text), " ")
	if len(text) > playwrightSpreadTextMax {
		text = strings.ToValidUTF8(text[:playwrightSpreadTextMax], "") + " (cut)"
	}
	if spread.known {
		return playwrightSpreadPrefix + text + " sets " + strings.Join(open, ", ") + ", which no later literal key sets again"
	}
	return playwrightSpreadPrefix + text + " has content the config file does not prove; it can set " + strings.Join(open, ", ") + ", which no later literal key sets again"
}

// playwrightSpreadContent returns the members a top-level spread of expression copies, or known
// false when the config file does not prove them. It proves an object literal, and a name declared
// once as a top-level `const NAME = {...}` that the rest of the file only spreads, itself or one of
// its members, into the exported object outside any call. exported is the offset after the export
// operator.
func playwrightSpreadContent(source string, exported int, expression string) (map[string]string, bool) {
	if strings.HasPrefix(expression, "{") {
		return playwrightSpreadObject(expression)
	}
	name, end := playwrightIdentifier(expression, 0)
	lexed, ok := playwrightLex(source)
	if name == "" || end != len(expression) || !ok || len(playwrightTokenOffsets(source, "eval")) != 0 || playwrightCodeMutationToken(source, lexed) >= 0 {
		return nil, false
	}
	declared, object := -1, ""
	for _, match := range playwrightConstLiteral.FindAllStringSubmatchIndex(source, -1) {
		if source[match[2]:match[3]] != name {
			continue
		}
		value, next, ok := playwrightBalancedValue(source, match[1], '}')
		if declared >= 0 || !ok || !lexed.topLevel(match[2]) || !playwrightStatementEnds(source, next) {
			return nil, false
		}
		declared, object = match[2], "{"+value+"}"
	}
	if declared < 0 {
		return nil, false
	}
	for _, at := range playwrightTokenOffsets(source, name) {
		if at != declared && !playwrightOnlySpread(source, lexed, exported, at, len(name)) {
			return nil, false
		}
	}
	return playwrightSpreadObject(object)
}

// playwrightOnlySpread reports whether the name at offset at is only spread, itself or one of its
// members, into an object literal of the exported object that no call receives.
func playwrightOnlySpread(source string, lexed playwrightLexed, exported, at, length int) bool {
	previous := playwrightPreviousCode(source, at)
	if !lexed.code[at] || at < exported || previous < 2 || source[previous-2:previous+1] != "..." {
		return false
	}
	_, end, ok := playwrightMemberChain(source, at+length)
	next := skipPlaywrightSpace(source, end)
	if !ok || next >= len(source) || source[next] != ',' && source[next] != '}' || source[lexed.parent[at]] != '{' {
		return false
	}
	config := exported + strings.IndexByte(source[exported:], '{')
	open := lexed.parent[at]
	for ; open > config; open = lexed.parentOf[open] {
		if source[open] != '{' && source[open] != '[' {
			return false
		}
	}
	return open == config
}

// playwrightSpreadObject reads the object literal a spread copies. A `__proto__` key sets the
// prototype instead of a member, so it is not proven.
func playwrightSpreadObject(raw string) (map[string]string, bool) {
	object, ok := playwrightObject(raw)
	if !ok {
		return nil, false
	}
	content, ok := playwrightObjectProperties(object)
	if _, prototype := content["__proto__"]; !ok || prototype {
		return nil, false
	}
	return content, true
}
