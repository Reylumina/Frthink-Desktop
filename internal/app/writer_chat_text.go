package app

import (
	"slices"
	"strings"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// Pure chat text, prose and token-estimate helpers shared by the writer UI.

type cachedMessageTokens struct {
	variant         int
	contentLen      int
	reasoningLen    int
	tokens          int
	bodyTokens      int
	reasoningTokens int
	valid           bool
}

func (c cachedMessageTokens) matchesMessage(variant, contentLen, reasoningLen int) bool {
	return c.valid &&
		c.variant == variant &&
		c.contentLen == contentLen &&
		c.reasoningLen == reasoningLen
}

func estimateMessageTokens(variant int, content, reasoning string) cachedMessageTokens {
	body := llm.Estimate(content)
	reasoningTokens := 0
	if reasoning != "" {
		reasoningTokens = llm.Estimate(reasoning)
	}
	return cachedMessageTokens{
		variant:         variant,
		contentLen:      len(content),
		reasoningLen:    len(reasoning),
		tokens:          body + reasoningTokens,
		bodyTokens:      body,
		reasoningTokens: reasoningTokens,
		valid:           true,
	}
}

func bufferedMessageTokens(s *Session, message *models.ChatMessage, streaming bool) cachedMessageTokens {
	content := message.Content()
	reasoning := message.Reasoning()
	if streaming && s != nil && s.streamEstMsgID == message.ID && s.streamEstVar == message.SelectedVariant {
		body := s.streamEstBodyTokens
		reasoningTokens := s.streamEstReasonTokens
		return cachedMessageTokens{
			variant:         message.SelectedVariant,
			contentLen:      len(content),
			reasoningLen:    len(reasoning),
			tokens:          body + reasoningTokens,
			bodyTokens:      body,
			reasoningTokens: reasoningTokens,
			valid:           true,
		}
	}
	if s == nil {
		return estimateMessageTokens(message.SelectedVariant, content, reasoning)
	}
	if !streaming {
		if cached, ok := s.tokenCache[message.ID]; ok &&
			cached.matchesMessage(message.SelectedVariant, len(content), len(reasoning)) {
			return cached
		}
	}
	entry := estimateMessageTokens(message.SelectedVariant, content, reasoning)
	if !streaming {
		if s.tokenCache == nil {
			s.tokenCache = make(map[string]cachedMessageTokens, 16)
		}
		s.tokenCache[message.ID] = entry
	}
	return entry
}

// splitChatChapterTitle pulls a leading bold-only line out of a reply. A bold
// line in the middle is emphasis and stays in the body; only the first line
// earns the chapter head.
func splitChatChapterTitle(text string) (string, string) {
	before, after, ok := strings.Cut(text, "\n")
	if !ok {
		return "", text
	}
	first := strings.TrimSpace(strings.TrimSuffix(before, "\r"))
	if len(first) < 4 || !strings.HasPrefix(first, "**") || !strings.HasSuffix(first, "**") {
		return "", text
	}
	title := strings.TrimSpace(first[2 : len(first)-2])
	if title == "" || strings.Contains(title, "**") {
		return "", text
	}
	return title, after
}

// splitProseParagraphs cuts replies and user instructions at line boundaries
// and drops blank rows, so replies and user bubbles share the same rhythm.
func splitProseParagraphs(text string) []string {
	lines := strings.FieldsFunc(text, func(r rune) bool {
		return r == '\r' || r == '\n'
	})
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
}

// isPlainProse reports whether a reply is prose the body renderer can draw
// itself. A heading, list, quote, table, fence or inline emphasis would lose
// its meaning as plain text, so those keep the Markdown renderer.
func isPlainProse(text string) bool {
	if strings.Contains(text, "**") || strings.Contains(text, "`") ||
		strings.Contains(text, "](") || strings.Contains(text, "~~") {
		return false
	}
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "#"),
			strings.HasPrefix(trimmed, ">"),
			strings.HasPrefix(trimmed, "```"),
			strings.HasPrefix(trimmed, "|"),
			strings.HasPrefix(trimmed, "- "),
			strings.HasPrefix(trimmed, "* "),
			strings.HasPrefix(trimmed, "+ "),
			strings.HasPrefix(trimmed, "---"):
			return false
		}
		if len(trimmed) > 2 && trimmed[0] >= '0' && trimmed[0] <= '9' &&
			strings.Contains(trimmed[:3], ".") {
			return false
		}
	}
	return true
}

// transcriptFillsPane estimates whether the conversation is long enough to fill
// the pane. A list that is shorter than the viewport starts at the top; one that
// overflows keeps the end anchored, which is what a reader expects while a reply
// streams. The estimate is deliberately coarse: it only has to tell "a couple of
// turns" from "a session".
func transcriptFillsPane(s *Session) bool {
	const fillsAt = 900
	runes := 0
	for i := range s.Payload.Messages {
		runes += utf8.RuneCountInString(s.Payload.Messages[i].Content())
		if runes >= fillsAt {
			return true
		}
	}
	return false
}
