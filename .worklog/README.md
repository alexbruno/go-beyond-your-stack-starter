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

## Anything else

- Starter files (`README.md`, `skills.json`, `STACK_TIERS.md`, `.worklog/README.md`) were imported from the hackathon starter repo alongside `AGENTS.md` and `data/.gitignore` for local-only runtime config.
