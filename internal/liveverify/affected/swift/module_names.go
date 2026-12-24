// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// FrontierXcodeModuleUnresolved is the site entry of an Xcode target with an
// import that matches no module the plugin knows, while the project files leave
// the module name of some Xcode target open (SATS-V0-796). The target also gets
// an edge to each of those targets, so a plan that changes one reaches it.
const FrontierXcodeModuleUnresolved = "swift:xcode-module-unresolved"

var (
	moduleSettingPattern = regexp.MustCompile(`(?m)(?:^|[\s;{"])(PRODUCT_NAME|PRODUCT_MODULE_NAME|SWIFT_MODULE_NAME)(?:[ \t]*\[[^\]\n]*\])*"?[ \t]*=[ \t]*("(?:\\.|[^"\\])*"|[^;\n]*)`)
	// moduleRenamePattern matches a setting that names the module, or a name
	// the other settings use, in a way this does not follow.
	moduleRenamePattern    = regexp.MustCompile(`(?m)(?:^|[\s;{"])(?:TARGET_NAME|TARGETNAME|MODULEMAP_FILE)(?:[ \t]*\[[^\]\n]*\])*"?[ \t]*=|-module-name\b`)
	moduleMentionPattern   = regexp.MustCompile(`\b(?:PRODUCT_NAME|PRODUCT_MODULE_NAME|SWIFT_MODULE_NAME)\b`)
	variableUsePattern     = regexp.MustCompile(`\$[({]\w+`)
	settingVariablePattern = regexp.MustCompile(`\$(?:\([^)]*\)|\{[^}]*\})`)
	headerNamePattern      = regexp.MustCompile(`SWIFT_OBJC_INTERFACE_HEADER_NAME(?:[ \t]*\[[^\]\n]*\])*"?[ \t]*=[ \t]*"?([^";\n]+)`)
	moduleAliasPattern     = regexp.MustCompile(`SWIFT_MODULE_ALIASES|-module-alias\b`)
	nameVariablePattern    = regexp.MustCompile(`\$[({](?:TARGET_NAME|TARGETNAME|(PRODUCT_NAME))(?::(?:c99extidentifier|rfc1034identifier|identifier))*[)}]`)
)

// moduleSettings are the values that name a module in the build configurations
// of a target and of its project.
type moduleSettings struct {
	products []string
	modules  []string
	// open is set when a configuration was not read, or renames the module in
	// a way this does not follow.
	open bool
	// headers are the names, folded like a module's, that a generated header
	// has instead of the module's.
	headers []string
	// texts are the configurations as written, and missing is set when one
	// was not read.
	texts   []string
	missing bool
	// aliased is set when an import may mean a module of another name.
	aliased bool
}

// readModuleSettings reads the configurations of the lists. resolve finds a
// file reference in the tree.
func readModuleSettings(root *affected.Source, objects map[string]pbxObject, lists []string, resolve func(string) (string, bool)) moduleSettings {
	var settings moduleSettings
	for _, list := range lists {
		if list == "" {
			continue
		}
		configurations := objects[list].listIDs("buildConfigurations")
		settings.missing = settings.missing || len(configurations) == 0
		for _, id := range configurations {
			configuration := objects[id]
			settings.missing = settings.missing || configuration.field("isa") != "XCBuildConfiguration"
			settings.read(string(configuration))
			if !strings.Contains(string(configuration), "baseConfigurationReference") {
				continue
			}
			file, ok := resolve(configuration.fieldID("baseConfigurationReference"))
			text, err := root.Read(file)
			if !ok || err != nil {
				settings.missing = true
				continue
			}
			settings.read(string(text))
		}
	}
	settings.open = settings.open || settings.missing
	return settings
}

// read adds the settings of a configuration object or a configuration file.
func (settings *moduleSettings) read(text string) {
	text = strings.NewReplacer("\ufeff", "", "\r\n", "\n", "\r", "\n").Replace(text)
	settings.texts = append(settings.texts, text)
	// A zero byte says the file is in an encoding this does not read.
	settings.open = settings.open || moduleRenamePattern.MatchString(text) || strings.Contains(text, "#include") || strings.Contains(text, "\x00")
	for _, match := range headerNamePattern.FindAllStringSubmatch(text, -1) {
		if stem := strings.TrimSuffix(settingVariablePattern.ReplaceAllString(match[1], ""), "-Swift.h"); stem != "" {
			settings.headers = append(settings.headers, moduleIdentifier(stem))
		}
	}
	settings.aliased = settings.aliased || moduleAliasPattern.MatchString(text)
	matches := moduleSettingPattern.FindAllStringSubmatch(text, -1)
	// A spelling of the setting that the pattern does not know leaves it open.
	settings.open = settings.open || len(matches) != len(moduleMentionPattern.FindAllString(variableUsePattern.ReplaceAllString(text, ""), -1))
	for _, match := range matches {
		value, _, _ := strings.Cut(match[2], "//")
		value = strings.TrimSpace(value)
		if decoded, err := strconv.Unquote(value); err == nil {
			value = decoded
		}
		if value == "" || value == "$(inherited)" || value == "${inherited}" {
			continue
		}
		if match[1] == "PRODUCT_NAME" {
			settings.products = append(settings.products, value)
		} else {
			settings.modules = append(settings.modules, value)
		}
	}
}

