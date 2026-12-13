# LockNote.app

[中文](./README.md) | English

A simple, reliable, offline-first encrypted note-taking desktop app for Windows, macOS, and Linux.

Official Website: https://locknote.app

Author: LockNote.app <support@locknote.app>

![LockNote.app Screenshot](./docs/screenshots/locknote-screen-en.png)

## Features

- **Cross-platform desktop app** - Release packages are provided for Windows x64, macOS Apple Silicon, macOS Intel, and Linux x64
- **Encrypted local storage** - Notes and local image attachments are encrypted with AES-256-GCM; keys are derived via Argon2id
- **Offline-first** - Data is stored locally and works without a network connection
- **Markdown editor** - Markdown editing with edit, preview, and split modes, optional line numbers, and convenient formatting controls
- **Preview table of contents** - Automatically builds an h1-h6 table of contents with collapse, expand, and precise navigation; collapsed by default in split mode
- **Mermaid flowcharts** - Supports `mermaid` and `flowchart` fenced code blocks, diagram/source switching, zoom, reset, and SVG save-as
- **Encrypted image attachments** - Paste, drag, or insert local images into notes; images are decrypted only for in-app display
- **Image manager** - Browse encrypted local images in a compact, virtualized grid; add, copy references, insert into notes, or delete images
- **Markdown import/export** - Import Markdown files and export notes as Markdown; notes with images export with a timestamped assets folder
- **Notes organization** - Manage notebooks, tags, recent notes, pinned notes, and filters for structured writing
- **Todos** - Manage standalone tasks with priorities, due dates, subtasks, filters, and inline editing
- **Calendar view** - View note creation/edit activity, due todos, and completed todos by date
- **HeatMap activity view** - GitHub-style activity heatmap based on note activity and completed todos
- **Full-text search** - Search note titles, content, and tags
- **Version history** - Automatic history snapshots with rollback
- **Trash** - Deleted notes move to trash and can be restored or permanently deleted
- **Backup & restore** - Create encrypted backups, restore data, and import backups with a data key; restore verifies the backup belongs to the current vault and keeps a rollback snapshot
- **Startup experience** - Faster Windows cold-start flow, startup progress, and first-run feature introduction
- **Security settings** - Auto-lock dialog, password change dialog, data-key recovery, themes, and language switching
- **No lost drafts** - Pending edits are flushed to disk before switching notes, locking, or closing the window

## Tech Stack

- **Backend**: Go + Wails v2
- **Frontend**: React + TypeScript + TailwindCSS
- **Storage**: SQLite (metadata) + local encrypted files (note content and image attachments)
- **Crypto**: AES-256-GCM + Argon2id

## Development Requirements

- Go 1.24+
- Node.js 18+
- Wails CLI v2
- Platform build tools required by Wails for your operating system

## Install Wails CLI

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

## Development

```bash
cd frontend
npm install
cd ..

(cd cmd/locknote && wails dev)
```

### Tests

Before committing, run the same checks as CI (`.github/workflows/ci.yml`):

```bash
# Backend
go vet ./...
go test ./...

# Frontend
cd frontend
npx tsc --noEmit
npm test
```

Run `npm test` from `frontend/`. It discovers `src/*.test.ts`, compiles them into `.test-dist` with `tsconfig.test.json`, and runs them with Node’s built-in test runner. Use `.js` extensions on relative module imports in tests for NodeNext compatibility.

From the repository root, run `go test ./internal/database -run '^$' -bench BenchmarkNoteScale -benchmem -benchtime=3x`. This uses 10,000 and 100,000 synthetic metadata rows in temporary SQLite databases. It measures the first and last 50-row pages (including total counts) and a full path scan, excluding setup, ciphertext reads, decryption and rendering.

Soak test: `LOCKNOTE_SOAK_DURATION=5m go test ./internal/notes -run '^TestSearchMemorySoak$' -count=1 -v -timeout=7m`. It repeatedly searches, cancels, evicts and locks, checking cache bounds and cleanup. Post-GC Go heap growth from warm-up to the end is limited to 16 MiB. This does not measure WebView memory or total process memory.

### Desktop maintenance

When a new revision is saved, each note retains up to 20 revisions and 128 MiB of encrypted history, newest first. The latest revision is kept even if it exceeds the budget. Back up versions you need to keep permanently.

Settings → Backup & Restore provides a read-only health check and the last 50 maintenance events for this session. Only the time, action and outcome are kept in memory. Automatic backups are off by default. When enabled, the unlocked app backs up saved data once per local day and keeps seven automatic archives under `auto-backups` in the data directory. It skips vaults with no active notes. Store a manual backup on another device to protect against disk failure.

### Mermaid Flowcharts

Use a `mermaid` or `flowchart` fenced code block in Markdown. A `flowchart` fence can specify a direction after the marker, such as `TD`, `LR`, `BT`, or `RL`; `TD` is used when no direction is provided.

````markdown
```flowchart TD
    A[User input] --> B[Parse input]
    B --> C{Valid?}
    C -->|yes| D[Continue]
    C -->|no| E[Return error]
```
````

In preview, switch between the rendered diagram and source code, then use zoom or reset controls as needed. Download opens the native Save As dialog and writes the complete SVG file.

## Build

```bash
(cd cmd/locknote && wails build)
```

For platform-specific builds, use the helper script:

```bash
./build.sh darwin arm64
./build.sh darwin x86_64
./build.sh windows amd64
./build.sh linux amd64
./build.sh all
```

See [build.sh](./build.sh) for additional build options.

