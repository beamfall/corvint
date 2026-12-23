# Where the Python fault generator places no fault

Date: 2026-12-23. Requirement: FIH-V1-003.

An independent review of `tools/fault-harness/mutants_python.go` found faults that no longer parse. Such a
fault fails every test that imports the file, so it looks caught although nothing was tested. The review also
found faults that no test could catch, valid files that were refused, and quadratic run time.

## Decisions

- **When it is unsure, the generator emits no site.** A missing site costs one possible fault. A wrong one
  distorts the measurement.
- **`match` and `case` at the start of a line take a sign or star as part of the subject or pattern.** The rare
  expression statement `match - 1` loses its site.
- **Mapping pattern keys get no site.** Two equal keys do not compile, and a changed key could equal another.
- **Annotations, type parameters, type aliases, `if TYPE_CHECKING:` bodies, `@overload` stubs and the bodies of
  `if`, `elif` and `while` on `False`, `None` or `0` get no site.** Libraries that read annotations at run time,
  such as dataclasses and pydantic, lose those sites too.
- **Unbalanced brackets refuse the file.** Python rejects such a file, and matching the brackets once keeps the
  later passes linear.
- **Formatted strings follow Python 3.12 and later.** A field may span lines, and a backslash does not escape a
  brace.
- **Recorded lines are Git's.** A lone carriage return ends a Python line but not a Git line.

## Open

- The generator is a lexer, not a parser. Other files that Python rejects, such as Python 2 code or a bad
  dedent, still give sites.
- `if not TYPE_CHECKING:` with an `else`, and conditions such as `x and False`, are not recognised.
- Some faults change nothing, for example `while 1:` to `while 2:`. This follows from the stated operators.
