# Shell selection on ambiguous paths and words

V1-5385 keeps component boundaries for relative symlink targets. ASCII folds compare directly.
When a component contains non-ASCII bytes, the filesystem can equate different byte sequences.
The planner widens for that component without depending on the host filesystem.

V1-5389 and V1-5390 share one quote-removal pass. The delimiter scan tracks active quotes and
escapes while consuming the word. A dollar quote outside ordinary quoting uses the plain Bash
spelling and retains a hold because dialect, locale and ANSI-C escapes can change it.

V1-5391 keeps commands visible after a left shift in adjacent parentheses. An ambiguous shift
retains a dynamic-source hold. A quoted shift passed to let is already a single shell word.

V1-5414 refuses a path the change added, modified or changed the type of. An unknown status, as
in a plan with no base, leaves observed absence to decide. Other plugins outside Go and shell
need not describe computed script names, so the planner selects their units unless the declared
read scope excludes the deletion. Reverting these changes restores the previous selection rules.

## Differential check against bash

The lexer had skipped the text of array values, subscripts, arithmetic and `${` operands by
counting brackets. It now reads the quotes, comments and substitutions inside them, and removes
a backslash-newline before it recognises an operator, a word or a delimiter.

Generated scripts, each sourcing a marker file, ran under GNU Bash 5.3.9 on Linux. A miss is a
script where bash ran the marker and the plugin reported no hold. The last 12 seeds of 6,000
scripts gave 0 misses. On seeds 4, 12, 13 and 14 the 24,000 scripts gave 1,033 misses on the
base, 949 before this change and 0 after it. Generated text is mostly malformed,
so its hold rate says nothing about real scripts. Of the repository's 254 scripts, 2 hold before
and after. The generator stays out of the tree; the found cases are rows of `sourcedByBash`.

Forms the plugin still does not read, on the base as well: a command name that is itself an
expansion (`$D "$X"`), `eval`, `trap` handlers that source, `coproc`, `-c` joined to other
options (`bash -ec`), and a script given to a shell on standard input.
