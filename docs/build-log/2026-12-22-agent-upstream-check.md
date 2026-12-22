# Agent package upstream check (V1-5830, 2026-12-22)

Task 3 of change `agent-packages`: every NOT_VERIFIED upstream item, checked against each vendor's
own documentation. All pages were read on 2026-12-22 and answered HTTP 200. No agent host was
installed or run, so CONFIRMED means "the vendor documents it", not "observed". Behaviour on a real
host is still for qualification (AGT-V1-023).

## Sources

| Key | URL |
| --- | --- |
| CX-hooks | https://learn.chatgpt.com/docs/hooks.md |
| CX-cli | https://learn.chatgpt.com/docs/cli/reference.md |
| CX-plugins | https://developers.openai.com/plugins/build/plugins.md |
| CX-patch | https://raw.githubusercontent.com/openai/codex/main/codex-rs/apply-patch/src/parser.rs |
| CX-skills | https://learn.chatgpt.com/docs/build-skills.md |
| CC-hooks | https://code.claude.com/docs/en/hooks.md |
| CC-components | https://code.claude.com/docs/en/plugins/components.md |
| CC-reference | https://code.claude.com/docs/en/plugins/manifest-reference.md |
| OC-v1 | https://opencode.ai/v1/docs/plugins/ |
| OC-server | https://opencode.ai/docs/build/plugins/server/ |
| OC-migrate | https://opencode.ai/docs/build/plugins/migrate-v1/ |
| OC-api | https://opencode.ai/docs/build/api |
| OC-tools | https://opencode.ai/docs/tools/ |
| PI-ext | https://raw.githubusercontent.com/earendil-works/pi/refs/heads/main/packages/coding-agent/docs/extensions.md |
| PI-mcp | https://raw.githubusercontent.com/earendil-works/pi/refs/heads/main/packages/coding-agent/docs/mcp.md |
| PI-skills | https://raw.githubusercontent.com/earendil-works/pi/refs/heads/main/packages/coding-agent/docs/skills.md |
| PI-packages | https://raw.githubusercontent.com/earendil-works/pi/refs/heads/main/packages/coding-agent/docs/packages.md |

## Results

| Item | Result | Source and finding |
| --- | --- | --- |
| Codex: non-interactive plugin install | CONFIRMED | CX-cli: `codex plugin marketplace add owner/repo [--ref REF]`, then `codex plugin add <plugin@marketplace>` with optional `--json`. Hook trust is a separate manual step. |
| Codex: `PostToolUse` fires for `apply_patch` | CONFIRMED | CX-hooks, "Tool coverage" and "PostToolUse": `tool_name` is `apply_patch`; `Edit` and `Write` are matcher aliases only. |
| Codex: `PostToolUse` carries the edited paths | CONFIRMED inside the patch text | CX-hooks: the patch is `tool_input.command`; there is no path field. CX-patch, the vendor's parser, gives the headers `*** Add File: `, `*** Update File: `, `*** Delete File: ` and `*** Move to: `. |
| Codex: `PostToolUse` output that reaches the model | CONFIRMED | CX-hooks: plain stdout is ignored; `decision: "block"` with `reason`, and `hookSpecificOutput.additionalContext`, reach the model. |
| Codex: `Stop` block reason reaches the model | CONFIRMED | CX-hooks, "Stop": `{"decision":"block","reason":...}` continues the turn with `reason` as the new prompt text. Input carries `stop_hook_active`. Stdout must be JSON; plain text is invalid. |
| Codex: `SessionStart` source `compact` | CONFIRMED | CX-hooks, "SessionStart": `startup`, `resume`, `clear`, `compact`, `fork`; plain stdout becomes developer context. |
| Codex: plugin hooks need `/hooks` trust | CONFIRMED | CX-hooks: a plugin's hooks are skipped until reviewed, and again after a change. |
| Claude Code: plugin bundles MCP servers and skills | CONFIRMED | CC-components and CC-reference: `skills/<name>/SKILL.md`, `.mcp.json` or `mcpServers`, `hooks/hooks.json`. |
| OpenCode: message at `session.idle` | CONFIRMED for V2, NOT_VERIFIED for V1 | OC-server: `ctx.session.synthetic({sessionID, text})`. The V1 page shows no delivery call. |
| OpenCode: plugin registers an MCP server | CONFIRMED for V2, NOT_VERIFIED for V1 | OC-server: `ctx.mcp.transform` with `editor.set(...)`. |
| OpenCode: fields of the event stream's `data` | NOT_VERIFIED | OC-api names `session.created` and `session.idle` with a `data` object but does not list its fields. |
| OpenCode V1: arguments passed to `tool.execute.after` and `file.edited` | NOT_VERIFIED | OC-v1 lists both names and shows `args.filePath` for `tool.execute.before` only. |
| Pi: MCP client on by default | CONFIRMED | PI-mcp: built in, and it connects every enabled server at session start. Project `.pi/mcp.json` needs project trust. |
| Pi: other skill directories | CONFIRMED | PI-skills: also `~/.agents/skills/`, and `.agents/skills/` from the working directory up to the repository root. |
| Pi: npm install scripts under `pi install` | NOT_VERIFIED | PI-packages does not say. AGT-V1-007 forbids install scripts, so no package depends on it. |

## Differences from the accepted event mapping

- OpenCode now documents a V2 plugin API as current. V1 plugins do not run there (OC-migrate). V2
  has `session.created` and `session.idle`, but no `session.compacted` (it is
  `session.compaction.ended`) and no `file.edited`; the edit hook is
  `ctx.tool.hook("execute.after")`. The accepted names are V1's. `corvint agent hook` accepts the
  names of both, and the manifest lists both.
- Pi `tool_execution_end` carries no tool input (PI-ext), so only `tool_result` is mapped.
- `SessionStart` has a `fork` source on both Claude Code and Codex. It starts new state, as the
  forked-session scenario of AGT-V1-022 requires.

## Payloads

Claude Code and Codex send a documented JSON object to a command hook, and the shim forwards it
unchanged. OpenCode and Pi call JavaScript functions and define no stdin format. For them the shim
wraps the native event in an envelope this repository owns:

    {"session_id": "...", "cwd": "...", "event": {...}}

`event` holds only documented native fields. The fixtures under `internal/agenthook/testdata/` name
the page each one follows.

| Host and event | Fields used | Page |
| --- | --- | --- |
| Claude Code, all | `session_id`, `cwd`, `hook_event_name` | CC-hooks |
| Claude Code `PostToolUse` | `tool_name`, `tool_input.file_path` | CC-hooks |
| Codex, all | `session_id`, `cwd`, `hook_event_name` | CX-hooks |
| Codex `PostToolUse` | `tool_name`, `tool_input.command` | CX-hooks, CX-patch |
| Both, `Stop` | `stop_hook_active` | CC-hooks, CX-hooks |
| Both, `SessionStart` | `source` | CC-hooks, CX-hooks |
| OpenCode after edit | `tool`, `status`, `input.path` or `input.filePath`, `input.patchText` | OC-server, OC-tools, OC-migrate |
| Pi `tool_result` | `toolName`, `input.path`, `isError` | PI-ext |
| Pi `session_start` | `reason` | PI-ext |

A payload without this shape is not guessed at. The after-edit hook records nothing from it, and the
end-of-turn hook replies with a reason code. An edit the after-edit hook misses is still reported,
because the end-of-turn diff starts at the session-start commit (AGT-V1-013).
