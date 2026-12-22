# Shell selection on ambiguous paths and words

V1-5385 keeps component boundaries for relative symlink targets. ASCII folds compare directly.
When a component contains non-ASCII bytes, the filesystem can equate different byte sequences.
The planner widens for that component without depending on the host filesystem.

V1-5389 and V1-5390 share one quote-removal pass. The delimiter scan tracks active quotes and
escapes while consuming the word. A dollar quote outside ordinary quoting uses the plain Bash
spelling and retains a hold because dialect, locale and ANSI-C escapes can change it.

V1-5391 keeps commands visible after a left shift in adjacent parentheses. An ambiguous shift
retains a dynamic-source hold. A quoted shift passed to let is already a single shell word.

V1-5414 requires both deleted status and observed absence. Other plugins outside Go and shell
need not describe computed script names, so the planner selects their units unless the declared
read scope excludes the deletion. Reverting these changes restores the previous selection rules.
