# Ruby faults that still parse

Date: 2026-12-23. Requirement: FIH-V1-003.

A Ruby fault that no longer parses breaks every test, so it looks caught whatever was selected. The
first generator left heredoc bodies behind as code and read some literals as operators. It is now
checked against a real Ruby.

## Decisions

- **A label has its own token kind.** After `a:` Ruby always expects a value, after a symbol it does
  not. Inside an open ternary a colon directly after a word belongs to the ternary.
- **A constant may be a method.** `Array %w[a]` is a call. After a constant, `/`, `?` and a bare
  `<<` or `%` with a space before and none after refuse the file.
- **A possible local variable refuses where a method would not.** `x %w(1)` is a remainder when `x`
  is a variable. The lexer records names that are assigned or bound, too many rather than too few.
- **Brackets must balance.** Bracket kinds that do not match mean the lexer or the file is wrong, and
  either way the file is refused.
- **Interpolations nest at most 100 deep.** A deeper file is refused, because a stack overflow ends
  the process. A line break inside an interpolation, on a line that has already opened a heredoc, is
  refused as well.
- **Less is removed.** No statement is removed when its line opens a heredoc, when it assigns a
  variable in its arguments, when the next line starts with a logical operator, or when it is a
  Sorbet assertion (`T.let`, `T.must`). Sorbet `sig` blocks have no sites, nor has the literal in
  `1 while x`.
- **The tests ask Ruby.** One test compiles every fault of its sources with the `ruby` on the path. It
  is skipped, with a message, when there is none or it is older than 3.1.

## Open

- The compile test does not run where Ruby is absent, so a green run there says nothing about parsing.
