# Work log

Record of the key architectural and engineering decisions that shaped this solution, linked to git history via `Decision: D<N>` commit trailers.

## About your build

| | |
|---|---|
| Stack you built in | Go (standard library first) |
| Interface (API, CLI, UI, other) | Local Web UI + HTTP JSON API (served by Go via `embed.FS`) |
| Coding agent(s) and model(s) | Antigravity CLI (Gemini); OpenCode (DeepSeek V4.1 Flash 1017, NVIDIA NemoTron 3.5 Super VL) |
| LLM used in the agent feature | User-selected (Gemini, Anthropic, OpenAI, or any OpenAI-compatible endpoint) from git-ignored `data/agent.json`; deterministic local fallback when unset or failing |
| Extensions built, if any | Markdown export of the study plan, promote a completed step to the profile, visual skill dependency tree |
| Starter files | Imported from the hackathon starter repo alongside AGENTS.md and data/.gitignore for local-only runtime config |

## Decisions

### D1. Standard-library-first Go architecture and explicit agent guardrails

- **When:** day 1
- **Area:** architecture, agent setup
- **Context:** Coming from a JavaScript/TypeScript/Node.js background, Go is an unfamiliar (*Medium* distance) stack. Without explicit guardrails, coding agents risk introducing Node-style abstractions or unnecessary third-party frameworks.
- **Options considered:** Start ad-hoc with a third-party Go web framework (e.g., Gin/Fiber); or define idiomatic Go guidelines upfront in `AGENTS.md` (cohesive `internal/` packages, stdlib-first, mandatory `gofmt`/`go vet`/`go test`, strict secret isolation in `data/`).
- **Choice:** Standard-library-first idiomatic Go layout documented in `AGENTS.md`, including home-stack context so agents explicitly explain Go idioms and trade-offs.
- **Why:** Keeps the codebase idiomatic, minimal, and easy for reviewers to inspect and run. Trade-off: slightly more explicit HTTP plumbing compared to a full web framework.
- **Agent's role:** Drafted and refined `AGENTS.md` together; I explicitly added my home stack (JS/TS/Node.js and frontend frameworks) so agents can bridge unfamiliar Go concepts accurately.
- **Commits:** `624ac6a` (linked via `Decision: D1` trailer).

### D2. Serve the web UI directly from Go using `embed.FS` (zero build step)

- **When:** day 1
- **Area:** interface, architecture
- **Context:** Needed an interface that clearly demonstrates all five core capabilities on screen while keeping the project unmistakably Go-centric and effortless to run locally.
- **Options considered:** (1) Separate SPA built with a familiar frontend framework (Vue/React/Astro) requiring a Node.js build pipeline; (2) Server-rendered Go `html/template`; (3) Go HTTP JSON API + lightweight static HTML/CSS/JS UI embedded into the Go binary via `//go:embed` with zero build step.
- **Choice:** Go backend serving both the JSON API and an embedded static web UI via `//go:embed`, requiring only Go to build and run.
- **Why:** Enables single-command local startup (`go run`), avoids requiring a second toolchain (Node/npm) for reviewers, and keeps all domain logic in Go. Trade-off: less out-of-the-box component tooling than a full SPA framework.
- **Agent's role:** Asked the agent to compare embedding a static UI in Go versus using my familiar frontend frameworks and to check hackathon rules on reusing public libraries. Agreed on the zero-build `embed.FS` approach.
- **Commits:** `624ac6a` (linked via `Decision: D2` trailer).

### D3. Adopt public engineering workflow skills (`alexbruno/dev-skills`)

- **When:** day 1
- **Area:** agent setup, workflow
- **Context:** Working in an unfamiliar stack (Go) under a short hackathon window requires disciplined planning, onboarding, incremental vertical slices, and verification without ad-hoc prompting.
- **Options considered:** (1) Rely solely on `AGENTS.md` and ad-hoc prompts; (2) Install reusable public engineering skills (`alexbruno/dev-skills`) into `.agents/skills/` (tracked with `skills-lock.json`) to standardize workflows such as `unfamiliar-stack-onboarding`, `environment-preflight`, `incremental-implementation`, `verification-and-testing`, and `code-review`.
- **Choice:** Installed the public `alexbruno/dev-skills` suite into `.agents/skills/` and committed it alongside `skills-lock.json`.
- **Why:** Brings repeatable structure to unfamiliar-stack onboarding, vertical slicing, debugging, and verification while keeping the full agent setup transparent in the repository. Trade-off: adds agent configuration files to the repo, so we selectively apply only the skills relevant to each step.
- **Agent's role:** Verified the installed skills against hackathon rules and privacy/hygiene checks (no secrets, emails, or local paths) before committing.
- **Commits:** Linked via `Decision: D3` trailer.

