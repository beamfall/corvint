---
name: review
description: Advisory Corvint evidence check of the commits since a base, listing selected tests, flows and documents whose recorded evidence is missing. Use when preparing or reviewing a branch for merge.
argument-hint: "[BASE_COMMIT]"
allowed-tools: Bash(corvint review:*), Bash(git rev-parse:*), Bash(git merge-base:*), Bash(git status:*)
---

# Corvint review

Run `corvint review --base FULL_COMMIT_ID` on a clean `HEAD`. Use the commit in `$ARGUMENTS`, or by
default the merge base of `HEAD` and `origin/main`, resolved to a full commit ID. If the worktree is
dirty, say that the review covers only committed changes and ask whether to continue.

Report the verdict, every finding with its subject and reason, and every input that is not
`OBSERVED` or that gives a reason, with that reason. Exit 0 is `CLEAN`, 1 is `FINDINGS`, 3 is `INCOMPLETE` and 2 is a refusal.
Never present `INCOMPLETE` or a refusal as clean. The check is advisory, it runs no test, and review
by a person remains open. When a selected test was not run, name `corvint test --base` with the same
commit as the command that records the evidence; do not run it unasked.

Other Corvint capabilities: `corvint help` lists every command, and the catalog at
https://github.com/beamfall/corvint/blob/main/docs/CAPABILITIES.md gives each command and binary with
its maturity and refusals.
