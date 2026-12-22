// SPDX-License-Identifier: Apache-2.0

package testsupport

import (
	"slices"
	"strings"
)

// WithoutGitIdentity keeps the caller environment except for Git's author and
// committer overrides and repositoryVariables. Fixtures can append their own
// identity and pinned dates afterwards, or let their existing
// repository/command configuration supply them.
func WithoutGitIdentity(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		switch name {
		case "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE",
			"GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE":
			continue
		}
		if slices.Contains(repositoryVariables, name) {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}