### D4. Runtime state as an external-database simulation: unversioned `data/`, atomic JSON with a schema version

- **When:** day 1
- **Area:** architecture, persistence
- **Context:** The profile and gap overrides must survive page reloads and service restarts. The project author decided that `data/` simulates an external managed database: it is runtime data, fully decoupled from the code, **not versioned in Git**, and it must not travel with the repository when the project is cloned or moved.
- **Options considered:** (1) In-memory only (fails the persistence requirement); (2) SQLite (adds a dependency/CGO or driver and schema management); (3) A JSON file under the already git-ignored `data/`, written via temp file + `os.Rename`, behind a consumer-side `Store` interface.
- **Choice:** Runtime data at `data/state.json` (overridable by flag), kept **outside version control** via `data/.gitignore`, with an internal schema marker `{"version":1,...}` so future format migrations are possible. Atomic replace, directory `0700`, file `0600`; missing file starts empty, corrupt/unknown-schema state fails startup with an actionable error instead of wiping data. The directory is never committed, embedded, or copied as part of the code deliverable, and the `Store` interface keeps the adapter replaceable by a real database.
- **Why:** Standard-library only, zero setup, human-readable runtime state for debugging, and trivial reset by deleting one file, while preserving the "external database" mental model: a fresh clone or a moved repository starts with an empty store. Trade-off: one in-process owner, full-file rewrites, and no concurrent multi-user access — acceptable and explicitly out of scope for this local single-user service.
- **Agent's role:** The Architect drafted the options and trade-offs; **the project author decided** to treat `data/` as an external, unversioned database and to keep the JSON schema version only as an internal migration marker.
- **Commits:** `225685a` (first implementing code, carries `Decision: D4`); `7bc697d` (worklog entry committed after the code because history must not be rewritten).

### D5. Gap analysis as a pure domain function with persistent manual overrides

- **When:** day 1
- **Area:** domain, architecture
- **Context:** The product decisions require a deterministic, testable gap rule and a way for users to add/remove gap items that survives recalculations — without materializing a gap list that can drift from the profile.
- **Options considered:** (1) Build the gap in the HTTP handlers/UI; (2) Store a materialized gap list; (3) Keep the taxonomy and profile as the only sources of truth and compute the gap as a pure function, persisting only the user's override *intent* (`added`/`removed`).
- **Choice:** Pure `AutomaticGap`/`EffectiveGap` in `internal/domain`: automatic = targets ∪ all ancestors − profile; effective = ((automatic ∪ added) − removed) − profile. Overrides are normalized sets (removal wins conflicts), targeting a skill clears its prior removal, and every list is ordered depth asc → name asc → ID asc.
- **Why:** One source of truth, recomputed on every read, so profile/goal edits cannot leave stale gap data; the rule is directly unit-testable and feeds the learning path builder. Trade-off: recomputation per request — negligible for a 100-node taxonomy.
- **Agent's role:** The Architect turned the product decisions on goal targets, gap formula, and override persistence into the normative algorithm and edge cases.
- **Commits:** `225685a` (domain gap implementation — no `Decision: D5` trailer, documented deviation); `f60336c` (HTTP/UI gap endpoints, carries `Decision: D5`); D5 fix commits `10ef21e`, `ede885d`, `e6fb32d` carry `Decision: D5`; `7bc697d` (worklog entry committed after the code because history must not be rewritten).

### D6. State schema v2 with skill-keyed progress history

