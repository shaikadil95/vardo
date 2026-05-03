# SentinelOS Web UI — Design & Implementation Plan

## Vision

A single-page web interface served by the already-running daemon at `http://localhost:<port>`. Zero new Go dependencies. No npm, no build step, no node_modules. Fully embedded in the binary via `go:embed`. Opens with `sentinel ui`.

The UI is a **read-heavy audit surface** — developers review what the agent did, not configure it. The design language follows the Scandinavian/Nordic school applied to developer tooling: calm authority, functional hierarchy, restraint over decoration.

Reference points: Linear, Vercel Geist, Raycast. Not: Stripe Dashboard, Material, Ant Design.

---

## Design Philosophy

**Five rules that govern every decision:**

1. **Every element earns its place.** No decoration. Borders and dividers reduce cognitive load, not add visual interest.
2. **Color is signal, not style.** Color appears only on semantic states: error, warning, success, active. The chrome is grayscale.
3. **Typography does the structure work.** Weight and size carry hierarchy. Color is not used to create hierarchy within neutral text.
4. **Density respects keyboard users.** 32px row height, 13px base text. Developers don't need 48px touch targets.
5. **Motion is orientation.** 100–150ms ease-out transitions only. Nothing elastic. Nothing decorative.

---

## Design System

### Color Tokens

```css
:root {
  /* ── Backgrounds (layered depth, no gradients) ── */
  --bg-base:        #16161a;   /* page / app shell */
  --bg-surface:     #1c1c23;   /* sidebar, panels, cards */
  --bg-elevated:    #242430;   /* dropdowns, popovers */
  --bg-subtle:      #2a2a38;   /* hover states, input bg */
  --bg-overlay:     rgba(0, 0, 0, 0.55);

  /* ── Borders ── */
  --border-faint:   #22222e;   /* between sections — nearly invisible */
  --border-default: #32323f;   /* inputs, cards, dividers */
  --border-strong:  #50505f;   /* focus rings */

  /* ── Text ── */
  --text-primary:   #ededf0;   /* headings, primary labels */
  --text-secondary: #a0a0b0;   /* body, descriptions */
  --text-muted:     #62627a;   /* timestamps, meta, placeholders */
  --text-disabled:  #3f3f52;

  /* ── Accent (Linear indigo — one accent, used sparingly) ── */
  --accent:         #5e6ad2;
  --accent-hover:   #6b77e0;
  --accent-muted:   rgba(94, 106, 210, 0.12);
  --accent-border:  rgba(94, 106, 210, 0.35);

  /* ── Semantic ── */
  --color-success:  #a3be8c;   /* Nord14 — git adds, low risk */
  --color-warning:  #ebcb8b;   /* Nord13 — medium risk */
  --color-error:    #bf616a;   /* Nord11 — high/critical risk, destructive */
  --color-info:     #81a1c1;   /* Nord9 — info badges */
  --color-purple:   #b48ead;   /* Nord15 — copilot agent, types */
  --color-teal:     #8fbcbb;   /* Nord7 — vscode agent */

  /* ── Code surface ── */
  --code-bg:        #0f0f13;
  --code-text:      #d8dee9;
  --code-comment:   #4c566a;

  /* ── Status dot colors ── */
  --dot-live:    #a3be8c;
  --dot-offline: #62627a;
}
```

### Typography

```css
:root {
  --font-sans: 'Inter', -apple-system, BlinkMacSystemFont, 'Segoe UI',
               system-ui, sans-serif;
  --font-mono: 'Geist Mono', 'JetBrains Mono', 'SF Mono',
               'Fira Code', 'Cascadia Code', monospace;

  /* Scale — skews small and dense, like Linear */
  --text-xs:   11px;   /* badges, timestamps, meta labels */
  --text-sm:   12px;   /* table cells, secondary info */
  --text-base: 13px;   /* primary UI text (Linear's default) */
  --text-md:   14px;   /* body copy, descriptions */
  --text-lg:   16px;   /* section headings */
  --text-xl:   20px;   /* page titles */
  --text-2xl:  26px;   /* empty-state hero text */

  --weight-regular:  400;
  --weight-medium:   500;   /* most UI labels */
  --weight-semibold: 600;   /* section headings, button text */

  --leading-tight:   1.3;
  --leading-normal:  1.5;
  --tracking-tight:  -0.02em;   /* headings */
  --tracking-wide:    0.06em;   /* all-caps table headers, badges */
}
```

