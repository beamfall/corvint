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

Generated scripts, each sourcing a marker file, ran under one shell version, GNU Bash 5.3.9 on
Linux. A miss is a script where bash ran the marker and the plugin reported no hold. The last 12
seeds of 6,000 scripts gave 0 misses. On seeds 4, 12, 13 and 14 the 24,000 scripts gave 1,033
misses on the base, 949 before this change and 0 after it. That result is weak evidence: the text
is mostly malformed, the same seeds drove the fixes, and the generator made no redirection to a
name with a bracket, no expansion that leaves no word and no word glued to a source command. The
generator is not in the tree, so the run cannot be repeated from it. Of the repository's 254
scripts, 2 hold before and after. The found cases are rows of `sourcedByBash`.

Forms the plugin still does not read, on the base as well: a command name that is itself an
expansion (`$D "$X"`), a source command after an expansion that leaves no word
(`${x/} . "$X"`), `eval`, `trap` handlers that source, `coproc . "$X"`, `-c` joined to other
options (`bash -ec`), a command string built by `printf -v`, `read`, `+=`, an array or `$1`, and a
script given to a shell on standard input.

## After the second review

- A subscript opens only where a shell accepts an assignment. The operand of a redirection never
  does. A subscript or `$[` that holds a newline or an unquoted `;`, `&` or `|` also holds the
  file, since dash and older shells run the rest as commands.
- Reading is bounded by counted work. The first reading stops at the first construct that nothing
  closes, and one more reading takes brackets as text. The alternative, remembering each failed
  opening, kept more state for a file that holds either way. `$\<newline>` is read in place.
- An array value is read as one wherever a word ends in `=`, not only after `declare` and its
  kin: `readonly`, `local` and a plain argument otherwise need a list of commands.
- An ASCII link component and a non-ASCII one are one name when the ASCII characters of the
  second appear in the first in order. Full case folding tables would be exact for one file
  system only. The cost is a wider plan for a repository that mixes such names.
- A single quote in a here-document body is text. An operand that can put a source command first
  holds the file, and every other computed command name is excluded in AFP-V0-9971 by name.

The comparison ran again with those three forms, `${` operands and quotes in here-document bodies
added to the generator, on seeds not used for a fix: 6,000 scripts a seed, base against this
change. Bash 5.3 ran seven seeds, dash seven and bash 3.2 three. Without expansions that leave no
word (four seeds), bash 5.3 misses went from 859 to 0 and dash misses from 439 to 8, all eight
missed on the base too: dash ends `$'` at an escaped quote. With them (three seeds), bash 5.3
misses went from 873 to 303. The base caught two of the 303 by misreading a quote or a
continuation before `$e . "$X"`, a form it misses on its own. Dash has three such scripts, from
`$'`. Of 5,791 real scripts (repository, sibling checkouts, system), none holds that did not hold
before this round, and the most work was 3.8 units a byte against the bound of 64.

## After the third review

- Shells disagree on a single quote in arithmetic and in a subscript: bash 5.3 runs a substitution
  between the quotes in every such place, bash 3.2 and dash in some. The reader keeps the quote and
  holds the file when the quoted text could run a command or end the construct around it. Reading
  the text as commands instead would link a literal source, but only for the shells that run it.
- In double quotes a `${` operand is read with its single quotes as text unless the operator is
  certainly `#`, `%` or `/`. That replaced a pattern for defaults that a line continuation, a long
  name or a nested subscript defeated.
- An empty `<()` holds the file. bash drops it, so the next word is the command. Other expansions
  that leave no word stay excluded, now with the run form named in AFP-V0-9971.
- The check that every assignment of a name has the same text ran once for each use and read the
  whole file each time. The resolver now keeps its answer for a name.

The comparison ran on twelve seeds of 1,500 to 5,000 scripts with quotes in arithmetic, subscripts
and offsets, continued defaults, process substitutions in tests and nested subscripts added to the
generator. Misses on the base, before this round and after it:

| Shell | Seven seeds without vanishing expansions | Five seeds with them |
| --- | --- | --- |
| bash 5.3 | 2,503, 1,517, 0 of 14,787 sourced | 1,427, 908, 92 of 7,849 |
| bash 3.2 | 551, 300, 0 of 3,958 | 463, 283, 37 of 3,003 |
| dash | 685, 185, 4 of 7,941 | 369, 138, 40 of 4,159 |

No script is missed that the base or the previous round held. The scripts read of those still missed
have a source command after an expansion that leaves no word or, in dash, an escaped quote in `$'`
or a `[[` that holds `&`. Of the 5,791 real scripts none changed its hold or its edges in this
round.