- **When:** day 2
- **Area:** architecture, persistence
- **Context:** Progress tracking needs per-step completion and notes that survive path recalculations. A skill can leave the active path (profile/goal/gap change) and later return; its completion must be restored. The initial state schema was v1 with no progress field.
- **Options considered:** (1) Store progress only for active steps (lost on path change); (2) add a skill-keyed progress map and migrate the state envelope from v1 to v2; (3) a separate progress file.
- **Choice:** `profile.progress` as `map[skillID]{completed, note}` in the same state file; envelope v2; loading v1 migrates with empty progress; saving always writes v2; entries are preserved across path recomputation and only removed on an explicit clear.
- **Why:** Preserves completion and notes across adaptation and restart, keeps one runtime data file, and stays backward-compatible with v1 state. Trade-off: harmless stale entries for skills that never return.
- **Agent's role:** Architect defined the v1→v2 migration and progress contract; implementation stays with the Developer.
- **Commits:** `2d236b8` (first implementing code, carries `Decision: D6`); `005b9c6` (worklog entry committed after the code because history must not be rewritten).

### D7. Learning path as a pure function of gap + taxonomy + progress

- **When:** day 2
- **Area:** domain, architecture
- **Context:** The path and "what comes next" must adapt deterministically when profile, goal, or gap changes, without a materialized path drifting from the effective gap. Prerequisite satisfaction and out-of-order completion need one rule.
- **Options considered:** (1) Persist materialized path steps; (2) derive the path on every read from the effective gap, taxonomy, and progress; (3) hybrid.
- **Choice:** Pure `BuildPath` in `internal/domain`: one step per effective-gap skill; order by depth asc, name asc, ID asc (topological for the taxonomy forest); role target > manual > prerequisite; next step = first incomplete step with all ancestors owned, completed, or explicitly removed; out-of-path context is defined in D8; progress counts active steps only; the adaptation summary is a UI diff of the previous vs new path.
- **Why:** One source of truth, deterministic and unit-testable, with no path drift. Trade-off: recompute per request and a small UI-side diff. Waiving explicitly removed ancestors was confirmed on 2026-12-07; out-of-path context is recorded in D8.
- **Agent's role:** Architect translated the learning-path requirements into the normative algorithm; implementation stays with the Developer.
- **Commits:** `d278f12` (first implementing code, carries `Decision: D7`); `005b9c6` (worklog entry committed after the code because history must not be rewritten).

### D8. Out-of-path ancestors are non-blocking context

- **When:** day 2 (review round 1)
- **Area:** domain, product behavior
- **Context:** Automatic gap analysis adds only target ancestors to the effective gap. A manually added skill can therefore have ancestors outside the active path (e.g. manual `Next.js` while `JavaScript`/`Node.js` are not in the gap). Treating those ancestors as blocking left the path with `nextStepId:null` and unactionable pending prerequisites.
- **Options considered:** (1) Treat out-of-path ancestors as non-blocking context; (2) keep strict blocking and add a UI action to add them to the gap; (3) auto-include ancestors in the path.
- **Choice:** Option 1, confirmed by the Product Owner: `pendingPrerequisites` contains only active incomplete ancestors; missing out-of-path ancestors are exposed as `contextPrerequisites` (non-blocking); `nextStepID` treats an ancestor that is not an active step as satisfied.
- **Why:** Keeps the 1:1 gap-to-step contract, avoids a dead end, and preserves the user's explicit manual choice, while target ancestors remain strict. Trade-off: a manual step can be recommended without its out-of-path prerequisites.
- **Agent's role:** Architect surfaced the edge and options; the project author/PO chose option 1.
- **Commits:** `d16d055` (first implementing code, carries `Decision: D8`); `24f2f98` (worklog entry committed after the code because history must not be rewritten).

### D9. Local multi-provider agent configuration behind a provider interface

- **When:** day 2
- **Area:** architecture, agent, security
- **Context:** The AI agent feature must support Gemini, Anthropic, OpenAI, and Custom (OpenAI-compatible) with on-demand calls, while keeping keys local and never echoing them. Built-in providers need only an API key and model; Custom additionally needs a Base URL. The app must stay usable with no provider configured.
- **Options considered:** (1) call provider APIs directly from HTTP handlers; (2) force every provider through one OpenAI-compatible adapter; (3) a small `Provider` interface with four adapters, a local config store, and a factory.
- **Choice:** `internal/agent` with a `Provider` interface and four adapters (Gemini, Anthropic, OpenAI, Custom OpenAI-compatible); config in `data/agent.json` (version 1, atomic write, `0600`), missing/corrupt config treated as “not configured”; a blank API key on save keeps the existing key for the same provider; status exposes only provider/model/baseUrl and provider metadata (labels, default/richer models), never the key.
- **Why:** Standard-library only, testable with `httptest`, isolates provider wire formats, and keeps secrets out of the core state/logs/UI. Trade-off: four small adapters instead of one generic client.
- **Agent's role:** Architect defined the provider/config contract; implementation stays with the Developer.
- **Commits:** `691bc53` (first implementing commit carries `Decision: D9`); `4e9d26f` (worklog entry committed after the code because history must not be rewritten).

