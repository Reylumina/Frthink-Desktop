# Frthink Writer chat surface — behaviour and state inventory

Source root: `C:\Projects\Frthink\ios\Frthink\Features\Writer\`. References below use the bare file name plus line number. This document lists what the conversation surface does and what it can look like; it does not describe the product's purpose.

Files covered: `WriterController.swift`, `WriterPane+Actions.swift`, `WriterUndo.swift`, `ManuscriptSyncEngine.swift`, `NarrativeCommitCoordinator.swift`, `SceneMemoryBuilder.swift`, `WriterPromptBuilder.swift`. Supporting references from `WriterPane.swift`, `WriterComposerBar.swift`, `WriterMessageBubble.swift`, `RequestSnapshotsSheet.swift`, `ContextPruningSheet.swift`, `Core/Models/Chat.swift`, `Core/Models/Project.swift`, `Core/Store/ProjectSession.swift`.

## 1. Conversation actions

`WriterPane+Actions.swift` builds the long-press menu from `contextMenuSections(for:)` (`WriterPane+Actions.swift:10`), which splits user and assistant menus. Menu items carry `.disabled` while `controller.isBusy` (`WriterPane+Actions.swift:31,56,69,76,92,101`), where `isBusy = isGenerating || isPreparing` (`WriterController.swift:238`).

| Action | Trigger / entry | Data effect | Confirm / undo | Disabled or blocked by |
|---|---|---|---|---|
| Send | Composer send button, `WriterComposerBar.swift:141-148` → `send()` `WriterComposerBar.swift:175-186` → `controller.send` `WriterController.swift:193-203` | Trims text. `start()` snapshots, then persists the user message **before** preparation via `session.addUserMessage` + `saveNow` (`WriterController.swift:379-383`). On commit calls `session.beginAssistantMessage(model:)` (`WriterController.swift:609-611`) | No confirm. Failure paths retract the bubble and restore the instruction through `retractSend` (`WriterController.swift:329-340`) | Returns `false` if text empty or `isGenerating`/`isPreparing`; composer restores text and refocuses (`WriterComposerBar.swift:180-183`). `canSend` also requires `activeProvider != nil` (`WriterComposerBar.swift:159-164`) |
| Continue writing (续写) | Wand button in composer `WriterComposerBar.swift:106-124` → `startContinuation` `WriterPane+Actions.swift:201-204` → `continueWriting` `WriterController.swift:206-215` | `.continueWriting` action; if the last message is a normal assistant message its text becomes `continuationFragment` (`WriterPromptBuilder.swift:289-305`). Adds a new assistant message on commit (`WriterController.swift:623-637`) | No confirm, no undo | Guard `!isGenerating, !isPreparing` (`WriterController.swift:207`); button disabled on the same pair (`WriterComposerBar.swift:122`) |
| Stop / interrupt | Primary composer control switches to `stop.fill` while `isGenerating` (`WriterComposerBar.swift:129-136`) → `controller.stop()` `WriterController.swift:241-258` | If preparing: bumps `prepareGeneration`, cancels `prepareTask` and `prepareAssemblyTask`, sets `isPreparing = false`, **keeps** the persisted user bubble (`WriterController.swift:242-253`). If generating: `stopRequested = true`, `task?.cancel()` | No confirm. Partial output kept, toast "生成已停止，已收到的部分内容保存在原气泡" (`WriterController.swift:1249-1251`); empty output deletes message or variant and toasts "生成已停止" (`WriterController.swift:1252-1259`) | Guard `isGenerating` at `WriterController.swift:255` |
| Regenerate | Assistant menu "重新生成" (`WriterPane+Actions.swift:66-72`) and bubble action (`WriterPane.swift:862-864`) → `regenerate` `WriterController.swift:218-235` | Requires the id to exist and be `.assistant`, else toast "该助手消息已不存在" (`WriterController.swift:220-224`). Clears interrupted flag (`:225`); on commit `session.addVariant(to:)` then streams into the new selected variant (`WriterController.swift:638-657`) | No confirm. Old variant retained; failure deletes the selected variant when `fallbackVariant != nil` (`WriterController.swift:1255-1257,1266-1268,1277-1279`) | Menu item disabled while busy; guard `!isGenerating, !isPreparing` |
| Retry after trimming (budget alert) | Alert button "裁剪正文末尾后重试" `WriterPane.swift:1016-1018` → `retryAfterTrimming` `WriterController.swift:286-326` | Reuses the suspended user bubble (`preparedUserMessageID`), rebuilds via `WriterPromptBuilder.retryAfterTrimming` (`WriterPromptBuilder.swift:366-423`), which trims the body tail and re-prepares | No confirm. On failure retracts the bubble, restores the instruction, sets `errorMessage = "上下文预算信息已过期，请重新发送。"` (`WriterController.swift:299`), or `.cannotTrim`/`.stillTooLarge` error strings (`WriterController.swift:549,558`) | Requires `suspended != nil`; otherwise only closes the alert (`WriterController.swift:287-290`) |
| Rollback to here (回退到此) | Assistant menu `WriterPane+Actions.swift:73-79`; confirm alert `WriterPane.swift:232-236` (`MessageAction.rollback`) → `performRollback` `WriterPane+Actions.swift:329-354` | Stops generation and cancels pending narrative sync (`:333-334`). Finds the previous user message, puts its text in the composer and `composerDraft`, then `session.rollbackToMessage` removes that user message and everything after (`:338-350`); prunes story nodes and does not restore them | Confirm required ("回退到此指令", `WriterPane.swift:140,171`). **No undo path**, unlike withdraw | Menu item disabled while busy; on alert confirm |
| Withdraw user message (撤回) | User menu `WriterPane+Actions.swift:21-27` → `withdrawUserMessage` `WriterPane+Actions.swift:153-177` | Stops generation, cancels narrative sync, moves the message text into composer + draft, `session.withdraw` removes it and all later messages, `pruneStoryNodes` runs | Undo prompt "已撤销指令" restores messages at index and the story snapshot, and restores the previous draft only if the composer still holds the withdrawn text (`WriterPane+Actions.swift:168-176`) | Destructive attribute, but not `.disabled` while busy; the handler stops generation itself (`:154`) |
| Copy | User/assistant menu "复制" (`WriterPane+Actions.swift:17-19,41-43`); bubble action `WriterPane.swift:859` → `copyToClipboard` (`WriterPane+Actions.swift:206-210`) | `UIPasteboard.general.string`; toast "已复制". Empty text returns early | No | Never disabled |
| Insert at cursor (插入到光标处) | Assistant menu `WriterPane+Actions.swift:44-46` → `insertIntoManuscript` `WriterPane+Actions.swift:212-229` | `paragraphSeparated` pads blank lines (`:296-314`), `session.insertIntoManuscript`, moves `cursorOffset` | Prompt "已插入正文" with undo (`WriterPane+Actions.swift:222-228`) via `WriterBodyUndoAction` (`WriterUndo.swift:22-119`) | Entirely swallowed while busy: inserts into the manuscript even during generation (no `isBusy` check), although text does not enter the model context |
| Append to body (追加到正文末尾) | Assistant menu `WriterPane+Actions.swift:47-49`; confirm alert (`WriterPane.swift:139,169,236-238`) → `performMessageAction` `.append` (`WriterPane+Actions.swift:375-386`) | `session.appendToManuscript`, `cursorOffset = manuscriptLength`, register body undo + narrative commit (`registerCommittedBodyUndo` `WriterPane+Actions.swift:254-285`) | Confirm "追加到正文？"; undo prompt "已追加到正文". Undo also calls `NarrativeCommitCoordinator.undoCommit` | Alert confirm; no busy guard inside `performMessageAction` |
| Delete current variant / bubble | Assistant menu, label switches on `variants.count > 1` (`WriterPane+Actions.swift:89-95`); `MessageAction.delete` → `session.deleteSelectedVariant` (`WriterPane+Actions.swift:392-397`) | Removes the selected variant; if only one variant remains the whole message is removed (`ProjectSession.swift:1855-1877`) | Confirm text describes both cases (`WriterPane.swift:174-178`); toast is always "已删除当前版本" (`WriterPane+Actions.swift:397`) even when the bubble was removed | Menu item `.destructive, .disabled` while busy (`WriterPane+Actions.swift:92`) |
| Delete message (user bubble / assistant) | User menu `WriterPane+Actions.swift:28-34`; assistant menu uses `MessageAction.delete` | `session.deleteMessage` (`WriterPane+Actions.swift:398-403`) | Confirm "删除消息？"; no undo; toast "已删除消息" | Disabled while busy |
| Clean up history versions (清理历史版本) | Assistant menu only when `variants.count > 1` (`WriterPane+Actions.swift:81-87`) | `session.keepOnlySelectedVariant` drops all other variants and their reasonings (`ProjectSession.swift:1400-1413`) | Confirm "清理历史版本？" says irreversible (`WriterPane.swift:172-173`); toast "已清理历史版本" | No busy attribute on that item (only the parent menu is reachable while idle in practice) |
| Switch variant | Version switcher `‹ 2/3 ›` under the assistant bubble (`WriterMessageBubble.swift:228-258`), also action `WriterPane.swift:866-868` | `session.selectVariant` changes `selectedVariant` only; reasoning follows the variant (`Chat.swift:58-63`) | No | Chevrons disable at range ends (`WriterMessageBubble.swift:238,253`); the switcher is hidden in selection mode (`:155`) |
| Fold to summary / exclude from model / restore original | Context-pruning submenu (`WriterPane+Actions.swift:99-151`); sheet `ContextPruningSheet.swift:1-120` | `.summaryOnly` stores `prunedSummary`; `.excluded` keeps the message locally but out of the prompt; `.normal` clears the summary (`ProjectSession.swift:1709-1725`) | No confirm for exclude/restore (toast only). Summary sheet has explicit Save and optional model distillation | Items disabled while busy (`WriterPane+Actions.swift:101`) |
| Multi-select delete | Menu "多选消息" `WriterPane.swift:426-433` → `beginSelection` (`WriterPane+Actions.swift:356-361`); selection bar `WriterChatChrome.swift:30-76`; delete routes to `MessageAction.deleteSelected` (`WriterPane+Actions.swift:404-412`) | `session.deleteMessages(ids)`; selection is pruned to the loaded window (`WriterPane.swift:633-638`) | Confirm "删除 N 条消息？" (`WriterPane.swift:144,181-182`); no undo | Entry disabled while busy or when messages are empty (`WriterPane.swift:433`); delete button disabled when `selectedCount == 0 || isBusy` (`WriterChatChrome.swift:64`). Entering selection while generating exits it immediately (`WriterPane.swift:213-215`) |
| Clear conversation | `MessageAction.clearAll` (`WriterPane+Actions.swift:413-419`) | `session.clearConversation()` removes all messages (`ProjectSession.swift:1464-1469`) | Confirm "清空聊天记录？"; irreversible | Not exposed in the menus read; only through `performMessageAction` |
| Extract entities (提取设定) | Assistant menu, only if content is non-blank (`WriterPane+Actions.swift:51-61`) → `extractEntities` (`:179-197`) | Runs `NarrativeViewSupport.refreshEntitiesFromText`; toast reports added/updated counts or "未发现可更新的新设定" | No | Disabled while busy |
| Load earlier conversation | Button above the list when `messages.count > visibleMessageCount` (`WriterPane.swift:546-554`) | `visibleMessageCount += 30`, starting at 15 (`WriterPane.swift:42`) | No | Always available |
| Jump to latest | Floating button when `!isAtBottom` (`WriterPane.swift:679-699`) | Scrolls to the bottom anchor twice (`WriterPane.swift:782-790`) | No | Only visible off-bottom |
| Story choice → composer / send | `StoryChoicesSheet` callbacks (`WriterPane.swift:1086-1097`) | Fills composer and `composerDraft`, or sends directly through `controller.send` | No | Sheet entry disabled while busy (`WriterPane.swift:400`) |
| Undo / redo (body insertion) | Toolbar menu "撤销/重做" bound to `WriterUndoState` (`WriterPane.swift:359-371`); shake and system edit menu go through the same `UndoManager` | `WriterBodyUndoAction.undo/redo` removes or reinserts the block and re-fires `onUndo/onRedo` narrative commit hooks (`WriterUndo.swift:76-118`) | Undo prompt toast for 4 s with a "撤销" button (`WriterPane.swift:713-758`) | Disabled per `canUndo`/`canRedo`; prompt only when the receipt is the last one (`WriterUndo.swift:62-73`) |

Action count: 21 (19 conversation-level, 2 global undo/redo). Variant switching and multi-select are included as conversation actions because they change what the surface shows.

## 2. Long-running states

### 2.1 Controller-observable flags

All are `private(set)` on `@MainActor @Observable WriterController` unless noted.

| Property | Line | Meaning for the surface |
|---|---|---|
| `isGenerating` | `WriterController.swift:19` | From request start (`run` `:744`) until `finish` clears it (`:1230`). Drives the stop button, disables menus, triggers scroll follow (`WriterPane.swift:654-661`) and a light haptic (`:221`) |
| `isPreparing` | `WriterController.swift:49` | Background prompt assembly; composer shows `ProgressView` and placeholder "码字机准备中…" (`WriterComposerBar.swift:137-139,167-169`), continuation disabled |
| `streamingMessageID` | `WriterController.swift:22` | Selects which message renders as the streaming bubble (`WriterPane.swift:831`); set to nil on finish triggers `settleAtBottom` (`:662-669`) |
| `streamingText` | `WriterController.swift:25` | Current accumulated display text |
| `streamingCharacterCount` | `WriterController.swift:28` | Shown as "N 字" in the streaming header (`WriterMessageBubble.swift:343`) |
| `displayTick` | `WriterController.swift:31` | Frame-coalesced tick; the scroll follower observes only this (`WriterChatChrome.swift:95`) |
| `streamingReasoning` | `WriterController.swift:34` | Reasoning text, throttled to 250 ms (`WriterController.swift:1126-1133`) |
| `streamingReasoningCharacterCount` | `WriterController.swift:37` | Drives the collapsed reasoning header ("思考过程（N 字）", `WriterMessageBubble.swift:457-459`) |
| `activeToolStatus` | `WriterController.swift:52` | Read-tool loop status string, rendered above the composer by `WriterToolStatusLine` (`WriterPane.swift:1140-1149`) |
| `budgetAlert` | `WriterController.swift:68` | Non-nil presents the context-budget alert (`WriterPane.swift:1013-1028`) |
| `instructionToRestore` | `WriterController.swift:71` | One-shot text handed back to the composer after a failed retry; consumed via `consumeInstructionToRestore` (`:74-77`, observed at `WriterPane.swift:216-220`) |
| `stopRequested` (private) | `WriterController.swift:144` | User stop flag, treated as cancellation at finish |
| `backgroundExpired` (private) | `WriterController.swift:97` | Set by the background-task expiry handler; finish marks the message interrupted (`:1200-1206`) |
| `suspended` (private) | `WriterController.swift:127` | Send suspended by the budget alert; **does not affect `isBusy`** |
| `autoSummarizing` (private) | `WriterController.swift:42` | Prevents overlapping background summarisation; invisible |

`isBusy = isGenerating || isPreparing` (`WriterController.swift:238`) is the single gate used by menus, toolbar, selection, story choices, POV picker and model picker.

### 2.2 Surface states

| State | How it is entered | What the user sees | Exit |
|---|---|---|---|
| Idle / empty conversation | No messages | Empty state icon + "从这里开始写" (`WriterPane.swift:812-823`) | Any message |
| Idle with history | Messages exist, nothing running | Bubbles, composer send enabled when provider configured and text non-blank | Send / continue |
| Preparing | `start()` after snapshot (`WriterController.swift:401-468`) | Spinner in the primary control, placeholder "码字机准备中…", tool status line hidden | Commit → streaming, error, or stop |
| Preparing cancelled | `stop()` while `isPreparing` (`WriterController.swift:242-253`) | Returns to idle immediately; the user bubble already in the transcript stays with no reply | — |
| Streaming (text) | `run()` sets buffers and `isGenerating` (`WriterController.swift:744-763`) | Streaming bubble: badge + "创作中" + right-aligned "N 字" (`WriterMessageBubble.swift:336-349`); "……" until first text (`:363-367`) | Finish |
| Streaming (reasoning first) | `.reasoning` events (`WriterController.swift:1078-1081`) | Collapsed reasoning disclosure with character count, expandable (`WriterMessageBubble.swift:354-361,416-442`) | Finish persists it into the message |
| Tool loop running | Round produced tool calls; `activeToolStatus` set (`WriterController.swift:867`) | Status line above composer: "正在回查前文…" / "正在查阅设定档案…" / "正在回看前文对话…" / "正在检索前文…" / "正在查阅设定…" (`WriterController.swift:1002-1014`) | Cleared on next text delta (`:938,942`), round end (`:848,860`), or finish |
| Tool loop capped | `round == NarrativeReadTools.maxStepsPerTurn` forces `tools = nil` (`WriterController.swift:836-840`) | No explicit UI; generation continues without tools | Finish |
| Budget-suspended | `estimatedInputTokens > effectiveInputBudget` (`WriterController.swift:560-575`) | Alert "上下文预算不足" with three buttons (`WriterPane.swift:1015-1028`); composer stays enabled | Trim-retry, inspect prompt, or cancel |
| Stopped with partial output | Stop with non-empty content | Normal completed bubble; toast "生成已停止，已收到的部分内容保存在原气泡" (`WriterController.swift:1249-1251`) | — |
| Stopped without output | Stop before any content | New message deleted or selected variant removed; toast "生成已停止" (`WriterController.swift:1252-1259`) | — |
| Failed | Non-cancellation error from stream/assemble | Message deleted (new) or selected variant removed; `store.errorMessage` shown by the app-level error surface (`WriterController.swift:1263-1270`) | Next send |
| Empty response | Model returned only reasoning/no text | Treated as failure: bubble deleted, `errorMessage = "模型没有返回正文内容，请检查模型是否支持流式输出。"` (`WriterController.swift:1274-1281`) | Next send |
| Interrupted badge | `payload.interruptedMessageIDs` contains the id; shown as "已中断" pill (`WriterMessageBubble.swift:175-182`) | Accent pill next to model name | Cleared by `regenerate` (`WriterController.swift:225`) |
| Partial output after background expiry | Background time expired → `stop()` → `backgroundExpired` (`WriterController.swift:1179-1181`) | Same as stopped, plus interrupted badge via finish `defer` (`:1200-1206`) | — |
| Selection mode | Multi-select entry or long-press path | Bottom bar replaced by `WriterSelectionBar` (`WriterPane.swift:973-998`), checkmarks on bubbles (`WriterMessageBubble.swift:71-81`), context menu suppressed (`WriterPane.swift:898-907`) | Done, or generation start (`:213-215`) |
| Scrolled away from bottom | User drags down >10 pt (`WriterPane.swift:602-609`) or bottom sentinel leaves the viewport (`:847-853`) | "回到最新" floating button (`:679-699`); streaming auto-follow pauses (`WriterChatChrome.swift:95-103`) | Button, message count change, or generation start |
| Settling after finish | `streamingMessageID` becomes nil (`WriterPane.swift:662-669`) | Two-pass scroll to bottom; suppresses the off-bottom flag (`WriterPane.swift:850`) | 60 ms |
| Undo prompt visible | Insert/append/withdraw success | Floating capsule with text and "撤销" above the composer (`WriterPane.swift:713-758`) | 4 s timer or tap |

Per-message modifiers that change a completed bubble: `contextMode` `.normal` / `.summaryOnly` / `.excluded` (opacity 1 / 0.72 / 0.55 and a status pill, `WriterMessageBubble.swift:123-127,152-158,195-205`), `hasBranches` (variant switcher and "n/m" counter, `:187-191`), `reasoning` present (collapsed block, `:144-152`), empty content ("（空回复）", `:209-214`).

Long-running state count: 18 states (14 surface states with distinct presentation + 4 terminal/transient variants counted within them), 16 controller flags, 5 per-message modifiers.

## 3. Per-turn metadata available to the UI

| Datum | Source | Currently displayed? |
|---|---|---|
| Model name | `ChatMessage.model` (`Chat.swift:31`), written on finish (`WriterController.swift:1250,1284` → `ProjectSession.swift:1800-1809`) | Yes, in the bubble header (`WriterMessageBubble.swift:169-174`) and the toolbar (`WriterPane.swift:932-944,965-971`) |
| Created timestamp | `ChatMessage.createdAt` (`Chat.swift:29`) | No, not shown in the bubble; shown in request snapshots (`RequestSnapshotsSheet.swift:61-64`) |
| Reasoning text | `variantReasonings[selectedVariant]` (`Chat.swift:32-63`) | Yes, collapsed by default with character count |
| Variant index and count | `selectedVariant`, `variants` | Yes, `‹ n/m ›` and header "n/m" |
| Interrupted flag | `interruptedMessageIDs` (`Project.swift:187`) | Yes, "已中断" pill |
| Context mode and summary | `contextMode`, `prunedSummary` (`Chat.swift:35-37`) | Yes, pill + "发给模型的摘要：…" preview (`WriterMessageBubble.swift:137-143`) |
| Live character count | `streamingCharacterCount` | Yes |
| Live reasoning character count | `streamingReasoningCharacterCount` | Yes |
| Tool status | `activeToolStatus` | Yes, status line |
| Estimated input tokens | `RequestSnapshot.estimatedInputTokens` | Only inside 提示词回看 (`RequestSnapshotsSheet.swift:158-160`) |
| Input budget / context window / output reserve | `RequestSnapshot.inputBudgetTokens/modelContextWindowTokens/outputReserveTokens` | Only inside 提示词回看 and the budget alert (`WriterController.swift:147-161`) |
| Omitted history count | `RequestSnapshot.omittedHistoryMessages` | Only inside 提示词回看, warning tone (`RequestSnapshotsSheet.swift:81-85`) |
| Prompt source ids | `RequestSnapshot.sourceIds` | Only inside 提示词回看 (`RequestSnapshotsSheet.swift:86-91,163-178`) |
| Prompt cache hit stats | `LLMTokenUsage.currentCacheStats()` | Only inside 提示词回看 (`RequestSnapshotsSheet.swift:18-20,100-152`) |
| Elapsed time | none | No elapsed-time field exists in the controller |
| Token counts per message | none | Per-turn tokens exist only as request snapshots |
| Request snapshots | `payload.requestSnapshots` (`Project.swift:88-120`), recorded per request (`ProjectSession.swift:1890-1915`) | Yes, list + detail sheet; capped at 30 entries / 200k estimated tokens (`ProjectSession.swift:1919-1933`) |

## 4. State that survives a restart

| State | Where it lives | Notes |
|---|---|---|
| Composer draft | `payload.composerDraft` (`Project.swift:172`) | Written only on keyboard dismissal, send, or page disappear (`WriterComposerBar.swift:71-82,152-157`); restored on appear if the composer is empty (`WriterPane.swift:293-295`). Also overwritten by withdraw/rollback (`WriterPane+Actions.swift:159,341`) |
| Messages, variants, reasonings, context modes | `payload.messages` | `ChatMessage` is `Codable` (`Chat.swift:18-41`) |
| Interrupted markers | `payload.interruptedMessageIDs` (`Project.swift:187`) | A message still marked generating at load becomes interrupted via `recoverInterruptedGeneration` (`Project.swift:274-283`, called at `ProjectSession.swift:306`) |
| Generating id | `payload.generatingMessageID` (`Project.swift:185`) | Written at `beginGeneration` and a synchronous save fires at request start (`WriterController.swift:764-766`), so a process kill leaves the "generating" marker for recovery |
| Scene boundary / continuation anchor / body send range | `payload.sceneBoundaryOffset`, `continuationAnchor`, `bodyPrompt*` | Restored into the prompt snapshot (`WriterController.swift:494-516`) |
| Request snapshots | `payload.requestSnapshots` | Persisted with the payload |
| Body append receipts (≤100) | `payload.bodyAppendReceipts` (`ProjectSession.swift:1527-1530`) | Supports undo after restart within the last 100 inserts |
| Narrative workspace / story graph | `session.narrativeWorkspace` | Committed prose nodes, pending sync queue, pyramid |
| Scroll position | view-local `@State` (`WriterPane.swift:36,53,57`) | **Not persisted**; the page always starts at the bottom (`WriterPane.swift:619-630`) |
| Reasoning expanded state | `expandedReasoningIDs` (`WriterPane.swift:43`) | **Not persisted**; collapsed after relaunch |
| Loaded message window | `visibleMessageCount` (`WriterPane.swift:42`) | Not persisted; resets to 15 |
| Last error | `store.errorMessage` / `store.toast` (`AppStore`) | App-level, not stored in the project file |

## 5. Guards, preconditions, cancellation

| Condition | Enforced at | Consequence |
|---|---|---|
| Send needs non-blank trimmed text | `WriterController.swift:195`; also `WriterComposerBar.swift:176-177` | Returns false; text restored |
| Send/continue/regenerate require idle | `WriterController.swift:195,207,219` | Silently returns; composer still clears and restores text because `send` returns false |
| Active provider configured | `activeClient` throws `LLMError.notConfigured` (`WriterController.swift:707-713`) | `start` catches, sets `errorMessage`, returns false (`:470-473`) |
| Regenerate target is an assistant message | `WriterController.swift:220-224` | Toast "该助手消息已不存在" |
| Commit-time regenerate target still exists | `WriterController.swift:639-644` | Toast, generation not started (new variant not added) |
| Prompt assembly must complete for the current generation token | `prepareGeneration` comparison (`WriterController.swift:439,453-455`) | Stale preparation results are dropped silently |
| Budget must fit output reservation | `PromptBudget.make` throws (`WriterController.swift:719-728`) | Caught in `finishPreparation` (`:526-539`): retract bubble, error message |
| Over-budget prompt suspends rather than aborts | `WriterController.swift:560-575` | The user bubble stays; alert shown |
| Background time expiry stops generation | `beginBackgroundTask` handler (`WriterController.swift:1171-1183`) | `backgroundExpired = true` then `stop()`; finish marks interrupted |
| Leaving the page or losing the active project | `handleDisappear` checks `RootView.activeProjectKey` after 2 s and calls `stop()` (`WriterPane.swift:341-351`) | Background project switch cancels generation; tab switches are documented as not doing so (`:341`) |
| App goes to background | `scenePhase == .background` → `controller.checkpoint(session:)` (`WriterPane.swift:256-261`) | Flushes pending delta and schedules a checkpoint |
| Selection vs generation | `WriterPane.swift:213-215` | Starting generation exits selection mode |
| Withdraw and rollback cancel narrative sync | `NarrativeCommitCoordinator.cancelPendingSync(projectID:)` (`WriterPane+Actions.swift:155,334`; `NarrativeCommitCoordinator.swift:213-216`) | Cancels the background commit-delta task for that project |

What cancels what: `stop()` during preparation cancels both the outer `prepareTask` and the detached `prepareAssemblyTask`; during generation it cancels `task` and `summaryTask`. Cancellation is converted to a normal finish by `stopRequested` or `error.isLLMCancellation` (`WriterController.swift:1246-1260`).

## 6. Counters, budgets and warnings a desktop client must surface

| Signal | Definition | Where surfaced |
|---|---|---|
| Input budget | `min(inputBudget, contextWindow - outputBudget - 1024)` via `PromptBudget.make` (`WriterController.swift:715-728`) | Budget alert text (`WriterController.swift:154-160`) |
| Estimated prompt tokens | `TokenEstimator.estimate(messages:)` after assembly (`WriterPromptBuilder.swift:252,355`) | Budget alert, request snapshots |
| Output reserve | `plan.outputBudget` sent as `maxTokens` (`WriterController.swift:773`) | Budget alert, request snapshots |
| Context window | `settings.contextWindowTokens` or model table (`WriterController.swift:720-722`) | Budget alert, request snapshots |
| Omitted history | `trimHistory` returns `omitted` (`WriterPromptBuilder.swift:475-526`) | Snapshot warning "丢弃 N 条" |
| Body tail scope | `bodyPromptSendWhole`, `bodyPromptTailCodePoints`, scene boundary, continuation anchor (`WriterPromptBuilder.swift:430-468`) | Body range sheet, scene boundary sheet (not part of the controller) |
| Trim retry result | `.cannotTrim` / `.stillTooLarge(characters:)` / `.prepared` (`WriterPromptBuilder.swift:60-66`) | Error messages at `WriterController.swift:549,558` |
| Scene memory quota | 3 local + 2 cross-line plot threads, max 5 (`SceneMemoryBuilder.swift:74-97`); 4 epistemic gaps (`:31-34`); 3 BM25 recalls, 500 tokens (`:45-62`) | Not shown in the chat surface; visible only in request snapshots' message text |
| Auto-summarisation threshold | `conversationSummaryThresholdPercent` compared against used/limit (`WriterController.swift:1294-1310`) | Silent; success appends summarized ids, failure toasts `error.localizedDescription` (`:1342-1345`) |
| Auto scene pruning | `extractAndApplyDelta` sets the scene boundary and calls `autoPruneMessagesBefore`, then toasts "检测到换场，已自动收起前场上下文" (`NarrativeCommitCoordinator.swift:510-529`) | Toast; messages flip to `.summaryOnly`/`.excluded` pills |
| Background cold-sync failure | `scheduleColdDeltaSync` catch | Toast "后台世界更新失败，可稍后在世界核查中重试" (`NarrativeCommitCoordinator.swift:397-400`) |
| Manuscript sync progress (not chat, library-level) | `ManuscriptSyncProgress` with `completedChunks/totalChunks/entitiesAdded/eventsUpdated/threadsUpdated/stageLabel` (`ManuscriptSyncEngine.swift:17-40`); stages "提取档案" (`:232`), "提取剧情" (`:290`), "实体去重" (`:435`), "整理档案" (`:601`) | No chat-surface consumer; a desktop port that runs full-book sync needs its own progress UI |
| Undo availability | `WriterUndoState.canUndo/canRedo/undoTitle/redoTitle` (`WriterUndo.swift:143-190`) | Menu items (`WriterPane.swift:359-371`) |

## 7. Points where the code disagrees with itself, or is ambiguous

1. **Sticky caches for events and worldbooks are never refreshed on the narrative path.** `WriterController.updateStickyCaches` consumes `matchedEventIDs` / `matchedWorldbookIDs` (`WriterController.swift:601-605`), but `buildWithNarrativeOrchestrator` returns them as empty literals (`WriterPromptBuilder.swift:356-357`) for every request whose snapshot carries a `narrativeWorkspace`, which `promptSnapshot` always provides (`WriterController.swift:489-513`). `stickyEventTurns` and `stickyWorldbookTurns` therefore only decay.
2. **`omittedHistoryMessages` is hard-coded to 0 on the narrative path** (`WriterPromptBuilder.swift:354`) while the non-narrative path computes it (`:252`) and the UI renders a warning above zero (`RequestSnapshotsSheet.swift:81-85`). Under normal operation the "丢弃 N 条历史消息" warning can never appear.
3. **Stop during preparation leaves an unanswered user bubble.** `stop()` deliberately does not restore the instruction (`WriterController.swift:249-253`, comment "这里不再把它吐回输入框"), while a preparation error retracts the same bubble and restores the text (`:445-449`), and budget cancel does the same (`:264-273`). The same user action (abort) produces three different transcript outcomes.
4. **Budget suspension does not set `isBusy`.** `suspended` is a separate private field (`WriterController.swift:127`) and `isBusy` only reads generating/preparing (`:238`). While the alert is up the composer is enabled and `send()` passes its guards, so a second instruction can start while the first remains suspended; nothing in `start()` checks `suspended != nil`.
5. **User stop with partial text never sets the interrupted badge.** `markInterrupted` runs only when `backgroundExpired` (`WriterController.swift:1200-1206`) or on crash recovery (`Project.swift:274-283`); the user-stop path calls `finishAssistantMessage` without it (`:1249-1251`). The "已中断" pill therefore means "system/OS interrupted", not "user interrupted", although the strings and flags are similar.
6. **Delete-variant toast is wrong when the bubble disappears.** `performMessageAction(.delete)` always toasts "已删除当前版本" (`WriterPane+Actions.swift:397`), but `deleteSelectedVariant` removes the whole message when `variants.count <= 1` (`ProjectSession.swift:1855-1862`).
7. **Rollback has no undo while withdraw does.** Withdraw snapshots messages and story nodes and offers an undo prompt (`WriterPane+Actions.swift:162-176`); `performRollback` prunes the same story nodes and offers no recovery (`:329-354`).
8. **Regenerate failure with a nil fallback variant leaves an empty variant.** All three failure branches delete the variant only `if fallbackVariant != nil` (`WriterController.swift:1255-1257,1266-1268,1277-1279`). `fallbackVariant` is derived from `fallbackVariant(for:)`, which returns nil when the index is out of range (`:678-686`) — whether that is reachable after the `commit` re-check (`:639-644`) is unclear.
9. **Live character counter goes backwards between tool rounds.** `resetRoundStreamingBuffers` zeroes `streamingText` / `streamingCharacterCount` when a round produced text before tool calls (`WriterController.swift:864-866,988-1000`), so "N 字" drops mid-generation and the session message content is cleared (`ProjectSession.swift:1792-1798`).
10. **Character count unit differs inside one error string.** `retryAfterTrimming` reports `characters: trimmed.count` (`WriterPromptBuilder.swift:422`) but sets `explicitBodyRange = .tail(count: trimmed.unicodeScalars.count)` (`:416`). The user-visible "只保留正文末尾 N 字" number (`WriterController.swift:558`) and the actual tail limit can differ for non-BMP text.
11. **`stop()` cancels an unrelated background summary even when idle.** `summaryTask?.cancel()` runs before the `isGenerating` guard (`WriterController.swift:254-255`), so pressing stop in a state where generation already ended cancels the auto-summarisation pass.
12. **`displayTick` resets to 0 at each request** (`WriterController.swift:751`) while otherwise incrementing with `&+=` (`:998,1139`), so a follower that treats it as a monotonic counter will see a backwards step.
13. **`activeToolStatus` after a round that returns no tool calls is cleared only on specific branches** (`WriterController.swift:848,860,874-877`); the status is not cleared at the top of the next round, so a very fast subsequent round could briefly show the previous status. Whether that is visible depends on the 33–100 ms display interval (`:102-113`).
14. **"Extract entities" is not guarded by `isBusy` at the action level** (`WriterPane+Actions.swift:179-197`); only the menu item is disabled. Any other caller would run it during generation.
15. **The budget alert remains described as a "send" while the send is suspended.** `BudgetAlert.message` says "可以只把正文末尾的部分发给模型后重试" (`WriterController.swift:158`) even for the `.continuation` and `.regenerate` pending actions, where no user instruction exists to re-enter.

Items 3, 4, and 8 are the ones a desktop port must decide explicitly rather than copy: the iOS controller has no state that says "a send is waiting on the user" other than the private `suspended` member and the presence of `budgetAlert`.
