# Work log

Record of the key architectural and engineering decisions that shaped this solution, linked to git history via `Decision: D<N>` commit trailers.

## About your build

| | |
|---|---|
| Stack you built in | Go (standard library first) |
| Interface (API, CLI, UI, other) | Local Web UI + HTTP JSON API (served by Go via `embed.FS`) |
| Coding agent(s) and model(s) | Antigravity CLI (Gemini) |
| LLM used in the agent feature | TBD (configurable via git-ignored `data/`, with deterministic local fallback) |
| Extensions built, if any | TBD |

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
- **Looking back:** TBD.

### D2. Serve the web UI directly from Go using `embed.FS` (zero build step)

- **When:** day 1
- **Area:** interface, architecture
- **Context:** Needed an interface that clearly demonstrates all five core capabilities on screen while keeping the project unmistakably Go-centric and effortless to run locally.
- **Options considered:** (1) Separate SPA built with a familiar frontend framework (Vue/React/Astro) requiring a Node.js build pipeline; (2) Server-rendered Go `html/template`; (3) Go HTTP JSON API + lightweight static HTML/CSS/JS UI embedded into the Go binary via `//go:embed` with zero build step.
- **Choice:** Go backend serving both the JSON API and an embedded static web UI via `//go:embed`, requiring only Go to build and run.
- **Why:** Enables single-command local startup (`go run`), avoids requiring a second toolchain (Node/npm) for reviewers, and keeps all domain logic in Go. Trade-off: less out-of-the-box component tooling than a full SPA framework.
- **Agent's role:** Asked the agent to compare embedding a static UI in Go versus using my familiar frontend frameworks and to check hackathon rules on reusing public libraries. Agreed on the zero-build `embed.FS` approach.
- **Commits:** `624ac6a` (linked via `Decision: D2` trailer).
- **Looking back:** TBD.

### D3. Adopt public engineering workflow skills (`alexbruno/dev-skills`)

- **When:** day 1
- **Area:** agent setup, workflow
- **Context:** Working in an unfamiliar stack (Go) under a short hackathon window requires disciplined planning, onboarding, incremental vertical slices, and verification without ad-hoc prompting.
- **Options considered:** (1) Rely solely on `AGENTS.md` and ad-hoc prompts; (2) Install reusable public engineering skills (`alexbruno/dev-skills`) into `.agents/skills/` (tracked with `skills-lock.json`) to standardize workflows such as `unfamiliar-stack-onboarding`, `environment-preflight`, `incremental-implementation`, `verification-and-testing`, and `code-review`.
- **Choice:** Installed the public `alexbruno/dev-skills` suite into `.agents/skills/` and committed it alongside `skills-lock.json`.
- **Why:** Brings repeatable structure to unfamiliar-stack onboarding, vertical slicing, debugging, and verification while keeping the full agent setup transparent in the repository. Trade-off: adds agent configuration files to the repo, so we selectively apply only the skills relevant to each step.
- **Agent's role:** Verified the installed skills against hackathon rules and privacy/hygiene checks (no secrets, emails, or local paths) before committing.
- **Commits:** Linked via `Decision: D3` trailer.
- **Looking back:** TBD.

### D4. Runtime state as an external-database simulation: unversioned `data/`, atomic JSON with a schema version

- **When:** day 1 (B1)
- **Area:** architecture, persistence
- **Context:** B1 requires the profile and gap overrides to survive page reloads and service restarts. The project author decided that `data/` simulates an external managed database: it is runtime data, fully decoupled from the code, **not versioned in Git**, and it must not travel with the repository when the project is cloned or moved.
- **Options considered:** (1) In-memory only (fails the persistence requirement); (2) SQLite (adds a dependency/CGO or driver and schema management); (3) A JSON file under the already git-ignored `data/`, written via temp file + `os.Rename`, behind a consumer-side `Store` interface.
- **Choice:** Runtime data at `data/state.json` (overridable by flag), kept **outside version control** via `data/.gitignore`, with an internal schema marker `{"version":1,...}` so future format migrations are possible. Atomic replace, directory `0700`, file `0600`; missing file starts empty, corrupt/unknown-schema state fails startup with an actionable error instead of wiping data. The directory is never committed, embedded, or copied as part of the code deliverable, and the `Store` interface keeps the adapter replaceable by a real database.
- **Why:** Standard-library only, zero setup, human-readable runtime state for debugging, and trivial reset by deleting one file, while preserving the "external database" mental model: a fresh clone or a moved repository starts with an empty store. Trade-off: one in-process owner, full-file rewrites, and no concurrent multi-user access — acceptable and explicitly out of scope for B1.
- **Agent's role:** The Architect drafted the options and trade-offs; **the project author decided** to treat `data/` as an external, unversioned database and to keep the JSON schema version only as an internal migration marker.
- **Commits:** `225685a` (first implementing code, carries `Decision: D4`);
  `7bc697d` (worklog entry committed after the code because history must not
  be rewritten; entries carry no trailer of their own).
- **Looking back:** TBD.

### D5. Gap analysis as a pure domain function with persistent manual overrides

- **When:** day 1 (B1)
- **Area:** domain, architecture
- **Context:** The product decisions require a deterministic, testable gap rule and a way for users to add/remove gap items that survives recalculations — without materializing a gap list that can drift from the profile.
- **Options considered:** (1) Build the gap in the HTTP handlers/UI; (2) Store a materialized gap list; (3) Keep the taxonomy and profile as the only sources of truth and compute the gap as a pure function, persisting only the user's override *intent* (`added`/`removed`).
- **Choice:** Pure `AutomaticGap`/`EffectiveGap` in `internal/domain`: automatic = targets ∪ all ancestors − profile; effective = ((automatic ∪ added) − removed) − profile. Overrides are normalized sets (removal wins conflicts), targeting a skill clears its prior removal, and every list is ordered depth asc → name asc → ID asc.
- **Why:** One source of truth, recomputed on every read, so profile/goal edits cannot leave stale gap data; the rule is directly unit-testable and will feed B2's path building. Trade-off: recomputation per request — negligible for a 100-node taxonomy.
- **Agent's role:** The Architect turned the Product Owner's D-A/D-B/D-C decisions into the normative algorithm and edge cases in `workflow/b1-skill-profile-gap/SPEC.md` §7.
- **Commits:** `225685a` (domain gap implementation — no `Decision: D5` trailer,
  documented deviation); `f60336c` (HTTP/UI gap endpoints, carries `Decision: D5`);
  D5 fix commits `10ef21e`, `ede885d`, `e6fb32d` carry `Decision: D5`;
  `7bc697d` (worklog entry committed after the code because history must not be
  rewritten; entries carry no trailer of their own).
- **Looking back:** TBD.

## Anything else

- Starter files (`README.md`, `skills.json`, `STACK_TIERS.md`, `.worklog/README.md`) were imported from the hackathon starter repo alongside `AGENTS.md` and `data/.gitignore` for local-only runtime config.
