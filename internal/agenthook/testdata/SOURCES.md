# Sources of the host payload fixtures

Each fixture follows the official page named here. `@ROOT@` stands for the working tree. The keys
are the ones of `docs/build-log/2026-12-22-agent-upstream-check.md`. Values are examples. A field
that no page documents is not in a fixture.

| Key | Page |
| --- | --- |
| CC-hooks | https://code.claude.com/docs/en/hooks.md |
| CX-hooks | https://learn.chatgpt.com/docs/hooks.md |
| CX-patch | https://raw.githubusercontent.com/openai/codex/main/codex-rs/apply-patch/src/parser.rs |
| OC-v1 | https://opencode.ai/v1/docs/plugins/ |
| OC-server | https://opencode.ai/docs/build/plugins/server/ |
| OC-migrate | https://opencode.ai/docs/build/plugins/migrate-v1/ |
| OC-api | https://opencode.ai/docs/build/api |
| OC-tools | https://opencode.ai/docs/tools/ |
| PI-ext | https://raw.githubusercontent.com/earendil-works/pi/refs/heads/main/packages/coding-agent/docs/extensions.md |

OpenCode and Pi define no stdin format. Their fixtures are the envelope this repository owns, with
the documented native fields under `event`.

| Fixture | Source |
| --- | --- |
| claude-code-SessionStart-startup.json | CC-hooks |
| claude-code-SessionStart-resume.json | CC-hooks |
| claude-code-SessionStart-compact.json | CC-hooks |
| claude-code-SessionStart-fork.json | CC-hooks |
| claude-code-PostToolUse-Write.json | CC-hooks |
| claude-code-PostToolUse-Edit.json | CC-hooks |
| claude-code-Stop.json | CC-hooks |
| claude-code-Stop-active.json | CC-hooks |
| codex-SessionStart-startup.json | CX-hooks |
| codex-SessionStart-compact.json | CX-hooks |
| codex-PostToolUse-apply_patch.json | CX-hooks, CX-patch |
| codex-PostToolUse-Bash.json | CX-hooks |
| codex-Stop.json | CX-hooks |
| codex-Stop-active.json | CX-hooks |
| opencode-session.created.json | OC-v1, OC-api |
| opencode-file.edited.json | OC-v1; the page names the event and no field |
| opencode-tool.execute.after.json | OC-v1; the page names the event and `tool`, no path field |
| opencode-execute.after-edit.json | OC-server, OC-tools |
| opencode-execute.after-patch.json | OC-server, OC-tools |
| opencode-execute.after-error.json | OC-server |
| opencode-session.idle.json | OC-v1, OC-migrate, OC-api |
| opencode-session.compacted.json | OC-v1 |
| opencode-session.compaction.ended.json | OC-api |
| pi-session_start-startup.json | PI-ext |
| pi-session_start-fork.json | PI-ext |
| pi-tool_result-edit.json | PI-ext |
| pi-tool_result-error.json | PI-ext |
| pi-agent_settled.json | PI-ext |
| pi-session_compact.json | PI-ext |
