package testsupport

import "os"

// gitIsolation is the environment IsolateGit sets. Packages that cannot import
// this one (internal/tasks/store, internal/analyzernativebridge) carry the same
// list inline.
var gitIsolation = [][2]string{
	{"GIT_CONFIG_GLOBAL", os.DevNull},
	{"GIT_CONFIG_NOSYSTEM", "1"},
	{"GIT_CONFIG_PARAMETERS", "'maintenance.auto'='false' 'gc.auto'='0'"},
	{"GIT_AUTHOR_NAME", "t"}, {"GIT_AUTHOR_EMAIL", "t@example.test"},
	{"GIT_COMMITTER_NAME", "t"}, {"GIT_COMMITTER_EMAIL", "t@example.test"},
}

// repositoryVariables point git at a repository other than the one in its
// working directory. A Git hook, alias or `git bisect run` exports them; a
// fixture that inherited one would write its `git init` and `git config` into
// the caller's repository.
var repositoryVariables = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_PREFIX", "GIT_NAMESPACE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
}

// IsolateGit detaches every git a test binary spawns with the inherited
// environment from the account's global and system configuration and from the
// caller's repository, and gives it the fixture identity RunGit uses. Call it
// from TestMain before m.Run.
//
// The self-hosted CI runners share one account whose ~/.gitconfig is replaced
// at every job start; a package confined by test-confine holds a Landlock rule
// on the old inode, so git then exits 128 reading the global configuration
// (V1-2633, V1-2635). Hiding that configuration also hides CI's global
// maintenance.auto=false and gc.auto=0, so they are set here as command-line
// configuration instead: a detached `git maintenance` would outlive the test
// (V1-1030). A test that exercises ambient configuration or identity sets its
// own values with t.Setenv, which override these.
func IsolateGit() {
	// Caller dates override fixture clocks just as caller names override config.
	// Leave dates unset so each fixture can pin its own clock (V1-4719).
	for _, name := range append([]string{"GIT_AUTHOR_DATE", "GIT_COMMITTER_DATE"}, repositoryVariables...) {
		if err := os.Unsetenv(name); err != nil {
			panic("testsupport.IsolateGit: " + err.Error())
		}
	}
	for _, variable := range gitIsolation {
		if err := os.Setenv(variable[0], variable[1]); err != nil {
			panic("testsupport.IsolateGit: " + err.Error())
		}
	}
}
