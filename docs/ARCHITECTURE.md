# Architecture

## Layers

```text
main.go
  mygo.App, window, native menu, keyring bootstrap
    internal/app
      App, Session, shelf, writer, world, settings, archive dialogs
        internal/core/models
          Project, ProjectPayload, ChatMessage, WorldBook, AppSettings
        internal/core/prompts
          prompt library and block assembly
        internal/core/llm
          Request/Event types, token budget, OpenAI/Anthropic/Gemini clients
        internal/core/store
          JSON files, AES-GCM payload, atomic writes
        internal/core/archive
          .frthink envelope, gzip+base64, snapshot mapping
```

Dependencies point inward. `core` packages do not import `app` or MyGo. The
`app` package is the only place that touches MyGo widgets, dialogs, menus and
the OS credential store.

## UI state and threading

`App.View` runs on the UI thread. All widgets read and write Go structs
directly; there is no binding layer. Background streams send small closures
through `App.Update`, which calls `Window.Update`. A stream never mutates a
widget from its own goroutine.

`Session` owns one open book: the editor buffer, the payload, the chat list
and the active stream. `Session.Sync` runs each frame and schedules a 2-second
autosave when the editor changed. World fields call `scheduleSave` when their
input reports `Changed()`.

## Persistence

```text
<root>/settings.json
<root>/projects/<id>/project.json
<root>/projects/<id>/payload.json        AES-256-GCM
<root>/projects/<id>/source.txt         AES-256-GCM
<root>/projects/<id>/translations.json  AES-256-GCM
```

Writes go through a temp file, `fsync` and `rename`, so a crash leaves either
the old file or the new one. `LoadPayload` distinguishes "missing" from
"unreadable": missing creates a default payload, unreadable returns
`ErrCorrupted` and leaves the file alone.

The payload key is a 32-byte secret in the OS keyring, mirrored to
`<root>/.payload-key` with mode 0600 as a recovery copy. The mirror keeps a
keyring outage from generating a new key over existing books. There is no key
rotation yet.

## Prompt assembly

`prompts.From` builds an assembly from the payload world, the manuscript, the
project supplement and global settings. `WritingBlocks` fixes the order:

```text
project supplement, global preset, skills, style preference,
universe entries, imitation template, plot outline, corpus,
worldbook entries, character cards, conversation summary,
authoritative body
```

`WritingMessages` moves the body user block ahead of the imitation template,
puts system-category blocks into one system message, keeps the active history
and appends the current user instruction. `RequestSnapshot` stores the exact
message list and token budget for a future prompt review panel.

## LLM protocols

All clients implement `llm.Client`: `Stream`, `Complete`, `CompleteToolCall`,
`ListModels` and `TestConnection`.

- OpenAI-compatible: `/chat/completions`, SSE `choices[].delta`, optional
  `stream_options.include_usage`, DeepSeek beta endpoint and dialect handling.
- Anthropic: `/v1/messages`, `x-api-key` plus `anthropic-version`, SSE
  `content_block_delta`, `thinking_delta` and `partial_json`.
- Gemini: `{base}/v1beta/models/{model}:streamGenerateContent?alt=sse`,
  `x-goog-api-key`, `parts[].text` and `parts[].thought`.

`ResolveUsage` prefers reported prompt and completion counts and falls back to
the local estimator. Every client reports one `EventFinished` with the total.

## Archive format

```json
{
  "format": "writing-workspace-backup",
  "version": 1,
  "compression": "gzip+base64",
  "createdAt": 1760000000000,
  "payload": "<base64(gzip(utf8(json)))>"
}
```

The inner payload contains `formatVersion`, `createdAt` and a `projects` array.
Each project carries identity fields and a `snapshot`. The exporter writes the
Android snapshot keys (`authoritativeBody`, `characterCards`, `worldbooks`,
`conversationSummary`, Android message `kind`/`versions`) because the iOS
reader already accepts them. The importer maps the same keys back into
`models.ProjectPayload` and regenerates the local project id.

A full backup uses `format: "frthink-full-backup"` and the same envelope. Its
inner payload adds `settings`, every project, and `activeProjectId`. The
exporter writes the iOS settings object plus Android aliases (`owner`,
`outputBudgetTokens`, Android `skills` and `worldbooks`). The importer starts
from the local settings map and overlays only keys present in the archive, so
an Android backup cannot reset streaming, context window or provider fields
it never stored. `ownerID`, theme, font size, haptics and frame-rate limits
stay local. Universes merge by id; an empty Android corpus node does not clear
the local corpus, and a non-empty top-level node merges its libraries and
entries. Export writes a top-level Android corpus node when libraries exist.
Credentials remain outside this pass.