### D10. On-demand AI with deterministic fallback, explicit mode/reason/retry, and failure simulation

- **When:** day 2
- **Area:** agent, resilience, UX
- **Context:** LLM calls can be unconfigured, fail, time out, or return invalid output; the hackathon scores graceful degradation. AI guidance also becomes stale when the profile/goal/path changes.
- **Options considered:** (1) return a 5xx on AI failure; (2) silently substitute deterministic text; (3) return deterministic guidance explicitly labeled with mode, reason, and a retry action, plus a failure-simulation toggle.
- **Choice:** Every AI action is on-demand and always returns 200 with either `mode:"ai"` or `mode:"fallback"`; no config, simulated failure, timeout, provider error, or invalid output produces deterministic taxonomy/profile/path guidance with a secret-free `fallbackReason`; `simulateFailure` bypasses the provider without touching credentials; the plan response carries an input fingerprint (profile + goal + path + progress) and `GET /api/agent/status` exposes the current fingerprint so the UI can mark stale plans as outdated.
- **Why:** The user is never blocked, degradation is visible and demoable in one click, and stale AI guidance is explicit. Trade-off: fallback guidance is less personalized than a live LLM.
- **Agent's role:** Architect defined the fallback/mode/fingerprint contract; the Product Owner confirmed the three flows and the failure simulator.
- **Commits:** `61965a1` (first implementing commit carries `Decision: D10`); `66c0fdc` (follow-up Snapshot commit carries `Decision: D10`); `4e9d26f` (worklog entry committed after the code because history must not be rewritten).

### D11. Adopt `@jsweb/ui` via pinned CDN as the intended UI microframework

- **When:** day 2 · **Corrected:** 2026-12-09
- **Area:** UI, tooling, architecture
- **Context:** The web UI needs demo-grade polish. The project author installed `emilkowalski/skills` and the `jsweb-ui` (`@jsweb/ui`) skill and chose the pinned CDN path, intending `@jsweb/ui` to be the UI layer for the whole application. The demo already depends on online inference APIs, so offline UI operation is **not** a requirement. D2 still requires an embedded static UI and single-command Go startup; no Node build pipeline.
- **Options considered:** (1) vendor a runtime and rewrite the UI; (2) use a pinned CDN script; (3) keep the UI vanilla-only and use `@jsweb/ui` only as a reference.
- **Choice:** Apply the design-engineering principles from `emilkowalski/skills` (restrained motion, press/hover/focus, reduced motion, layout stability). Load `https://unpkg.com/@jsweb/ui@1.3.4/index.umd.js` with `async` and initialize the sidebar summary `createScope`/reactive state via its `onload` hook (`window.__initSummary`) so `app.js` and the capability panels are never blocked by the CDN. The capability panels were built vanilla as an implementation shortcut, **not** as an author decision; using `@jsweb/ui` across the panels is tracked in B9 (`workflow/frontend-architecture/`).
- **Why:** Honors the author's CDN/microframework choice and keeps the zero-build constraint. Trade-off: the summary depends on the CDN; the vanilla panels are an implementation gap to close, not a product scope decision.
- **Agent's role:** Architect evaluated the references and integration boundary; implementation stays with the Developer. Correction: the earlier "summary-only" wording was an unconfirmed assumption, not the author's decision.
- **Commits:** `2c74890` (first UI shell commit carries `Decision: D11`); `fd18dbc` (follow-up that switched the CDN to `async` + `onload`/`__initSummary` so app startup is not blocked by the CDN).

### D12. Adopt the Quiet workspace design concept for the demo UI

