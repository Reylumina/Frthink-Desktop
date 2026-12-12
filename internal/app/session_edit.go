package app

import (
	"strings"
	"unicode/utf8"

	"frthink/internal/core/models"

	"github.com/egoist/mygo/ui/editor"
)

// Insert puts an assistant reply into the manuscript at the caret and
// records a receipt so the insertion can be undone. The caret ends after the
// inserted text, as it does when the author types there.
func (s *Session) Insert(a *App, message models.ChatMessage) {
	text := message.Content()
	if strings.TrimSpace(text) == "" {
		return
	}
	a.requestAgentApproval("body", "写作 Agent 请求将本轮回复插入正文光标处，是否批准？", func() {
		s.applyInsert(a, text)
	})
}

func (s *Session) applyInsert(a *App, text string) {
	body := s.Editor.String()
	cursor := s.EditorState.Cursor()
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(body) {
		cursor = len(body)
	}
	for cursor > 0 && cursor < len(body) && !utf8.RuneStart(body[cursor]) {
		cursor--
	}
	location := s.manuscriptOffset() + utf16Length(body[:cursor])
	if s.Payload.SceneBoundaryOffset != nil && location < *s.Payload.SceneBoundaryOffset {
		*s.Payload.SceneBoundaryOffset += utf16Length(text)
	}
	s.Editor.Edit(editor.Edit{Start: cursor, End: cursor, Text: text})
	after := cursor + len(text)
	s.EditorState.SetSelections(editor.Selection{Anchor: after, Head: after})
	receipt := models.BodyAppendReceipt{
		ID:        models.NewID(),
		Location:  location,
		Text:      text,
		CreatedAt: models.Now(),
	}
	s.Payload.BodyAppendReceipts = append(s.Payload.BodyAppendReceipts, receipt)
	s.Payload.LastBodyAppendUndo = &receipt
	s.Payload.LastBodyAppendRedo = nil
	s.scheduleSave(a)
	a.Toast("已插入正文")
}

// AppendToManuscript puts a reply after the last character of the manuscript, which is
// what iOS appendToManuscript does. It shares the receipt and undo path with Insert.
func (s *Session) AppendToManuscript(a *App, message models.ChatMessage) {
	text := message.Content()
	if strings.TrimSpace(text) == "" {
		return
	}
	a.requestAgentApproval("body", "写作 Agent 请求将本轮回复追加到正文末尾，是否批准？", func() {
		s.applyAppendToManuscript(a, text)
	})
}

func (s *Session) applyAppendToManuscript(a *App, text string) {
	body := s.Editor.String()
	if !strings.HasSuffix(body, "\n\n") {
		if strings.HasSuffix(body, "\n") {
			text = "\n" + text
		} else if body != "" {
			text = "\n\n" + text
		}
	}
	end := len(body)
	location := s.manuscriptOffset() + utf16Length(body)
	if s.Payload.SceneBoundaryOffset != nil && location < *s.Payload.SceneBoundaryOffset {
		*s.Payload.SceneBoundaryOffset += utf16Length(text)
	}
	s.Editor.Edit(editor.Edit{Start: end, End: end, Text: text})
	after := end + len(text)
	s.EditorState.SetSelections(editor.Selection{Anchor: after, Head: after})
	receipt := models.BodyAppendReceipt{
		ID:        models.NewID(),
		Location:  location,
		Text:      text,
		CreatedAt: models.Now(),
	}
	s.Payload.BodyAppendReceipts = append(s.Payload.BodyAppendReceipts, receipt)
	s.Payload.LastBodyAppendUndo = &receipt
	s.Payload.LastBodyAppendRedo = nil
	s.scheduleSave(a)
	a.Toast("已追加到正文")
}

// UndoInsert removes the last insertion when the text still matches.
func (s *Session) UndoInsert(a *App) {
	receipt := s.Payload.LastBodyAppendUndo
	if receipt == nil {
		return
	}
	text := s.Editor.String()
	localLocation := receipt.Location - s.manuscriptOffset()
	if localLocation < 0 || localLocation > utf16Length(text) {
		a.Toast("这次插入位于当前编辑窗口之前，无法撤销")
		return
	}
	start := byteOffsetForUTF16(text, localLocation)
	end := start + len(receipt.Text)
	if start < 0 || end > len(text) || text[start:end] != receipt.Text {
		a.Toast("正文已变化，无法撤销这次插入")
		return
	}
	s.Editor.Edit(editor.Edit{Start: start, End: end})
	if s.Payload.SceneBoundaryOffset != nil && receipt.Location < *s.Payload.SceneBoundaryOffset {
		next := *s.Payload.SceneBoundaryOffset - utf16Length(receipt.Text)
		if next < 0 {
			next = 0
		}
		s.Payload.SceneBoundaryOffset = &next
	}
	s.Payload.LastBodyAppendUndo = nil
	s.Payload.LastBodyAppendRedo = receipt
	for i := len(s.Payload.BodyAppendReceipts) - 1; i >= 0; i-- {
		if s.Payload.BodyAppendReceipts[i].ID == receipt.ID {
			s.Payload.BodyAppendReceipts = append(s.Payload.BodyAppendReceipts[:i], s.Payload.BodyAppendReceipts[i+1:]...)
			break
		}
	}
	s.scheduleSave(a)
	a.Toast("已撤销插入")
}

// RedoInsert restores the insertion removed by the last UndoInsert, at the
// same UTF-16 location, and moves the caret after it.
func (s *Session) RedoInsert(a *App) {
	receipt := s.Payload.LastBodyAppendRedo
	if receipt == nil {
		return
	}
	text := s.Editor.String()
	localLocation := receipt.Location - s.manuscriptOffset()
	if localLocation < 0 || localLocation > utf16Length(text) {
		a.Toast("这次插入位于当前编辑窗口之前，无法重做")
		return
	}
	start := byteOffsetForUTF16(text, localLocation)
	if start < 0 || start > len(text) {
		a.Toast("无法定位这次插入")
		return
	}
	if strings.HasPrefix(text[start:], receipt.Text) {
		a.Toast("正文里已经有这段插入")
		return
	}
	s.Editor.Edit(editor.Edit{Start: start, End: start, Text: receipt.Text})
	after := start + len(receipt.Text)
	s.EditorState.SetSelections(editor.Selection{Anchor: after, Head: after})
	if s.Payload.SceneBoundaryOffset != nil && receipt.Location < *s.Payload.SceneBoundaryOffset {
		*s.Payload.SceneBoundaryOffset += utf16Length(receipt.Text)
	}
	found := false
	for _, item := range s.Payload.BodyAppendReceipts {
		if item.ID == receipt.ID {
			found = true
			break
		}
	}
	if !found {
		s.Payload.BodyAppendReceipts = append(s.Payload.BodyAppendReceipts, *receipt)
	}
	s.Payload.LastBodyAppendUndo = receipt
	s.Payload.LastBodyAppendRedo = nil
	s.scheduleSave(a)
	a.Toast("已重做插入")
}