## Shelf, branches and corpus

`visibleProjects` filters on `Project.TrashedAt`; trashing writes a timestamp
and restoring clears it, so the same project directory survives both. A
branch is a new project with the same `BranchRootID`, the next `BranchOrder`
and a title suffix. Its payload keeps the world book, chat history and shared
settings but clears the manuscript, chapters, anchor and insertion receipts.

Corpus libraries live in `AppSettings` because they are shared across books;
a library may also carry a `ProjectID` for one book. The corpus section writes
the settings document directly, and the prompt composer includes only enabled
libraries whose project scope matches.

## Shared libraries and world refresh

`AppSettings` owns the shared library: `UniverseEntries`, `Skills`,
`GlobalPreset` and `AIFlavorRules`. `UniverseEntry` kinds are `preset`,
`worldbook` and `skill`; the archive importer merges them by id, and the
prompt composer receives only entries enabled globally and listed in the
project's `EnabledUniverseEntryIDs`. The `宇宙` and `技能与预设` pages edit
those settings directly and call `store.SaveSettings` after a switch or an
explicit save. With a book open, the row switch updates that book's
`EnabledUniverseEntryIDs`; without one it updates the settings-level list. The
editor's `全局启用` checkbox changes `UniverseEntry.Enabled`, so an entry needs
both flags before the composer includes it.

World refresh reuses `prompts.WorldRefreshMessages`. The chunk size comes from
`llm.MakeBudget` and the effective input budget, minus the measured prompt
overhead of the current character baseline. The code keeps a 22% safety margin,
assumes 1.2 tokens per Han rune and uses an overlap of one sixteenth of the
chunk, preferring a newline near the end. Each chunk uses the cards already
extracted as its incremental baseline, and the source SHA-256 plus
`RefreshedUpTo` decide whether a later click continues from the previous run or
restarts at the beginning. `worldRefreshStop` owns a cancellable context; the
header swaps the extract action for `停止`, and a cancelled run keeps the
chunks that already finished. Replies are scanned for the first balanced JSON
object; a top-level array and the `characters_list`, `styleNotes` and
`plotEvents` aliases are accepted. Characters
match by canonical name or alias, fields append line by line without
overwriting existing prose, and aliases merge without duplicating the canonical
name. `RefreshedUpTo`, `LastRefreshedAt` and `AnalysisSourceHash` are persisted
with the world book after the run. A failed chunk or a cancelled run keeps the
chunks that already succeeded and reports the request, parse or stop state.

## Translation workspace

`models.TranslationPlan` ports the iOS sentence splitter: normalise line
endings, split blocks on blank lines, split sentences on terminal punctuation,
merge short sentences below 40 runes, and cap segments at 600 runes. A run
without punctuation is hard-split at the limit so it can still be sent; the
iOS splitter only breaks at punctuation. Both count code points rather than
grapheme clusters, so emoji or combining sequences can segment differently
from iOS even though the SHA-256 cache key is identical for identical text.

Source and cache are separate encrypted files. `translations.json` keeps the
iOS `owner/project/target/sourceHash/segment/payload/updatedAt` shape and the
Android `index/text` aliases through the existing model decoder. Text import
uses `models.DecodeTextFile`, which handles UTF-8, UTF-8 BOM and UTF-16
LE/BE with a BOM, normalises line endings and rejects NUL bytes. GB18030 is
rejected instead of being decoded as UTF-8. The page
builds `ui.List` rows from the plan and translates in a goroutine; every
result returns through `runOnUI`, then updates the cache and writes
`translations.json`. The page follows `TranslationPane`: a fixed source editor,
the action section, then one segment list showing source and translation, with
no master-detail split. Closing the book cancels the batch without discarding
completed segments.

## Narrative reducer

`internal/core/narrative` ports the deterministic part of the Swift engine.
`MaterializedNarrativeState` keeps four separate ledgers: author directives,
objective fact events, character beliefs and prospective threads. `Apply`
replays a `PlotNodeDelta` in the same order as Swift: directives, entity page
upserts/replacements, facts, belief updates, thread transitions, then pyramid
patches. Low-authority changes never overwrite a higher-authority slot; they
append a `StateConflictWarning` instead. A one-shot thread already marked
`enacted` cannot be promoted again by a non-author event.

The JSON shape follows the Swift property names. `DirectiveScope` uses the
synthesized enum shape `{"global":{}}` or `{"entity":{"id":"..."}}`, which
is pinned by `TestDirectiveScopeJSON`. Dates use `models.Date` so the archive
and local files share the ISO-8601 encoder.