### Spacing (4px base grid)

```css
:root {
  --space-1:  4px;
  --space-2:  8px;
  --space-3: 12px;
  --space-4: 16px;
  --space-5: 20px;
  --space-6: 24px;
  --space-8: 32px;
  --space-10: 40px;
  --space-12: 48px;
}
```

### Border Radius

```css
:root {
  --radius-sm:  3px;    /* badges, inline code, tags */
  --radius-md:  6px;    /* buttons, inputs — primary */
  --radius-lg:  8px;    /* cards, panels */
  --radius-xl: 12px;    /* modals */
  /* Never pill-shaped buttons. Never. */
}
```

### Motion

```css
:root {
  --duration-instant:  50ms;
  --duration-fast:    100ms;   /* hover color changes */
  --duration-normal:  150ms;   /* default transitions */
  --duration-enter:   200ms;   /* panels, dropdowns appearing */

  --ease-out:    cubic-bezier(0.16, 1, 0.3, 1);
  --ease-in-out: cubic-bezier(0.4, 0, 0.2, 1);

  /* Standard declarations */
  --transition-base:  color 100ms var(--ease-out),
                      background-color 100ms var(--ease-out),
                      border-color 100ms var(--ease-out);
  --transition-enter: opacity 200ms var(--ease-out),
                      transform 200ms var(--ease-out);
}
```

---

## Component Specifications

### Agent Badge

Agents are visually distinguished by a single muted color. No bright hues.

