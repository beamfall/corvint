# A `>` that ends type arguments or an arrow starts no JSX text

Date: 2026-12-25. Ticket: V1-5801 (the parser part). Amends AFP-V0-905 through TJAA-V0-1191, which is
proposed and waits for the owner.

AFP-V0-905 reads any `>` as a possible start of JSX text. So `useState<string>('<b>')` and
`() => f('<b>')` raised `typescript:unparsed-source` in a file that also holds a `<b>` element.

## Decisions

- **The `>` must be proven, not guessed.** `hello<b>text</b>` in JSX text looks like type arguments. A
  small reading of tags, elements and braces from the start of the source tells them apart.
- **The whole source must be placed.** One thing the reading cannot place ends the proof, and a source
  that needed a proof before it keeps its entry as well, because later text may hide code too.
- **`<p>a => text</p>` keeps its entry.** The JSX grammar forbids the `>`, but some older tools read it.
- A token after a `}`, after a tag, or after a string that ends in `>` still raises the entry. The ticket
  does not cover them.

## Review

An independent review found five ways in which the first version proved a `>` that opened JSX text, each
in a source TypeScript accepts, and one quadratic scan: an attribute named like a keyword (`<Fade in />`),
a comment before a regular expression, `/>` and `/*` inside one, and a member named like a keyword. The
first differential run had missed them, because its generator wrote none of these forms. All are fixed, each
with a case in `jsx_position_v15801_test.go`. The review bot of the pull request found two more, also fixed: a
comment between a dot and such a member, and a source whose end, after the last token, was never read.

## Evidence

A scratch differential run (not checked in) compared the reading with the parser of TypeScript 6.0.3 on
240,000 generated programs that parse as TSX and hold the forms above. `main` refuses 80,911 and this
change 80,822. In the 89 newly accepted sources none of 177 proven tokens starts in JSX text, and no token
hides a string literal. A repeat with other seeds after the last repair gave 80,717, 80,627 and no failure. The first version, run as a control, failed 55 times. The programs are adversarial, so
the counts say nothing about the gain in real files. The two repositories of the 2026-12-22 entry are not
available here, so their counts are `NOT_RUN`, and so are Babel, esbuild and Flow.

## Found beside it

`main` misses code behind a regular expression that starts with a brace after a `)`, as in
`{xs.map((x) => { if (x) /{/.test('a'); return 1 })} https://x.example {load('a.json')}`: its second slash
is read as the start of a regular expression, and the source gets no entry. A `//` or `/*` inside an
ambiguous regular expression hides the rest of its line or more in the same way. Not changed here.
