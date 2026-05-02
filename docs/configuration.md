---
layout: default
title: Configuration
nav_order: 6
---

# Configuration
{: .no_toc }

## Table of contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## Config File Location

SentinelOS reads configuration from a TOML file at:

```
~/.config/sentinel/config.toml
```

XDG Base Directory is respected: if `XDG_CONFIG_HOME` is set, the config lives at `$XDG_CONFIG_HOME/sentinel/config.toml`.

If the file does not exist, **all defaults are used silently** — no error is thrown and no file is created automatically. This means SentinelOS works out of the box with zero configuration.

---

## Full Config Reference

```toml
[general]
session_timeout = "30m"        # Auto-end idle sessions after this duration
retention_days  = 90           # Delete sessions older than N days on prune

[hooks]
port = 7437                    # HTTP daemon listen port
mode = "observe"               # "observe" (log only) or "enforce" (policy eval, future)

[recap]
noise_filter     = "moderate"  # "aggressive" | "moderate" | "verbose"
shell_history    = true        # Include shell history in recaps
# exclude_patterns = ["node_modules/**", ".git/**", "*.min.js"]

[commit]
format            = "conventional"  # Commit message format (only "conventional" supported)
include_session_id = true           # Append [sentinel:<id>] footer to commits
max_subject_len   = 72              # Max characters in the subject line
```

---

## `[general]`

### `session_timeout`

**Type:** duration string (e.g., `"30m"`, `"1h"`, `"2h30m"`)  
**Default:** `"30m"`

Future feature: sessions idle longer than this duration are automatically finalized. Not yet enforced in Phase 3 — `sentinel end` must be called explicitly.

### `retention_days`

**Type:** integer  
**Default:** `90`

Sessions older than this many days are deleted during a prune operation. Prune runs when `store.PruneBefore()` is called (not yet exposed as a CLI command — future `sentinel prune`).

---

## `[hooks]`

### `port`

**Type:** integer  
**Default:** `7437`

The TCP port the daemon listens on. Hook config files written by `sentinel init` use this value to construct the endpoint URLs. If you change this port, re-run `sentinel init` to update the hook configs.

### `mode`

**Type:** string  
**Default:** `"observe"`

| Value | Behavior |
|-------|---------|
| `"observe"` | All actions are recorded; `PreToolUse` always returns `allow`. The noop policy evaluator is used. |
| `"enforce"` | Policy evaluation runs for each `PreToolUse` event. Deny responses block the agent. *(Future Phase 4 — noop evaluator is used regardless today.)* |

---

## `[recap]`

### `noise_filter`

**Type:** string  
**Default:** `"moderate"`

Controls what gets shown in `sentinel recap` output.

#### Filter Levels

| Level | Removes |
|-------|---------|
| `verbose` | Nothing — all actions are shown including reads, directory listings, and transitive deps |
| `moderate` | Directory listings (`list_directory` actions) and transitive lockfile entries |
| `aggressive` | All observations (category = `observation`), `read_file`, `list_directory`, and all lockfile internals |

#### Transitive Lockfile Entries

A package action is considered a transitive lockfile entry if:
- `action_type == install_package`
- `source == git_diff`
- `parameters.transitive == true`

These are sub-dependencies that the lockfile parser detected but were not directly requested by the agent.

### `shell_history`

**Type:** boolean  
**Default:** `true`

When true, `sentinel recap` includes commands from the shell history file (`~/.zsh_history` or `~/.bash_history`) that fall within the session's time window.

{: .note }
> zsh extended history (`: <epoch>:<duration>;<command>`) is preferred because it has precise timestamps. Bash history with `HISTTIMEFORMAT` set also works. Bash history without timestamps is skipped entirely — entries cannot be filtered to the session window.

### `exclude_patterns`

**Type:** list of glob strings  
**Default:** `[]` (empty — nothing excluded)

Targets matching any pattern are removed from recap output, regardless of filter level.

Patterns are matched against both the **full path** and the **filename** using `filepath.Match`. The `**` prefix is also supported for directory prefix matching.

```toml
[recap]
exclude_patterns = [
  "node_modules/**",
  ".git/**",
  "*.min.js",
  "*.lock",
  "dist/**"
]
```

---

## `[commit]`

### `format`

**Type:** string  
**Default:** `"conventional"`

The only supported format is `"conventional"` ([Conventional Commits](https://www.conventionalcommits.org/)). Future formats may include `"angular"` or `"custom"`.

### `include_session_id`

**Type:** boolean  
**Default:** `true`

When true, the session ULID is appended as a footer trailer:

```
feat(server): add REST API endpoints

- Files: 5 created, 3 modified
- Packages: +express@4.18.2

[sentinel:01JSTK3M7N2P4Q6R8S0T1V2W3X]
```

Setting this to `false` omits the `[sentinel:...]` line. This is useful if your commit linter rejects unknown trailers.

### `max_subject_len`

**Type:** integer  
**Default:** `72`

Maximum length of the generated commit subject line (type, scope, and summary combined). If the generated subject exceeds this limit, it is truncated with `"..."`.

---

## Data Directory

Session data (the bbolt database) lives separately from the config directory:

```
~/.local/share/sentinel/sessions.db
```

XDG-compliant: if `XDG_DATA_HOME` is set, data lives at `$XDG_DATA_HOME/sentinel/sessions.db`.

You can override this per-invocation with `data_dir` at the top level of the config file:

```toml
data_dir = "/mnt/external/sentinel"
```

---

## PID File

The daemon PID is stored at:

```
~/.config/sentinel/sentinel.pid
```

(Always in the config dir, not affected by `data_dir` or `XDG_DATA_HOME`.)

---

## Environment Variables

SentinelOS reads the following environment variables for agent detection at session start:

| Variable | Agent |
|----------|-------|
| `CLAUDE_CODE` | Sets agent to `claude` |
| `GITHUB_COPILOT` | Sets agent to `copilot` |
| `CURSOR_SESSION` | Sets agent to `cursor` |

These are the same variables that agent processes themselves set when running. No variables need to be set manually.

---

## Log Level

```toml
log_level = "info"   # "debug" | "info" | "warn" | "error"
```

**Default:** `"info"`

Currently used for future structured logging integration. The daemon logs to stderr using the standard library `log` package.