- **When:** day 2 (design revision)
- **Area:** UI, design system
- **Context:** The first UI polish pass was functionally correct but visually read as a 2000s admin page: a giant card with a raw bulleted taxonomy list, tiny generic buttons, and unused width. The project author rejected it and asked for a modern concept using the installed design skills.
- **Options considered:** (1) keep the existing tabs/cards and only restyle colors; (2) Quiet workspace (Linear/Notion-like left step rail, sticky summary, compact rows, two-column canvas); (3) Editorial (large serif hero, floating cards); (4) Canvas (data-dashboard with metric cards and table).
- **Choice:** Quiet workspace, chosen by the project author from an isolated prototype picker. Left step rail, sticky summary metrics, warm neutral canvas, one indigo accent, compact taxonomy rows, two-column content, clear type hierarchy, restrained motion. `DESIGN.md` records the rules and anti-patterns.
- **Why:** It reads as a real product rather than a form, uses the screen width, keeps the five capabilities central, and is less risky than the more expressive Editorial direction. Trade-off: less visually dramatic than Editorial.
- **Agent's role:** Architect used the `prototype`, `emil-design-eng`, `apple-design`, and `learn-taste` references; the project author chose Quiet.
- **Commits:** `aa9b8e4` (first redesign commit carries `Decision: D12`); `fed1bac` (summary-strip DOM rendering fix); `49e81f8` (progress-bar guard and instrumentation cleanup); `8ff51d3` (review fixes: pathPanel, real `@jsweb/ui` directives, `.hidden`, profile rows); `abefd8b` (review fixes: wire top Save profile, per-step canvas titles, empty tag, quiet plan list).
- **Looking back:** The Quiet direction resolved the visual rejection and the five capabilities stay central. Process note: the follow-up fix commits `8ff51d3`/`abefd8b` implement D12 but were committed without the `Decision: D12` trailer; history is preserved forward-only and future D12 work carries it. The summary strip is now genuinely driven by `@jsweb/ui` directives (no direct DOM fallback), matching D11.

### D13. Adopt the Pathflow visual direction (Stitch refinement)

- **When:** day 2 (second design revision)
- **Area:** UI, design system, fonts, summary placement
- **Context:** The Quiet workspace fixed the 2000s look but still read as a clean admin tool. The project author used Stitch to create **Pathflow**, a Todoist-inspired refinement: warm-stone sidebar, white centered column, hairline cards, three font roles, status pills, and an always-visible sidebar summary.
- **Options considered:** (1) keep Quiet; (2) Pathflow with Google Fonts CDN, deterministic heuristics, and the summary in the sidebar footer; (3) Pathflow with self-hosted fonts; (4) a dark-mode variant (out of scope).
- **Choice:** Pathflow. Google Fonts + Material Symbols via CDN; heuristics for readiness/effort/phases/hours labeled “estimated”; summary moved from the top strip to the sidebar footer (goal, gap, readiness, path, AI). Light theme only; no fake persona.
- **Why:** warmer and more modern/professional, a calmer single reading column, clearer hierarchy and states, while keeping the five capabilities and the zero-build vanilla UI. Trade-offs: network dependency for fonts/icons; some metrics are deterministic estimates rather than stored data; the narrower column uses less width.
- **Agent's role:** the project author created the Stitch design and assets; the Architect mapped it to the app and updated `DESIGN.md`.
- **Commits:** `60d38e5` (first Pathflow commit carries `Decision: D13`); `d9e229e` (review fixes); `ec07387` (design fidelity, interactions, responsive); `a5f69db` (Analyze Skill Gaps saves and opens the gap).
- **Looking back:** Pathflow is implemented with the 288px sidebar summary, real `@jsweb/ui` directives (no fallback), matched/partial/missing heuristics, a one-card profile with the add-skill combobox, a separate gap metric card, phased path, and a two-column AI Coach. The estimates are deterministic and labeled “estimated”. Process note: `0bb8260` and `d9e229e` have misleading subjects (D12/Quiet) but implement D13; history is preserved forward-only and future D13 work uses accurate subjects.

### D14. Timestamped per-step study notes timeline (interaction & data design)