The workspace is stored as encrypted `narrative.json` beside the payload and
is loaded with the session. `/narrative/{id}` adds one node per manual change
and writes it immediately. The page can add or retire directives, create
entity pages, record/retract facts, edit aliases, identity, summary, voice and
hard boundaries, and advance a thread. A read failure sets
`NarrativeError` and blocks writes, so a corrupt file cannot be replaced by
an empty workspace. Single-book and full backups carry the workspace as
`narrativeWorkspace` and restore it into `narrative.json` on import.

`narrative.ExtractMechanicalAnchors` is the offline index layer: entity
names and aliases longer than one rune are scanned longest-first with overlap
suppression, then time markers and counted artifact phrases are matched by the
same regexes as the iOS client. `AnchorIndex` keeps UTF-16 spans, supports
causal-limit queries and replaces one page without rebuilding the rest.
`ManuscriptGrep`, `EntityPage.RenderedMarkdown`, `ApplyReFold` and
`ExecuteReadTool` port the read-only tool contracts: grep is truncated before
it searches, entity lookup resolves ids/names/aliases, duplicate tool output
folds to a step stub, and `restore_turn` returns the original range. When the
`nativeReadTools` setting is on and the provider supports tool declarations,
`startGeneration` switches to `CompleteTurn`, executes at most two tool calls,
appends the `assistant(tool_calls)` and `tool` messages, and asks again for the
final prose. This path is non-streaming until the last answer because the next
request depends on the tool result; providers without tool support keep the
normal streaming path.

`EffectiveTailText` and `BuildQueryConeBlock` provide the deterministic core
of the context orchestrator. The writer inserts the resulting narrative block
before the current user instruction, so the model sees verbatim author rules,
on-stage facts, POV-safe beliefs, one-hop off-stage relations, ready threads,
causal ancestor summaries and recent pyramid memory. `RecallHistoricalExcerpts`
ranks early manuscript windows with the same CJK-bigram BM25 shape as iOS, and
`BuildLexicalPrefetchSection` adds relevant mechanical anchors while excluding
the active tail and anything after the causal cutoff. `IncrementalBM25Index`
caches tokenized sentence windows by page hash and offset, so unchanged pages
are not re-tokenized. `MaterializedNarrativeState.BookIndexLines` adds a
200-line directory of enabled entities and open threads. Before assembly, the
chat history passes through `ApplyReFold` against the provider window and
effective input budget, while the frozen system prefix from
`prompts.WritingPrefixMessages` stays untouched. `PreservedStyleDistillation`
stores the style template, notes, centroid excerpt and scene excerpts chosen by
`提炼文风` and its library entries; the writer injects the centroid and a
scene-matched excerpt with explicit do-not-continue wrappers.

`StoryGraph` ports the acyclic topology separately: primary and secondary
parents, deterministic Kahn lineage, cycle rejection, downstream impact,
state replay and prefix checkpoints. The graph is stored without checkpoints
in encrypted `story_graph.json`. Every manual edit appends a node, replays the
new head and updates both files; the page can check out an ancestor, continue
from that branch, or create a new child branch from any node.

`narrative.BuildExtractionMessages` asks the active provider for state changes
that already happened in the last 4000 characters of the manuscript. The
reply is reduced to its first balanced JSON object; speculative top-level keys
and `todo`/`plan` thread actions are counted and dropped. Facts, beliefs and
thread events keep a `TextSpanAnchor` only when their quote occurs verbatim in
the excerpt, which makes them `canonProseQuote`; missing quotes downgrade the
record to `inferredByAI` and increment the ungrounded count. A new entity is
kept only when its name or quote is present in the excerpt. The resulting
delta is appended as an `抽取` node, replayed and checkpointed like a manual
edit, so extraction cannot bypass the graph. `narrative.AuditDreaming` checks
stale beliefs, oversized entity pages and overdue threads from the branch
lineage; `CleanupDelta` compacts pages, aligns beliefs and promotes pending
threads, then the page appends the cleanup as a visible `整理` node.
`narrative.BuildEntityExtractionMessages` and `ParseEntities` are a separate
entity-page pass: the parser resolves an incoming id or same-kind name/alias
first, merges aliases, identity, summary, voice profile and hard boundaries,
and only then creates a hashed new page. Both LLM actions append a graph node.
`narrative.BuildStoryChoiceMessages` and `ParseStoryChoices` back the writer's
`剧情走向` panel: the prompt injects active rules, ready and pending threads,
enabled entity facts, recent scene cards and the manuscript tail; the parser
keeps 2-3 distinct titles and rejects malformed or empty lists. Accepting a
choice can fill the composer or append a scene card before sending it.
`narrative.SceneRollupNeeded` and `VolumeRollupNeeded` drive the manual
pyramid section: six scene cards or ten closed plotlines expose a rollup
button. The prompt asks for a compact summary; a deterministic code-point
fallback runs when no provider is configured or the reply is empty. The
resulting patch consumes the oldest entries and adds the summary, and the
consumption counts are stored in the graph node so replay is deterministic.
`narrative.LintStyle` counts four template patterns per 1,000 narration
characters, skips dialogue quotes and returns up to 50 UTF-16 anchored spans.
The latest style report is stored as `latestStyleLint` in the workspace JSON.

