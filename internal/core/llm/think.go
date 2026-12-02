package llm

import (
	"strings"

	"frthink/internal/core/models"
)

const (
	openThinkTag  = "<think>"
	closeThinkTag = "</think>"
)

// ThinkSplitter strips  thinking...</think> from a streaming response and
// reports the two parts separately. It tolerates tags split across chunks.
type ThinkSplitter struct {
	insideThink           bool
	buffer                string
	trimLeadingAfterClose bool
	checkDuplicateOpenTag bool
}

// NewThinkSplitter creates a splitter. startsInsideThink is true when the
// request ended with an unclosed  thinking prefill.
func NewThinkSplitter(startsInsideThink bool) *ThinkSplitter {
	return &ThinkSplitter{
		insideThink:           startsInsideThink,
		checkDuplicateOpenTag: startsInsideThink,
	}
}

// StartsInsideThink reports whether the last message is an unclosed
//
//	thinking prefill.
func StartsInsideThink(messages []models.LLMMessage) bool {
	if len(messages) == 0 {
		return false
	}
	last := messages[len(messages)-1]
	if last.Role != "assistant" {
		return false
	}
	return strings.Contains(last.Content, openThinkTag) && !strings.Contains(last.Content, closeThinkTag)
}

// Push adds a chunk and returns the events it completed.
func (s *ThinkSplitter) Push(chunk string) []Event {
	if chunk == "" {
		return nil
	}
	s.buffer += chunk
	events := make([]Event, 0, 2)

	for s.buffer != "" {
		if s.trimLeadingAfterClose {
			if s.buffer == "\r" {
				break
			}
			if strings.HasPrefix(s.buffer, "\r\n") {
				s.buffer = s.buffer[2:]
			} else if strings.HasPrefix(s.buffer, "\n") {
				s.buffer = s.buffer[1:]
			}
			s.trimLeadingAfterClose = false
			if s.buffer == "" {
				break
			}
		}

		if s.insideThink {
			if s.checkDuplicateOpenTag {
				if len(s.buffer) < len(openThinkTag) && strings.HasPrefix(openThinkTag, s.buffer) {
					break
				}
				if strings.HasPrefix(s.buffer, openThinkTag) {
					s.buffer = s.buffer[len(openThinkTag):]
					if strings.HasPrefix(s.buffer, "\r\n") {
						s.buffer = s.buffer[2:]
					} else if strings.HasPrefix(s.buffer, "\n") {
						s.buffer = s.buffer[1:]
					}
				}
				s.checkDuplicateOpenTag = false
				if s.buffer == "" {
					break
				}
			}
			if idx := strings.Index(s.buffer, closeThinkTag); idx >= 0 {
				if thought := s.buffer[:idx]; thought != "" {
					events = append(events, Event{Type: EventReasoning, Text: thought})
				}
				s.buffer = s.buffer[idx+len(closeThinkTag):]
				s.insideThink = false
				s.trimLeadingAfterClose = true
			} else {
				keep := trailingPartialPrefixLength(closeThinkTag, s.buffer)
				if emit := len(s.buffer) - keep; emit > 0 {
					events = append(events, Event{Type: EventReasoning, Text: s.buffer[:emit]})
					s.buffer = s.buffer[emit:]
				}
				break
			}
		} else {
			if idx := strings.Index(s.buffer, openThinkTag); idx >= 0 {
				if prose := s.buffer[:idx]; prose != "" {
					events = append(events, Event{Type: EventDelta, Text: prose})
				}
				s.buffer = s.buffer[idx+len(openThinkTag):]
				s.insideThink = true
			} else {
				keep := trailingPartialPrefixLength(openThinkTag, s.buffer)
				if emit := len(s.buffer) - keep; emit > 0 {
					events = append(events, Event{Type: EventDelta, Text: s.buffer[:emit]})
					s.buffer = s.buffer[emit:]
				}
				break
			}
		}
	}
	return events
}

// Finish flushes the remaining buffer.
func (s *ThinkSplitter) Finish() []Event {
	if s.buffer == "" {
		return nil
	}
	tail := s.buffer
	s.buffer = ""
	s.trimLeadingAfterClose = false
	if s.insideThink {
		return []Event{{Type: EventReasoning, Text: tail}}
	}
	return []Event{{Type: EventDelta, Text: tail}}
}

// StripThinkTags splits a complete response into prose and reasoning.
func StripThinkTags(text string, startsInsideThink bool) (prose, reasoning string) {
	splitter := NewThinkSplitter(startsInsideThink)
	events := append(splitter.Push(text), splitter.Finish()...)
	var proseBuilder, reasoningBuilder strings.Builder
	for _, event := range events {
		switch event.Type {
		case EventDelta:
			proseBuilder.WriteString(event.Text)
		case EventReasoning:
			reasoningBuilder.WriteString(event.Text)
		}
	}
	return proseBuilder.String(), reasoningBuilder.String()
}

func trailingPartialPrefixLength(tag, text string) int {
	maxLen := len(tag) - 1
	if len(text) < maxLen {
		maxLen = len(text)
	}
	for length := maxLen; length >= 1; length-- {
		if strings.HasSuffix(text, tag[:length]) {
			return length
		}
	}
	return 0
}
