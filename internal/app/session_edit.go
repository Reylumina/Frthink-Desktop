package app

import (
	"slices"
	"strings"
	"unicode/utf8"

	"frthink/internal/core/models"
	"frthink/internal/plaintext"
)

// Insert puts an assistant reply into the manuscript at the caret and
// records a receipt so the insertion can be undone. The caret ends after the
// inserted text, as it does when the author types there.
func (s *Session) Insert(a *App, message models.ChatMessage) {
	text := message.Content()
	if strings.TrimSpace(text) == "" {
		return
	}
	a.requestAgentApproval(agentApprovalBody, "写作 Agent 请求将本轮回复插入正文光标处，是否批准？", func() {
		s.applyInsert(a, text)
	})
}

func (s *Session) applyInsert(a *App, text string) {
	body := s.Body.String()
	cursor := s.Body.Cursor()
	location := s.manuscriptOffset() + utf16PrefixLength(body, cursor)
	if s.Payload.SceneBoundaryOffset != nil && location < *s.Payload.SceneBoundaryOffset {
		*s.Payload.SceneBoundaryOffset += utf16Length(text)
	}
	s.Body.Insert("插入正文", cursor, text)
	receipt := models.BodyAppendReceipt{
		ID:        models.NewID(),
		Location:  location,
		Text:      plaintext.Normalize(text),
		CreatedAt: models.Now(),
	}
	s.Payload.BodyAppendReceipts = append(s.Payload.BodyAppendReceipts, receipt)
	s.Payload.LastBodyAppendUndo = &receipt
	s.Payload.LastBodyAppendRedo = nil
	s.scheduleSave(a)
	a.Toast("已插入正文")
}

// AppendToManuscript puts a reply after the last character of the manuscript. It
// shares the receipt and undo path with Insert.
func (s *Session) AppendToManuscript(a *App, message models.ChatMessage) {
	text := message.Content()
	if strings.TrimSpace(text) == "" {
		return
	}
	a.requestAgentApproval(agentApprovalBody, "写作 Agent 请求将本轮回复追加到正文末尾，是否批准？", func() {
		s.applyAppendToManuscript(a, text)
	})
}

func (s *Session) applyAppendToManuscript(a *App, text string) {
	body := s.Body.String()
	if !strings.HasSuffix(body, "\n\n") {
		if strings.HasSuffix(body, "\n") {
			text = "\n" + text
		} else if body != "" {
			text = "\n\n" + text
		}
	}
	text = plaintext.Normalize(text)
	end := s.Body.Len()
	location := s.manuscriptOffset() + utf16Length(body)
	if s.Payload.SceneBoundaryOffset != nil && location < *s.Payload.SceneBoundaryOffset {
		*s.Payload.SceneBoundaryOffset += utf16Length(text)
	}
	s.Body.Insert("追加正文", end, text)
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
	body := s.Body.String()
	localLocation := receipt.Location - s.manuscriptOffset()
	if localLocation < 0 || localLocation > utf16Length(body) {
		a.Toast("这次插入位于当前编辑窗口之前，无法撤销")
		return
	}
	start := runeOffsetForUTF16(body, localLocation)
	end := start + utf8.RuneCountInString(receipt.Text)
	if start < 0 || end > s.Body.Len() || s.Body.Snapshot().Slice(start, end).String() != receipt.Text {
		a.Toast("正文已变化，无法撤销这次插入")
		return
	}
	s.Body.Delete("撤销插入", start, end)
	if s.Payload.SceneBoundaryOffset != nil && receipt.Location < *s.Payload.SceneBoundaryOffset {
		next := max(*s.Payload.SceneBoundaryOffset-utf16Length(receipt.Text), 0)
		s.Payload.SceneBoundaryOffset = &next
	}
	s.Payload.LastBodyAppendUndo = nil
	s.Payload.LastBodyAppendRedo = receipt
	for i, v := range slices.Backward(s.Payload.BodyAppendReceipts) {
		if v.ID == receipt.ID {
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
	body := s.Body.String()
	localLocation := receipt.Location - s.manuscriptOffset()
	if localLocation < 0 || localLocation > utf16Length(body) {
		a.Toast("这次插入位于当前编辑窗口之前，无法重做")
		return
	}
	start := runeOffsetForUTF16(body, localLocation)
	if start < 0 || start > s.Body.Len() {
		a.Toast("无法定位这次插入")
		return
	}
	receiptRunes := utf8.RuneCountInString(receipt.Text)
	if start+receiptRunes <= s.Body.Len() &&
		s.Body.Snapshot().Slice(start, start+receiptRunes).String() == receipt.Text {
		a.Toast("正文里已经有这段插入")
		return
	}
	s.Body.ReplaceRange("重做插入", start, start, receipt.Text, true)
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