// moduleEvidence is what the project files say about a target's module name.
type moduleEvidence int

const (
	// moduleNamed is a name in plain text with nothing left open.
	moduleNamed moduleEvidence = iota
	// moduleUnstated is a target nothing names: neither a product reference
	// nor a setting. Xcode falls back to the target's name.
	moduleUnstated
	// moduleOpen is a name that depends on something not read.
	moduleOpen
)

// toolchainModules are the modules an import means without a target that is
// known to make one of that name. The list is short on purpose: any other
// import that no known module answers may mean a target with an open name.
var toolchainModules = []string{"Foundation", "Swift", "Testing", "XCTest"}

// names returns the module names a target may have, spelled as moduleIdentifier
// does, and how far the project files settle them. Every value counts,
// whichever configuration wins, and so does the target's name.
func (settings moduleSettings) names(target, reference string) ([]string, moduleEvidence) {
	products := []string{target}
	literal := reference != "" && !strings.ContainsAny(reference, `$\`)
	if literal {
		stem := strings.TrimSuffix(reference, path.Ext(reference))
		// Xcode puts `lib` in front of a library's file name, not its module's.
		products = append(products, reference, stem, strings.TrimPrefix(stem, "lib"))
	}
	known := !settings.open
	expand := func(value string, names []string) []string {
		var expanded []string
		for _, name := range names {
			result := nameVariablePattern.ReplaceAllStringFunc(value, func(variable string) string {
				if strings.Contains(variable, "PRODUCT_NAME") {
					return name
				}
				return target
			})
			if strings.ContainsAny(result, `$\`) {
				known = false
				continue
			}
			expanded = append(expanded, result)
		}
		return expanded
	}
	for _, value := range settings.products {
		if strings.Contains(value, "(PRODUCT_NAME") || strings.Contains(value, "{PRODUCT_NAME") {
			known = false
			continue
		}
		values := expand(value, []string{target})
		products = append(products, values...)
		literal = literal || len(values) != 0
	}
	modules := slices.Clone(products)
	for _, value := range settings.modules {
		values := expand(value, products)
		modules = append(modules, values...)
		literal = literal || len(values) != 0 && !strings.Contains(value, "PRODUCT_NAME")
	}
	var folded []string
	for _, name := range modules {
		folded = append(folded, moduleIdentifier(name))
		if first := []rune(name); len(first) != 0 && unicode.IsDigit(first[0]) {
			// An identifier cannot start with a digit, so Xcode replaces it.
			folded = append(folded, moduleIdentifier(string(first[1:])))
		}
	}
	evidence := moduleNamed
	switch {
	case !known || strings.Contains(reference, `\`) || strings.Contains(reference, "$") && !literal:
		evidence = moduleOpen
	case !literal:
		evidence = moduleUnstated
	}
	return uniqueSorted(folded), evidence
}

// linkModules gives an Xcode target an edge to each Xcode target that may make
// a module it imports (SATS-V0-796): two platform targets of one framework
// share a product and no target name. A target with an open name may make any
// module but the toolchain's, and one that nothing names any module that no
// known target makes. An import with no other maker then raises an entry,
// because nothing says which target makes it.
func linkModules(candidates []candidate, packages []*observedPackage) {
	known := map[string]bool{}
	makers := map[string][]string{}
	var open, unstated, every []string
	for _, candidate := range candidates {
		known[moduleIdentifier(candidate.module)] = true
		if candidate.project == "" {
			// An import spells `my-kit` as `my_kit`.
			name := moduleIdentifier(candidate.module)
			makers[name] = append(makers[name], candidate.module)
			continue
		}
		every = append(every, candidate.module)
		switch candidate.evidence {
		case moduleOpen:
			open = append(open, candidate.module)
		case moduleUnstated:
			unstated = append(unstated, candidate.module)
		}
		for _, name := range candidate.modules {
			known[name] = true
			makers[name] = append(makers[name], candidate.module)
		}
	}
	for _, observed := range packages {
		for name := range observed.targets {
			known[moduleIdentifier(name)] = true
		}
	}
	for _, candidate := range candidates {
		add := func(names []string) {
			for _, name := range names {
				candidate.rawImports[name] = true
			}
		}
		for _, name := range sortedKeys(candidate.rawImports) {
			add(makers[moduleIdentifier(name)])
		}
		if candidate.project == "" {
			continue
		}
		var may []string
		unmatched := false
		for name := range candidate.imports {
			switch {
			case candidate.aliased:
				may, unmatched = every, true
			case known[moduleIdentifier(name)]:
				may = append(may, open...)
			case !slices.Contains(toolchainModules, name):
				may, unmatched = slices.Concat(may, open, unstated), true
			}
		}
		add(may)
		if unmatched && slices.ContainsFunc(may, func(name string) bool { return name != candidate.module }) {
			candidate.frontier[FrontierXcodeModuleUnresolved] = true
		}
	}
}
