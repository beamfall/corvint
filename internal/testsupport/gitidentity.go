// SPDX-License-Identifier: Apache-2.0

package testsupport

import "strings"

// WithoutGitIdentity keeps the caller environment except for Git's author and
// committer overrides and the variables that name a repository. Fixtures can
// append their own identity and pinned dates afterwards, or let their existing
// repository/command configuration supply them. A Git hook, alias or `git
// bisect run` exports GIT_DIR and its companions; a fixture that inherited them
// would write its `git init` and `git config` into the caller's repository.
func WithoutGitIdentity(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE",
			"GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE",
			"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_PREFIX", "GIT_NAMESPACE",
			"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}
