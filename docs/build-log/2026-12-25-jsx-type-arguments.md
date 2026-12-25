# A `>` that ends type arguments or an arrow starts no JSX text

Date: 2026-12-25. Ticket: V1-5801 (the parser part). Amends AFP-V0-905 through TJAA-V0-1191, which is
proposed and waits for the owner.

AFP-V0-905 reads any `>` as a possible start of JSX text. So `useState<string>('<b>')` and
`() => f('<b>')` raised `typescript:unparsed-source` in a file that also holds a `<b>` element.

## Decisions

- **The `>` must be proven, not guessed.** `hello<b>text</b>` in JSX text looks like type arguments. A
  small reading of tags, elements and braces from the start of the source tells them apart.
- **One doubt ends the proof for the rest of the source.** The old rule then stands alone, so the change
  can only remove an entry it can prove false.
- **`<p>a => text</p>` keeps its entry.** The JSX grammar forbids the `>`, but some older tools read it.
- A token after a `}`, after a tag, or after a string that ends in `>` still raises the entry. The ticket
  does not cover them.

## Evidence

A scratch differential run (not checked in) compared the reading with the parser of TypeScript 6.0.3 on
180,000 generated programs that parse as TSX. None of 47,001 proven tokens started in JSX text, and no
newly accepted source hid a string literal. The control, which drops the JSX-text condition on `<`, failed
74 times. The two repositories of the 2026-12-22 entry are not available here, so the change in their
counts is `NOT_RUN`.

## Found beside it

`main` misses code behind a regular expression that starts with a brace after a `)`, as in
`{xs.map((x) => { if (x) /{/.test('a'); return 1 })} https://x.example {load('a.json')}`: its second slash
is read as the start of a regular expression, and the source gets no entry. Not changed here.
