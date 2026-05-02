# VARDÖ SentinelOS — Definitive Product & Technical Document

**Version:** 5.0 (Redesign)  
**Date:** 2026-05-02  
**Status:** Definitive — Ready for Execution  
**Author:** Vardö Technologies  
**Audience:** Founder, Engineering, Investors, Advisors  

---

## Table of Contents

1. [Executive Summary](#1-executive-summary)
2. [Problem Statement](#2-problem-statement)
3. [Market Context & Competitive Landscape](#3-market-context--competitive-landscape)
4. [Product Vision & Positioning](#4-product-vision--positioning)
5. [Target Users](#5-target-users)
6. [Product Architecture — Three Layers](#6-product-architecture--three-layers)
7. [Technical Architecture](#7-technical-architecture)
8. [Layer 1: sentinel CLI — Detailed Specification](#8-layer-1-sentinel-cli--detailed-specification)
9. [Layer 2: MCP Tool Wrappers — Detailed Specification](#9-layer-2-mcp-tool-wrappers--detailed-specification)
10. [Layer 3: VS Code Extension — Detailed Specification](#10-layer-3-vs-code-extension--detailed-specification)
11. [Core Pipeline — The Normalization Engine](#11-core-pipeline--the-normalization-engine)
12. [Data Model & Storage](#12-data-model--storage)
13. [Package Safety System (Slopsquatting Shield)](#13-package-safety-system-slopsquatting-shield)
14. [Go-to-Market Strategy](#14-go-to-market-strategy)
15. [Monetization Model](#15-monetization-model)
16. [Execution Timeline — Week by Week](#16-execution-timeline--week-by-week)
17. [Tech Stack — Every Choice Justified](#17-tech-stack--every-choice-justified)
18. [Success Metrics & KPIs](#18-success-metrics--kpis)
19. [Risks & Mitigations](#19-risks--mitigations)
20. [Phase 1-3 Roadmap (Post-Validation)](#20-phase-1-3-roadmap-post-validation)
21. [Design Principles & Anti-Patterns](#21-design-principles--anti-patterns)
22. [Appendix: Interface Contracts](#22-appendix-interface-contracts)

---

## 1. Executive Summary

### What We Are Building

SentinelOS is a developer tool that makes AI agent work **visible, safe, and reproducible**. It ships as a single Go binary (`sentinel`) that captures every AI agent action through three complementary mechanisms:

1. **Agent Hooks (Primary)** — Real-time interception via agent hook APIs. Claude Code, VS Code Agent Mode, and Copilot CLI send PreToolUse/PostToolUse HTTP callbacks to `sentinel serve`. Every tool call is seen, recorded, and can be denied — including native shell commands, file edits, and package installs that bypass MCP.
2. **MCP Tool Servers (Complementary)** — For agents without hook APIs (Cursor, older tools), SentinelOS provides MCP-compatible tool servers (filesystem, shell, packages) that agents use natively. Every action is recorded and safety-checked as it executes.
3. **CLI Recap (Universal Fallback)** — Post-session analysis. Developer runs `sentinel recap` after any agent session and gets a structured summary from git diffs, lockfiles, and shell history. Works with any agent, any IDE, zero integration needed.

Plus a **VS Code Extension** for live session timeline, commit messages, and package safety indicators.

### The One-Sentence Pitch

> **For developers:** "Every AI agent action — recorded, structured, and safety-checked — without changing how you work."

> **For investors:** "We're the permission layer for AI agents. Every tool call flows through us. Hooks capture everything, MCP wraps the rest. Cross-agent from day one."

### Key Decisions


| Decision               | Choice                                   | Rationale                                                            |
| ---------------------- | ---------------------------------------- | -------------------------------------------------------------------- |
| Primary interception   | Agent hooks (HTTP callbacks)             | Catches everything — including native shell, which MCP wrappers miss |
| Secondary interception | MCP tool wrappers (BE the tool)          | Universal fallback for agents without hook APIs                      |
| Integration UX         | `sentinel init` — one command            | Detects agents, writes hook configs, starts daemon, done             |
| Team rollout           | `.claude/settings.json` committed to git | Entire team gets hooks on `git clone` — zero per-developer setup     |
| First paid feature     | Package safety (slopsquatting)           | Concrete, measurable, emotional value                                |
| Phase 0 daemon         | Yes — lightweight HTTP on :7437          | Hooks need something to POST to. This IS the product for hook agents |
| Architecture principle | Single binary, multiple modes            | One distribution, one update, one codebase                           |


---

## 2. Problem Statement

### 2.1 The Core Problem

AI coding agents (GitHub Copilot, Claude Code, Cursor, Aider, Devin) are now a standard part of the development workflow. Developers delegate multi-step tasks — implementing features, fixing bugs, refactoring modules — that span dozens of file edits, package installations, shell commands, and configuration changes.

**When the agent finishes, the developer faces three unresolved problems:**

### 2.2 Pain 1 — Post-Session Blindness

The developer has no structured record of what the agent did. They see a modified working tree and must manually reconstruct the session:

- Run `git diff` — shows file changes but mixes lockfile noise with real logic changes
- Check `package.json` / lockfiles — shows new deps but not *why* they were added
- Scan terminal history — shows commands but with no context or session association
- Review agent chat — conversational, not structured, not exportable

**Time cost:** 10-20 minutes per session. Often skipped entirely, leading to commits the developer doesn't fully understand.

### 2.3 Pain 2 — Commit & PR Paralysis

Writing a meaningful commit message or PR description after an agent session requires reverse-engineering the agent's intent from the resulting diff. Most developers default to:

```
fix: form validation
```

When the actual change was:

```
feat(forms): add zod schema validation with @tanstack/react-query integration

- Installed zod@3.22.4 for runtime type validation
- Installed @tanstack/react-query@5.17.1 for server state management
- Created useFormValidation hook with schema-driven error handling
- Refactored Form.tsx to use controlled inputs with zod resolver
- Added TypeScript strict types for form state
- All 14 existing tests pass, 3 new tests added
```

The second message is what the team needs. The first is what they get.

### 2.4 Pain 3 — Supply Chain Blindness

When an agent installs packages, the developer rarely verifies:

- Is this the correct package name? (typosquatting / slopsquatting risk)
- Is this package maintained? (abandonment risk)
- Does this package have known vulnerabilities? (security risk)
- Is the version pinned appropriately? (reproducibility risk)

AI agents hallucinate package names. This is documented and growing. The term "slopsquatting" describes attackers registering package names that LLMs commonly hallucinate, then filling them with malware. **The developer's implicit trust in the agent becomes an attack vector.**

### 2.5 Pain 4 — Lost Reproducibility

If the agent successfully fixed a bug, that fix cannot be:

- Reproduced in another part of the codebase
- Shared with teammates as a pattern
- Documented as institutional knowledge
- Verified to be the *minimal* fix (vs. including unnecessary changes)

The agent's successful work is immediately lost — it exists only as a commit diff, not as a reproducible recipe.

### 2.6 Why Existing Tools Don't Solve This


| Tool                 | What It Does       | Why It Fails                                                          |
| -------------------- | ------------------ | --------------------------------------------------------------------- |
| `git diff`           | Shows file changes | No structure. Mixes noise with signal. No package/command context.    |
| Agent chat history   | Conversation log   | Not structured. Not exportable. Not filterable. Buried in chat panel. |
| IDE terminal history | Shell commands     | No session association. No file change context. Not filterable.       |
| LangSmith / Langfuse | LLM observability  | For developers *building* agents, not *using* them. Wrong persona.    |
| Snyk / Socket.dev    | Package scanning   | Post-install scanning of lockfiles. Not real-time interception.       |
| IDE source control   | Git staging UI     | Shows *what* changed but not *why* or *how*. No agent context.        |


---

## 3. Market Context & Competitive Landscape

### 3.1 Market Timing (May 2026)

**AI Agent Adoption Inflection:**

- GitHub Copilot has 35M+ users (Jan 2026 reported)
- Claude Code (terminal agent) growing rapidly in professional dev workflows
- Cursor has become a mainstream IDE choice for AI-native developers
- "Agentic coding" — multi-step autonomous tasks — is the default mode, not a feature flag
- "Vibe coding" (minimal review of agent output) is mainstream, especially among senior devs

**Governance Demand Forming:**

- CISOs at enterprises are creating "AI governance" budget lines
- NIS2 (EU) requires audit trails for autonomous system actions (enforcement 2025-2026)
- EU AI Act categorizes certain AI-assisted development as requiring documentation
- SOC2 auditors are beginning to ask: "How do you govern AI-generated code?"

**Supply Chain Attacks via Agents Are Real:**

- Documented slopsquatting attacks targeting AI-hallucinated package names (2025)
- npm, PyPI both reporting increased malicious package registrations targeting AI patterns
- Security researchers demonstrating agent prompt injection → malicious dependency install chains

### 3.2 Competitive Landscape


| Company / Tool                 | Category                        | Overlap with SentinelOS                                      | Differentiation                                                                                                                                                                       |
| ------------------------------ | ------------------------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Invariant Labs**             | Agent guardrails & traces       | Most direct competitor. Runtime monitoring of agent actions. | They focus on LLM application developers building agents. We focus on developers *using* agents as tools. Different persona, different distribution.                                  |
| **Lakera**                     | Prompt injection defense        | Tangential. Input-side protection.                           | They protect models from bad input. We protect environments from model output. Orthogonal layers.                                                                                     |
| **Socket.dev**                 | Package supply chain            | Overlaps on package safety only.                             | They scan lockfiles post-install. We intercept pre-install. Different enforcement point.                                                                                              |
| **Snyk**                       | SAST / SCA / Container security | Overlaps on dependency vulnerability checking.               | Broad security platform. Not agent-specific. Not real-time. Not workflow-integrated.                                                                                                  |
| **LangSmith / Langfuse**       | LLM observability               | Overlaps on "recording what agents do."                      | Built for ML engineers debugging agent behavior. Not for end-user developers wanting workflow artifacts.                                                                              |
| **GitHub (native)**            | Copilot features                | Potential future competition.                                | They could ship session summaries for Copilot. But only for Copilot. We're cross-agent. And they won't ship enforcement (conflict of interest — they want agents to be frictionless). |
| **Cursor / Windsurf (native)** | IDE agent features              | Potential future competition.                                | Same logic as GitHub. IDE vendors want their agents to feel powerful, not constrained.                                                                                                |


### 3.3 Key Market Insight

**The real competition is not another startup — it's developer apathy.**

Most developers don't feel the pain of unobserved agent actions until something breaks in production. The product must deliver value BEFORE something breaks — it must make the *normal* workflow better, not just prevent rare disasters.

**The conversion funnel:**

1. Developer installs because the recap/summary saves them 10 minutes per session (workflow value)
2. Developer keeps it because the package safety caught something real (safety value)
3. Team adopts because shared session artifacts improve code review quality (collaboration value)
4. Enterprise buys because audit trails satisfy compliance requirements (governance value)

Each level funds the next. Never lead with governance. Always lead with workflow.

---

## 4. Product Vision & Positioning

### 4.1 The Vision Statement

> SentinelOS makes AI agent work a first-class artifact in the software development lifecycle — visible, verifiable, reproducible, and safe by default.

### 4.2 Positioning Hierarchy

**Level 1 (What developers hear):**

> "See exactly what your AI agent did. Get better commit messages. Stop installing sketchy packages."

**Level 2 (What team leads hear):**

> "Your team's agent work is structured, reviewable, and safe. No config needed per-developer."

**Level 3 (What CISOs/CTOs hear):**

> "Every AI agent action in your org is recorded, policy-evaluated, and auditable. Compliance-ready."

**Level 4 (What investors hear):**

> "The permission layer for AI agents. Cross-agent, cross-IDE, protocol-level moat. $0 → $1M ARR in 18 months."

### 4.3 What We Are

- The **commit history** for agent work (familiar metaphor for developers)
- The **permission system** for AI tool calls (familiar metaphor for security teams)
- The **flight data recorder** for autonomous actions (familiar metaphor for regulated industries)

### 4.4 What We Are NOT

- **Not a code scanner.** We don't inspect output quality. We record and govern *execution*.
- **Not an observability platform.** We're not Datadog for agents. We're developer-workflow tooling.
- **Not a sandbox.** We don't isolate agents. We instrument their tool calls in-place.
- **Not a prompt guardrail.** Prompt engineering is not a security boundary. Tool-call governance is.

---

## 5. Target Users

### 5.1 Primary Persona — The AI-Assisted Developer (Phase 0)


| Dimension            | Profile                                                                           |
| -------------------- | --------------------------------------------------------------------------------- |
| **Role**             | Software developer, mid-to-senior level                                           |
| **Environment**      | VS Code, Cursor, or terminal. macOS or Linux. Git-based projects.                 |
| **Agent Usage**      | Delegates multi-step tasks to Copilot, Claude, Cursor AI, or Aider daily          |
| **Behavior**         | Lets agents run freely. Reviews diffs briefly. Commits quickly.                   |
| **Motivation**       | Ship faster. Reduce manual work. Automate the boring parts.                       |
| **Frustration**      | Vague commit messages. "What did the agent actually do?" Lockfile noise in diffs. |
| **Budget Authority** | Can install tools freely. Can expense $9-29/mo without approval.                  |


### 5.2 Secondary Persona — The Code Reviewer (Phase 0-1)


| Dimension            | Profile                                                                      |
| -------------------- | ---------------------------------------------------------------------------- |
| **Role**             | Senior engineer / tech lead reviewing PRs                                    |
| **Environment**      | GitHub/GitLab PR interface. VS Code for deeper review.                       |
| **Agent Usage**      | May or may not use agents themselves. Reviews PRs from teammates who do.     |
| **Behavior**         | Wants to understand *what* changed and *why*. Looks for risks.               |
| **Motivation**       | Maintain code quality. Catch issues before merge.                            |
| **Frustration**      | PRs with no description. Unexplained new dependencies. "fix: stuff" commits. |
| **Budget Authority** | Influences team tooling decisions.                                           |


### 5.3 Tertiary Persona — The Engineering Manager (Phase 1+)


| Dimension            | Profile                                                                  |
| -------------------- | ------------------------------------------------------------------------ |
| **Role**             | Engineering manager or CTO at a 10-100 person company                    |
| **Concern**          | "What are the agents doing across my team? Are we introducing risk?"     |
| **Motivation**       | Confidence without process overhead. Visibility without micromanagement. |
| **Budget Authority** | Approves team subscriptions. Budget for security tooling.                |


### 5.4 Enterprise Persona — The CISO/Security Lead (Phase 2+)


| Dimension            | Profile                                                                  |
| -------------------- | ------------------------------------------------------------------------ |
| **Role**             | CISO, Security Architect, or Compliance Lead                             |
| **Concern**          | "Can we prove what AI agents did in our environment for audit purposes?" |
| **Motivation**       | Compliance (NIS2, SOC2, EU AI Act). Risk reduction.                      |
| **Budget Authority** | Dedicated security tooling budget. Procurement process.                  |


---

## 6. Product Architecture — Three Layers

### 6.1 Architecture Overview

```
┌─────────────────────────────────────────────────────────────────────────┐
│                         SENTINEL (Single Go Binary)                       │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                           │
│  ┌───────────────────┐  ┌─────────────────┐  ┌─────────────────────┐   │
│  │   LAYER 1         │  │   LAYER 2       │  │     LAYER 3         │   │
│  │   Agent Hooks     │  │   MCP Tools     │  │  IDE Extension      │   │
│  │   (Primary)       │  │   (Complement)  │  │  (Enhancement)      │   │
│  │                   │  │                 │  │                     │   │
│  │  Claude Code:     │  │  For agents     │  │  VS Code / Cursor   │   │
│  │   HTTP hooks      │  │  without hooks: │  │  live timeline,     │   │
│  │  VS Code Agent:   │  │  sentinel-fs    │  │  commit msg,        │   │
│  │   preToolUse      │  │  sentinel-shell │  │  Fix Recipe,        │   │
│  │  Copilot CLI:     │  │  sentinel-pkgs  │  │  package indicators │   │
│  │   hooks.json      │  │                 │  │                     │   │
│  └────────┬──────────┘  └───────┬─────────┘  └──────────┬──────────┘   │
│           │                     │                        │              │
│           ▼                     ▼                        ▼              │
│  ┌──────────────────────────────────────────────────────────────────┐   │
│  │                     CORE PIPELINE                                 │   │
│  │  ┌─────────┐  ┌────────────┐  ┌───────────┐  ┌──────────────┐  │   │
│  │  │ Ingest  │→ │ Normalize  │→ │ Evaluate  │→ │    Store     │  │   │
│  │  │         │  │(ActionReq) │  │ (Policy)  │  │   (bbolt)    │  │   │
│  │  └─────────┘  └────────────┘  └───────────┘  └──────────────┘  │   │
│  └──────────────────────────────────────────────────────────────────┘   │
│           │                                                              │
│           ▼                                                              │
│  ┌──────────────────────────────────────────────────────────────────┐   │
│  │                     EXPORT LAYER                                  │   │
│  │  Fix Recipe │ Commit Msg │ Bash Script │ JSON API │ CI Workflow  │   │
│  └──────────────────────────────────────────────────────────────────┘   │
│                                                                           │
│  ┌──────────────────────────────────────────────────────────────────┐   │
│  │  CLI FALLBACK: `sentinel recap` — git diff + lockfile + history  │   │
│  │  Works with ANY agent, ANY IDE, no integration needed             │   │
│  └──────────────────────────────────────────────────────────────────┘   │
│                                                                           │
└─────────────────────────────────────────────────────────────────────────┘
```

### 6.2 Layer Responsibilities


| Layer                  | When It Ships | Input Source                                                                              | What It Catches                                                                                        | Enforcement                               |
| ---------------------- | ------------- | ----------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ | ----------------------------------------- |
| Layer 1: Agent Hooks   | Week 3-6      | PreToolUse / PostToolUse HTTP callbacks from Claude Code, VS Code Agent Mode, Copilot CLI | **Everything** — every tool call the agent makes, including native shell, file edits, package installs | Yes — can deny PreToolUse                 |
| Layer 2: MCP Tools     | Week 5-10     | Tool calls routed through sentinel MCP servers                                            | Only what flows through sentinel tools                                                                 | Yes — tool refuses unsafe operations      |
| Layer 3: IDE Extension | Week 8-14     | Core pipeline API (localhost)                                                             | Displays what Layer 1 + 2 captured                                                                     | Displays warnings, delegates to hooks/MCP |
| Fallback: CLI Recap    | Week 1-4      | Git diffs, lockfiles, shell history                                                       | File + package changes (post-hoc)                                                                      | None                                      |


### 6.3 Why Hooks Are the Primary Layer

The earlier version of this document positioned MCP tool wrappers as the primary interception mechanism. **That was wrong.** Here's why hooks win:

```
Agent runs `pip install debugpy` through its OWN native shell:
  - Hook:        PreToolUse fires → sentinel sees it ✅ → can DENY ✅
  - MCP wrapper: agent didn't use sentinel-shell → invisible ❌
  - CLI recap:   might catch it in shell history (best-effort) ⚠️
```

Hooks sit at the **agent level**. They see every tool call regardless of which tool server handles execution. MCP wrappers only see what the agent explicitly routes through them.

**Claude Code's hook system is production-grade:**

- HTTP hooks: POST JSON to `http://localhost:7437` — this IS the daemon
- PreToolUse: can return `allow / deny / ask` with reason
- Matchers: regex on tool names (`Bash`, `Edit|Write`, `mcp__.`*)
- `if` field: permission rule syntax (`"Bash(pip install *)"`, `"Edit(*.env)"`)
- SubagentStart/Stop: visibility into multi-agent delegation
- SessionStart/End: automatic session lifecycle management
- Input modification: can rewrite tool args before execution

**MCP wrappers remain valuable for:**

- Agents that don't have hook APIs (older tools, custom agents)
- Package safety enforcement (slopsquatting detection is best done inside the package tool)
- Developers who want sentinel to BE their tool server (full control)

### 6.4 Graceful Degradation

The product works at every layer independently:

- **Hooks configured (Claude Code / VS Code):** Full real-time capture + enforcement. Best experience.
- **MCP tools only (Cursor, Claude Desktop):** Real-time capture + package safety. No native shell visibility.
- **CLI only (any agent):** Post-session recap from git diffs. Universal fallback.
- **All three:** Maximum coverage — hooks catch everything, MCP tools add package safety, IDE shows it live.

---

## 7. Technical Architecture

### 7.1 System Overview

```
┌─────────────────────────────────────────────────────────────────────┐
│                    Developer's Machine                                │
│                                                                       │
│  ┌──────────┐                                                        │
│  │  Agent   │──── PreToolUse ────▶ ┌────────────────────────────┐   │
│  │(Claude   │                      │   sentinel serve            │   │
│  │ Code,    │◀─── allow/deny ───── │   (HTTP daemon on :7437)   │   │
│  │ Copilot, │                      │                            │   │
│  │ VS Code  │──── PostToolUse ───▶ │   Receives ALL tool calls  │   │
│  │ Agent)   │                      │   via agent hook system     │   │
│  └──────────┘                      └──────────┬─────────────────┘   │
│       │                                       │                      │
│       │  (for agents without hooks)           │                      │
│       ▼                                       ▼                      │
│  ┌──────────────────────┐          ┌────────────────────┐           │
│  │ sentinel MCP tools   │          │   Core Pipeline     │           │
│  │ (filesystem, shell,  │────────▶ │   ActionRequest     │           │
│  │  packages)           │          │   + Policy eval     │           │
│  └──────────────────────┘          │   + Session store   │           │
│                                    └─────────┬──────────┘           │
│                                              │                       │
│                                              ▼                       │
│                                    ┌────────────────────┐           │
│                                    │   bbolt (local)    │           │
│                                    └─────────┬──────────┘           │
│                                              │                       │
│               ┌──────────────────────────────┼──────────────┐       │
│               ▼                              ▼              ▼       │
│  ┌────────────────────┐  ┌───────────────────────┐  ┌────────────┐ │
│  │  sentinel recap    │  │  HTTP API (:7437)     │  │  VS Code   │ │
│  │  (CLI export)      │  │  (SSE for extension)  │  │  Extension │ │
│  └────────────────────┘  └───────────────────────┘  └────────────┘ │
│                                                                       │
└─────────────────────────────────────────────────────────────────────┘
```

### 7.2 Process Model

**Phase 0 (Hooks-First + Lightweight Daemon):**

`sentinel serve` runs as a lightweight HTTP daemon on `localhost:7437`. Agent hooks POST to it. This is not optional infrastructure — it IS the product for hook-based agents.

```
Claude Code starts session
  → SessionStart hook fires → POST to localhost:7437/hooks/session-start
  → sentinel creates session in bbolt

Agent calls Bash("pip install debugpy")
  → PreToolUse hook fires → POST to localhost:7437/hooks/pre-tool-use
  → sentinel normalizes to ActionRequest, evaluates policy
  → returns { "allow" } or { "deny", reason, suggestion }

Agent call completes  
  → PostToolUse hook fires → POST to localhost:7437/hooks/post-tool-use
  → sentinel records result in bbolt

Session ends
  → SessionEnd hook fires → POST to localhost:7437/hooks/session-end
  → sentinel finalizes session, generates commit message
```

**For agents without hooks (Cursor, older tools):**

MCP tool servers are spawned by the MCP client as child processes. They write to the same bbolt database, and optionally notify `sentinel serve` via Unix socket for live timeline updates.

```
Cursor starts → spawns `sentinel mcp filesystem` as subprocess
Tool call arrives → sentinel subprocess processes it → writes to bbolt → responds
```

**Fallback (any agent, no integration):**

```
Developer runs any agent → agent does its thing
Developer runs `sentinel recap` → analyzes git diff + lockfiles + shell history
```

### 7.3 Data Flow — Detailed

**Path A: Hook-based agents (Claude Code, VS Code Agent Mode)**

```
1. Agent issues tool call (e.g., Bash("pip install debugpy"))
           │
           ▼
2. Agent's hook system fires PreToolUse:
   POST http://localhost:7437/hooks/pre-tool-use
   { tool_name: "Bash", tool_input: { command: "pip install debugpy" } }
           │
           ▼
3. sentinel daemon receives hook, creates ActionRequest:
   {
     action_type: "shell_command",
     target: "pip install debugpy",
     source: "hook",
     session_id: "ses_abc123",
     timestamp: "2026-05-02T14:32:07Z",
     agent: "claude-code",
     risk_class: "medium"  // package install
   }
           │
           ▼
4. Policy Evaluator runs:
   - Phase 0: always returns ALLOW (observe only)
   - Phase 1: hardcoded rules (package blocklist, path restrictions)
   - Phase 2: OPA/Rego evaluation
           │
           ├─── ALLOW ───┐
           │              ▼
           │     5a. Record in bbolt
           │     5b. Return { "decision": "allow" } to agent hook
           │     5c. Agent proceeds with tool call
           │     5d. PostToolUse fires → record result
           │
           ├─── DENY ────┐
           │              ▼
           │     5a. Record denial in bbolt
           │     5b. Return { "decision": "deny", "reason": "..." }
           │     5c. Agent receives denial, adapts behavior
           │
           └─── WARN ────┐  (Phase 1+)
                          ▼
                 5a. Return { "decision": "allow" } (let it proceed)
                 5b. Record warning in bbolt
                 5c. Notify VS Code extension
                 5d. PostToolUse fires → record result + warning
```

**Path B: MCP-based agents (Cursor, Claude Desktop, others)**

```
1. Agent issues tool call (e.g., "write_file /src/app.ts <content>")
           │
           ▼
2. MCP client routes to sentinel mcp filesystem (stdio)
           │
           ▼
3. sentinel receives MCP request, creates ActionRequest:
   {
     action_type: "write_file",
     target: "/src/app.ts",
     source: "mcp",
     params: { content: "...", mode: "create" },
     session_id: "ses_abc123",
     agent: "cursor"
   }
           │
           ▼
4. Same policy evaluation as Path A
           │
           ▼
5. Execute action → record result → return MCP response
```

**Both paths feed the same Core Pipeline → same bbolt store → same `sentinel recap` output.**

---

## 8. Layer 1: `sentinel` CLI — Detailed Specification

### 8.1 Commands

#### `sentinel start`

Creates a session checkpoint. All subsequent changes are attributed to this session.

```bash
$ sentinel start
✓ Session started: ses_7f3a2b (checkpoint at HEAD: a1b2c3d)
  Run your agent, then use `sentinel recap` when done.
```

**Implementation:**

- Records current HEAD commit SHA
- Creates a session record in bbolt with timestamp and initial state
- If no git repo, records file modification timestamps in the working directory

#### `sentinel recap`

Analyzes all changes since the last checkpoint (or last commit if no explicit start) and generates a structured summary. **Includes ghost installs captured by hooks — packages installed by the agent that aren't in project files.**

```bash
$ sentinel recap

┌─────────────────────────────────────────────────┐
│  Session: ses_7f3a2b                            │
│  Duration: 4m 32s                               │
│  Agent: claude-code (detected from shell hist)  │
└─────────────────────────────────────────────────┘

📦 Packages (3 added, 1 upgraded)
   + zod@3.22.4                    (new → package.json)
   + @tanstack/react-query@5.17.1  (new → package.json)
   + @hookform/resolvers@3.3.4     (new → package.json)
   ↑ typescript 5.2.2 → 5.3.3     (upgraded)

⚠️  Ghost Installs (from hooks — not in project files)
   + debugpy@1.8.1          (pip install, not in requirements.txt)
   + icecream@2.1.3         (pip install, not in requirements.txt)
   + memory-profiler@0.61   (pip install, not in requirements.txt)

📝 Files Modified (5)
   M src/components/Form.tsx         +47/-12  (validation logic added)
   A src/hooks/useFormValidation.ts  +89      (new file)
   A src/types/form.ts              +34      (new file)
   M src/api/client.ts              +23/-8   (query client setup)
   M tsconfig.json                  +2/-0    (strict mode enabled)

🖥️  Shell Commands (3)
   $ npm install zod @tanstack/react-query @hookform/resolvers
   $ npx tsc --noEmit               ✓ passed
   $ npm test                        ✓ 14 passed

📋 Actions:
   [C] Copy Fix Recipe to clipboard
   [G] Generate commit message
   [B] Export as Bash replay script
   [Q] Quit
```

**Implementation — Reconstruction Algorithm:**

```
1. Determine data sources (in priority order):
   a. Hook records in bbolt (if sentinel daemon was running)
      → Most authoritative: exact tool calls, timestamps, allow/deny decisions
   b. MCP tool session data in bbolt (if MCP tools were active)
      → Authoritative for actions routed through MCP tools
   c. Git diff + lockfile diff (always available)
      → Reliable for file changes and in-project package changes
   d. Shell history (best-effort fallback)
      → Catches commands not captured by hooks or MCP

2. Analyze git diff (checkpoint → working tree):
   - Parse unified diff output
   - Classify files: Modified, Added, Deleted, Renamed
   - Calculate line deltas per file
   - Extract meaningful change summaries (function signatures, class names)

3. Analyze lockfile diff:
   - Detect lockfile type (package-lock.json, yarn.lock, Cargo.lock, go.sum, etc.)
   - Parse before/after lockfile state
   - Extract: added packages (with versions), removed packages, upgraded packages
   - Flag packages with zero or very low download counts

4. Merge hook records (if available):
   - Hook records contain every tool call the agent made
   - Package installs NOT in lockfile = ghost installs → flag with ⚠️
   - File writes that don't appear in git diff = agent wrote then deleted → note it
   - Shell commands with exit codes = verification history

5. Analyze shell history (optional, best-effort):
   - Read shell history file (~/.zsh_history, ~/.bash_history)
   - Filter to commands within session timeframe
   - Identify agent-related commands (npm install, pip install, cargo add, etc.)
   - Identify verification commands (test runners, type checkers, linters)

6. Generate structured output:
   - Normalize all data into ActionRecord entries
   - Group by: Packages, Ghost Installs, Files, Commands
   - Apply noise filter (suppress lockfile internals, .gitignore patterns)
   - Format for terminal display
```

#### `sentinel commit`

Generates a commit message and commits the current changes.

```bash
$ sentinel commit

Generated commit message:
───────────────────────────────────────────────
feat(forms): add zod schema validation with react-query integration

- Add zod@3.22.4 for runtime type validation
- Add @tanstack/react-query@5.17.1 for async form state
- Create useFormValidation hook with schema-driven errors
- Refactor Form.tsx to use controlled inputs with zod resolver
- Enable TypeScript strict mode

Verified: tsc --noEmit ✓, npm test ✓ (14 passed)

[sentinel:ses_7f3a2b]
───────────────────────────────────────────────

[C]ommit with this message  [E]dit first  [A]bort
```

**Implementation:**

- Uses session data from `recap` analysis
- Generates commit message following Conventional Commits format
- Subject line: `<type>(<scope>): <summary>` (max 72 chars)
- Body: structured list of changes
- Footer: session identifier for traceability
- Opens `$EDITOR` if user chooses to edit

#### `sentinel export`

Exports the session as various formats.

```bash
$ sentinel export --format=markdown    # Fix Recipe (default)
$ sentinel export --format=bash        # Executable replay script
$ sentinel export --format=json        # Machine-readable session record
$ sentinel export --format=github-pr   # GitHub PR description template
```

#### `sentinel history`

Lists past sessions.

```bash
$ sentinel history

ID          │ Date                │ Duration │ Changes │ Agent
────────────┼─────────────────────┼──────────┼─────────┼────────────
ses_7f3a2b  │ 2026-05-02 14:30   │ 4m 32s   │ +5 files│ claude-code
ses_9d1c4e  │ 2026-05-02 11:15   │ 12m 08s  │ +3 pkgs │ copilot
ses_2b8f7a  │ 2026-05-01 16:42   │ 7m 21s   │ +8 files│ cursor
```

#### `sentinel mcp install`

Auto-configures MCP tool servers for the developer's agents.

```bash
$ sentinel mcp install

Detected MCP configurations:
  ✓ Claude Desktop (~/.config/claude/claude_desktop_config.json)
  ✓ Cursor (~/.cursor/mcp.json)
  ○ VS Code (not detected)

Install sentinel MCP tools for:
  [1] Claude Desktop
  [2] Cursor
  [3] Both
  [A] All detected

> 3

✓ Configured sentinel-fs for Claude Desktop
✓ Configured sentinel-shell for Claude Desktop
✓ Configured sentinel-packages for Claude Desktop
✓ Configured sentinel-fs for Cursor
✓ Configured sentinel-shell for Cursor
✓ Configured sentinel-packages for Cursor

Done. Your agents will now use sentinel-managed tools.
Run `sentinel mcp status` to verify.
```

#### `sentinel mcp status`

Shows which MCP tools are configured and active.

```bash
$ sentinel mcp status

MCP Tool Servers:
  sentinel-fs        │ configured in: Claude Desktop, Cursor │ sessions today: 3
  sentinel-shell     │ configured in: Claude Desktop, Cursor │ sessions today: 3
  sentinel-packages  │ configured in: Claude Desktop, Cursor │ sessions today: 2
  
Package Safety:
  Registry cache: 1,247 packages verified
  Last slopsquatting check: 2m ago
  Catches this week: 2 (colorsjs → colors, lodsah → lodash)
```

### 8.2 Hook Integration & One-Command Setup

#### The Hooks-First Principle

The earlier version of this document proposed environment snapshotting (diffing `pip freeze` before and after) to catch "ghost installs" — packages installed by the agent but not tracked in project files. **That approach was over-engineered.** 

The correct answer: **hooks already solve this problem.** When an agent calls `pip install debugpy`, a PreToolUse hook fires with the exact command. Sentinel sees it in real-time, records it, and can even deny it — no snapshot diffing needed.

```
Ghost Install Problem:
  Agent runs: pip install debugpy → pip install icecream → pip install memory-profiler
  
  Without hooks:  git diff shows nothing. You need environment snapshotting. Complex. Fragile.
  With hooks:     PreToolUse fires 3 times. Sentinel records each. Exact. Real-time. Can deny.
```

#### `sentinel init` — One-Command Integration

This is the critical UX moment: a developer should go from "never heard of sentinel" to "fully protected" in under 60 seconds with a single command.

```bash
$ sentinel init

🔍 Detecting your development environment...

  ✓ Claude Code detected (~/.claude/settings.json)
  ✓ VS Code detected (extensions directory found)
  ○ Cursor (not detected)
  ✓ Git repository detected (branch: main)

📋 What sentinel will configure:

  1. Claude Code hooks → HTTP callbacks to sentinel daemon
     Writes to: .claude/settings.json (project-level, committable)
     
  2. VS Code Agent Mode hooks → preToolUse/postToolUse
     Writes to: .vscode/settings.json
     
  3. MCP tool servers → fallback for non-hook agents
     Writes to: detected agent configs

  [Y] Configure all detected (Recommended)
  [S] Select which to configure
  [Q] Quit

> Y

✓ Claude Code hooks configured → .claude/settings.json
✓ VS Code hooks configured → .vscode/settings.json
✓ Starting sentinel daemon on localhost:7437
✓ Daemon healthy (PID 54321)

🎉 Done! Sentinel is now watching your AI agents.
   Run any agent — sentinel captures everything automatically.
   Run `sentinel recap` after a session to see what happened.
   
   💡 Commit .claude/settings.json to share hooks with your team.
```

**What `sentinel init` actually does:**

```
1. Detect installed agents:
   - Claude Code: check for ~/.claude/ directory
   - VS Code: check for code/code-insiders in PATH + extensions dir
   - Cursor: check for ~/.cursor/ directory
   - Copilot CLI: check for gh copilot extension
   
2. Start daemon if not running:
   - `sentinel serve` on localhost:7437
   - Writes PID to ~/.config/sentinel/sentinel.pid
   - Health check: GET /health → 200 OK
   
3. Write hook configs for each detected agent:
   (see detailed configs below)
   
4. Verify hooks are working:
   - Simulate a hook call → daemon responds → ✓
```

#### Claude Code Hook Configuration

`sentinel init` writes this to `.claude/settings.json` (project-level — committable to git, so the whole team gets hooks automatically):

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": ".*",
        "hooks": [
          {
            "type": "http",
            "url": "http://localhost:7437/hooks/pre-tool-use",
            "timeout": 3000
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": ".*",
        "hooks": [
          {
            "type": "http",
            "url": "http://localhost:7437/hooks/post-tool-use",
            "timeout": 2000
          }
        ]
      }
    ],
    "SessionStart": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "http",
            "url": "http://localhost:7437/hooks/session-start",
            "timeout": 2000
          }
        ]
      }
    ],
    "SessionEnd": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "http",
            "url": "http://localhost:7437/hooks/session-end",
            "timeout": 5000
          }
        ]
      }
    ],
    "SubagentStart": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "http",
            "url": "http://localhost:7437/hooks/subagent-start",
            "timeout": 2000
          }
        ]
      }
    ],
    "SubagentStop": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "http",
            "url": "http://localhost:7437/hooks/subagent-stop",
            "timeout": 2000
          }
        ]
      }
    ]
  }
}
```

**Why project-level (`.claude/settings.json`, not `~/.claude/settings.json`):**

- Committable to git → every team member gets hooks on `git clone`
- Different projects can have different policies
- Code review catches if someone removes the hooks
- This is the "one-command, whole-team" integration

#### Hook Endpoint Design

`sentinel serve` exposes these HTTP endpoints for agent hooks:

`**POST /hooks/pre-tool-use`**

```json
// Request (from Claude Code):
{
  "hook_type": "PreToolUse",
  "tool_name": "Bash",
  "tool_input": {
    "command": "pip install debugpy"
  },
  "session_id": "abc123",
  "agent_id": "claude-code"
}

// Response (allow):
{
  "decision": "allow"
}

// Response (deny):
{
  "decision": "deny",
  "reason": "Package 'debugpy' failed safety check: name similarity to 'debug-py' (known malware)",
  "suggestion": "Use the verified package: pip install debugpy==1.8.1 (from PyPI, 50M+ downloads)"
}

// Response (modify — rewrite the command):
{
  "decision": "allow",
  "updatedInput": {
    "command": "pip install debugpy==1.8.1"  
  }
}
```

`**POST /hooks/post-tool-use**`

```json
// Request:
{
  "hook_type": "PostToolUse",
  "tool_name": "Bash",
  "tool_input": {
    "command": "pip install debugpy"
  },
  "tool_output": {
    "stdout": "Successfully installed debugpy-1.8.1",
    "exit_code": 0
  },
  "session_id": "abc123"
}

// Response:
{
  "status": "recorded"
}
```

`**POST /hooks/session-start**` / `**POST /hooks/session-end**`

Session lifecycle management. On session-start, sentinel creates a bbolt session record with timestamp and HEAD SHA. On session-end, sentinel finalizes the session and auto-generates a commit message draft.

`**POST /hooks/subagent-start**` / `**POST /hooks/subagent-stop**`

Free multi-agent visibility. When Claude Code delegates to a sub-agent, sentinel records the delegation chain — which sub-agent was spawned, what task it was given, what it did.

#### How Hooks Solve the Ghost Install Problem

```
Agent calls: Bash("pip install debugpy")

1. PreToolUse fires → POST to sentinel
2. Sentinel parses command: pip install debugpy
3. Sentinel runs package safety check (optional, <50ms)
4. Sentinel records: ActionRequest{type: "package_install", package: "debugpy", 
                                    source: "pip", in_manifest: false}
5. Returns "allow" (Phase 0 = observe only)
6. PostToolUse fires → sentinel records success + exact version installed

Result: sentinel knows about debugpy BEFORE it's installed, records it 
WITH the session, and can show it in `sentinel recap` — all without 
snapshotting pip freeze or diffing environments.
```

**What about agents without hooks?**

For agents that don't have hook APIs (Cursor, older tools), the MCP tool server approach still works — `sentinel-shell` captures package installs that flow through it. And `sentinel recap` always has the shell history fallback. The three layers (hooks → MCP → CLI fallback) provide defense in depth.

#### Team Onboarding (Zero-Effort)

Because `.claude/settings.json` is committable:

```
Developer A: 
  $ sentinel init          ← writes .claude/settings.json
  $ git add .claude/
  $ git commit -m "chore: add sentinel agent hooks"
  $ git push

Developer B (any teammate):
  $ git pull               ← gets .claude/settings.json automatically
  $ brew install sentinel  ← install sentinel (or curl install script)
  $ sentinel serve         ← start daemon
  
  Done. Claude Code reads .claude/settings.json and starts sending hooks.
  No init needed. No configuration. Just works.
```

### 8.3 CLI Configuration

Configuration lives in `~/.config/sentinel/config.toml`:

```toml
[general]
# Default export format
export_format = "markdown"
# Session timeout (auto-end session after inactivity)
session_timeout = "30m"
# Data retention period
retention_days = 90

[recap]
# Include shell history analysis
shell_history = true
# Noise filter level: "aggressive" | "moderate" | "verbose"
noise_filter = "moderate"
# Files/patterns to always exclude from recap
exclude_patterns = [
  "*.lock",
  "node_modules/**",
  ".git/**",
  "dist/**"
]

[hooks]
# Daemon port for hook HTTP endpoints
port = 7437
# Hook timeout in milliseconds (agent waits this long for response)
timeout = 3000
# Phase 0: observe-only (allow everything, record all)
# Phase 1: enforce (deny based on policy)
mode = "observe"

[packages]
# Enable slopsquatting detection
slopsquatting_check = true
# Minimum download count to pass verification
min_downloads = 100
# Package age threshold (flag packages newer than this)
min_age_days = 30
# Known-good packages (skip verification)
allowlist = ["@company/*"]

[commit]
# Commit message format
format = "conventional"  # "conventional" | "freeform"
# Include session ID in commit footer
include_session_id = true
# Auto-stage all changes before commit
auto_stage = false

[mcp]
# Which tool servers to enable
tools = ["filesystem", "shell", "packages"]
# Path restrictions for filesystem tool
allowed_paths = ["."]  # Relative to project root
# Shell command blocklist
blocked_commands = ["rm -rf /", "curl | bash"]
```

---

## 9. Layer 2: MCP Tool Wrappers — Detailed Specification

### 9.1 MCP Protocol Compliance

All tool servers implement the MCP (Model Context Protocol) specification using stdio transport. They are standard MCP servers that any MCP-compatible client can use.

**Transport:** stdio (stdin/stdout JSON-RPC)  
**Protocol version:** MCP 1.0  
**Capabilities:** tools, resources (for session data)

### 9.2 Tool Server: `sentinel-fs` (Filesystem)

**MCP Tools Exposed:**


| Tool Name        | Description             | Parameters                                         |
| ---------------- | ----------------------- | -------------------------------------------------- |
| `read_file`      | Read file contents      | `path: string`                                     |
| `write_file`     | Write/create a file     | `path: string, content: string`                    |
| `edit_file`      | Apply a targeted edit   | `path: string, old_text: string, new_text: string` |
| `list_directory` | List directory contents | `path: string, recursive?: boolean`                |
| `delete_file`    | Delete a file           | `path: string`                                     |
| `move_file`      | Move/rename a file      | `source: string, destination: string`              |
| `file_info`      | Get file metadata       | `path: string`                                     |


**Recording behavior:**

- `read_file`, `list_directory`, `file_info` → recorded as Observations (suppressed in display)
- `write_file`, `edit_file`, `delete_file`, `move_file` → recorded as Mutations

**Pre-execution snapshot (Phase 1):**

- Before `write_file` or `edit_file`, capture current file content
- Store as Myers diff in bbolt
- Enables rollback capability

**Path restriction enforcement:**

- All paths resolved relative to project root
- Symlink following restricted to project boundary
- `../` traversal blocked beyond project root
- Configurable allowed_paths in config.toml

### 9.3 Tool Server: `sentinel-shell` (Shell Execution)

**MCP Tools Exposed:**


| Tool Name     | Description                 | Parameters                                                |
| ------------- | --------------------------- | --------------------------------------------------------- |
| `run_command` | Execute a shell command     | `command: string, working_dir?: string, timeout?: number` |
| `run_script`  | Execute a multi-line script | `script: string, interpreter?: string`                    |


**Recording behavior:**

- All commands recorded as Mutations
- Captures: command, exit code, stdout (truncated at 10KB), stderr, duration
- Environment variables are NOT recorded (security)

**Safety features (Phase 0 — hardcoded rules):**

- Commands on explicit blocklist are denied with explanation
- Default blocklist: `rm -rf /`, `curl | sh`, `wget | bash`, `chmod 777`, etc.
- Commands that modify files outside project root are flagged (warn, not block in Phase 0)

**Safety features (Phase 1 — configurable):**

- Command allowlist mode (only listed commands permitted)
- Working directory restriction
- Network access restriction (block curl/wget to unknown domains)
- Resource limits (timeout, max output size)

### 9.4 Tool Server: `sentinel-packages` (Package Management)

**MCP Tools Exposed:**


| Tool Name         | Description             | Parameters                                      |
| ----------------- | ----------------------- | ----------------------------------------------- |
| `install_package` | Install a package       | `name: string, version?: string, dev?: boolean` |
| `remove_package`  | Remove a package        | `name: string`                                  |
| `list_packages`   | List installed packages | `dev_only?: boolean`                            |
| `search_packages` | Search package registry | `query: string`                                 |
| `package_info`    | Get package details     | `name: string, registry?: string`               |


**Supported package managers:**

- npm / yarn / pnpm (Node.js)
- pip / uv (Python)
- cargo (Rust)
- go modules (Go)

**Auto-detection:** The tool server detects the project's package manager from:

- `package.json` + lockfile type → npm/yarn/pnpm
- `requirements.txt` / `pyproject.toml` → pip/uv
- `Cargo.toml` → cargo
- `go.mod` → go

**Package Safety Pipeline (detailed in Section 13):**

Every `install_package` call goes through:

1. Registry verification (does this package exist?)
2. Typosquatting detection (is this name similar to a popular package?)
3. Package health check (age, downloads, maintainers, known vulnerabilities)
4. Version resolution and pinning
5. Decision: ALLOW / WARN / DENY

---

## 10. Layer 3: VS Code Extension — Detailed Specification

### 10.1 Extension Architecture

```
┌────────────────────────────────────────────────────────────┐
│                    VS Code Extension                         │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │  Extension Host (TypeScript)                          │  │
│  │                                                        │  │
│  │  ├── Session Manager (watches bbolt via sentinel API) │  │
│  │  ├── Timeline Provider (TreeView API)                 │  │
│  │  ├── Commit Message Provider (SCM API)                │  │
│  │  ├── CodeLens Provider (inline indicators)            │  │
│  │  └── Command Handlers (export, commit, etc.)          │  │
│  └───────────────────────────┬──────────────────────────┘  │
│                              │                              │
│                    HTTP (localhost:7437)                     │
│                              │                              │
│  ┌───────────────────────────▼──────────────────────────┐  │
│  │  sentinel serve (Go daemon — started by extension)    │  │
│  │  Serves: session data, live updates (SSE), exports    │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                              │
└────────────────────────────────────────────────────────────┘
```

### 10.2 UI Components

#### Activity Bar Icon & Sidebar Panel

- Sentinel icon in VS Code activity bar
- Sidebar shows:
  - **Active Session** (if MCP tools running): live updating timeline
  - **Last Session** (from bbolt): most recent session summary
  - **Session History**: list of past sessions with search/filter
  - **Package Safety Status**: verified/unverified package counts

#### Live Session Timeline

```
┌─────────────────────────────────────────────┐
│ 🟢 Active Session (ses_7f3a2b)              │
│ Started 4m ago │ 12 actions │ claude-code    │
├─────────────────────────────────────────────┤
│                                             │
│ 📦 Packages (3)                             │
│   ├── ✅ zod@3.22.4                        │
│   ├── ✅ @tanstack/react-query@5.17.1      │
│   └── ⚠️  lodahs@1.0.0 → BLOCKED          │
│          (did you mean lodash?)             │
│                                             │
│ 📝 Files (5)                                │
│   ├── M Form.tsx          +47/-12           │
│   ├── A useFormValidation.ts  +89           │
│   ├── A form.ts           +34              │
│   ├── M client.ts         +23/-8           │
│   └── M tsconfig.json     +2/-0            │
│                                             │
│ 🖥️ Commands (2)                             │
│   ├── ✅ npx tsc --noEmit                  │
│   └── ✅ npm test (14 passed)              │
│                                             │
│ 👁️ 34 read operations (hidden)              │
│                                             │
├─────────────────────────────────────────────┤
│ [📋 Fix Recipe] [💬 Commit Msg] [📤 Export]│
└─────────────────────────────────────────────┘
```

#### Commit Message Pre-Population

When the developer opens the Source Control panel after a session:

- The commit message input is pre-populated with a generated Conventional Commits message
- A subtle indicator shows "(generated by sentinel — click to edit)"
- The developer can freely edit, clear, or accept the message
- "Append Fix Recipe as body" action available via inline button

#### Package Safety Indicators (CodeLens)

In `package.json`, above each dependency line:

```
// ✅ Verified: 23M downloads/week, 8 years old, 0 known vulnerabilities
"zod": "^3.22.4",

// ⚠️ Warning: Package is 12 days old, 47 downloads total
"new-sketchy-lib": "^0.1.0",
```

### 10.3 Extension Commands (Command Palette)


| Command                               | Description                                    |
| ------------------------------------- | ---------------------------------------------- |
| `Sentinel: Show Session Timeline`     | Open/focus the sidebar panel                   |
| `Sentinel: Export Fix Recipe`         | Export current session as Markdown             |
| `Sentinel: Generate Commit Message`   | Generate and pre-populate commit message       |
| `Sentinel: Export Bash Replay Script` | Export session as executable script            |
| `Sentinel: View Session History`      | Show past sessions list                        |
| `Sentinel: Start Session`             | Manually start a session checkpoint            |
| `Sentinel: End Session`               | Manually end current session                   |
| `Sentinel: Configure MCP Tools`       | Run `sentinel mcp install` for detected agents |
| `Sentinel: Package Safety Report`     | Show safety status of all dependencies         |


### 10.4 Extension Settings

```jsonc
{
  // Enable/disable commit message pre-population
  "sentinel.commitMessage.enabled": true,
  // Enable/disable session timeline auto-open
  "sentinel.timeline.autoOpen": false,
  // Noise filter level for timeline
  "sentinel.timeline.noiseFilter": "moderate",
  // Auto-start session on agent activity detection
  "sentinel.session.autoStart": true,
  // Show package safety indicators in package.json
  "sentinel.packages.showIndicators": true
}
```

---

## 11. Core Pipeline — The Normalization Engine

### 11.1 ActionRequest — The Universal Record

Every action from every source (git analysis, MCP tool execution, VS Code hooks) is normalized into a single struct:

```go
type ActionRequest struct {
    // Identity
    ID        string    `json:"id"`         // Unique action ID (ULID)
    SessionID string    `json:"session_id"` // Session this action belongs to
    Timestamp time.Time `json:"timestamp"`  // When the action occurred
    
    // Classification
    ActionType  ActionType  `json:"action_type"`  // write_file, install_package, run_command, etc.
    Category    Category    `json:"category"`     // Mutation or Observation
    RiskClass   RiskClass   `json:"risk_class"`   // low, medium, high, critical
    
    // Target
    Target     string         `json:"target"`      // File path, package name, command
    Parameters map[string]any `json:"parameters"`  // Action-specific parameters
    
    // Context
    Agent      string `json:"agent"`       // Agent identifier (copilot, claude, cursor, etc.)
    Source     Source `json:"source"`      // How this was captured (mcp, git_diff, shell_history)
    
    // Result (filled after execution)
    Decision   Decision `json:"decision"`   // allow, deny, warn
    Result     *Result  `json:"result"`     // Execution outcome
    
    // Policy (Phase 1+)
    PolicyRef  string `json:"policy_ref"`  // Which policy evaluated this
    DenyReason string `json:"deny_reason"` // If denied, why
}

type ActionType string
const (
    ActionWriteFile      ActionType = "write_file"
    ActionEditFile       ActionType = "edit_file"
    ActionDeleteFile     ActionType = "delete_file"
    ActionMoveFile       ActionType = "move_file"
    ActionReadFile       ActionType = "read_file"
    ActionListDir        ActionType = "list_directory"
    ActionInstallPkg     ActionType = "install_package"
    ActionRemovePkg      ActionType = "remove_package"
    ActionRunCommand     ActionType = "run_command"
    ActionRunScript      ActionType = "run_script"
    ActionFetchURL       ActionType = "fetch_url"
)

type Category string
const (
    CategoryMutation    Category = "mutation"
    CategoryObservation Category = "observation"
)

type RiskClass string
const (
    RiskLow      RiskClass = "low"
    RiskMedium   RiskClass = "medium"
    RiskHigh     RiskClass = "high"
    RiskCritical RiskClass = "critical"
)

type Decision string
const (
    DecisionAllow Decision = "allow"
    DecisionDeny  Decision = "deny"
    DecisionWarn  Decision = "warn"
)

type Source string
const (
    SourceMCP         Source = "mcp"          // Captured by MCP tool server
    SourceGitDiff     Source = "git_diff"     // Reconstructed from git
    SourceShellHist   Source = "shell_history" // Parsed from shell history
    SourceVSCodeHook  Source = "vscode_hook"  // VS Code preToolUse/postToolUse
)

type Result struct {
    Status    string `json:"status"`     // "success", "error", "timeout"
    Output    string `json:"output"`     // Truncated stdout/result
    Error     string `json:"error"`      // Error message if failed
    Duration  int64  `json:"duration_ms"` // Execution time in ms
    Metadata  map[string]any `json:"metadata"` // Action-specific metadata
}
```

### 11.2 Risk Classification Rules

```go
func classifyRisk(req ActionRequest) RiskClass {
    switch {
    // Critical: actions that affect system-level resources
    case req.ActionType == ActionRunCommand && isDestructiveCommand(req.Target):
        return RiskCritical
    case req.ActionType == ActionInstallPkg && !isVerifiedPackage(req.Target):
        return RiskCritical
    case req.ActionType == ActionDeleteFile && isProtectedPath(req.Target):
        return RiskCritical
    
    // High: actions that modify important files
    case req.ActionType == ActionWriteFile && isSensitivePath(req.Target):
        return RiskHigh
    case req.ActionType == ActionRunCommand && hasNetworkAccess(req.Target):
        return RiskHigh
    
    // Medium: standard mutations
    case req.Category == CategoryMutation:
        return RiskMedium
    
    // Low: observations
    default:
        return RiskLow
    }
}
```

### 11.3 Policy Evaluator Interface

```go
type PolicyEvaluator interface {
    Evaluate(ctx context.Context, req ActionRequest) (PolicyDecision, error)
}

type PolicyDecision struct {
    Decision   Decision
    Reason     string
    Suggestion string // Alternative action suggestion (for denials)
    PolicyRef  string // Which policy/rule triggered this decision
}

// Phase 0: Always allow (no-op)
type NoOpEvaluator struct{}
func (e *NoOpEvaluator) Evaluate(ctx context.Context, req ActionRequest) (PolicyDecision, error) {
    return PolicyDecision{Decision: DecisionAllow}, nil
}

// Phase 0.5: Hardcoded rules (package safety, path restrictions)
type HardcodedEvaluator struct {
    config Config
    pkgVerifier PackageVerifier
}

// Phase 1+: OPA/Rego
type RegoEvaluator struct {
    engine *opa.OPA
    bundle *opa.Bundle
}
```

### 11.4 Session Management

```go
type Session struct {
    ID         string            `json:"id"`
    StartedAt  time.Time         `json:"started_at"`
    EndedAt    *time.Time        `json:"ended_at"`
    Agent      string            `json:"agent"`
    Checkpoint string            `json:"checkpoint"` // Git SHA at session start
    Project    string            `json:"project"`    // Project root path
    Stats      SessionStats      `json:"stats"`
    Actions    []ActionRequest   `json:"actions"`    // Loaded on demand
}

type SessionStats struct {
    TotalActions      int `json:"total_actions"`
    Mutations         int `json:"mutations"`
    Observations      int `json:"observations"`
    PackagesAdded     int `json:"packages_added"`
    GhostInstalls     int `json:"ghost_installs"`      // packages installed but not in project files (from hooks)
    FilesModified     int `json:"files_modified"`
    FilesCreated      int `json:"files_created"`
    FilesDeleted      int `json:"files_deleted"`
    CommandsRun       int `json:"commands_run"`
    Denials           int `json:"denials"`
    Warnings          int `json:"warnings"`
    HooksCaptured     int `json:"hooks_captured"`       // total hook events received from agent
}
```

---

## 12. Data Model & Storage

### 12.1 Storage Engine: bbolt

**Choice rationale:**

- Pure Go, embedded, zero dependencies
- ACID transactions
- Crash-safe (survives unexpected termination)
- No external process (no Postgres, Redis, SQLite)
- Append-friendly for log-style data
- Enterprise IT approved (runs on developer machines without admin)

**Database location:** `~/.local/share/sentinel/sessions.db`

### 12.2 Bucket Structure

```
sentinel.db
├── sessions/
│   ├── ses_7f3a2b → Session JSON (metadata, stats)
│   ├── ses_9d1c4e → Session JSON
│   └── ...
├── actions/
│   ├── ses_7f3a2b/
│   │   ├── 01HXYZ... → ActionRequest JSON (ordered by ULID)
│   │   ├── 01HXYZ... → ActionRequest JSON
│   │   └── ...
│   └── ses_9d1c4e/
│       └── ...
├── hooks/
│   ├── ses_7f3a2b/
│   │   ├── 01HXYZ... → HookEvent JSON (PreToolUse/PostToolUse, ordered by ULID)
│   │   ├── 01HXYZ... → HookEvent JSON
│   │   └── ...
│   └── ses_9d1c4e/
│       └── ...
├── packages/
│   ├── npm/zod → PackageVerification JSON (cached registry data)
│   ├── npm/@tanstack/react-query → PackageVerification JSON
│   └── ...
├── snapshots/ (Phase 1)
│   ├── ses_7f3a2b/
│   │   ├── src/app.ts → pre-execution file content (for rollback)
│   │   └── ...
│   └── ...
└── config/
    └── state → Runtime state (active session ID, daemon PID, etc.)
```

### 12.3 Data Retention

- Default retention: 90 days
- Configurable in `config.toml`
- Cleanup runs on `sentinel recap` or `sentinel serve` startup
- `sentinel history --clear` for manual cleanup
- Package verification cache: 7 days TTL (re-verify after)

### 12.4 Data Privacy

- All data is local by default. Zero network transmission.
- No telemetry, analytics, or crash reporting without explicit opt-in.
- Secret detection: `ActionRequest.Parameters` is scanned for patterns matching API keys, tokens, passwords. Matches are replaced with `[REDACTED]` before storage.
- File content in snapshots (Phase 1) is stored in the local bbolt DB only.
- `sentinel export` outputs never contain redacted values.

---

## 13. Package Safety System (Slopsquatting Shield)

### 13.1 The Threat Model

AI agents frequently hallucinate package names. Attackers exploit this by:

1. Registering package names that LLMs commonly hallucinate
2. Filling these packages with malicious code (credential theft, crypto miners, backdoors)
3. Waiting for agents to `npm install` the fake package on developer machines

This is called **slopsquatting** — a portmanteau of "slop" (LLM hallucination) and "typosquatting."

### 13.2 Verification Pipeline

When `sentinel-packages` receives an `install_package` request:

```
Step 1: Registry Lookup
   └─ Query npm/PyPI/crates.io registry API
   └─ Does this package exist? If no → DENY with "package not found"
   └─ If yes → continue

Step 2: Typosquatting Detection
   └─ Compute Levenshtein distance to top 10,000 packages in registry
   └─ If distance ≤ 2 from a popular package AND this package has <1000 downloads:
      └─ Flag as potential typosquat
      └─ DENY with "Did you mean <popular_package>?"

Step 3: Package Health Check
   └─ Age: When was this package first published?
      └─ If < 30 days → flag (configurable threshold)
   └─ Downloads: Weekly download count
      └─ If < 100 → flag (configurable threshold)  
   └─ Maintainers: Number of maintainers
      └─ If == 1 AND package is < 90 days old → additional flag
   └─ Known vulnerabilities: Check against OSV database
      └─ If critical CVE exists → DENY

Step 4: Decision
   └─ Zero flags → ALLOW (install proceeds normally)
   └─ 1 soft flag → WARN (install proceeds, warning recorded + shown in timeline)
   └─ 1 hard flag (typosquat, critical CVE) → DENY (install blocked, reason provided)
   └─ Package in user's allowlist → ALLOW (skip all checks)
```

### 13.3 Registry Cache

To avoid adding latency for every package operation:

- First-time lookup: 30-80ms (network call to registry)
- Cached lookup: <1ms (bbolt read)
- Cache TTL: 7 days for verified packages, 1 day for flagged packages
- Cache stored in `packages/` bucket in bbolt

### 13.4 Supported Registries


| Registry   | API                                         | Cache Strategy                  |
| ---------- | ------------------------------------------- | ------------------------------- |
| npm        | `https://registry.npmjs.org/<package>`      | Full package metadata cached    |
| PyPI       | `https://pypi.org/pypi/<package>/json`      | Version + download stats cached |
| crates.io  | `https://crates.io/api/v1/crates/<package>` | Metadata cached                 |
| pkg.go.dev | `https://proxy.golang.org/<module>/@latest` | Module info cached              |


### 13.5 Popular Package Index

For typosquatting detection, we maintain a local index of popular packages:

- Top 10,000 npm packages by weekly downloads (updated weekly via background fetch)
- Top 5,000 PyPI packages by monthly downloads
- Top 2,000 crates.io packages
- Top 2,000 Go modules

Index stored in bbolt `packages/index/` bucket. Updated on `sentinel mcp status` or weekly cron.

### 13.6 User Experience on Denial

When the MCP tool denies a package install, the agent receives:

```json
{
  "error": {
    "code": "PACKAGE_VERIFICATION_FAILED",
    "message": "Package 'colorsjs' failed safety verification: name is 94% similar to popular package 'colors' (23M weekly downloads). 'colorsjs' has 0 downloads and was published 2 days ago. This is likely a typosquatting attempt. Use 'colors' instead.",
    "suggestion": "Install 'colors' instead: install_package({\"name\": \"colors\"})"
  }
}
```

The agent typically self-corrects and installs the correct package. The developer never needs to intervene.

---

## 14. Go-to-Market Strategy

### 14.1 Distribution Channels


| Channel                 | Mechanism                                         | Target                    |
| ----------------------- | ------------------------------------------------- | ------------------------- |
| **Homebrew**            | `brew install sentinel`                           | macOS developers          |
| **apt / snap**          | `sudo apt install sentinel`                       | Linux developers          |
| **npm (npx)**           | `npx @sentinel/cli recap`                         | Quick try without install |
| **curl**                | `curl -fsSL https://sentinel.dev/install.sh | sh` | Universal                 |
| **VS Code Marketplace** | Extension install                                 | VS Code / Cursor users    |
| **GitHub Releases**     | Binary downloads                                  | Manual install            |


### 14.2 Launch Sequence

#### Launch 1: CLI on Hacker News / Twitter (Week 4)

**Asset:** Blog post titled "I built a tool that shows you exactly what your AI agent did to your codebase"

**Demo:** 30-second screen recording of `sentinel recap` after a Claude Code session

**Call to action:** `brew install sentinel && sentinel recap`

**Target metrics:** 50-100 installs in first 48 hours, 200 in first week

#### Launch 2: MCP Tools + Package Safety (Week 8)

**Asset:** Blog post titled "Your AI agent almost installed malware. Here's how to stop it."

**Demo:** Screen recording of slopsquatting catch — agent tries to install typosquatted package, sentinel blocks it, agent self-corrects

**Call to action:** `sentinel mcp install` (for existing users) or full install flow

**Target metrics:** 500 total users, first 10 Pro subscriptions

#### Launch 3: VS Code Extension (Week 12)

**Asset:** VS Code Marketplace listing + Product Hunt launch

**Demo:** Full IDE workflow — session timeline, commit message, Fix Recipe export

**Call to action:** Install extension from marketplace

**Target metrics:** 1,000 WAU, 50 Pro subscribers

### 14.3 Viral Mechanisms

**Mechanism 1: Fix Recipe in PRs**
Every Fix Recipe export includes a subtle footer:

```markdown
---
*Generated by [sentinel](https://sentinel.dev) — AI agent session recorder*
```

When a developer pastes this into a PR, their team sees it.

**Mechanism 2: Slopsquatting Catch Screenshots**
When sentinel catches a suspicious package, the terminal output is designed to be screenshot-worthy:

```
⚠️  BLOCKED: Agent attempted to install `colorsjs` (npm)
   Reason: 94% similar to `colors` (23M downloads/week)
   `colorsjs` — 0 downloads, published 2 days ago
   Agent auto-corrected to `colors` ✓
```

This is optimized for Twitter/X sharing.

**Mechanism 3: Commit Message Attribution**
Generated commit messages include `[sentinel]` tag:

```
feat(forms): add zod validation [sentinel:ses_7f3a2b]
```

Teammates see this in git log and ask "what's sentinel?"

### 14.4 Content Strategy


| Week | Content                                                    | Channel                         |
| ---- | ---------------------------------------------------------- | ------------------------------- |
| 1    | "Building a flight recorder for AI agents" (dev log)       | Blog, Twitter                   |
| 4    | Launch post + demo video                                   | HN, Reddit, Twitter             |
| 6    | "Your AI agent's package installs are a supply chain risk" | Blog, security Twitter          |
| 8    | MCP tools launch + slopsquatting demo                      | HN, Reddit, MCP community       |
| 10   | "How I review AI-generated PRs in 30 seconds"              | Blog, dev.to                    |
| 12   | VS Code extension launch                                   | Product Hunt, VS Code community |
| 14   | "Month 1 stats: We caught 47 slopsquatting attempts"       | Blog, Twitter                   |


---

## 15. Monetization Model

### 15.1 Pricing Tiers


| Tier           | Price                          | Target                               | Features                                                                                                                                                                                                                          |
| -------------- | ------------------------------ | ------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Free**       | $0 forever                     | Individual devs trying it out        | CLI recap, MCP filesystem + shell tools, current session display, basic Fix Recipe export, 7-day session history                                                                                                                  |
| **Pro**        | $9/mo or $89/year              | Individual devs who use agents daily | Everything in Free + Package Safety (slopsquatting detection), 90-day session history, advanced exports (bash script, CI workflow, GitHub PR template), custom recap templates, priority package index updates                    |
| **Team**       | $29/mo flat (up to 10 devs)    | Small teams (2-10 developers)        | Everything in Pro + shared session library, team package allowlist/blocklist, Slack/Discord notifications on blocked actions, team dashboard (web), usage analytics                                                               |
| **Enterprise** | Custom (starting ~$15/seat/mo) | 50+ seat organizations               | Everything in Team + OPA/Rego policy engine, SSO (SAML/OIDC), audit log export (SIEM-compatible), custom policy authoring, ANDP delegation protocol, cryptographic provenance, compliance reports (NIS2, SOC2), dedicated support |


### 15.2 Conversion Drivers


| Free → Pro                                                                                          | Pro → Team                                                                                                               | Team → Enterprise                                                                                         |
| --------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------- |
| Package safety is the killer feature. Developers who see one slopsquatting catch want it always-on. | First developer shows the shared session library to their tech lead. "Look, I can see what everyone's agents are doing." | Engineering manager wants org-wide package policy. "Block all unverified packages across all developers." |
| Session history >7 days. "I need to reference last week's agent session."                           | Team-wide blocklist management. "No one on my team should install packages from unknown publishers."                     | Compliance team needs audit trails. "Show me every AI agent action from the last quarter."                |
| Advanced exports. "I want the bash replay script for CI."                                           | Slack notifications. "Alert the team channel when an agent hits a package safety warning."                               | Custom Rego policies. "Agents cannot modify migration files without tech lead approval."                  |


### 15.3 Revenue Projections (Conservative)


| Month          | WAU    | Pro Subs | Team Subs | MRR     |
| -------------- | ------ | -------- | --------- | ------- |
| 3 (CLI launch) | 200    | 0        | 0         | $0      |
| 4 (MCP + Pro)  | 400    | 20       | 0         | $180    |
| 6              | 800    | 60       | 3         | $627    |
| 9              | 1,500  | 150      | 10        | $1,640  |
| 12             | 3,000  | 350      | 25        | $3,875  |
| 18             | 8,000  | 1,000    | 80        | $11,320 |
| 24             | 20,000 | 3,000    | 250       | $34,250 |


*Assumptions: 5% free→Pro conversion, 1% team conversion, 10% annual churn*

### 15.4 Why This Model Works

1. **Free tier is generous enough to hook.** The recap CLI and filesystem/shell MCP tools are free forever. This is the viral loop — developers install, use, share.
2. **Pro conversion is emotional.** The first slopsquatting catch creates an "oh shit" moment. The developer thinks "this could have been bad." They pay $9/mo for peace of mind.
3. **Team tier is flat, not per-seat.** $29/mo for up to 10 devs removes the "I need to get budget approval for 8 seats × $15" friction. One credit card, done.
4. **Enterprise tier is where the real money is.** But we don't optimize for it until we have 50+ inbound enterprise inquiries driven by bottom-up adoption.

---

## 16. Execution Timeline — Week by Week

### Phase 0A: CLI Foundation (Weeks 1-4)

#### Week 1: Core Infrastructure


| Day | Task                                                                                        | Deliverable                                           |
| --- | ------------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| 1-2 | Project setup: Go module, CI (GitHub Actions), Homebrew formula template (later not urgent) | `sentinel --version` works                            |
| 2-3 | ActionRequest struct + serialization + bbolt session store                                  | Can write/read ActionRequests to/from bbolt           |
| 3-4 | Git diff analyzer: parse `git diff --stat` and `git diff` into structured changes           | Returns file changes with line deltas                 |
| 4-5 | Lockfile parser: npm (package-lock.json v2/v3), basic yarn.lock                             | Returns added/removed/upgraded packages with versions |


#### Week 2: Recap Engine


| Day | Task                                                                                       | Deliverable                                          |
| --- | ------------------------------------------------------------------------------------------ | ---------------------------------------------------- |
| 1-2 | Session management: `sentinel start`, checkpoint creation, session lookup                  | Sessions persist in bbolt across commands            |
| 2-3 | Shell history parser: read zsh/bash history, filter by timeframe, classify commands        | Returns relevant shell commands for session          |
| 3-4 | Recap composer: merge git analysis + lockfile analysis + shell history into session record | `sentinel recap` produces structured terminal output |
| 4-5 | Noise filter: classify Mutations vs Observations, suppress lockfile internals              | Clean output with only meaningful changes            |


#### Week 3: Hook Daemon + Export Engine


| Day | Task                                                                                         | Deliverable                                                    |
| --- | -------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| 1-2 | `sentinel serve` HTTP daemon: health endpoint, basic HTTP hook receivers (pre/post tool use) | Daemon starts on :7437, receives POSTs                         |
| 2-3 | Hook → ActionRequest normalization: parse Claude Code hook payloads, create ActionRequests   | Hook events become session records in bbolt                    |
| 3-4 | `sentinel init` command: detect Claude Code/VS Code, write `.claude/settings.json` hooks     | One-command hook setup                                         |
| 4-5 | Fix Recipe Markdown generator + commit message generator                                     | `sentinel export --format=markdown` and `sentinel commit` work |


#### Week 4: Polish & Launch


| Day | Task                                                                            | Deliverable                       |
| --- | ------------------------------------------------------------------------------- | --------------------------------- |
| 1-2 | Bash script generator, clipboard integration (pbcopy/xclip), `sentinel history` | Full CLI + export feature set     |
| 2-3 | Configuration system: `config.toml` parsing, XDG paths, sensible defaults       | Configurable without editing code |
| 3-4 | Distribution: Homebrew formula, GitHub releases, install script, CI pipeline    | `brew install sentinel` works     |
| 4-5 | Launch on HN/Twitter/Reddit. Demo: hooks catching ghost installs in real-time.  | First real users                  |


### Phase 0B: MCP Tool Servers (Weeks 5-10)

#### Week 5: MCP Infrastructure


| Day | Task                                                                             | Deliverable                                            |
| --- | -------------------------------------------------------------------------------- | ------------------------------------------------------ |
| 1-2 | MCP protocol implementation: stdio transport, JSON-RPC, tool registration        | Minimal MCP server that responds to `initialize`       |
| 2-3 | MCP tool handler framework: request routing, response formatting, error handling | Can register and dispatch tool calls                   |
| 3-5 | `sentinel-fs` MCP server: `read_file`, `write_file`, `list_directory`            | Claude Desktop can use sentinel-fs for file operations |


#### Week 6: Filesystem + Shell Tools


| Day | Task                                                                           | Deliverable                                                    |
| --- | ------------------------------------------------------------------------------ | -------------------------------------------------------------- |
| 1-2 | `sentinel-fs` completion: `edit_file`, `delete_file`, `move_file`, `file_info` | Full filesystem MCP server                                     |
| 3-4 | `sentinel-shell` MCP server: `run_command`, `run_script` with output capture   | Agents can execute commands through sentinel                   |
| 4-5 | Session recording integration: MCP tool calls → ActionRequest → bbolt          | MCP sessions appear in `sentinel recap` and `sentinel history` |


#### Week 7: Package Manager Tool


| Day | Task                                                                                 | Deliverable                                        |
| --- | ------------------------------------------------------------------------------------ | -------------------------------------------------- |
| 1-2 | `sentinel-packages` MCP server: `install_package`, `remove_package`, `list_packages` | Basic package operations work                      |
| 3-4 | Package manager detection + execution (npm, pip, cargo, go)                          | `install_package` runs the correct package manager |
| 4-5 | `sentinel mcp install` auto-configurator: detect MCP configs, write tool entries     | One-command setup for Claude Desktop / Cursor      |


#### Week 8: Package Safety


| Day | Task                                                                         | Deliverable                                     |
| --- | ---------------------------------------------------------------------------- | ----------------------------------------------- |
| 1-2 | Registry lookup: npm API integration, caching in bbolt                       | Can verify if a package exists and get metadata |
| 2-3 | Typosquatting detection: Levenshtein distance against popular package index  | Catches obvious typosquats                      |
| 3-4 | Package health scoring: age, downloads, maintainers, OSV vulnerability check | Full verification pipeline                      |
| 4-5 | Denial UX: error messages with suggestions, agent self-correction tested     | End-to-end slopsquatting catch working          |


#### Week 9: Pro Tier + Payments


| Day | Task                                                                   | Deliverable                             |
| --- | ---------------------------------------------------------------------- | --------------------------------------- |
| 1-2 | License key system: generate, validate, store locally                  | Pro features gated behind valid license |
| 2-3 | Payment integration: Stripe Checkout for Pro ($9/mo) and Team ($29/mo) | Users can subscribe                     |
| 3-4 | Pro feature gates: 90-day history, bash export, custom templates       | Free vs Pro distinction clear           |
| 4-5 | Landing page + pricing page + docs site                                | sentinelos.dev fully functional         |


#### Week 10: Polish & Second Launch


| Day | Task                                                                     | Deliverable                        |
| --- | ------------------------------------------------------------------------ | ---------------------------------- |
| 1-2 | PyPI registry support for `sentinel-packages`                            | Python developers supported        |
| 2-3 | Integration testing: full flows with Claude Desktop, Cursor, Claude Code | Verified cross-agent compatibility |
| 3-5 | Launch MCP tools + Package Safety. Blog post. Demo video.                | Second launch wave                 |


### Phase 0C: VS Code Extension (Weeks 11-14)

#### Week 11: Extension Foundation


| Day | Task                                                                     | Deliverable                                 |
| --- | ------------------------------------------------------------------------ | ------------------------------------------- |
| 1-2 | VS Code extension scaffold: TypeScript, activation, command registration | Extension installs and activates            |
| 2-3 | `sentinel serve` HTTP API: session data endpoints, SSE for live updates  | Extension can read session data from daemon |
| 3-5 | Timeline TreeView: display session actions grouped by category           | Sidebar shows current session               |


#### Week 12: IDE Integration


| Day | Task                                                                       | Deliverable                           |
| --- | -------------------------------------------------------------------------- | ------------------------------------- |
| 1-2 | Live timeline updates via SSE: new actions appear in real-time             | Timeline updates as agent works       |
| 2-3 | Commit message SCM integration: pre-populate on session end                | Commit messages auto-generated        |
| 3-4 | Export commands: Fix Recipe, bash script, copy to clipboard from extension | All exports work from command palette |
| 4-5 | Session history panel: list past sessions, click to view                   | Full session navigation               |


#### Week 13: Package Indicators + Polish


| Day | Task                                                                       | Deliverable                 |
| --- | -------------------------------------------------------------------------- | --------------------------- |
| 1-2 | Package safety CodeLens in package.json                                    | Inline safety indicators    |
| 2-3 | Extension settings: noise filter, auto-open, commit message enable/disable | Configurable experience     |
| 3-5 | Testing, bug fixes, UX polish, marketplace listing                         | Extension ready for publish |


#### Week 14: Extension Launch


| Day | Task                                                    | Deliverable          |
| --- | ------------------------------------------------------- | -------------------- |
| 1-2 | VS Code Marketplace submission + Product Hunt listing   | Extension published  |
| 2-3 | Documentation: extension guide, configuration reference | Users can self-serve |
| 3-5 | Launch. Monitor. Fix bugs. Engage community.            | Third launch wave    |


---

## 17. Tech Stack — Every Choice Justified

### 17.1 Core Daemon/CLI


| Component     | Choice            | Alternatives Rejected                                                                 | Rationale                                                                                     |
| ------------- | ----------------- | ------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| Language      | Go 1.22+          | Rust (slower iteration), TypeScript (runtime deps, performance), Python (performance) | Single binary, zero deps, excellent concurrency, fast compile, strong stdlib for HTTP/JSON/OS |
| Storage       | bbolt (etcd fork) | SQLite (CGO dependency), BadgerDB (heavier), plain JSON files (no ACID)               | Pure Go, embedded, ACID, crash-safe, no CGO, no external process                              |
| MCP transport | stdio (JSON-RPC)  | HTTP SSE, WebSocket                                                                   | stdio is the MCP standard for local tool servers. Simplest integration path.                  |
| CLI framework | cobra + bubbletea | urfave/cli (less mature), raw flag parsing                                            | cobra: industry standard for Go CLIs. bubbletea: rich TUI for interactive elements.           |
| Configuration | TOML (koanf)      | YAML, JSON, env vars only                                                             | TOML is human-friendly, well-specified, comment-friendly. koanf for multi-source config.      |
| ID generation | ULID              | UUID v4, nanoid                                                                       | ULIDs are sortable by time — critical for session action ordering.                            |
| HTTP server   | net/http (stdlib) | gin, echo, fiber                                                                      | stdlib is sufficient for localhost API. Zero dependency for a simple REST API.                |
| Diff engine   | go-diff (Myers)   | shelling out to `git diff`, custom implementation                                     | Pure Go, no external deps, well-tested. Used for file snapshot diffs in Phase 1.              |


### 17.2 VS Code Extension


| Component     | Choice                                           | Rationale                                   |
| ------------- | ------------------------------------------------ | ------------------------------------------- |
| Language      | TypeScript (strict mode)                         | Only option for VS Code extensions          |
| Build         | esbuild                                          | Fast bundling, tree shaking, minimal output |
| UI framework  | VS Code TreeView API + WebView (for rich panels) | Native VS Code look and feel                |
| Communication | HTTP to localhost + SSE for live updates         | Simple, debuggable, no WebSocket complexity |


### 17.3 Infrastructure


| Component          | Choice                                                                                 | Rationale                                                           |
| ------------------ | -------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| CI/CD              | GitHub Actions                                                                         | Standard. Free for open-source.                                     |
| Binary releases    | GoReleaser                                                                             | Cross-compilation, checksums, Homebrew formula generation           |
| Website            | Astro + Tailwind (static)                                                              | Fast, cheap to host, SEO-friendly                                   |
| Payments           | Stripe                                                                                 | Industry standard. Handles subscriptions, invoicing, tax.           |
| License validation | License key checked against Stripe metadata (offline-first with periodic online check) | No cloud dependency for core product                                |
| Package index      | Static JSON file fetched weekly from CDN                                               | Decoupled from runtime. No API dependency for typosquatting checks. |
| Documentation      | Starlight (Astro)                                                                      | In same repo as website. Searchable. Versioned.                     |


### 17.4 What We Explicitly Don't Use


| Technology         | Why Not                                                              |
| ------------------ | -------------------------------------------------------------------- |
| Docker             | Adds complexity. Developers don't want to run Docker for a CLI tool. |
| Kubernetes         | We're a single binary on a developer machine.                        |
| PostgreSQL / Redis | No server-side data store needed. Local bbolt handles everything.    |
| GraphQL            | Over-engineered for a localhost API. REST is fine.                   |
| gRPC               | MCP uses JSON-RPC. Keep the protocol stack simple.                   |
| Electron           | We're a VS Code extension, not a standalone app.                     |
| React/Next.js      | Website is static content. No SPA needed.                            |


---

## 18. Success Metrics & KPIs

### 18.1 Phase 0A Metrics (Weeks 1-4: CLI)


| Metric       | Target                                                | How Measured                                    |
| ------------ | ----------------------------------------------------- | ----------------------------------------------- |
| Installs     | 200 in first 2 weeks                                  | Homebrew analytics + GitHub release downloads   |
| First recap  | 80% of installs run `sentinel recap` at least once    | Anonymous opt-in telemetry (install count only) |
| Repeat usage | 40% of first-time users run recap again within 7 days | Anonymous opt-in telemetry                      |
| Export usage | 30% of recaps result in an export action              | Local counter (self-reported in surveys)        |
| GitHub stars | 100 in first month                                    | GitHub                                          |
| Bug reports  | <10 P0 bugs in first week                             | GitHub Issues                                   |


### 18.2 Phase 0B Metrics (Weeks 5-10: MCP Tools)


| Metric                          | Target                                        | How Measured                                    |
| ------------------------------- | --------------------------------------------- | ----------------------------------------------- |
| MCP tool installations          | 500 users configure at least one MCP tool     | Self-reported + `sentinel mcp status` analytics |
| Package safety catches          | First real slopsquatting catch within 2 weeks | User reports / Twitter screenshots              |
| Pro conversions                 | 20 paying users by Week 10                    | Stripe                                          |
| Cross-agent usage               | >3 different agents used with sentinel tools  | Survey / GitHub discussions                     |
| Package verification cache hits | >90% after first week of usage                | Local metrics                                   |


### 18.3 Phase 0C Metrics (Weeks 11-14: VS Code Extension)


| Metric                         | Target                                            | How Measured                                          |
| ------------------------------ | ------------------------------------------------- | ----------------------------------------------------- |
| Extension installs             | 1,000 within 2 weeks of launch                    | VS Code Marketplace                                   |
| WAU (all surfaces)             | 1,000 by Week 14                                  | Combined: CLI usage + MCP sessions + extension active |
| Pro subscribers                | 50 total                                          | Stripe                                                |
| Team subscribers               | 5 total                                           | Stripe                                                |
| MRR                            | $500+                                             | Stripe                                                |
| Commit message acceptance rate | >60% of generated messages are used (not cleared) | Extension telemetry (opt-in)                          |
| Uninstall rate                 | <10% monthly                                      | Marketplace analytics                                 |


### 18.4 North Star Metrics


| Metric                              | Definition                                                                     | Why It Matters                                                          |
| ----------------------------------- | ------------------------------------------------------------------------------ | ----------------------------------------------------------------------- |
| **Sessions per user per week**      | Average number of times a user generates a recap or has an MCP-tracked session | Retention proxy. If this is >3, the product is habitual.                |
| **Package safety catches per week** | Total slopsquatting/unsafe package denials across all users                    | Value demonstration. If this is zero, the threat model isn't validated. |
| **Pro conversion rate**             | % of WAU that convert to Pro within 30 days of first use                       | WTP validation. If <3%, the value prop needs work.                      |
| **Fix Recipe paste rate**           | % of exported Fix Recipes that end up in a PR description                      | Viral loop fuel. Higher = more organic growth.                          |


---

## 19. Risks & Mitigations

### 19.1 Technical Risks


| Risk                                                                                 | Likelihood   | Impact | Mitigation                                                                                                                                                 |
| ------------------------------------------------------------------------------------ | ------------ | ------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| MCP tool servers are buggy → agent gets errors → developer blames sentinel           | HIGH (50%)   | HIGH   | Extensive integration testing with real agents. Graceful degradation: if sentinel tool errors, fall back to native tool. Error rate monitoring from Day 1. |
| bbolt corruption on crash → session data lost                                        | LOW (10%)    | MEDIUM | bbolt is designed to be crash-safe. But: always write complete records in single transactions. Add integrity check on startup.                             |
| Git diff analysis is inaccurate for complex scenarios (rebases, stashes, submodules) | MEDIUM (35%) | LOW    | Document limitations clearly. MCP tools provide authoritative data when available. Git analysis is "best effort" baseline.                                 |
| Shell history parsing fails (non-standard shells, history disabled)                  | MEDIUM (40%) | LOW    | Shell history is additive, never required. Recap works without it. Document supported shells.                                                              |
| Package registry API rate limits                                                     | MEDIUM (30%) | MEDIUM | Aggressive caching (7-day TTL). Exponential backoff. Offline mode falls back to cached data.                                                               |
| Popular package index becomes stale → false positives in typosquatting detection     | LOW (15%)    | MEDIUM | Weekly auto-update. Conservative thresholds (distance ≤ 2 only). User allowlist for false positives.                                                       |


### 19.2 Product Risks


| Risk                                                                  | Likelihood   | Impact   | Mitigation                                                                                                                                                                           |
| --------------------------------------------------------------------- | ------------ | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Developers don't bother running `sentinel recap` → low engagement     | MEDIUM (40%) | HIGH     | Auto-integration: VS Code extension auto-generates commit msg on session end. `sentinel recap` is for power users; extension is for everyone else.                                   |
| Agent developers build native session summaries (GitHub, Cursor)      | HIGH (60%)   | CRITICAL | Multi-agent + cross-agent is the differentiation. Native summaries will be single-agent. Also: enforcement/safety is our moat, not summaries alone.                                  |
| Slopsquatting is rarer than expected → package safety feels pointless | MEDIUM (30%) | HIGH     | Package safety also covers: abandoned packages, packages with CVEs, incorrect versions. Broader than just typosquatting.                                                             |
| Developer resistance to adding hook configs / MCP tool changes        | LOW (20%)    | MEDIUM   | `sentinel init` makes it one command. Hook configs are project-level (`.claude/settings.json`), committable — team gets them automatically. CLI recap works without any integration. |
| "Free tier is too good" → no one upgrades                             | MEDIUM (40%) | HIGH     | Monitor conversion rate from Week 8. If <2% at Week 12, tighten free tier (reduce history to 3 days, remove shell tool).                                                             |


### 19.3 Market Risks


| Risk                                                    | Likelihood   | Impact | Mitigation                                                                                                                                |
| ------------------------------------------------------- | ------------ | ------ | ----------------------------------------------------------------------------------------------------------------------------------------- |
| AI agent usage plateaus → smaller TAM than projected    | LOW (15%)    | HIGH   | All indicators point to acceleration, not plateau. But: the product also has value for current usage levels.                              |
| MCP protocol loses adoption → tool wrappers less useful | LOW (10%)    | HIGH   | MCP has critical mass (Anthropic, Microsoft, Google adopted). Even if superseded, the pattern (tool registration) will persist.           |
| Enterprise regulatory demand doesn't materialize        | LOW (20%)    | MEDIUM | Enterprise is Phase 2+. We're not betting Phase 0 revenue on compliance buyers.                                                           |
| Funded competitor enters with >$5M and faster team      | MEDIUM (35%) | HIGH   | Speed + developer trust + community = our defense. Open-source the core. Make switching costs high through session history and team data. |


### 19.4 Founder Risks


| Risk                                               | Likelihood | Impact   | Mitigation                                                                                                                                        |
| -------------------------------------------------- | ---------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| Solo founder burnout building 3 layers in 14 weeks | HIGH (50%) | CRITICAL | Strict scope discipline. CLI first, prove value, THEN MCP tools. Don't start Layer 2 until Layer 1 has real users.                                |
| Scope creep from the v4 Final vision doc           | HIGH (60%) | HIGH     | This document supersedes v4 Final for execution. Post this above your desk: "Nothing exists beyond this doc until 1,000 WAU."                     |
| Cannot do marketing + engineering simultaneously   | HIGH (55%) | HIGH     | Batch work: engineering in weeks 1-3, launch in week 4. Engineering in weeks 5-9, launch in week 10. Never try to ship and market simultaneously. |


---

## 20. Phase 1-3 Roadmap (Post-Validation)

### Phase 1: Enforcement & Teams (Months 4-12)

**Trigger:** 1,000 WAU + 50 Pro subscribers + 5 Team subscribers

**Goal:** Introduce configurable enforcement, team features, and begin enterprise conversations.


| Feature                            | Description                                                                                        | Revenue Impact                    |
| ---------------------------------- | -------------------------------------------------------------------------------------------------- | --------------------------------- |
| Hardcoded policy rules             | Path allowlists, command blocklists, package scope restrictions — all configurable via config.toml | Pro tier value increase           |
| OPA/Rego policy engine             | Full policy-as-code for MCP tool evaluation. Custom deny rules.                                    | Enterprise tier enabler           |
| Pre-execution file snapshots       | Myers diff snapshots before every file write. Enables rollback.                                    | Pro tier feature                  |
| One-command rollback               | `sentinel rollback ses_xxx` reverts all file changes from a session                                | Pro tier (high conversion driver) |
| Team session dashboard (web)       | View all team members' agent sessions. Filter by risk level.                                       | Team tier value increase          |
| Slack/Discord bot                  | Post notifications when agent actions are denied or flagged                                        | Team tier feature                 |
| VS Code hook integration           | ALSO capture via preToolUse/postToolUse for richer Copilot data                                    | DX improvement (free)             |
| `sentinel serve` persistent daemon | Cross-tool session correlation, risk scoring, real-time alerts                                     | Architecture upgrade              |
| Warning mode                       | "Agent is about to install unverified package" — show in IDE, let developer decide                 | Bridge to enforcement             |
| Additional registries              | Cargo (crates.io), Go modules, pip (PyPI) fully supported for package safety                       | Broader audience                  |


### Phase 2: Platform Expansion (Months 12-24)

**Trigger:** $10K MRR + 20 enterprise inquiries + 5,000 WAU

**Goal:** Enterprise-ready product. Platform integrations. Formal policy ecosystem.


| Feature                  | Description                                               |
| ------------------------ | --------------------------------------------------------- |
| ANDP Delegation Protocol | Sub-agent scoping. Authority narrowing. Cascade kill.     |
| Cryptographic provenance | Ed25519 signing of session records. Merkle-rooted logs.   |
| SIEM/SOAR integrations   | Splunk, Datadog, PagerDuty export                         |
| SSO (SAML/OIDC)          | Enterprise authentication via WorkOS                      |
| Compliance reports       | NIS2, SOC2, EU AI Act documentation generation            |
| Policy marketplace       | Shared Rego policies across organizations                 |
| Windows support          | WSL2 + native Windows daemon                              |
| CI/CD integration        | GitHub Actions / GitLab CI check that validates agent PRs |
| Risk & Drift Engine      | Embedding-based session anomaly detection                 |
| API gateway mode         | Anthropic/OpenAI API interception for non-MCP agents      |
| SaaS control plane       | Multi-tenant policy management for enterprises            |


### Phase 3: Standard & Formal Verification (Months 24-36)

**Trigger:** $1M ARR + 100 enterprise customers + ANDP adoption by 3+ agent frameworks

**Goal:** Become the industry standard for AI agent governance.


| Feature                            | Description                                                           |
| ---------------------------------- | --------------------------------------------------------------------- |
| ANDP as open standard              | RFC-style specification. Agent frameworks natively implement.         |
| Formal verification (narrow scope) | Delegation invariant proofs. Policy consistency verification.         |
| Verified adapters                  | Database migration adapter with formal pre/post conditions.           |
| Constrained DSLs                   | Domain-specific languages for sensitive operations (migrations, IaC). |
| Multi-cloud governance             | Cross-cloud agent action policies (AWS/GCP/Azure).                    |
| OEM SDK                            | SentinelOS runtime embedded in IDE agent runtimes.                    |


---

## 21. Design Principles & Anti-Patterns

### 21.1 The Five Laws

**Law 1: Value Before Permission**  
The developer must receive value from SentinelOS before it asks them to change anything. The CLI recap delivers value with zero behavior change. MCP tools deliver value with a 3-line config change. Never require more change than the value justifies.

**Law 2: Silent by Default, Loud When It Matters**  
The product does not interrupt. It records silently. It generates quietly. It only demands attention when: (a) it catches something dangerous, or (b) the developer explicitly asks for output. No notification spam. No badge counts. No "10 actions recorded!" popups.

**Law 3: Graceful Degradation Over Perfect Coverage**  
If the shell history isn't available, generate a recap without it. If the package registry is unreachable, allow the install and flag it for later verification. If the VS Code extension can't connect to the daemon, show a "limited" indicator but don't error. Never let an incomplete input prevent useful output.

**Law 4: The Agent Is the User Too**  
When SentinelOS denies an action, the denial message must be useful TO THE AGENT. "Package not found. Did you mean X?" lets the agent self-correct. "DENIED BY POLICY" forces a human to intervene. Design error messages for both audiences.

**Law 5: Speed Is a Feature**  
Every interaction has a latency budget:

- Hook response (PreToolUse): <5ms overhead (P99 — agent is blocked waiting)
- MCP tool response: <10ms overhead (excluding actual execution time)
- CLI recap generation: <3 seconds for a 200-action session
- VS Code timeline update: <200ms from action to display
- Export generation: <2 seconds to clipboard

If these budgets are exceeded, it's a P0 bug.

### 21.2 Anti-Patterns (Never Do These)


| Anti-Pattern                                         | Why It's Wrong                                                                                        | What To Do Instead                                                              |
| ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| Security-first language in B2C UI                    | Developers don't buy security tools for personal use. They buy productivity tools.                    | Use workflow language: "session," "recap," "recipe," "check."                   |
| Requiring daemon for CLI fallback                    | CLI recap should work without a daemon. Hooks need the daemon, but the universal fallback should not. | CLI recap reads git diff + bbolt directly. Daemon is for hooks + live features. |
| Blocking agent actions without explanation           | Developers will uninstall immediately. The agent will get confused.                                   | Always provide: reason + suggestion + alternative.                              |
| Building for enterprise before proving B2C           | Enterprise sales cycles are 6-12 months. You'll run out of money.                                     | B2C adoption → organic team spread → enterprise inbound.                        |
| Treating the v4 Final architecture as the build plan | That's a 3-year vision. Building toward it now creates over-engineering.                              | Build the simplest thing that delivers value. Architecture evolves with users.  |
| Collecting data without explicit consent             | Trust is your #1 asset. One privacy scandal kills a security-adjacent product.                        | Local-first. No telemetry by default. Privacy statement at first launch.        |
| Supporting every agent/IDE on Day 1                  | Spread thin = nothing works well.                                                                     | CLI (universal) + MCP tools (Claude + Cursor) first. Add more as users request. |


---

## 22. Appendix: Interface Contracts

### 22.1 Core Go Interfaces

```go
// --- Core Pipeline ---

type Ingester interface {
    // Ingest converts raw input (git diff, MCP request, hook payload) into ActionRequests
    Ingest(ctx context.Context, raw RawInput) ([]ActionRequest, error)
}

type Normalizer interface {
    // Normalize enriches an ActionRequest with classification, risk scoring, etc.
    Normalize(ctx context.Context, req *ActionRequest) error
}

type PolicyEvaluator interface {
    // Evaluate runs the active policy against an ActionRequest
    Evaluate(ctx context.Context, req ActionRequest) (PolicyDecision, error)
}

type SessionStore interface {
    // Session CRUD
    CreateSession(ctx context.Context, session Session) error
    GetSession(ctx context.Context, id string) (Session, error)
    EndSession(ctx context.Context, id string) error
    ListSessions(ctx context.Context, filter SessionFilter) ([]Session, error)
    DeleteSession(ctx context.Context, id string) error
    
    // Action recording
    RecordAction(ctx context.Context, sessionID string, action ActionRequest) error
    GetActions(ctx context.Context, sessionID string) ([]ActionRequest, error)
    
    // Cleanup
    PruneBefore(ctx context.Context, before time.Time) (int, error)
}

// --- MCP Tool Server ---

type ToolServer interface {
    // MCP protocol methods
    Initialize(params InitializeParams) (InitializeResult, error)
    ListTools() []ToolDefinition
    CallTool(ctx context.Context, name string, args map[string]any) (ToolResult, error)
}

// --- Hook Handler (HTTP daemon) ---

type HookHandler interface {
    // HandlePreToolUse processes a PreToolUse hook from an agent
    HandlePreToolUse(ctx context.Context, event HookEvent) (HookResponse, error)
    // HandlePostToolUse processes a PostToolUse hook (records result)
    HandlePostToolUse(ctx context.Context, event HookEvent) error
    // HandleSessionStart creates a new session from agent lifecycle event
    HandleSessionStart(ctx context.Context, event HookEvent) error
    // HandleSessionEnd finalizes a session
    HandleSessionEnd(ctx context.Context, event HookEvent) error
}

type HookEvent struct {
    HookType  string         `json:"hook_type"`   // PreToolUse, PostToolUse, SessionStart, etc.
    ToolName  string         `json:"tool_name"`   // Bash, Edit, Write, mcp__sentinel__*, etc.
    ToolInput map[string]any `json:"tool_input"`  // Tool-specific arguments
    ToolOutput map[string]any `json:"tool_output"` // Only in PostToolUse
    SessionID string         `json:"session_id"`
    AgentID   string         `json:"agent_id"`
    Timestamp time.Time      `json:"timestamp"`
}

type HookResponse struct {
    Decision     string         `json:"decision"`               // "allow", "deny"
    Reason       string         `json:"reason,omitempty"`       // Why denied
    Suggestion   string         `json:"suggestion,omitempty"`   // What to do instead
    UpdatedInput map[string]any `json:"updatedInput,omitempty"` // Rewrite tool args (optional)
}

// --- Package Verification ---

type PackageVerifier interface {
    // Verify checks a package against all safety criteria
    Verify(ctx context.Context, pkg PackageRequest) (VerificationResult, error)
}

type RegistryClient interface {
    // Lookup retrieves package metadata from the registry
    Lookup(ctx context.Context, name string, registry Registry) (PackageMetadata, error)
}

type TyposquatDetector interface {
    // Check returns similar popular packages if the input looks suspicious
    Check(ctx context.Context, name string, registry Registry) ([]SimilarPackage, error)
}

// --- Export ---

type Exporter interface {
    // Export generates output in the specified format
    Export(ctx context.Context, session Session, format ExportFormat) ([]byte, error)
}

type ExportFormat string
const (
    FormatMarkdown  ExportFormat = "markdown"
    FormatBash      ExportFormat = "bash"
    FormatJSON      ExportFormat = "json"
    FormatGitHubPR  ExportFormat = "github-pr"
)

// --- Commit Message ---

type CommitMessageGenerator interface {
    Generate(ctx context.Context, session Session) (CommitMessage, error)
}

type CommitMessage struct {
    Subject string // One-line subject (max 72 chars)
    Body    string // Optional multi-line body
    Footer  string // Sentinel session reference
}
```

### 22.2 MCP Tool Server Protocol

Request example (from agent via MCP client):

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "install_package",
    "arguments": {
      "name": "zod",
      "version": "^3.22.0",
      "dev": false
    }
  }
}
```

Success response:

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "content": [
      {
        "type": "text",
        "text": "✅ Installed zod@3.22.4 (verified: 4.2M weekly downloads, 3 years old, 0 CVEs)"
      }
    ]
  }
}
```

Denial response:

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "content": [
      {
        "type": "text",
        "text": "❌ Package 'colorsjs' failed safety verification.\n\nReason: Name is 94% similar to 'colors' (23M weekly downloads). 'colorsjs' has 0 downloads and was published 2 days ago.\n\nSuggestion: Use 'colors' instead."
      }
    ],
    "isError": true
  }
}
```

### 22.3 Local HTTP API (for VS Code extension)

```
Base URL: http://localhost:7437/api/v1