- **When:** day 2 (UI follow-up)
- **Area:** UX, interaction design, domain, API
- **Context:** A single editable note per step overwrites prior takeaways and conflates saving a note with completing a step. Learners benefit from a personal chronological study log per skill.
- **Choice:** Replace the single-note editor with an append-only timeline: `Add study note` / `Study notes (N)` opens a persistent panel with a new-note input, two explicit actions (`Save note` and `Mark complete`/`Mark incomplete`), and a newest-first timeline below. In Go, add `StepNote{Text, CreatedAt}` (RFC3339 UTC captured server-side) and `Notes []StepNote` to `StepProgress`/`PathStep`, expose `POST /api/path/steps/{skillId}/notes`, preserve `Notes` across completion toggles, and synthesize legacy single `Note` entries into the timeline while keeping `state.json` v2 backward-compatible.
- **Why:** Decouples note-taking from completion, preserves study history across restarts and path adaptations, uses stdlib only, and requires zero breaking schema migration.
- **Agent's role:** The project author designed the interaction and timeline behavior; the Architect specified the additive v2 model/API and delegated implementation to Developer subagents.

### D15. Beginner target skills enter the effective gap and learning path

- **When:** day 2 (domain follow-up)
- **Area:** domain, gap, learning path
- **Context:** A skill owned at `Beginner` and explicitly selected as a goal target appeared as `Partial` in Gap Analysis but was excluded from `gap.effective` and the Learning Path.
- **Choice:** In `internal/service`, exclude a `Beginner` profile skill from the "already covered" set when it is explicitly listed in `goal.TargetSkills`, so it enters the automatic/effective gap, effort estimate, AI plan, and Learning Path (while non-target `Beginner` ancestors remain `OwnedPrerequisites`).
- **Why:** Aligns Gap Analysis (`Partial`) with Learning Path and supports intentional upskilling without breaking existing prerequisite rules.

### D16. Study-plan Markdown export is built in the browser, not persisted
- **When:** day 3 · **Area:** UI, export
- **Context & choice:** The AI plan is session-only (D10) and the study plan is already fully described by `profile` + `gap` + `path`, so `app.js` builds the Markdown from in-memory state (`lastAIPlan` for the AI section), downloads it via a Blob and copies it via the Clipboard API with a hidden-textarea `execCommand` fallback. No endpoint, no stored copy. One source of truth and no second persistence layer; trade-off is that the Markdown layout lives in JS and must be verified in the browser rather than by a Go test.
- **Commits:** this change (`Decision: D16`).

### D17. Skill promotion is a service-layer operation, not a client profile rewrite
- **When:** day 3 · **Area:** service, HTTP, product behavior
- **Context & choice:** Promoting a completed step touches profile invariants (only active completed steps, never downgrade or duplicate, an owned skill cannot stay in the gap overrides, persisted atomically). `POST /api/path/steps/{skillId}/promote` in `internal/service` enforces them under one lock and returns a consistent `{profile, gap, path}` snapshot that the UI applies verbatim. Keeps the rule testable in Go and race-free instead of rebuilding the profile in the browser; the guards are `goal_required` → `already_promoted` → `step_not_found` → `step_not_completed`, with `already_promoted` first because a covered Intermediate/Advanced skill is never an effective-gap step.
- **Commits:** this change (`Decision: D17`).

### D18. Dependency tree is a client-derived view with a fixed status precedence
- **When:** day 3 · **Area:** UI, gap analysis
- **Context & choice:** The taxonomy, goal targets, overrides, profile, and path are already loaded, so Gap Analysis renders a nested `role="tree"` forest seeded from targets ∪ manual additions ∪ removed skills plus every taxonomy ancestor, with precedence Completed in path → Matched → Partial → Removed from gap → Missing. No new endpoint; removed precedes missing so a waiver stays visible.
- **Why:** Ships the prerequisite hierarchy without duplicating gap rules server-side; the status function mirrors the matrix heuristics and is display-only.
- **Commits:** this change (`Decision: D18`).

### D19. Global activity indicator
- **When:** day 3 · **Area:** UI, client-side
- **Choice & why:** One pending-request counter, one DOM pill, one CSS block, and two hooks (`fetchJSON` entry + `finally`, `switchStep` end). The toast lane moves to `bottom: 72px` so the pill and toasts never overlap without JS layout coordination; `prefers-reduced-motion` disables the fade and spinner. No API, `go.mod`, or dependency change.
- **Commits:** this change (`Decision: D19`).
