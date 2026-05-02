---
layout: home
title: SentinelOS
nav_order: 1
description: "AI agent action recorder and safety checker"
permalink: /
---

# SentinelOS
{: .fs-9 }

Makes every AI agent session **visible, safe, and reproducible**.
{: .fs-6 .fw-300 }

[Get Started]({% link getting-started.md %}){: .btn .btn-primary .fs-5 .mb-4 .mb-md-0 .mr-2 }
[View on GitHub](https://github.com/shaikadil95/vardo){: .btn .fs-5 .mb-4 .mb-md-0 }

---

SentinelOS ships as a **single Go binary** (`sentinel`) that sits alongside your AI coding agent and captures everything it does — every file edit, package install, shell command, and URL fetch — then gives you structured session summaries, risk-classified action timelines, and multiple export formats.

## What It Does

| Capability | Description |
|------------|-------------|
| **Records** | Every file edit, package install, and shell command your AI agent makes |
| **Classifies** | Actions by risk level (low → critical) with rule-based analysis |
| **Intercepts** | Agent tool calls via HTTP hooks (Claude Code, Copilot CLI) with allow/deny decisions |
| **Structures** | Sessions into readable summaries with packages, files, and commands |
| **Exports** | Fix Recipes (Markdown), bash replay scripts, and full JSON data |
| **Generates** | Conventional Commits messages derived from session actions |
| **Streams** | Real-time events via Server-Sent Events for IDE extensions and dashboards |
| **Filters** | Noise with configurable levels — see only what matters |

## How It Works

```
┌──────────────────────────────────────────────────────────────────┐
│                         Your Workflow                            │
│                                                                  │
│  sentinel init       →  configure agent hooks (one-time)        │
│  sentinel serve      →  start HTTP daemon on :7437              │
│  sentinel start      →  begin recording (snapshot git HEAD)     │
│                                                                  │
│  [ AI agent runs ]                                               │
│       │                                                          │
│       ├── PreToolUse hook  →  POST /hooks/pre-tool-use          │
│       │                         normalize → classify → allow     │
│       └── PostToolUse hook →  POST /hooks/post-tool-use         │
│                                         → record to bbolt        │
│                                                                  │
│  sentinel recap      →  git diff + shell history + stored hooks │
│  sentinel export     →  Markdown Fix Recipe / Bash / JSON       │
│  sentinel commit     →  Conventional Commit message + git apply │
│  sentinel end        →  finalize, compute stats                  │
└──────────────────────────────────────────────────────────────────┘
```

## Supported Agents

| Agent | Detection | Hook Protocol |
|-------|-----------|---------------|
| **Claude Code** | `CLAUDE_CODE` env / `.claude/` dir / `claude` binary | HTTP hooks → `.claude/settings.json` |
| **Copilot CLI** | `GITHUB_COPILOT` env / `.github/` + `gh`/`copilot` binary | Command hooks → `.github/hooks/sentinel.json` |
| **VS Code** | `VSCODE_PID` env / `.vscode/` dir / `code` binary | Both configs |
| **Cursor** | `CURSOR_SESSION` env / `.cursor/` dir | Both configs |

## Data Privacy

All data is **local-only**. Sessions and actions are stored in an embedded [bbolt](https://github.com/etcd-io/bbolt) database at `~/.local/share/sentinel/sessions.db`. Nothing is ever transmitted to a network.

## Development Status

| Phase | Status | What Was Built |
|-------|--------|----------------|
| **Phase 1** — Core Infrastructure | ✅ Complete | Domain models, bbolt store, git diff parser, lockfile parser, ULID IDs |
| **Phase 2** — Recap Engine | ✅ Complete | Session management, risk classifier, shell history ingester, recap composer, noise filter, terminal UI |
| **Phase 3** — Hook Daemon + Export | ✅ Complete | HTTP daemon, hook normalization (Claude Code + Copilot CLI), REST API, SSE, `sentinel init/serve/export/commit/history` |