GET  /sessions                    → List sessions (paginated)
GET  /sessions/:id                → Get session details
GET  /sessions/:id/actions        → Get session actions
GET  /sessions/active             → Get currently active session
POST /sessions/:id/export         → Generate export (body: {format: "markdown"})
POST /sessions/:id/commit-message → Generate commit message
GET  /events                      → SSE stream for live session updates
GET  /packages/status             → Package safety summary
GET  /health                      → Daemon health check
```

SSE event format:

```
event: action
data: {"session_id":"ses_7f3a2b","action":{"id":"01HXY...","action_type":"write_file","target":"/src/app.ts",...}}

event: session_end
data: {"session_id":"ses_7f3a2b","stats":{"total_actions":12,"mutations":8,...}}

event: package_alert
data: {"session_id":"ses_7f3a2b","package":"colorsjs","reason":"typosquat","suggestion":"colors"}
```

### 22.4 Configuration File Schema

```toml
# ~/.config/sentinel/config.toml

# ─── General ───────────────────────────────────────────
[general]
# Data directory (default: ~/.local/share/sentinel/)
data_dir = ""
# Session inactivity timeout
session_timeout = "30m"
# Data retention
retention_days = 90
# License key (Pro/Team)
license_key = ""

# ─── Recap ─────────────────────────────────────────────
[recap]
# Include shell history in recap
shell_history = true
# Noise filter: "aggressive" | "moderate" | "verbose"
noise_filter = "moderate"
# Patterns to exclude from file analysis
exclude_patterns = [
    "*.lock",
    "node_modules/**",
    ".git/**",
    "dist/**",
    "build/**",
    "__pycache__/**",
    "target/**",
]
# Include diffs in markdown export
include_diffs = true
# Max diff lines per file (truncate longer diffs)
max_diff_lines = 100

