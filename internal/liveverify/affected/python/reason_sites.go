package python

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// reasonSite is one place a frontier reason was raised; line 0 is the file.
type reasonSite struct {
	file string
	line int
}

func (site reasonSite) String() string {
	if site.line == 0 {
		return site.file
	}
	return site.file + ":" + strconv.Itoa(site.line)
}

// reasonSites holds the sites of every reason but FrontierAbsoluteImport.
type reasonSites map[string]map[reasonSite]bool

func (sites reasonSites) add(reason, file string, line int) {
	if sites[reason] == nil {
		sites[reason] = make(map[reasonSite]bool)
	}
	sites[reason][reasonSite{file, line}] = true
}

// raise adds the entries of every reason to frontier, by file and then line,
// bounded as FrontierAbsoluteImport is (AFP-V0-120).
func (sites reasonSites) raise(frontier map[string]bool) {
	for reason, raised := range sites {
		ordered := make([]reasonSite, 0, len(raised))
		for site := range raised {
			ordered = append(ordered, site)
		}
		slices.SortFunc(ordered, func(left, right reasonSite) int {
			return cmp.Or(strings.Compare(left.file, right.file), cmp.Compare(left.line, right.line))
		})
		names := make([]string, len(ordered))
		for index, site := range ordered {
			names[index] = site.String()
		}
		raiseBounded(frontier, reason, names)
	}
}

// raiseBounded adds one `reason:site` entry for each of the first
// absoluteImportSiteBound sites and one `reason:+N` entry for the rest.
func raiseBounded(frontier map[string]bool, reason string, sites []string) {
	named := min(len(sites), absoluteImportSiteBound)
	for _, site := range sites[:named] {
		frontier[reason+":"+site] = true
	}
	if extra := len(sites) - named; extra > 0 {
		frontier[reason+":+"+strconv.Itoa(extra)] = true
	}
}

// LabelledFrontier reports that the site of every reason but
// FrontierAbsoluteImport only tells the reader where to look: the module the
// reason hides may be any, so a plan decides as for the bare reason
// (AFP-V0-120).
func (Language) LabelledFrontier(entry string) bool {
	return !strings.HasPrefix(entry, FrontierAbsoluteImport+":")
}

var _ affected.LabelledFrontiers = Language{}
