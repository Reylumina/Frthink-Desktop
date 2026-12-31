# Status

Snapshot: 2026-12-31, desktop baseline `v0.5.62`+ (`main`, Go `1.27.3`, MyGo
`v1.0.0-beta.15`), targeting Android **`v0.8.405`** parity (`com.frthink.app`).
Release history lives in `CHANGELOG.md`; architecture and storage details live
in `docs/ARCHITECTURE.md`.

## Architecture & Gate Metrics

Measured via `uv run python -m scripts.frthink arch -v`:

| Metric | Current | Budget (`arch_budget.json`) |
| --- | ---: | ---: |
| `app_files` | 105 | 105 |
| `app_methods` | 141 | 141 |
| `session_methods` | 87 | 87 |
| `app_invalidates` | 7 | 7 |
| `app_llm_calls` | 0 | 0 |
| `app_store_calls` | 0 | 0 |
| `max_file_lines` | 699 | 700 |

- **Reactive adoption**: `ui.NewStore=9`, `ui.ForStore=4`, `ui.NewMemo=15`, `ui.NewSelector=3`, `ui.DialogFor=2`, `ui.Watch=3`.
- **Layer enforcement**: All 4 `depguard` rules (`core-no-ui`, `app-no-direct-core-io`, `subviews-pure`, `kit-design-pure`) pass with zero violations.
- **View subpackage coverage**: All 17 pure Props-driven `internal/app/*view` subpackages (including `roleplayview`) have headless `ui.NewTester` test coverage.

## Android `v0.8.405` Parity Matrix

| Area | Status | Notes |
| --- | --- | --- |
| **7-role model allocation** | Complete | `primary`, `structure_edit`, `style_edit`, `world`, `summary`, `roleplay`, `translation` with 405 fallback precedence (`internal/core/models/model_roles.go`), dropdown selector in `settingsview`, and backup preservation. |
| **Stream recovery & fault diagnostics** | Complete | Full 5-tier backoff (`1s → 2s → 4s → 8s → 15s`, immediate retry notice), DeepSeek `thinking`/`stream_options` exclusion, `create_character_card` thinking-disabled 400 retry, fault classification (`llm/fault.go`), and in-app diagnostics viewer (`settingsview`). |
| **405 Prompt Compiler & POV** | Complete | 14-slot 405 block order, P01/P02 removed from main path, P14 `task:continuation-anchor`, P05/P08/P10/P11/P12 aligned, always-on `task:writing-pov`, `PromptBlockPreference`, and Prompt Review UI (`promptsview`). |
| **Structured Global Presets, AI Flavor & Forbidden Words** | Complete | Eager `official-compliance-default` preset & legacy migration, `ui.ForStore`-backed structured lists, `AI_FLAVOR_RULES`, and batch `ForbiddenWords` management wired to Enhanced Writing (`skillsview`). |
| **Translation Glossary, 405 Chunking & Manager** | Complete | Longest-first top-16 glossary appended to system prompt, 400-codepoint chunking (`session_translation.go`), bubble translation dialog (`writerview`), and `translationview` management tab (export `.txt`, manual import, remote managed translation tasks). |
| **Style Library & import conversion** | Complete | 8-dimension resumable style learning (`workflow/style_learning.go`), reactive source textarea, search, blank creation, editable examples, lossless Skill/Style import conversion with Skill category & Universe shortcuts (`stylelibview`, `skillsview`, `universeview`). |
| **Writing Plan** | Complete | `WritingPlan` models, generate/patch workflow, user-tail prompt injection, archive round-trip, and stage add/delete/title/share editing (`writerview`). |
| **Bubble Self-Revision** | Complete | `internal/core/revision` with read-only context injection, cross-batch 60% deletion cap, background running pill, and `writerview` diff dialog. |
| **Enhanced Writing** | Complete | 5-stage pipeline (`internal/core/enhance`) with full style/skill/corpus/POV/plan/forbidden-words injection, creative NPC reasoning (`npc.go`), and draft-vs-revision diff & hit banner in `writerview`. |
| **PC Core 405 server & remote client** | Complete | Server callbacks wired for enhanced jobs, managed translation (with `start_index > 0` pagination fix), local LLM disconnect recovery, distillation `pause/resume/delete`/capabilities/binding/409, body sync, and tombstones; remote PC Core client pairing (`pccore-client.json`), `core-local/` model discovery, and managed translation controls (`settingsview`). |
| **Distillation v2, World Refresh & Material Extract** | Complete | Quick distillation v2 with reread feedback, knower grounding & gap/conflict flags; multi-product heavy distillation with 4 presets, `maxCharacters`, `DistillInstruction`, and per-conflict resolution dialog (`worldview/conflicts.go`); `ModelRoleWorld` world refresh with P32–P34 dedupe; standalone `material_extract` (`C2741W9`); and `worldview` character/relationship/thread/trigger editing. |
| **Encrypted paged body, sharded chat & `.frthink` I/O** | Complete | AES-256-GCM paged body & sharded chat, lossless `.frthink` archive round-trip (including `roleplayArchive` raw preservation), GB18030 body import fallback, Markdown-stripped `.txt` export, and multi-bookmark / paragraph-step / anchor-jump reader (`readerview`). |
| **Unified background task center & crash viewer** | Complete | `internal/core/taskrun` with task cancellation and clear-finished controls wired to sidebar popover (`sidebarview`), plus `last_crash.txt` dump & Settings viewer/copy/clear (`engine/workspace/crash.go`, `settingsview`). |
| **Roleplay / World Simulation** | Complete | Zero-UI domain & simulation package (`internal/core/roleplay`: schedules, story arcs, dialogue topics, time-lock blocking events, background NPC interactions, worldbook trigger mounting), runtime/encrypted persistence (`engine/runtime/roleplay.go`, `engine/workspace/roleplay.go`), pure Props `roleplayview` (scene backgrounds & variant portraits, stage/components/replay/variants, phone/group chat/moments, map/move, cast/arc/event config), worldbook trigger editor & shortcuts, `/roleplay/{id}` route, and lossless `.frthink` v1/v2 round-trip. |
| **Android-only platform features** | N/A (Desktop) | APK signature checks, `LlmTransferService` foreground service, AndroidKeyStore, `EncryptedSharedPreferences`, wake locks, and battery optimization prompts do not apply on desktop (desktop uses OS keyring + `0600` key mirror). |

## Verification & Re-measuring

```sh
task arch      # ~0.1s boundary + ratchet check
task fast      # incremental check on changed packages
task quick     # full gate (arch, gofumpt, go build, mygo vet, golangci-lint, go test -count=1)
task check     # quick + go vet + Python workflow tests + Linux/macOS cross builds
uv run python -m scripts.frthink installer
```

## Manual Checks Still Owed

- Clean-Windows installer run: shortcuts, uninstall cleanup, and launch failure path.
- Real display dragging, maximize/restore, minimize/background memory trim, and close on Windows, macOS, and Linux.
- Android `v0.8.405` device pairing with PC Core, body sync conflict resolution, enhanced/translation managed jobs, and full-backup round trip.
- Android import of a desktop project export and desktop import of an Android project export.
- Live provider streaming, stream recovery, and character-card ingest with real credentials.
