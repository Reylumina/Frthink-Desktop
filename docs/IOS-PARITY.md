# iOS parity audit

This page compares the iOS feature files with the desktop implementation. It
separates functional parity from platform-specific interaction. A mobile
gesture is not copied when the desktop already has a faster equivalent.

## Implemented

| iOS area | Desktop implementation |
|---|---|
| Shelf, trash, restore, branch siblings, book title/synopsis/cover | `library.go`, `branches.go`, `projects.go`, `book_info.go` |
| `.frthink` and full-backup archives | `archive.go`, `full_backup.go` |
| Native manuscript editor, autosave, word count | `writer.go`, `session.go` |
| Streaming chat, stop, variants, delete | `session_generation.go`, `writer.go` |
| Insert accepted prose at the caret, one-step undo and redo | `Session.Insert`, `UndoInsert`, `RedoInsert` |
| Local narrative commit for accepted prose | `insert_commit.go`, `StoryGraph.RemoveLeafNode` |
| Body prompt range, continuation anchor | `WriterBodyRangeSheet` equivalent in `body_controls.go` |
| Scene boundary and scene-isolated context | `ProjectPayload.SceneBoundaryOffset`, `session_generation.go` |
| Narrative POV selection | `writer_pov.go` |
| Writing materials summary | `writer_materials.go` |
| Selection rewrite with surrounding context | `rewrite.go` |
| Resumable full-book sync, post-commit extraction, pyramid rollup | `narrative_sync.go`, `insert_commit.go`, `pyramid_consolidate.go` |
| Per-message normal / summary-only / excluded modes | `models.ChatMessage.ContextMode`, `prune.go` |
| Prompt review and stored request snapshots | `prompt_review.go` |
| World book, narrative workspace, story graph | `world*.go`, `narrative*.go` |
| Translation workspace and segment cache | `translation.go`, `session_translation.go` |
| Corpus, universe, skills and presets | `corpus.go`, `universe.go`, `skills.go` |
| Provider settings and credential storage | `settings.go` |
| Chapter navigation, search, per-chapter counts, bookmark | `reader.go` and the writer sidebar |

## PC equivalents

| iOS interaction | Desktop adaptation |
|---|---|
| Message multi-select mode | Each message exposes insert, regenerate, summary and delete directly; no selection mode is needed with a pointer and keyboard. |
| `WriterChaptersSheet` | The chapter list is always visible in the rail, with the current chapter marked. |
| `ManuscriptReaderSheet` read/edit toggle | The writer is the editor and `/read/{id}` is the reading page; the rail switches between them. |
| Reader display sheet | Font size, line spacing, paragraph spacing and dark paper live in Settings > 外观 and apply to both pages. |
| Haptic switches and Dynamic Type | MyGo uses DPI-independent DIPs and system font stacks; haptics have no desktop equivalent. |
| Shake-to-undo | `Cmd/Ctrl+Z` in the editor and the one-step insert undo action. |

## Remaining functional gaps

1. Platform review, packaging and the external-client checks listed in
   `PLAN.md`. The iOS functional surface in this audit has a desktop
   equivalent; visual acceptance still requires launching the app.

## Platform rules

- Keep all sizing in DIPs. Do not apply a second DPI scale.
- Prefer direct row actions over modal selection modes on desktop.
- Use `ui.Modal` for focused forms, `ui.PopoverBase` for small contextual
  controls, and keep the editor caret and scroll position across both.
- Do not copy iOS navigation stacks or sheets one-for-one. The rail, the
  reader route and the two-column writer already carry those destinations.
