# Status

Snapshot: 2026-12-30, desktop baseline `v0.5.62`+ (`main`, Go `1.27.3`, MyGo
`v1.0.0-beta.15`), targeting Android **`v0.8.405`** parity (`com.frthink.app`).
Release history lives in `CHANGELOG.md`; architecture and storage details live
in `docs/ARCHITECTURE.md`.

## Architecture & Gate Metrics

Measured via `uv run python -m scripts.frthink arch -v`:

| Metric | Current | Budget (`arch_budget.json`) |
| --- | ---: | ---: |
| `app_files` | 106 | 106 |
| `app_methods` | 141 | 141 |
| `session_methods` | 91 | 91 |
| `app_invalidates` | 12 | 12 |
| `app_llm_calls` | 0 | 0 |
| `app_store_calls` | 0 | 0 |
| `max_file_lines` | 658 | 700 |

- **Reactive adoption**: `ui.NewStore=9`, `ui.ForStore=4`, `ui.NewMemo=15`, `ui.NewSelector=3`, `ui.DialogFor=2`, `ui.Watch=3`.
- **Layer enforcement**: All 4 `depguard` rules (`core-no-ui`, `app-no-direct-core-io`, `subviews-pure`, `kit-design-pure`) pass with zero violations.
- **View subpackage coverage**: All 16 pure Props-driven `internal/app/*view` subpackages have headless `ui.NewTester` test coverage.

## Android `v0.8.405` Parity Matrix

| Area | Status | Notes |
| --- | --- | --- |
| **7-role model allocation** | Complete | `primary`, `structure_edit`, `style_edit`, `world`, `summary`, `roleplay`, `translation` with 405 fallback precedence (`internal/core/models/model_roles.go`). |
| **Stream recovery & fault diagnostics** | Complete | Backoff recovery (`1s → 2s → 4s → 8s → 15s`), fault classification (`llm/fault.go`), and UI recovery/fault state in `writerview`. |
| **405 Prompt Compiler & POV** | Complete | `internal/core/prompts/compiler.go`, `pov.go` (`task:writing-pov`), `PromptBlockPreference`, and Prompt Review UI (`promptsview`). |
| **Structured Global Presets & AI Flavor Rules** | Complete | `ui.ForStore`-backed structured global presets and 9th category `AI_FLAVOR_RULES` in `settingsview`. |
| **Translation Glossary & 405 chunking** | Complete | `translation_glossary.go`, 405 chunking rules, and `translationview`. |
| **Style Library & import conversion** | Complete | 8-dimension resumable style learning (`workflow/style_learning.go`), Skill/Style import conversion (`workflow/import_convert.go`), and `stylelibview`. |
| **Writing Plan** | Complete | `WritingPlan` models, generate/patch workflow, prompt injection, and `writerview` UI. |
| **Bubble Self-Revision** | Complete | `internal/core/revision` with hard validation, resumable runtime, and `writerview` diff dialog. |
| **Enhanced Writing** | Complete | 5-stage pipeline (`internal/core/enhance`), creative NPC reasoning (`npc.go`), and `writerview` UI. |
| **PC Core 405 endpoints** | Complete | Managed enhanced jobs, managed translation tasks, local LLM proxy/recovery, distillation capabilities/metrics/conflicts, body sync, and tombstones. |
| **Evidence-First Distillation v2** | Complete | `internal/core/distill` (`evidence.go`, `quick.go`, `heavy.go`), checkpointed runtime, and `worldview` UI. |
| **Encrypted paged body & sharded chat** | Complete | AES-256-GCM paged body (`body.meta.json` + `body.pages/*.bin`) and sharded chat (`ProjectChatRef`, `store/chat_shards.go`) with incremental tail writes and archive hydration. |
| **Unified background task center & crash dump** | Complete | `internal/core/taskrun` wired to sidebar popover (`sidebarview`) and crash dumps in `internal/engine/workspace/crash.go`. |
| **Roleplay / World Simulation** | Deferred | Deferred to a dedicated future milestone (optional scope). |
| **Android-only platform features** | N/A (Desktop) | APK signature checks, `LlmTransferService` foreground service, AndroidKeyStore, `EncryptedSharedPreferences`, wake locks, and battery optimization prompts do not apply on desktop (desktop uses OS keyring + `0600` key mirror). |

## Verification & Re-measuring

```sh
task arch      # ~0.1s boundary + ratchet check
task fast      # incremental check on changed packages
task quick     # full gate (arch, gofumpt, go vet, mygo vet, go build, golangci-lint, go test -count=1)
task check     # quick + Python workflow tests + Linux/macOS cross builds
uv run python -m scripts.frthink installer
```

## Manual Checks Still Owed

- Clean-Windows installer run: shortcuts, uninstall cleanup, and launch failure path.
- Real display dragging, maximize/restore, minimize/background memory trim, and close on Windows, macOS, and Linux.
- Android `v0.8.405` device pairing with PC Core, body sync conflict resolution, enhanced/translation managed jobs, and full-backup round trip.
- Android import of a desktop project export and desktop import of an Android project export.
- Live provider streaming, stream recovery, and character-card ingest with real credentials.
