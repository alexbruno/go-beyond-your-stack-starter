# Go beyond your stack — B1: Skill Profile & Gap Analysis

Local learning-path service in **Go** (standard library only). It lets a user
record a skill profile, set a goal with explicit target skills, see the
deterministic gap, and manually refine it with persistent add/remove overrides,
all through a minimal embedded web UI plus a JSON API.

## Prerequisites

- **Go ≥ 1.22** (tested with go1.27.4). No third-party dependencies — `go.mod`
  has no `require` entries.

## Running

From the repository root:

```bash
go run ./cmd/server
```

By default the service binds to `127.0.0.1:8080` (loopback only, no outbound
network calls), loads the taxonomy from `skills.json`, and persists state to
`data/state.json`.

Flags:

| Flag | Default | Purpose |
|------|---------|---------|
| `-addr` | `127.0.0.1:8080` | Bind address |
| `-skills` | `skills.json` | Path to the skill taxonomy JSON |
| `-state` | `data/state.json` | Path to the JSON state file |

Open `http://127.0.0.1:8080/` for the web UI, or call the JSON API directly
(e.g. `GET /api/taxonomy`, `GET /api/profile`, `PUT /api/profile`,
`GET /api/gap`, `PUT /api/gap/overrides`).

## Tests and quality gates

```bash
gofmt -l .          # must print nothing
go vet ./...
go test ./...
go test -race ./...
```

## Runtime data model

State lives outside the codebase in the git-ignored `data/` directory
(default `data/state.json`), which stands in for an external managed database:

- It is **never committed, embedded in the binary, or migrated with the
  repository**. A fresh clone starts with an empty store.
- `data/` is git-ignored (`git check-ignore data/state.json` succeeds); only
  `data/.gitignore` is tracked.
- The file is schema-versioned (`{"version":1,"profile":{...}}`, an internal
  migration marker; `data/` itself is not Git-versioned) and written
  atomically (temp file + `fsync` + `os.Rename`, directory `0700`, file
  `0600`).
- Missing file ⇒ empty profile. Corrupt or unknown-schema state ⇒ startup
  fails with an actionable message instead of silently wiping data.

### Reset

Stop the service and delete `data/state.json` (or the whole `data/` directory).
The next start begins with an empty profile.

## Decisions

Architectural decisions are logged in `.worklog/README.md` and linked to git
history via `Decision: D<N>` commit trailers. D4 (unversioned runtime data
under `data/`, with an internal schema marker) and D5 (pure gap function with
persistent overrides) are implemented in this change.
