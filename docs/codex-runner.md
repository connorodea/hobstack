# Optional Codex runner

Set an agent's API field `provider` to `"codex"` to run that agent with the installed Codex CLI. Claude remains the default. The agent editor, setup wizard, account checks and other assistants keep their existing Claude behavior.

Install and sign in to Codex separately. HobStack finds `codex` on PATH or in the usual local installation folders. It does not install Codex, sign in, or switch providers automatically after a quota error.

## Create a Codex agent

Use the existing agent endpoint, replacing `7777` and the project ID with your instance's values:

```sh
curl -sS http://127.0.0.1:7777/api/projects/1/agents \
  -H 'Content-Type: application/json' \
  -d '{"name":"Coder","role":"Developer","provider":"codex","model":"","tools":["write","shell"]}'
```

An empty `model` uses Codex's configured default. An explicit model ID is passed through with `--model`; availability is checked by Codex. Optional `effort` accepts `low`, `medium`, `high`, or `xhigh`.

The existing agent update endpoint accepts `provider` too. Stop the agent before changing providers. Changing between Claude and Codex clears saved CLI sessions and context counters. An omitted provider preserves the saved choice on update; omitted, empty, or `"claude"` on creation selects Claude. Unknown providers fail instead of falling back.

## Run contract

HobStack uses:

```text
codex exec --sandbox danger-full-access --ephemeral -C <dir> -o <private-result-file> --json --color never --skip-git-repo-check -c 'approval_policy="never"' ... -
```

The prompt and team instructions go through stdin. Codex's JSONL events provide progress and token counts. The final answer comes only from the private output file, which is removed before completion. Missing, empty or unreadable answers, malformed output, failed turns and nonzero exits fail the run. Stop uses the existing runner cancellation path.

Each run has a fresh thread. HobStack replays up to **12 delivered chat messages**, clipping each to **2000 characters** plus an ellipsis, for chat follow-ups. Task runs receive the existing saved task context. Codex thread IDs are never saved as Claude session IDs.

Before starting, HobStack reads local MCP configuration with `codex mcp list --json`, using the same folder and environment, with a **20-second timeout**. Inherited servers are disabled for that invocation. A unique required HTTP server exposes the current run's HobStack tools. This does not change the user's Codex configuration. Unknown MCP transport formats fail closed.

## Limits of this adapter

- **Codex runs have full filesystem and shell access.** Claude tool permissions, command approval rules, read-only chat settings, budget limits and Claude Code hooks are not enforced by this adapter. Use it only where this access is intended.
- Codex uses its own login and environment. A project's selected Claude account is not passed to Codex, and Codex errors do not mark that Claude account as failed.
- Library MCP servers are not supported yet. A Codex run in a project with them fails with an explicit error. Claude plugins are not loaded.
- Cost and context-window values remain unknown unless reported by the CLI. A zero cost in HobStack is not evidence of a free run.
- Existing project pauses, including Claude quota pauses, remain in effect. This adapter does not resume a paused team automatically. Chat to an explicitly selected Codex agent still follows the existing paused-chat rules.
