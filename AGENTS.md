# Trama work rules

Read this file, `README.md`, `PLAN.md`, `docs/ARCHITECTURE.md` and
`docs/DESIGN.md` before changing the project. This file records constraints
specific to the desktop port and does not repeat the global rules.

## Compatibility surface

- The JSON tags in `internal/core/models` mirror the Swift and Android field
  names. Treat them as a wire format. Do not rename a field or change a date
  shape without updating `internal/core/archive` and the iOS reader in the
  same change.
- Prompt text in `internal/core/prompts` is copied verbatim from the iOS and
  Android prompt library. Never reword, translate or "tidy" a prompt string;
  the model behaviour and the prompt parity checks depend on exact bytes.
- `.frthink` files are envelopes around gzip-compressed JSON. Keep
  `version = 1`, `compression = "gzip+base64"` and the `writing-workspace-backup`
  format unless both clients change together.
- `payload.json` encryption uses AES-256-GCM. A missing key, a wrong key or a
  corrupt file must be reported as `ErrCorrupted`; never replace an unreadable
  payload with a new empty one.

## UI approach

- Build the interface with MyGo's native `ui` package. Do not introduce a
  webview or a browser frontend for desktop screens.
- Read the relevant MyGo example or package source before using an unfamiliar
  control. The vendored copy is `third_party/mygo`.
- Keep state in plain structs owned by `App` and `Session`. Background
  goroutines reach the UI thread through `App.Update`.
- Add or extend a `ui.NewTester` test for each new page or control flow that
  can run headlessly. A build-only check is not enough for a new page.

## Verification

Run these before claiming a change works:

```sh
gofmt -l internal main.go
go vet ./...
go build ./...
go test ./...
```

Also cross-compile when touching platform code or dependencies:

```sh
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

The repository has no Swift compiler here. Archive and prompt compatibility
against a real iOS export must be checked manually and marked unverified until
that round trip is run.

## Git boundaries

- This directory is currently untracked inside the `C:\Projects` workspace
  repository. Do not edit the parent repository or its `.gitignore` as part of
  a desktop change.
- Commit, tag and push only when the user asks for it. A branch and pull
  request are the default when publishing; `main` needs explicit permission.

## Documentation language

All repository files, comments, commit messages and documents are written in
English. User-facing UI strings stay in Simplified Chinese.
