# Go beyond your stack — Pathflow (Learning Path Service)

Local learning-path service in **Go** (standard library only). It lets a user record a skill profile, set a goal with explicit target skills, analyze deterministic skill gaps with persistent manual overrides, follow an adaptive learning path with study-note history, and use an on-demand AI Coach with transparent deterministic fallback — all through an embedded web UI plus a JSON API.

## Demo

[![Watch the Pathflow demo on YouTube](https://img.youtube.com/vi/ckGB5la53qY/maxresdefault.jpg)](https://youtu.be/ckGB5la53qY)

*Click the thumbnail above to watch the walkthrough on YouTube.*

## Prerequisites

- **Go ≥ 1.22** (tested with go 1.27.4). No third-party dependencies — `go.mod` has no `require` entries.

## Running

From the repository root:

```bash
go run ./cmd/server
```

By default the service binds to `localhost:8080` (loopback only, no outbound network calls), loads the taxonomy from `skills.json`, and persists state to `data/state.json`.

Flags:

| Flag | Default | Purpose |
|------|---------|---------|
| `-addr` | `localhost:8080` | Bind address |
| `-skills` | `skills.json` | Path to the skill taxonomy JSON |
| `-state` | `data/state.json` | Path to the JSON state file |
| `-agent-config` | `data/agent.json` | Path to the AI agent configuration file |

Open `http://localhost:8080/` for the web UI, or call the JSON API directly (e.g. `GET /api/taxonomy`, `GET /api/profile`, `PUT /api/profile`, `GET /api/gap`, `PUT /api/gap/overrides`, `GET /api/path`, `PUT /api/path/steps/{skillId}`, `POST /api/path/steps/{skillId}/notes`, `POST /api/path/steps/{skillId}/promote`).

## AI Agent Personalization

The agent capability adds on-demand AI guidance with four local provider options (Gemini, Anthropic, OpenAI, Custom OpenAI-compatible) and a deterministic fallback so every flow stays useful without credentials.

### Configuration

`PUT/DELETE /api/agent/config` manage the AI provider config persisted to `data/agent.json` (atomic write, file `0600`, git-ignored). API keys never appear in responses, logs, or HTML.

- Built-in providers (gemini, anthropic, openai): API key + model only.
- Custom: base URL + API key + model. Base URL must be `http`/`https`, with no userinfo, query, or fragment; `<baseUrl>/chat/completions` is used.
- An empty API key on save keeps the existing key for the same provider; otherwise `missing_api_key` (400).
- `GET /api/agent/status` returns safe config (no key), provider metadata (default/richer models), and the current input fingerprint.

Defaults / richer models:
- Gemini: `gemini-4-hydrogen` / `gemini-4-neon`
- Anthropic: `claude-haiku-5-5` / `claude-sonnet-5-5`
- OpenAI: `gpt-6-luna` / `gpt-6.1-terra`
- Custom: no default; model required.

### AI flows (all on-demand, explicit user action)

- `POST /api/agent/plan` — Personalized learning plan (strategy, per-step focus/exercise/mastery check, mini-project, mastery check, next-step guidance).
- `POST /api/agent/suggest-skills` — Goal-to-skill suggestions restricted to the taxonomy, with rationales and accept/dismiss.
- `POST /api/agent/replan` — Adaptive replanning commentary explaining impact and next focus.

Every AI action returns `200` with either `mode:"ai"` or `mode:"fallback"`, plus a secret-free `fallbackReason`. No provider configured, simulated failure, timeout, provider error, or invalid output all fall back to structured deterministic guidance — never a 5xx. A `simulateFailure` request field forces the fallback path without touching saved credentials.

The plan response carries an input fingerprint (profile + goal + path + progress). The UI compares it against `GET /api/agent/status` and marks a plan "outdated" when the fingerprint changes.

### Failure simulation

The "Simulate LLM failure" checkbox forces `simulateFailure:true` on every AI call, exercising the fallback in one click without changing or clearing saved credentials.

### Runtime data

Agent config lives outside the codebase in the git-ignored `data/` directory (default `data/agent.json`):

- It is **never committed, embedded in the binary, or migrated with the repository**. A fresh clone starts with no agent configured.
- `data/` is git-ignored (`git check-ignore data/agent.json` succeeds); only `data/.gitignore` is tracked.
- Written atomically (temp file + `fsync` + `os.Rename`, directory `0700`, file `0600`).
- Missing file ⇒ not configured. Corrupt or unknown-version file ⇒ not configured with a safe log warning; the app still starts.

### Reset

Stop the service and delete `data/agent.json` to clear the AI configuration.

## Demo UI

The embedded web UI is a single-command, zero-build demo that surfaces all five core capabilities through four guided steps in **Pathflow**: a warm-stone sidebar with an always-visible sidebar footer summary, a centered white single-column canvas, hairline cards, and one indigo accent.

1. **Profile & Goal** — current skills, add skill via compact taxonomy rows, goal form, and AI target suggestions.
2. **Gap Analysis** — automatic/effective gap, add to gap, and a removed list with a direct **Restore** button per item.
3. **Learning Path & Progress** — ordered steps with notes, NEXT highlight, pending/context prerequisites, progress bar, and adaptation banner.
4. **AI Coach & Resilience** — expanded AI config card, failure simulation, personalized plan, and adaptive replanning.

A fixed left sidebar rail (horizontal step row on narrow screens) exposes the four steps; the active step is a white card with an accent icon and Material Symbols (`person`, `troubleshoot`, `route`, `auto_awesome`). A sidebar footer summary shows the active goal, `NN% ready` (mono accent), readiness bar, gap count, path progress (`X / Y` and `%`), and AI status/mode, and updates after profile, gap, path, config, or AI changes. Main content stays centered at ~768px (`max-w-3xl`) with 40–48px padding — a single white column, never a two-column taxonomy/profile split. The summary enhancement is driven by the pinned `@jsweb/ui@1.3.4` CDN script; all capability panels remain vanilla HTML/CSS/JS and start and work independently of it.

The UI is a warm light theme with semantic badges, a button hierarchy (primary/secondary/destructive/ghost), hover/press/focus states, restrained motion, reduced motion support, and responsive layout. Keyboard-only operation is supported (steps via Arrow/Home/End, visible focus ring), and busy/success/error feedback is shown via toasts.

No API key is stored in HTML/JS, echoed in responses, or written to logs; agent config lives only in the git-ignored `data/` directory.

### Runtime third-party assets

The UI loads third-party runtime assets from CDNs; nothing is vendored or embedded and there is no build step:

- `@jsweb/ui@1.3.4` (`unpkg.com`) — enhances the sidebar summary; pinned with `integrity` and `crossorigin="anonymous"`.
- Google Fonts (`fonts.googleapis.com`) — `Wix Madefor Display`, `Instrument Sans`, `Red Hat Mono` (`preconnect`, `display=swap`).
- Material Symbols Outlined — step icons (`person`, `troubleshoot`, `route`, `auto_awesome`, `progress_activity`).

## Tie-Breaker Extensions

Four surfaces that close the learner loop; all are client-side except the promotion rule, which is enforced and tested in Go.

1. **Export the study plan as Markdown** — the Learning Path panel has `Download .md` and `Copy Markdown`. The document is built in the browser from the already-loaded profile, gap, path, and (when generated this session) the AI plan, so nothing new is persisted and there is no second source of truth. It contains the goal and goal type, a readiness/progress/gap summary, current skills with level and years, the phased path with `- [x]`/`- [ ]` checkboxes and saved study notes, and — when an AI plan exists — the active mode (`AI-Enhanced` / `Deterministic Fallback`), fallback reason, strategy, per-step guidance, mini-project, mastery check, and next step. Both actions disable with a hint when there is no goal or no path.
2. **Promote a completed skill to the profile** — completed path steps show `Promote` while the skill is absent or `Beginner`. `POST /api/path/steps/{skillId}/promote` adds it at `Intermediate` or upgrades `Beginner → Intermediate` (preserving years and note), drops the id from the gap overrides, persists, and returns a consistent `{profile, gap, path}` snapshot that the UI applies before refreshing readiness, gap, matrix, tree, path, and sidebar. Coded guards: `goal_required`, `already_promoted`, `step_not_found`, `step_not_completed`. A covered Intermediate/Advanced skill can never be an effective-gap step, so `already_promoted` is evaluated before the step guards.
3. **Skill dependency tree** — Gap Analysis renders goal targets, manual gap skills, removed skills, and every taxonomy ancestor as a forest (`role="tree"`) with per-node status: Completed in path, Matched, Partial, Missing, Removed from gap. It is derived from the loaded taxonomy, gap, profile, and path; no new endpoint.
4. **Sidebar icons** — `person`, `troubleshoot`, `route`, and `auto_awesome` replace the numeric prefixes (`01`–`04` in the former design), neutral when inactive and indigo when active; keyboard navigation, focus, and accessible names are unchanged.

Export filename: `pathflow-study-plan-<slug>.md`, where the slug comes from the goal description (ASCII-safe, fallback `study-plan`). Exports never include an API key, base URL, or any other secret — only the safe mode and fallback reason already returned by the API.

## Global activity indicator

A calm, global activity pill appears in the bottom-right corner (`bottom: 20px`, `right: 20px`, `z-index: 90`) whenever any API or AI request is in flight, and hides when the last request settles — success or failure. It is driven by a single pending-request counter incremented at the `fetchJSON` entry point and released in a `finally`, so overlapping requests (for example a profile save that cascades into gap and path refreshes) keep the pill visible until everything settles.

The label follows the active panel and uses one of four exact strings:

- Profile & Goal → `Syncing profile and goal...`
- Gap Analysis → `Analyzing skill gaps...`
- Learning Path → `Updating learning path...`
- AI Coach → `Waiting for AI Coach...`

The pill is non-blocking (`pointer-events: none` at all times, no backdrop, never in the tab order) and never overlaps the toasts, which live in a reserved lane at `bottom: 72px`. It respects `prefers-reduced-motion` (instant show/hide, static icon). It is announced politely (`role="status"`, `aria-live="polite"`) only while active. There is no API change, no new dependency, and no build step.

## Learning Path & Progress

Once a goal is set, `GET /api/path` derives an ordered learning path from the effective gap: one step per missing skill, ordered by depth ascending (ancestors before descendants, then name, then ID) with each step's taxonomy path, role (`target`, `prerequisite`, `manual`), study focus (`foundation`/`build`), pending, context, and owned prerequisites, and the next step to work on.

`PUT /api/path/steps/{skillId}` marks a step complete/incomplete with an optional trimmed note (<= 280 runes). Progress is persisted per skill in the state file, survives path recalculations, and is restored when a skill returns to the path. Out-of-order completion is allowed; a step with pending prerequisites shows a non-blocking warning but is not blocked. The next step is the first incomplete step whose prerequisites are satisfied (owned, completed, or explicitly removed from the gap — a removed ancestor is waived).

States: `no_goal`, `empty_gap`, `in_progress`, `complete`. Progress percentage is `floor(completed * 100 / total)` (0 when there are no active steps).

## Tests and quality gates

```bash
gofmt -l .          # must print nothing
go vet ./...
go test ./...
go test -race ./...
```

## Runtime data model

State lives outside the codebase in the git-ignored `data/` directory (default `data/state.json`), which stands in for an external managed database:

- It is **never committed, embedded in the binary, or migrated with the repository**. A fresh clone starts with an empty store.
- `data/` is git-ignored (`git check-ignore data/state.json` succeeds); only `data/.gitignore` is tracked.
- The file is schema-versioned (`{"version":2,"profile":{...}}`, an internal migration marker; `data/` itself is not Git-versioned). A legacy `version:1` state file loads with empty progress and is migrated on the next save. Written atomically (temp file + `fsync` + `os.Rename`, directory `0700`, file `0600`).
- `profile.progress` maps skill id to `{completed, note}` and is always present (never null). Entries survive path recalculations and restarts.
- Missing file ⇒ empty profile. Corrupt or unknown-schema state ⇒ startup fails with an actionable message instead of silently wiping data.

### Reset

Stop the service and delete `data/state.json` (or the whole `data/` directory). The next start begins with an empty profile.

## Decisions

Architectural and engineering decisions (`D1`–`D19`) are logged in `.worklog/README.md` and linked to git history via `Decision: D<N>` commit trailers.
