# AGENTS.md — Engineering Guidelines & Guardrails

## Project Context
- **Challenge:** Proxify Agentic Engineering Hackathon — *Go beyond your stack*.
- **Author's Home Stack & Distance Tier:**
  - **Primary backend/language stack:** JavaScript, TypeScript, Node.js.
  - **Strong web/frontend background:** HTML, CSS, JavaScript, Vue, Angular, React, and Astro.
  - **Target stack for this challenge:** **Go** (*Medium* distance tier per `STACK_TIERS.md`).
  - **Guidance for agents:** Treat Go as an unfamiliar stack for the author — explicitly call out Go idioms, explain Go-specific trade-offs (e.g., explicit error handling, interfaces, concurrency, standard library vs. third-party packages), and prevent Node.js/TypeScript habits from leaking into Go code. For the web UI, leverage standard HTML/CSS/JS cleanly without over-engineering.
- **Goal:** Build a learning-path service in **Go** (an unfamiliar stack for the author) that demonstrates all five core capabilities on screen:
  1. **Skill profile:** Store user skills, levels, experience, and target goal (role, project, or new stack).
  2. **Gap analysis:** List missing skills for the goal starting from the skill graph, supporting manual additions and removals.
  3. **Learning path:** Generate and display a structured path to acquire the missing skills.
  4. **Progress check:** Track completed steps, identify what comes next, and recalculate/adapt when the path or goal changes.
  5. **Agent feature:** Integrate an LLM/agent that meaningfully improves the experience (e.g., contextual path generation, adaptive replanning, rationale) and degrades gracefully when an LLM call fails.
- **Interface:** Local web application served by the Go backend (API + embedded/static web UI) with single-command startup.

---

## UI Design
- **Before building or changing UI, read `DESIGN.md`.** The approved B4 direction is **Pathflow**: warm-stone sidebar, centered white canvas, hairline cards, one indigo accent, a sidebar summary, and no raw bulleted skill lists or generic admin-page patterns.

## Core Engineering Rules (Go Idioms & Quality)
1. **Write idiomatic Go:**
   - Keep packages small, cohesive, and decoupled (`cmd/`, `internal/domain`, `internal/service`, `internal/agent`, `internal/storage`, `internal/http`).
   - Prefer explicit error handling (`if err != nil { return fmt.Errorf("...: %w", err) }`); never ignore errors or panic in request paths.
   - Define small interfaces on the consumer side (especially around storage and LLM providers).
   - Avoid Java/OOP boilerplate patterns (no deep inheritance hierarchies, getter/setter bloat, or over-engineered abstractions).
2. **Verification loop before finishing any task:**
   - Always format code with `gofmt -w .`.
   - Always run `go vet ./...` and `go test ./...` and fix all warnings or test failures before concluding a step.
3. **Resilience & LLM Fallback:**
   - Isolate LLM provider calls behind a clean interface with strict request timeouts and structured response validation.
   - Always implement a deterministic local fallback (using the skill graph and domain rules) so the application remains usable when no API key is configured or when an LLM call fails, times out, or returns invalid output.

---

## Security & Privacy Guardrails (Strict)
- **Zero secrets in repo or logs:** NEVER commit API keys, tokens, `.env` files, or credentials into source code, tests, `.worklog/README.md`, or sample data.
- **Local runtime config only:** User-provided AI provider selection and API tokens must be stored only in a git-ignored local directory (`data/`) and never logged or echoed back in HTTP responses or error messages.
- **Log hygiene:** Do not include personal names, emails, local absolute paths, or account IDs in tracked files or session logs.

---

## Decision Log & Git Hygiene (`.worklog/README.md`)
- **Log architectural/engineering decisions as they happen:** Assign sequential IDs (`D1`, `D2`, `D3`, ...) in `.worklog/README.md` in the same commit as the first code implementing that decision (or earlier). Keep entries concise (under 200 lines total for the file).
- **Commit trailers:** Every commit implementing a logged decision MUST include `Decision: D<N>` on the final line of the commit message (one trailer line per decision if multiple apply).
- **Preserve Git history:** NEVER squash, rebase, amend published commits, or force-push. Keep commits small, atomic, and descriptive.

---

## Working Style with the User
- Keep changes incremental, testable, and focused on a working vertical slice covering all five core capabilities first before adding extensions.
- Surface architectural trade-offs and assumptions clearly before introducing new dependencies. Prefer Go's standard library (`net/http`, `encoding/json`, `embed`, `testing`) unless an external dependency provides clear value.