| Agent | Color token | Label |
|---|---|---|
| claude | `--accent` (#5e6ad2) | claude |
| copilot | `--color-purple` (#b48ead) | copilot |
| vscode | `--color-teal` (#8fbcbb) | vscode |
| cursor | `--color-info` (#81a1c1) | cursor |
| unknown | `--text-muted` | unknown |

```
Dimensions: inline-block, padding: 2px 7px, border-radius: var(--radius-sm)
Background: 12% opacity of badge color
Text: badge color at full opacity, 11px, weight 500, letter-spacing 0.03em
```

### Risk Badge

```
LOW      → color: var(--color-success),   bg: rgba(163,190,140, 0.10)
MED      → color: var(--color-warning),   bg: rgba(235,203,139, 0.10)
HIGH     → color: var(--color-error),     bg: rgba(191, 97,106, 0.12)
CRIT     → color: var(--color-error),     bg: rgba(191, 97,106, 0.18), bold
```

### Status Dot

12×12px circle, no border, no label in tight contexts.

```
● Active  → var(--dot-live)     — animate: pulse 2s ease-in-out infinite
● Offline → var(--dot-offline)  — static
```

Pulse keyframe: opacity oscillates 1 → 0.4 → 1 at scale 1 → 1.2 → 1. Subtle — not a beacon.

### Data Table

- No zebra striping.
- Column headers: 11px, weight 600, letter-spacing 0.06em, `text-transform: uppercase`, color `--text-muted`
- Row height: 36px
- Row hover: `background: var(--bg-subtle)`, transition 100ms
- Selected row: `border-left: 2px solid var(--accent)`, `background: var(--accent-muted)`
- Cell padding: `8px 12px`
- No outer border on the table itself — rows breathe in open space.

### Card

```css
background: var(--bg-surface);
border: 1px solid var(--border-faint);
border-radius: var(--radius-lg);
padding: var(--space-4);
/* No box-shadow — shadow implies elevation, elevation implies layering,
   layering implies visual noise. Used only on modal overlays. */
```

### Button

```
Primary:     bg var(--accent),        text #fff,              hover: var(--accent-hover)
Secondary:   bg transparent,          border var(--border-default),  text var(--text-secondary)
Danger:      bg var(--color-error),   text #fff
Ghost:       bg var(--accent-muted),  text var(--accent)

Height: 30px (small), 32px (default), 36px (large)
Padding: 6px 14px
Font: 13px, weight 500
Border-radius: var(--radius-md)
No shadows. No gradients. Flat.
```

### Input / Search

```
Height: 32px
Padding: 6px 10px
Background: var(--bg-base)   ← "cutout" — recesses into the page
Border: 1px solid var(--border-default)
Border-radius: var(--radius-md)
Font: 13px, var(--font-sans)
Color: var(--text-primary)

Focus:
  border-color: var(--accent)
  box-shadow: 0 0 0 3px var(--accent-muted)   ← focus ring
  outline: none
```

### Scrollbar (WebKit + Firefox)

```css
/* Thin, Nordic-quiet scrollbars */
::-webkit-scrollbar        { width: 6px; height: 6px; }
::-webkit-scrollbar-track  { background: transparent; }
::-webkit-scrollbar-thumb  { background: var(--border-default);
                              border-radius: 3px; }
::-webkit-scrollbar-thumb:hover { background: var(--border-strong); }
scrollbar-width: thin;
scrollbar-color: var(--border-default) transparent;
```

---

## Layout

```
┌─────────────────────────────────────────────────────────────┐
│  ◈ sentinel                    ● live  ·  port 3742        │  48px topbar
├────────┬─────────────────────────────────────────���──────────┤
│        │                                                      │
│   ≡    │  [page content]                                     │  nav: 200px
│        │                                                      │
│  Sessions                                                    │  expanded sidebar
│  Capsules                                                    │
│  Live Feed                                                   │
│                                                              │
│        │                                                      │
└────────┴─────────────────────────────────────────────────────┘
```

**Topbar** (height: 48px, `background: var(--bg-surface)`, `border-bottom: 1px solid var(--border-faint)`):
- Left: `◈ sentinel` wordmark — `font-weight: 600`, `letter-spacing: -0.03em`, `color: var(--text-primary)`
- Right: status dot + "live" label + port number in `--text-muted`

**Sidebar** (width: 200px, `background: var(--bg-surface)`, `border-right: 1px solid var(--border-faint)`):
- Nav items: 32px height, `padding: 0 12px`, `font-size: 13px`, `weight: 500`
- Active: `background: var(--accent-muted)`, `color: var(--accent)`, `border-left: 2px solid var(--accent)`
- Hover: `background: var(--bg-subtle)`, transition 100ms
- Icon: 16×16px SVG, inline before label, `color` inherits

**Main content**: `padding: 24px 32px`, `overflow-y: auto`

---

## Views

### 1 — Sessions List  `/`

```
Sessions                                          ● 2 active

Filter:  [All ▾]  [Any branch ▾]  [Any agent ▾]

  ID              Agent      Branch       Started      Duration    Actions
  ──────────────────────────────────────────────────────────────────────────
  01JX4A2B...   [claude]   main          2m ago       4m 23s      47
  01JW8C3D...   [copilot]  feat/auth     1h ago       1h 12m      234
  01JV1E2F...   [claude]   main          3h ago       22m 11s     89
  01JU9G4H...   [cursor]   fix/typo      1d ago       8m          21

  Showing 4 of 12 sessions  ·  Load more
```

- ID column: truncated ULID, `font-family: var(--font-mono)`, `font-size: 12px`, `color: var(--text-muted)`, full ID on hover via `title` attr
- "2 active" pill: `--dot-live` color, subtle pulsing dot
- Clicking a row navigates to Session Detail
- Empty state: centered icon + "No sessions recorded yet. Run sentinel start to begin."
- Filters are `<select>` elements styled to match the input spec — no custom dropdowns

### 2 — Session Detail  `/sessions/:id`

```
← Sessions

  01JX4A2B3C4D5E6F7G8H9I0J  ·  [claude]  ·  main  ·  started 4m ago  ·  ● ACTIVE

  ┌──────────────┬──────────────┬──────────────┬──────────────┐
  │  47           │  23          │  8            │  0            │
  │  actions      │  mutations   │  commands     │  packages     │
  └──────────────┴──────────────┴──────────────┴──────────────┘

  [Actions]  [Files]  [Commands]                    Risk Overview: LOW

  ───────────────────────────────��────────────────────────────────���
  12:34:01  WriteFile   src/main.go              [LOW]
  12:34:05  Bash        go test ./...             [LOW]
  12:34:12  Edit        internal/app/hook.go      [MED]
  12:34:18  Bash        go build ./cmd/sentinel   [LOW]
```

**Stats row**: 4-column grid. Each stat is `font-size: 26px, weight: 600, color: var(--text-primary)` above a `font-size: 11px, uppercase, color: var(--text-muted)` label.

**Tabs**: `border-bottom: 1px solid var(--border-faint)`. Active tab: `border-bottom: 2px solid var(--accent)`, `color: var(--text-primary)`. Inactive: `color: var(--text-muted)`.

**Actions tab**: table with columns — Time (mono, muted), Tool (primary), Target (mono, secondary), Risk badge. Click row to expand inline detail showing full tool input as a `<pre>` block.

**Files tab**:
```
  + new      src/handler.go          ← color-success
  ~ mod      internal/app/hook.go    +12 -4       ← warning for mod
  - del      tmp/scratch.go          ← color-error
```

**Commands tab**: each command in a `<code>` block with `background: var(--code-bg)`, `color: var(--code-text)`, `border-radius: var(--radius-sm)`, `padding: 8px 12px`.

### 3 — Live Feed  `/live`

```
Live Feed                                      [⏸ Pause]  [✕ Clear]

  ┌───────────────────────────────���─────────────────────────────────���──┐
  │ Listening for events…  ●                                           │
  └────────────────────────────────────────────────────────────────────┘

  12:35:02  action.recorded   [claude]  Bash         go vet ./...
  12:35:00  action.recorded   [claude]  Edit         cmd/sentinel/main.go
  12:34:58  hook.decision     [claude]  WriteFile    allow
  12:34:55  session.started   [claude]  01JX4A2B...  main
```

- New events appear at the **top** (newest first), with a 200ms fade-in + 4px translateY(-4px) → 0 enter animation
- Pause button stops scrolling (events still accumulate in buffer)
- Each row type is color-coded via a left-border accent: `session.*` → `--accent`, `action.*` → `--text-muted`, `hook.decision` with deny → `--color-error`
- Session ID in live feed is a link → Session Detail

### 4 — Capsules  `/capsules`

```
Capsules

  ID              Branch     Agent      Created       Score    Summary
  ─────────────────────────────────────────────��────────────────────────────
  01JX4A2B...   main       [claude]   2h ago        0.87     Implemented webhook handler and...
  01JW8C3D...   feat/api   [copilot]  1d ago        0.73     Added session management API...
  01JV1E2F...   main       [claude]   3d ago        0.61     Fixed bbolt locking race in...
```

Score column: colored by value — ≥0.80 `--color-success`, 0.60–0.79 `--color-warning`, <0.60 `--text-muted`.

### 5 — Capsule Detail  (slide-in panel, not full page)

When a capsule row is clicked, a right-side panel slides in over the table (not a route change):

```
                    ┌──────────────────────────────────────┐
                    │  Capsule  01JX4A2B...         [✕]   │
                    │  ────────────────────────────────    │
                    │  Branch    main                      │
                    │  Agent     claude                    │
                    │  Created   2h ago                    │
                    │  Score     0.87                      │
                    │                                      │
                    │  Similarity                          │
                    │  branch   ████████░░  0.40           │
                    │  project  ██████░░░░  0.25           │
                    │  files    ████░░░░░░  0.17           │
                    │  agent    ██░░░░░░░░  0.08           │
                    │  recency  █░░░░░░░░░  0.04           │
                    │                                      │
                    │  Action Summary                      │
                    │  ─────────────────────────────────   │
                    │  Implemented webhook handler for...  │
                    │  Modified 4 files, ran 2 commands.   │
                    │                                      │
                    │  Files Touched                       │
                    │  internal/infra/server/hooks.go      │
                    │  internal/app/hook_service.go        │
                    │  internal/domain/hook.go             │
                    └──────────────────────────────────────┘
```

Panel: `width: 380px`, slides in from the right with `transform: translateX(100%) → 0` at 200ms ease-out. `background: var(--bg-surface)`, `border-left: 1px solid var(--border-default)`.

Progress bars: `height: 4px`, `background: var(--bg-subtle)`, filled portion `background: var(--accent)`, `border-radius: 2px`.

---

## Technical Architecture

### Stack Decision

| Concern | Choice | Rationale |
|---|---|---|
| JS framework | **None — vanilla ES modules** | Zero CDN dependency. Works offline/air-gapped. Full control. |
| CSS framework | **None — custom CSS tokens** | Nordic precision requires 1:1 mapping of design to code. Utility classes fight Nordic density. |
| State management | **Custom reactive store (~60 lines)** | Simpler than Redux. Sufficient for this data model. |
| Routing | **Hash router (~30 lines)** | No server-side routing needed. `#/sessions/01JX...` is shareable. |
| API client | **fetch wrapper (~50 lines)** | Typed, error-handling, base URL from `window.location` |
| Real-time | **Native `EventSource` API** | SSE endpoint already exists. 2 lines to connect. |
| Bundling | **None** | Browser loads ES modules natively. Go embeds all files as-is. |
| Fonts | **System font stack** | `Inter` is in the CSS stack but falls back to `-apple-system`. No Google Fonts. Works offline. |

### File Structure

```
internal/infra/server/
  ui.go                      ← go:embed + GET / handler  (~30 lines)
  static/
    index.html               ← app shell, nav, mount point  (~60 lines)
    css/
      tokens.css             ← all custom properties  (~100 lines)
      reset.css              ← minimal reset, scrollbar  (~40 lines)
      layout.css             ← topbar, sidebar, content  (~80 lines)
      components.css         ← table, card, button, badge, input  (~200 lines)
      views.css              ← view-specific styles  (~150 lines)
    js/
      store.js               ← reactive state (Observer pattern)  (~60 lines)
      router.js              ← hash-based routing  (~35 lines)
      api.js                 ← fetch wrapper + EventSource  (~70 lines)
      utils.js               ← date formatters, truncate, risk labels  (~60 lines)
      components/
        badge.js             ← AgentBadge, RiskBadge, StatusDot  (~50 lines)
        table.js             ← sortable data table component  (~80 lines)
        panel.js             ← slide-in detail panel  (~60 lines)
        empty.js             ← empty state illustrations  (~30 lines)
      views/
        sessions.js          ← sessions list + filters  (~120 lines)
        session-detail.js    ← stats, tabs, actions/files/cmds  (~180 lines)
        live-feed.js         ← SSE consumer, event list  (~100 lines)
        capsules.js          ← capsules list  (~80 lines)
      app.js                 ← root, nav active state, router mount  (~60 lines)
```

**Total frontend: ~1,500 lines across 16 files. No dependencies. No build step.**

### Go Integration

**`internal/infra/server/ui.go`** (new file, ~30 lines):

```go
package server

import (
    "embed"
    "io/fs"
    "net/http"
)

//go:embed static
var staticFiles embed.FS

// mountUI registers the static file handler on the mux.
// Called once from New() before the server starts.
func (s *Server) mountUI(mux *http.ServeMux) {
    sub, _ := fs.Sub(staticFiles, "static")
    mux.Handle("GET /", http.FileServerFS(sub))
}
```

Add one line to `server.go`'s `New()`: `s.mountUI(mux)`.

**`sentinel ui` CLI command** (new ~20-line command):

```go
// Opens http://localhost:<port> in the default browser.
// Starts daemon if not running (same logic as sentinel start).
sentinel ui [--port 3742] [--no-open]
```

### API Mapping

All data is served by the existing API. No new endpoints required for Phase 1 and 2.

| View | API calls |
|---|---|
| Sessions list | `GET /api/v1/sessions?limit=50` |
| Session detail | `GET /api/v1/sessions/{id}` + `GET /api/v1/sessions/{id}/actions` |
| Live feed | `GET /api/v1/events` (SSE) |
| Capsules list | `GET /api/v1/capsules?limit=50` |
| Capsule detail | `GET /api/v1/capsules/{id}` |
| Status dot | `GET /health` (poll every 10s) |

Phase 3 additions (if needed):
- `GET /api/v1/sessions?branch=&agent=` — filters already supported
- `DELETE /api/v1/sessions/{id}` — for a delete action in UI
- `GET /api/v1/stats` — dashboard summary card (optional)

---

## Implementation Phases

### Phase 1 — Foundation + Sessions List (1–2 days)

Goal: `sentinel ui` opens a browser, shows the sessions list, daemon status is visible.

- [ ] `ui.go` — `go:embed` handler wired into `server.go`
- [ ] `sentinel ui` CLI command (`newUICmd`)
- [ ] `tokens.css` + `reset.css` — full design system
- [ ] `layout.css` — topbar, sidebar, content area
- [ ] `index.html` — shell with nav
- [ ] `router.js` + `store.js` + `api.js`
- [ ] `utils.js` — formatDate, truncateID, riskLabel
- [ ] `components/badge.js` — AgentBadge, RiskBadge
- [ ] `views/sessions.js` — list with filters
- [ ] `components/empty.js` — empty state

**Done = sessions list renders, links to session detail (even if detail is placeholder)**

### Phase 2 — Session Detail + Live Feed (1–2 days)

Goal: full recap view in the browser, live SSE feed working.

- [ ] `components/table.js` — reusable sortable table
- [ ] `views/session-detail.js` — stats row, tabs, actions/files/commands
- [ ] `components/panel.js` — slide-in right panel (reused for capsules)
- [ ] `views/live-feed.js` — EventSource consumer, pause/clear
- [ ] `views.css` — session detail layout, tab styles, live feed

**Done = full session workflow: list → detail → live monitoring**

### Phase 3 — Capsules + Polish (1 day)

Goal: capsule browser, all empty states, error states, loading skeletons.

- [ ] `views/capsules.js` — list + panel detail
- [ ] Progress bars for similarity scores in capsule detail
- [ ] Loading skeleton states (CSS animated placeholder bars)
- [ ] Error boundaries (fetch failure → inline error message, retry button)
- [ ] Keyboard navigation (`j`/`k` for list rows, `Esc` to close panels)
- [ ] `⌘K` / `Ctrl+K` quick search across sessions + capsules (Phase 3 stretch)

**Done = full feature coverage, production-quality polish**

---

## What the CLI Keeps

The web UI does not replace any CLI command. The CLI surface for machine-facing operations is untouched:

```
sentinel start                       ← hook scripts call this
sentinel end                         ← hook scripts call this
sentinel serve                       ← daemon
sentinel stop / restart              ← daemon lifecycle
sentinel capsule find --hook-output  ← parsed by bash as JSON
sentinel export -f json              ← piped to other tools
sentinel commit --apply              ← git integration
sentinel recap / history             ← keep as plain-text fallback (CI/piped)
```

`sentinel ui` is an additive command. It is the human entry point. The machine entry points are untouched.

---

## Design Constraints (Do Not Break)

1. **No external network requests from the frontend.** All JS, CSS, fonts loaded from the embedded binary. Works fully offline and behind corporate firewalls.
2. **No `localStorage` or cookies for auth.** It is a local tool on a trusted port. Adding auth would hurt DX with zero security gain.
3. **`text/plain` and `application/json` responses from the API remain unchanged.** The web UI is purely additive — no existing endpoint responses are modified.
4. **The UI must degrade to a plain "daemon offline" page if the API is unreachable.** `GET /health` failure shows a clear error with a terminal command suggestion.
5. **Never intercept or transform `--hook-output` routes.** Machine-parseable CLI paths must stay deterministic.

---

## Open Questions for Implementation

1. **Font loading**: Ship Inter as a woff2 file embedded in the binary (adds ~80kb), or use system font stack only? Recommendation: system stack first, add Inter as an enhancement in Phase 3.
2. **Dark-only vs theme toggle**: Since this is a developer tool used in terminal contexts, dark-only is the right default. Add `prefers-color-scheme` media query support if requested.
3. **Port conflict warning**: If `sentinel ui` opens the browser and the daemon isn't running, the page should show a clear "daemon offline" state rather than a blank screen.
4. **CORS**: The daemon's `cors` middleware already allows localhost. Confirm it covers the browser's origin headers when the UI is served from the daemon itself (same origin — no CORS needed, but verify).
