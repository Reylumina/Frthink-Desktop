# Frthink Desktop

Frthink Desktop is a native Go + [MyGo](third_party/mygo) desktop writing workspace for **Frthink** (`main` branch) and **Trama** (`trama` branch), with no webview, no frontend bundler, and no JavaScript bridge.

- **`main` branch (Frthink)**: Lightweight multi-book writing desk compatible with the Android `v0.8.213` and iOS `main` clients (Shelf, Writer, Reader, Translation, World Overview + Character Cards + Worldbook + Events + Style Rules, Corpus Library with AI extraction, Local Source Documents, and `.frthink` full/project backup round trips).
- **`trama` branch (Trama)**: Long-form narrative engine port (`internal/core/narrative`) with Entity Pages (`档案`), Focus + Context Story Graph (`剧情`), Style Fingerprint + Markdown Style Template + Author Directives (`规则`), Query-Cone context orchestration, BM25/grep read tools, dreaming audit, and style lint.

## Key Capabilities

- **Native UI & Performance**: Hardware-accelerated MyGo UI with virtualized chapter/entity/reader lists, cached themes and Markdown styles, SHA-256-keyed bounded cover cache, and native Windows Explorer file open/save dialogs (`GetOpenFileNameW` / `GetSaveFileNameW`).
- **Encrypted Local Storage**: Books, settings, and narrative state are encrypted at rest with AES-256-GCM (`payload.json` and paged manuscript storage); unreadable or mismatched keys fail safely as `ErrCorrupted`.
- **Cross-Client `.frthink` Compatibility**:
  - Imports and exports `writing-workspace-backup`, `frthink-full-backup`, `chapleap-full-backup`, and `*-full-backup` / `*-backup` gzip+base64 envelopes.
  - Full-backup alignment with Android `v0.8.213` (`StoredSettings`, `CorpusLibrary` / `CorpusOrigin`, `LocalSourceDocuments`, dangling `enabledUniverseEntryIds` filtering) and iOS `main`.
- **AI Writing & Corpus Tools**:
  - OpenAI-compatible, Anthropic, and Gemini streaming/non-streaming clients with token budget trimming and 14-block KV-cache-friendly prompt prefix ordering.
  - Corpus library AI extraction from pasted passages or unprocessed assistant chat bubbles (`processedKeys` / `deletedTextKeys` deduplication) and keyword search.

## Build & Verify

```sh
gofmt -l internal main.go
go vet ./...
go build -o dist/Frthink.exe .
go test ./... -count=1
```

Cross-compile checks:

```sh
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

## Branches & Releases

- `main`: **Frthink** (`dist/Frthink.exe`)
- `trama`: **Trama** (`dist/Trama.exe`)
