---
name: npm-version-management
description: >-
  Advisory policy for disciplined NPM package versioning via `npm version`.
  Detects manual `"version"` edits or Git tag drift in `package.json` and guides
  the user with recommended commands rather than executing release or Git
  mutation commands automatically.
---

# NPM Version Management

Advisory best-practice policy for managing NPM package versions in Node.js/JS/TS projects.

## The Cardinal Rule: Advisory Only — Never Mutate Versions Automatically

> [!CAUTION]
> **NEVER manually edit the `"version"` field in `package.json` using file editing tools, text editors, or search-and-replace scripts.**
>
> **NEVER execute `npm version`, destructive Git commands (`git checkout`, `git reset`), `git tag`, or `git push` automatically.** This skill is strictly **advisory**: inspect read-only state, explain best practices, and let the user choose and execute any version or Git command in their own terminal.

Git tags, CI/CD pipelines, release tooling, and package registries depend on `npm version`'s atomic update of `package.json`, commit, and annotated tag. Manual edits break this synchronization, causing version drift, pipeline failures, and lost release tracking.

## Read-Only Drift Detection

When inspecting a repository before a release or build, use **read-only** checks to verify whether `package.json`'s `"version"` field matches Git history and tags:

1. **Uncommitted version edit**: inspect `git diff package.json` (read-only) to check for unstaged or staged edits to `"version"`.
2. **Missing or mismatched tag**: read `"version"` (`X.Y.Z`) from `package.json` and check `git tag -l "vX.Y.Z"` (read-only). If the tag is missing or points to a different commit, version drift is present.
3. **Working tree & branch readiness**: check `git status --porcelain` and current branch (read-only) so you can advise the user accurately.

## Guiding the User

### When Asked to Bump or Change a Version

Do **not** edit `"version"` in `package.json` and do **not** run release commands on the user's behalf. Instead:

1. Explain why version bumps should be performed via `npm version` (atomic manifest update + commit + annotated Git tag).
2. Remind the user of the pre-bump checklist:
   - Clean Git working tree (`git status --porcelain` is empty; do not bypass with `--force`).
   - All tests, typechecks, and linters passing.
   - On the designated release branch (e.g., `main`, `release/*`).
3. Present the appropriate command for the user to run:

| SemVer Level | When to Use | Command for User | Example (`1.0.0` -> ) |
| :--- | :--- | :--- | :--- |
| **PATCH** | Backward-compatible bug fixes | `npm version patch` | `1.0.1` |
| **MINOR** | Backward-compatible new features | `npm version minor` | `1.1.0` |
| **MAJOR** | Breaking changes, incompatible API | `npm version major` | `2.0.0` |
| **Pre-release** | Alpha/beta/RC iterations | `npm version prepatch --preid=alpha` (or `prerelease`) | `1.0.1-alpha.0` |
| **Explicit** | Specific target version | `npm version 2.4.0` | `2.4.0` |

- Optional custom commit message: `npm version minor -m "Release %s: description"`.
- Recommend keeping `preversion` (test/lint) and `version` (build) local, and pushing commits/tags **explicitly** after reviewing (`git push --follow-tags`) rather than auto-pushing inside `postversion`.

### When Manual Edits or Drift Are Detected

Alert the user clearly that `package.json` and Git tags are out of sync (breaking the `npm version` best practice), and present the remediation options so **the user decides and executes** the one that fits their situation:

- **Option 1 (Recommended) — Revert the manual `"version"` edit and use `npm version`**:
  - Remind the user to inspect `git diff package.json` first so no other intended edits are lost.
  - Provide the commands for them to run if appropriate:
    - If uncommitted: revert the manual `"version"` edit in `package.json` (and lockfile if changed), then run `npm version <patch|minor|major|X.Y.Z>`.
    - If committed locally (`HEAD`): undo the local commit or amend out the manual version edit, then run `npm version <patch|minor|major|X.Y.Z>`.
- **Option 2 — Retroactively synchronize the Git tag** (if the manual version edit is already pushed or must be preserved):
  - Suggest syncing the lockfile (`npm install --package-lock-only`), committing if needed, creating the matching annotated tag (`git tag -a "vX.Y.Z" -m "vX.Y.Z"`), and pushing when ready (`git push --follow-tags`).

## Agent Guardrails

1. **Intercept manual version requests**: If asked to "change the version to X", "bump version in `package.json`", or "cut a release", **never** edit `"version"` with file tools and **never** run `npm version`, `git checkout`, `git reset`, `git tag`, or `git push` automatically.
2. **Advise, don't mutate**: Explain the best practice, report any detected drift from read-only checks, and present the exact commands/options for the user to choose and run.
3. **Never silently ignore drift**: Always notify the user when `package.json` diverges from Git tags so they can decide how to reconcile it.