## Long-term rules and scene pruning

The long-term rules log is the iOS `WorldBook.longTermRules` string. Two paths
write it through `ApplySummaryUpdate`: the manual `从最近对话归纳规则` action and the
automatic pass after a finished reply. Both build the same pair of messages,
`prompts.ConversationRulesSystem` and
`prompts.LongTermRulesUserMessage(world.LongTermRules, turns)`, send one
non-streaming request bounded by `llm.MakeBudget`, and store the answer with the
keys of the turns that produced it. `pendingUserMessages` drops a turn whose id is
already in `SummarizedMessageIDs`, which `ApplySummaryUpdate` derives from
`SummarySourceMessageKeys`, so a repeated pass never resends covered history.
`maybeAutoSummarize` runs at the end of `finishStream`: when
`autoConversationSummary` is on and the estimated conversation reaches
`conversationSummaryThresholdPercent` of the effective input budget, it starts the
same update silently. `/materials/rules` edits the log directly; a project that is
not open goes through `store.LoadPayload` and `SavePayload`.

Scene detection has a local half and a model half. `hasExplicitSceneBreakPrefix`
recognizes a first line that opens a chapter, act, prologue, epilogue or a
typographic break; an accepted passage with that shape moves `sceneBoundaryOffset`
forward when `autoSceneContextPruning` is on. The adoption extraction asks for an
optional `scene_transition` object. `narrative.SceneTransitionSignal.ShouldAutoPrune`
accepts a shifted scene or a previous layer other than `canon_ongoing`, and
`applySceneShift` then moves the same range and calls `autoPruneMessagesBefore`,
which marks every normal turn before the adopted one `excluded` and stores the
formatted time anchor and neutral bridge as `summaryOnly` on the last of them. The
adopted turn stays normal, so the writer keeps the passage it just accepted.

## Manuscript paging

`internal/core/store/body.go` splits the manuscript into encrypted pages of
32,000 UTF-16 units under `projects/<id>/body.pages/`. A header in
`body.meta.json` keeps the character count, UTF-16 length, chapters, page size,
page count and each page's UTF-16 start, so a surrogate pair can be kept on one
page without breaking the window offset. Opening a large book therefore reads
only the header and the last two pages. The writer keeps those pages in its
editor (`Session.BodyWindow`), and `SaveBodyWindow` rewrites only the suffix
from the window's first page. Pages
before that boundary stay untouched. `SaveNow` writes the page files before
the payload; the payload then carries an empty manuscript and the metadata
holds the counts. If a page or header cannot be read, `Session.BodyError`
blocks saves so an empty buffer cannot replace the original file.

Callers that need the whole text join the prefix pages with the live editor
tail. The reader, prompt assembler for whole-body or anchored requests,
translation copy, style lint, dreaming audit and archive export all use that
path. Tail-only prompts read the two-page window directly. `.frthink` export
hydrates the snapshot with the joined body before encoding, so the archive
shape is unchanged.

## Reader index

`models.ScanChapters` uses the same heading regex as the iOS client and
returns UTF-16 offsets. `models.SplitParagraphs` keeps one non-empty line per
row, so `ui.List` virtualizes a long manuscript instead of building every
paragraph at once. The reader page stores the first visible paragraph offset
in `readerOffset`, and chapter jumps and search reuse that same index.

`RequestSnapshot` is rendered by the prompt-review page. Each snapshot keeps
the exact `LLMMessage` list that was sent, so the page does not rebuild a
prompt from current settings and cannot drift from the real request.

## Testing strategy

`core` tests are pure Go. LLM clients run against `httptest` servers that emit
real SSE frames. Store tests use a temp directory and a fixed AES key. Archive
tests assert the envelope, gzip payload and a full project round trip. App
tests build MyGo view trees with `ui.NewTester`; they catch missing widgets,
invalid bindings and panics without opening a window.
