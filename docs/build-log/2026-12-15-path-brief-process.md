# Path brief under a process restriction

V1-5757, TBC-V1-011. On Darwin arm64 in the Codex workspace sandbox, Git resolved
HEAD successfully but the owned process group check returned EPERM. The path brief
discarded the result. The diagnostic now names that permission limit while preserving
`path-brief-unavailable` and exit 2. The process runner and its checks are unchanged.

With Go 1.27.4 the pathbrief package and the focused CLI path tests passed.
On Beamfall, `context --path cmd/beamfall/bundles.go` reported the new refusal in the
sandbox and returned a brief where the check was permitted. The suggested
`impact cmd/beamfall/bundles.go --limit 10` worked inside the sandbox with 54 results
omitted. An unborn HEAD on the unrestricted host retained the Git read refusal.
The affected plan retained Go build variant and shell invocation uncertainty.