## Download & Run

Download the zip package for your system from [GitHub Releases](https://github.com/JackyZhang8/locknote/releases).

| System | Release asset | How to run |
| --- | --- | --- |
| Windows x64 | `locknote-windows-amd64.zip` | Extract and run `LockNote.exe` |
| macOS Apple Silicon | `locknote-darwin-arm64.zip` | Extract and open `LockNote.app` |
| macOS Intel | `locknote-darwin-x86_64.zip` | Extract and open `LockNote.app` |
| Linux x64 | `locknote-linux-amd64.zip` | Extract and run `./LockNote` |

### Windows Notes

The .zip/.exe downloaded from GitHub Releases may be marked as "from the Internet" (MOTW), which can cause:

- "Windows protected your PC" (SmartScreen)
- Slow or stuck first launch (security scan + WebView2 initialization)

Workarounds (choose one):

1. Recommended: Unblock the zip first, then extract

   - Right click zip -> Properties -> Unblock -> Apply

2. Or: Unblock the exe after extraction

   - Right click exe -> Properties -> Unblock -> Apply

3. PowerShell (optional):

```powershell
Unblock-File .\LockNote.exe
# Or unblock everything in the extracted folder:
Get-ChildItem -Recurse | Unblock-File
```

### macOS Notes

- Use `locknote-darwin-arm64.zip` for Apple Silicon Macs and `locknote-darwin-x86_64.zip` for Intel Macs.
- Release builds are packaged as `LockNote.app`.
- If macOS still blocks the app, open System Settings -> Privacy & Security and allow the app there. Only use this for packages downloaded from the official release page.

### Linux Notes

```bash
unzip locknote-linux-amd64.zip
chmod +x LockNote
./LockNote
```

Linux builds require GTK 3 and WebKitGTK runtime libraries. Package names vary by distribution; on Ubuntu/Debian they are typically installed with:

```bash
sudo apt install libgtk-3-0 libwebkit2gtk-4.0-37
```

## Project Structure

```
locknote/
├── cmd/locknote/           # Desktop entry, Wails APIs and package tests
│   ├── main.go
│   ├── app.go
│   ├── api_*.go
│   └── wails.json          # Desktop build and development configuration
├── build.sh                # Multi-platform build helper
├── internal/
│   ├── apperror/           # Application error codes and classification
│   ├── attachments/        # Encrypted image attachments
│   ├── backup/             # Backup service
│   ├── core/               # Shared domain types
│   ├── crypto/             # Crypto module
│   ├── database/           # SQLite database
│   ├── fsutil/             # Atomic file writes
│   ├── markdown/           # Markdown title extraction
│   ├── notebooks/          # Notebook service
│   ├── notes/              # Note storage, caching, lists, search, history and backup import
│   ├── smartviews/         # Smart views
│   ├── tags/               # Tags service
│   ├── todos/              # Todo service
│   └── version/            # Single source of truth for the version
├── mobile/                 # Mobile bridge package and Mobile.xcframework
├── tests/source/           # Cross-file source contract tests
├── frontend/
│   ├── assets.go           # Embed the frontend build output
│   ├── src/
│   │   ├── appError.ts     # Application error handling and localization
│   │   ├── components/     # React components
│   │   ├── i18n/           # Localization resources
│   │   ├── store/          # Zustand state
│   │   └── assets/         # Frontend assets
│   ├── wailsjs/            # Generated Wails bindings
│   └── ...
├── icons/                  # Application icons
├── build/                  # Platform packaging resources and build output
└── docs/
    ├── screenshots/        # README screenshots
    ├── changelog/          # Release notes in English and Chinese
    ├── plans/              # Implementation plans
    ├── INTRO.en.md         # English introduction
    └── INTRO.zh-CN.md      # Chinese introduction
```

Desktop Go code and package tests live in cmd/locknote/; shared services live in internal/. The Go module files stay at the root. Run Wails commands in cmd/locknote/; build output remains in build/bin/ at the repository root.
Source contract tests live in tests/source/: run go test ./tests/source, or go test ./... for all Go tests.

## Security Model

LockNote encrypts note bodies, titles and previews, note history, attachments and thumbnails, and todo titles. Tag names, notebook names, original attachment filenames, smart-view filters, password hints, timestamps, and file counts and sizes are not encrypted.

Backups contain only notes, history, and attachments; they do not contain tags, notebooks, todos, settings, or the database. **Restore Backup works only with a backup from the same vault.** To move data to another device or use a different key, use recovery-key import. If both the password and recovery key are lost, the data is unrecoverable by design.

- The master key remains in memory only after unlocking and is zeroed on lock
- Each note uses an independent random nonce
- Recovery keys are 16-character Crockford Base32 and the data key is derived with Argon2id (legacy vaults stay compatible)
- Ciphertext files are written with `fsync + rename`, so a power loss cannot leave a truncated file
- The vault is checked for an existing master password before it is written, preventing accidental key overwrite
- Database migrations are versioned; a failed migration blocks startup instead of silently degrading to an empty list
- Restoring a backup verifies it belongs to the current vault and keeps a rollback snapshot
- Password reset is supported through the recovery key

## Changelog

- [v1.1.2](./docs/changelog/CHANGELOG-1.1.2.md)
- [v1.1.0](./docs/changelog/CHANGELOG-1.1.0.md)
- [v1.0.9](./docs/changelog/CHANGELOG-1.0.9.md)

## Version

v1.1.2

## License

MIT. See [LICENSE](./LICENSE).
