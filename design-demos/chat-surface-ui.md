# Chat surface inventory · iOS writer as the reference

Source of truth: `C:\Projects\Frthink\ios\Frthink\Features\Writer`. Every claim below carries the file and line it came from. This document lists what the conversation screen has to express; it does not propose a look.

## 1. Layout constants that the surface depends on

| What | Value | Where |
|---|---|---|
| Conversation column cap | 720 pt | WriterPane.swift:567 (`Theme.Layout.chatMaxWidth`) |
| Answer column cap | font size × 36 | WriterPane.swift:761 (`WriterTypography.bodyMaxWidth`) |
| User bubble cap | 80% of the measured column | WriterPane.swift:770, WriterTypography.userBubbleWidthRatio |
| Reading margin | `Theme.Layout.readingMargin` on both sides | WriterPane.swift:574 |
| Message list spacing | `Theme.Spacing.l` between turns | WriterPane.swift:545 |
| Visible window | last 15 messages, +30 per "load earlier" | WriterPane.swift:42, 546-554 |
| Scroll indicators | hidden | WriterPane.swift:598 |

The two caps are separate on purpose: the answer column is narrower than the conversation column, so prose stays at a readable measure while user bubbles may run wider.

## 2. The four regions of the screen

1. Toolbar (WriterPane.swift:266-287): the title carries the book name over the active model name (932-944); tapping it opens the provider picker (912-930). Trailing actions are 正文 (opens the manuscript sheet) and a ⋯ menu.
2. Message list (541-676): a windowed VStack inside a ScrollView, with a bottom sentinel that marks "the reader is at the newest content" (840-854).
3. Status line above the composer (199, 1140-1149): a single progress row, present only while a tool status exists.
4. Bottom bar (974-998): either the composer or, in selection mode, a selection bar. Height is measured and used as the inset for overlays (31, 202-206, 707-710).

Overlays that float above the list, each with its own layer: the "jump to latest" button, the undo prompt, alerts, sheets, and the budget alert.

## 3. Message roles and their visible differences

| Role | Rendering | Where |
|---|---|---|
| system | centered caption line, secondary ink | 87-92 |
| user | filled bubble, inverted text, justified, ≤80% column, no border or shadow | 96-132 |
| assistant | no surface at all: badge + model name header, then body prose | 134-164 |

Assistant header carries: the 码字机 badge, the model id, an 已中断 pill (accent on accent-soft), a context-mode pill, and `n/m` when variants exist (166-193).

Context mode is part of the message model, not the view: `normal`, `summaryOnly` (pill 仅发摘要, shows the summary that was actually sent, body dimmed to 0.72), `excluded` (pill 不发给模型, dimmed to 0.55 and the user bubble drops to 0.55 opacity) — 123-127, 137-143, 154, 196-205.

## 4. Per-turn actions (all in the long-press menu, none permanently visible)

`WriterMessageActions` (8-19) with wiring at 857-873:

| Action | Effect |
|---|---|
| copy | clipboard |
| insert | insert into the manuscript at the cursor |
| append | append to the end of the manuscript; asks for confirmation; undoable via the undo prompt |
| regenerate | re-runs the turn |
| rollback | restores that instruction to the composer and deletes the branch after it; destructive confirm |
| selectVariant | switches among candidate variants in place |
| cleanupVersions | keeps only the shown variant; destructive confirm |
| deleteVariant | deletes only the shown variant |
| beginSelection / toggleSelection | enters or extends multi-select |

Each destructive action has its own confirm title and body text (137-186); the confirmation is one shared alert container (228-238).

## 5. Selection mode

Entered from the ⋯ menu, which selects the newest message (426-433). The composer is replaced by a selection bar with select-all, a live count, delete and done (30-76, 974-993). Selection is pruned to the loaded window whenever the message list changes (633-638). Entering generation exits selection (213-215). In selection mode the long-press menus are suppressed and every row shows a checkmark overlay (71-81, 899-907).

## 6. Composer states

