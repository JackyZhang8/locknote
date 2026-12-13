# Project Layout Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Keep the repository root concise and group desktop Go code and release notes by purpose.

**Architecture:** Move the desktop main package and its tests to `cmd/locknote/`, alongside its Wails configuration. Keep the Go module at the root and shared services in `internal/`. Embed frontend output from a small `frontend/assets.go` package because Go embed patterns cannot traverse parent directories.

**Tech Stack:** Go, Wails v2, React/Vite, Bash, GitHub Actions.

---

### Task 1: Group code and documentation

- Move root `*.go` and `wails.json` to `cmd/locknote/`.
- Move `CHANGELOG-*.md` to `docs/changelog/` and the loose icon to `icons/`.
- Move `screenshot/` to `docs/screenshots/` and `Mobile.xcframework/` to `mobile/`.
- Add `frontend/assets.go` exporting embedded `dist` assets; use it in the desktop entry.
- Configure Wails frontend, asset and build directories relative to `cmd/locknote/`.
- Use `frontend/assets_dev.go` for the `bindings` and `dev` build tags so first-time Wails builds do not need existing `dist` output.

### Task 2: Update integration points

- Update `build.sh` and local `dev.sh` to execute Wails in `cmd/locknote/`.
- Update `.github/workflows/ci.yml` and `release-v2.yml` for the desktop package location.
- Update source contract tests and version metadata tests for relocated files.
- Update Chinese/English README and INTRO commands, structure and changelog links.

### Task 3: Verify

- Build frontend with `npm run build` in `frontend/`.
- Run `go vet ./...` and `go test ./...` from the repository root.
- Run frontend tests and check Bash syntax.
- Build the native desktop app with Wails from `cmd/locknote/`.
- Review diff for stale paths and unrelated changes; preserve the pre-existing frontend/package.json.md5 edit.

## Completed verification

- `go test ./...` and `go vet ./...` passed using system Clang and a writable temporary Go cache.
- Frontend production build and all 153 frontend tests passed.
- Wails production compilation and macOS packaging passed, including a full build with the previous `frontend/dist/` temporarily removed.
- The frontend package compiled with both `bindings` and `dev` tags without `dist/`.
- All 48 unchanged moved files matched their original bytes; README links and Bash syntax checks passed.
- Build validation regenerated bindings; those unrelated generated changes were restored afterward.
