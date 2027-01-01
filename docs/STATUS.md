# Status

Snapshot: 2027-01-01, `main` at the `v0.5.63` baseline, **Go `1.27.5`**,
**MyGo `v1.0.0-beta.20`**, Android **`v0.8.405`** parity complete across core
pipelines, UI, PC Core, roleplay and translation.

Architecture and persistence details live in `docs/ARCHITECTURE.md`; release
history lives in `CHANGELOG.md`; metrics snapshots live in
`METRICS_BASELINE.json`.

## Current Gates

- **Architecture**: all four `tools/frthink` boundary rules pass; `Session`,
  translation core and all controllers no longer take concrete `*App`, and
  coupling ratchets are recorded in `internal/archcheck/arch_budget.json`.
  `app_backrefs`, `session_app_params`, `app_invalidates` and
  `view_func_props` are all 0.
- **Static checks**: the tracked `.golangci.yml` gate and strict lint pass with
  0 findings (`gocognit=0`, `gocyclo=0`) and zero `bodyclose`, `errcheck`,
  `exhaustive`, `nilerr`, or `unconvert` findings. `deadcode` reports 0
  unreachable functions.
- **Vulnerabilities**: `govulncheck ./...` reports 0 reachable module or
  standard-library vulnerabilities under Go `1.27.5`.
- **Tests**: 54 test files, 210 test functions, 21 passing packages. Baseline
  tests cover nil/empty/zero/error cases and Golden Files for config, project
  payload and PC Core JSON responses. Existing `ui.NewTester` suites enforce
  `Tester.Untracked()`; async settings flows use `testing/synctest`; pixel
  tests call `golden.ResetTextFonts`.
- **Known test debt**: 27 of 48 packages have no direct test file, including 14
  pure Props-driven view packages without dedicated `ui.NewTester` suites.
  `-race` remains unverified in this Windows workspace (`CGO_ENABLED=0`, no C
  compiler).

## Android `v0.8.405` Parity

| Area | Status | Summary |
| --- | --- | --- |
| 7-role model allocation | Complete | Dropdown selection, fallback precedence, and backup preservation. |
| Stream recovery & diagnostics | Complete | 5-tier backoff, DeepSeek thinking exclusions, fault classification, and in-app viewer. |
| 405 prompt compiler & POV | Complete | 14-slot order, P01/P02 removal, continuation anchor, Writing Plan injection, and Prompt Review. |
| Global presets & forbidden words | Complete | Structured presets, AI Flavor Rules, forbidden-word batch management, and Enhanced Writing integration. |
| Translation | Complete | 400-codepoint chunks, longest-first glossary, manual/AI coexistence, and managed remote tasks. |
| Style library & import | Complete | 8-dimension resumable learning, search, editing, and Skill/Style import conversion. |
| Writing Plan & self-revision | Complete | Plan generation/patching, user-tail injection, and bubble revision with 60% deletion guard. |
| Enhanced Writing | Complete | 5-stage pipeline, creative NPC reasoning, forbidden-word scan, and draft/revision diff. |
| PC Core server & remote client | Complete | LAN/Tailscale pairing, distillation/enhanced/translation/local-LLM endpoints, body sync, and tombstones. |
| Distillation v2 & world tools | Complete | Evidence-first quick/heavy distillation, conflict resolution, world refresh dedupe, and material extraction. |
| Encrypted storage & archives | Complete | AES-256-GCM paged body/chat/roleplay data, lossless `.frthink` v1/v2 round-trip, and rollback-safe imports. |
| Roleplay / world simulation | Complete | 18-action protocol, director settlement, schedules/arcs/topics, phone/group chat, maps, and native stage UI. |
| Background tasks & crash reports | Complete | Cancellable task center popover and readable/clearable crash diagnostics. |

## Verification

```sh
go run ./tools/frthink check        # arch, gofumpt, go build, mygo vet, golangci-lint, go test -count=1
go run ./tools/frthink check --full # check + go vet + Linux/macOS cross-builds
go run ./tools/frthink installer    # Windows app + installer
```

## Manual Checks Still Owed

- Clean-Windows installer run: shortcuts, uninstall cleanup, and launch failure path.
- Real display checks on Windows/macOS/Linux: chrome, drag, maximize/restore, memory trim.
- Android `v0.8.405` device pairing, body sync conflict resolution, managed jobs, and backup round-trip.
- Live provider streaming, recovery, and character-card ingest with real credentials.