| State | Visible result | Where |
|---|---|---|
| empty, provider configured | placeholder 告诉码字机你的创作想法… | 166-173 |
| no provider | placeholder 先在设置里添加 AI 服务商; send disabled | 159-173 |
| preparing | placeholder 码字机准备中…; primary control becomes a spinner | 137-139, 167 |
| generating | primary control becomes stop; continuation disabled | 129-136, 122 |
| text present, idle | send enabled at 34 pt accent circle | 141-147, 263-288 |
| send fails | text restored into the field and the field refocused | 175-186 |
| keyboard open (iOS only) | circular dismiss control appears beside the field | 59-64, 86-103 |

The field is 1 to 5 lines (49-51). The draft is written back to `session.payload.composerDraft` only on blur or disappearance, so typing does not churn the store (151-157, 71-83).

## 7. Streaming states

- Streaming is a different view, not a flag on the bubble: `WriterStreamingBubble` (310-381), chosen per message id at 831-835.
- Its header shows 创作中 plus a live character count with a numeric transition (336-349).
- An empty first frame renders `……` so the bubble never collapses (363-367).
- Text is committed at 33 ms intervals, one frame per commit, and only this view subscribes (306-309, 95-103).
- Reasoning streams in its own collapsible block, default folded, header shows only the character count until opened (354-361, 415-442, 445-482).
- Completion swaps the streaming bubble for the finished one at the same width, so wrapping does not jump (662-669, 828).

## 8. Scroll behaviour that the design has to survive

- Anchoring depends on content height versus viewport: short content aligns top, long content aligns bottom (534-539).
- Following pauses when the reader drags up, and resumes only when the bottom sentinel is visible again (602-609, 840-854).
- Sending a message uses the emphasis motion; layout changes use the layout motion (644-652).
- Shrinking the content (delete, rollback) always returns to the bottom (639-642).
- "回到最新" appears only while the reader is away from the bottom (678-699), and the jump re-aligns twice to survive momentum scrolling (781-790).

## 9. Sheets reachable from the conversation

manuscript, materials, request snapshots (提示词回看), body range (正文发送范围), scene boundary (换场起点), style lint (行文观感), story graph (剧情线), story choices (剧情走向), per-message prune summary (71-97, 1047-1101). Story choices can either fill the composer or send directly (1086-1097).

## 10. Cross-cutting state the surface shows

- Budget alert: three choices — trim the body tail and retry, open the prompt snapshot, cancel; the pending instruction is held by the controller and, when a retry fails, restored into the composer (1015-1028, 216-220).
- Undo prompt: an ephemeral capsule above the composer with a single 撤销 action, cleared after 4 seconds (109-114, 712-758).
- Continuation anchor: either 放置续写锚 or 取消续写锚点 in the ⋯ menu, depending on whether an anchor exists (460-474).
- POV picker: 全知 plus enabled characters, disabled while busy (402-412, 477-517).
- Haptics and toasts accompany send, append and view switches (221-222, 1013, 510-514).

## 11. What is disabled while generating

Header 正文 button, ⋯ menu items that mutate state, selection entry, import, export, POV, anchor changes, and continuation. Model switching is disabled too (929). The composer's send becomes stop. This is the single most important rule to express visually: one busy flag (or a small busy enum) gates almost every control on the surface.

## 12. Open questions for the desktop port

1. iOS uses sheets for the manuscript because the phone has no room; the desktop already uses routed pages. Which of the nine sheets become pages, which become panels, and which stay modal?
2. iOS hides per-turn actions behind a long press because a phone has no hover. On the desktop the same actions could be hover-revealed on the turn; they must not become a permanent icon row per message.
3. The context-mode pills (仅发摘要, 不发给模型) exist in the model but the desktop must show them per turn, or the author cannot tell what was sent.
4. Variant switching (`n/m` plus arrows) is a first-class state on iOS; check the desktop exposes it.
5. Streaming character count, reasoning fold and elapsed states all need a desktop equivalent that does not reflow the turn at completion.