# ─── Commit Messages ──────────────────────────────────
[commit]
# Format: "conventional" | "freeform"
format = "conventional"
# Include [sentinel:session_id] footer
include_session_id = true
# Auto-stage changes before commit
auto_stage = false
# Max subject line length
max_subject_length = 72

# ─── MCP Tools ─────────────────────────────────────────
[mcp]
# Enabled tool servers
tools = ["filesystem", "shell", "packages"]

[mcp.filesystem]
# Paths the filesystem tool can access (relative to project root)
allowed_paths = ["."]
# Deny writes to these patterns
protected_patterns = [
    ".env*",
    "*.pem",
    "*.key",
    ".git/**",
]

[mcp.shell]
# Commands that are always blocked
blocked_commands = [
    "rm -rf /",
    "rm -rf ~",
    "chmod 777",
    "curl * | sh",
    "curl * | bash",
    "wget * | sh",
]
# Maximum command execution time
timeout = "120s"
# Working directory restriction (empty = project root only)
allowed_dirs = ["."]

[mcp.packages]
# Enable package safety verification
verify = true
# Minimum weekly downloads for a package to pass
min_downloads = 100
# Minimum age in days for a package to pass
min_age_days = 30
# Packages that skip verification
allowlist = []
# Registries to check against (auto-detected from project)
registries = ["npm", "pypi", "crates", "go"]

# ─── Server (VS Code Extension Backend) ───────────────
[server]
# Port for the local HTTP API
port = 7437
# Auto-start on VS Code extension activation
auto_start = true

# ─── Privacy ───────────────────────────────────────────
[privacy]
# Opt-in anonymous usage analytics
analytics = false
# Redact values matching these patterns from session records
redact_patterns = [
    "(?i)(api[_-]?key|token|secret|password|credential)\\s*[:=]\\s*\\S+",
    "(?i)bearer\\s+\\S+",
    "ghp_[a-zA-Z0-9]{36}",
    "sk-[a-zA-Z0-9]{48}",
]
```

---

## End of Document

This document is the single source of truth for Vardö SentinelOS execution. It supersedes v3 Final, v4, v4 Final, and the Phase 0 PRD for implementation decisions. The architectural vision from v4 Final remains the long-term destination; this document defines the road to get there.

**The next action is: `go mod init github.com/vardotech/sentinel`**

---

*Vardö Technologies · Confidential · v5.0 Redesign · 2026*