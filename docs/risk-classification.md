---
layout: default
title: Risk Classification
nav_order: 9
---

# Risk Classification
{: .no_toc }

Every action recorded by SentinelOS is assigned a **risk class** based on its type and target. This drives both the recap display and (in future phases) policy-based allow/deny decisions.

## Table of contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## Risk Levels

| Level | Value | Meaning |
|-------|-------|---------|
| 🟢 `low` | Low impact | Read-only operations; edits to non-sensitive files |
| 🟡 `medium` | Moderate impact | Destructive operations on non-sensitive files; URL fetches; package removals |
| 🟠 `high` | High impact | Edits to sensitive files; any package install; dangerous shell commands |
| 🔴 `critical` | Critical impact | Edits to security-critical config files; `rm -rf /`; `sudo rm` |

---

## Classification by Action Type

### File Operations

| Action Type | Base Risk | Notes |
|------------|-----------|-------|
| `read_file` | 🟢 low | All reads are low risk |
| `list_directory` | 🟢 low | All directory listings are low risk |
| `write_file` (new) | 🟢 low → 🔴 critical | Depends on the file path (see tables below) |
| `edit_file` | 🟢 low → 🔴 critical | Same path-based rules as write |
| `delete_file` | 🟡 medium → 🔴 critical | Minimum medium (deletes are inherently riskier); escalated by path |
| `move_file` | 🟡 medium → 🔴 critical | Same as delete |

### Package Operations

| Action Type | Risk | Notes |
|------------|------|-------|
| `install_package` | 🟠 high | **Always high** — any package install can introduce malicious code |
| `remove_package` | 🟡 medium | Removes a dependency; may break the application |

### Command Execution

| Action Type | Base Risk | Notes |
|------------|-----------|-------|
| `run_command` | 🟢 low → 🔴 critical | Depends on command content (see tables below) |
| `run_script` | Same as `run_command` | |

### URL Fetches

| Action Type | Risk |
|------------|------|
| `fetch_url` | 🟡 medium |

---

## File Path Risk Rules

File paths are matched against two lists of patterns. Both the **full path** and the **filename** (base name) are checked using `filepath.Match` glob syntax.

### Critical Paths

Edits to these files always produce `critical` risk, regardless of operation:

| Pattern | Example |
|---------|---------|
| `.claude/settings.json` | AI agent configuration |
| `.vscode/settings.json` | VS Code configuration |
| `go.mod` | Go module dependencies |
| `go.sum` | Go module checksums |
| `package.json` | Node.js dependencies |
| `package-lock.json` | npm lockfile |
| `yarn.lock` | Yarn lockfile |
| `pnpm-lock.yaml` | pnpm lockfile |
| `requirements.txt` | Python dependencies |
| `Pipfile.lock` | Pipenv lockfile |

### High-Risk Paths

Edits to these files produce `high` risk:

| Pattern | Example |
|---------|---------|
| `*.env` | `.env`, `.env.local` |
| `*.pem` | TLS certificates |
| `*.key` | Private keys |
| `*.secret` | Secret files |
| `Dockerfile` | Container definition |
| `docker-compose*` | `docker-compose.yml` |
| `.github/workflows/*` | GitHub Actions CI |
| `Makefile` | Build scripts |
| `Taskfile*` | Taskfile.yml |

### Escalation for Deletes and Moves

For `delete_file` and `move_file`, the minimum risk is always **medium** — even if the file itself would normally be low risk. If the path-based rule returns a higher risk level, that higher level is used.

---

## Command Risk Rules

Commands are classified by inspecting the lowercased command string.

### Critical Commands

| Pattern | Example |
|---------|---------|
| `rm -rf /` | Recursive delete from root |
| `sudo rm ...` | Privileged delete |

### High-Risk Commands

| Pattern | Example |
|---------|---------|
| `rm ` | `rm file.txt`, `rm -rf ./temp` |
| `sudo ` | Any sudo invocation |
| `chmod ` | Permission changes |
| `chown ` | Ownership changes |
| `curl \| sh` | Remote code execution |
| `curl \| bash` | Remote code execution |
| `wget ` | File download |
| `npm install -g` | Global package install |
| `pip install` | Python package install |
| `docker run` | Container execution |
| `eval ` | Arbitrary code evaluation |
| `\| sh` (anywhere) | Pipe to shell |
| `\| bash` (anywhere) | Pipe to bash |

### Low-Risk Commands (Known Safe)

The following command prefixes are explicitly classified as **low** risk:

| Prefix | Examples |
|--------|---------|
| `go test` | `go test ./...` |
| `go build` | `go build ./...` |
| `go fmt` | `go fmt ./...` |
| `go vet` | `go vet ./...` |
| `npm test` | `npm test`, `npm run test` |
| `npm run build` | |
| `npm run lint` | |
| `yarn test` | |
| `yarn build` | |
| `yarn lint` | |
| `make test` | |
| `make build` | |
| `make lint` | |
| `cat ` | |
| `echo ` | |
| `ls ` | |
| `pwd` | |
| `date` | |
| `whoami` | |
| `git status` | |
| `git log` | |
| `git diff` | |
| `git branch` | |

Any command not matching a low-risk or high-risk rule defaults to **medium**.

---

## How Classification Works

The risk classifier (`adapter/normalizer/risk`) is called during two code paths:

1. **Recap** — after all ingesters run, `risk.Normalize()` is called on every `ActionRequest` before deduplication.
2. **Hook pipeline** — in `HookService.HandlePreToolUse()`, `risk.Normalize()` is called immediately after the hook payload is converted to an `ActionRequest`. The risk level is then passed to the policy evaluator.

The normalizer is non-destructive: it only sets `Category` and `RiskClass` if they are not already set. If an ingester has pre-populated these fields, the classifier leaves them unchanged.

---

## Viewing Risk in Output

### Recap Terminal Output

Risk is shown implicitly through color coding:

- 🟢 Green — low
- 🟡 Amber — medium
- 🔴 Red — high or critical

### Markdown Export

The risk summary table at the bottom of the Fix Recipe shows counts per level:

```markdown
## ⚠️ Risk Summary
- 🔴 Critical: 0
- 🟠 High: 2
- 🟡 Medium: 5
- 🟢 Low: 16
```

### JSON Export

Every action object in the JSON export includes `"risk_class": "low|medium|high|critical"`.

---

## Custom Rules (Future)

The current implementation uses a hardcoded rule set in `adapter/normalizer/risk/classifier.go`. Future phases will add:
- User-configurable path pattern lists in `config.toml`
- A policy engine (OPA/Rego) for complex rules
- Per-project rule overrides
