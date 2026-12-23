# 2026-12-22: v1.0.0-rc.4 publication record (RCF-V1-001, RCF-V1-002)

Requirements: RCF-V1-001, RCF-V1-002, RCF-V1-004. Change: `rc4-candidate`, tasks 4.3 and 4.4.

## Result

[`v1.0.0-rc.4`](https://github.com/beamfall/corvint/releases/tag/v1.0.0-rc.4) was published as a
GitHub prerelease at 2026-12-23T02:37:10Z (2026-12-22, 9:37 PM EST).

- Draw seed (REL-V1-002): the tag commit `dadab72333dbd287715a6088f9f3aa0734e8779b`, Corvint
  1.0.0-rc.4 build 275. The annotated tag object is `1e8a4a38b9e5a9dbd1f551f35b1d913b40dab8dc`.
- Candidate commit: `3e70c063821b7330383d78112eceeae6dd875fee` (build 274), the only parent of the
  tag commit. The two differ only in four Markdown files under `docs/`.
- Published `SHA256SUMS` digest, SHA-256:
  `cdaafd6a6e1bae9d51a6d84b5165782d7a0c17044e3372ffb53079fe27da0545`.
- V1-0019 is `NOT_RUN`. The draw has not been made. It follows this publication and blocks 1.0
  (RCF-V1-004).

## Approval

The owner approved "Push the RC4 tag" and "Publish the prerelease" in chat on 2026-12-22, for that
night and only if every remaining release check passed.

## Checks before publication

- [`release-gates.yml` run 51202792751](https://github.com/beamfall/corvint/actions/runs/51202792751)
  on the candidate commit: every gate job passed.
- [Tag workflow run 51225075190](https://github.com/beamfall/corvint/actions/runs/51225075190):
  test and build passed. Its publish job was skipped by design. Its 15 archives are byte-identical
  to the build 275 archives tested below.
- On darwin/arm64 and linux/amd64, the install lifecycle and the rc.3 to rc.4 upgrade and rollback
  passed on the build 275 archives. The hostile regressions passed on their source commit.
- Gaps: `memory-resident` is `NOT_COVERED` on both platforms, `case-folds-context-index` is
  `NOT_RUN` on Linux, and the linux/arm64 and darwin/amd64 lifecycles are `NOT_RUN`.

## Checks after publication

- The published assets, downloaded again from GitHub, are identical to the tested files.
- Update route on darwin/arm64, with the published build 275 `corvint-update` in scratch
  directories: `check` reported `UPDATE_AVAILABLE` from rc.3 build 204 to rc.4 build 275, `apply`
  installed the four published binaries byte for byte, and `rollback` restored rc.3.
- Two requests to GitHub failed before that `apply` succeeded: one anonymous `check` and one
  authenticated `apply` (after 31 seconds), each with `release download request failed`. Neither
  changed a binary. The next eight checks, four each with the build 244 and build 275 updaters,
  took one to three seconds. The cause was not established.
- The update route was not run on Linux. The Tasks component was only checked, with the build 244
  updater: `CURRENT` at `tasks-dev-20261216.1`.
