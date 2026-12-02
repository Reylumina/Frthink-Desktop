package app

import (
	"testing"

	"frthink/internal/core/models"
)

// Stopping a reply must leave the partial text in place and mark the message
// interrupted, the way iOS does through markInterrupted. A stream that ends without
// the marker is indistinguishable from a finished one.
func TestStopMarksThePartialReplyInterrupted(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("停笔")
	s := a.session
	s.Editor.Set("雨声停在窗外。")
	reply := models.NewChatMessage(models.RoleAssistant, "雨声停在窗")
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "接着写"),
		reply,
	}
	s.Streaming = true
	s.StreamingMessageID = reply.ID

	s.Stop(a)
	if s.Streaming {
		t.Fatalf("the session still reports a stream after stop")
	}
	// The stream goroutine reports its end after the cancel, which is where the
	// interrupted marker is written.
	s.finishStream(a, reply.ID, "test-model")

	if !s.isInterrupted(reply.ID) {
		t.Fatalf("the stopped reply carries no interrupted marker")
	}
	if got := s.Payload.Messages[1].Content(); got != "雨声停在窗" {
		t.Fatalf("the partial reply changed: %q", got)
	}
	if s.StreamError != "" {
		t.Fatalf("stopping reported an error: %q", s.StreamError)
	}
	if s.StreamStopped {
		t.Fatalf("the stop flag survived the interruption")
	}
}

// An author who stops before any text arrived gets no empty bubble and no error
// line: they asked to stop.
func TestStopDropsAnEmptyReply(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("停笔")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "接着写"),
		models.NewChatMessage(models.RoleAssistant, ""),
	}
	messageID := s.Payload.Messages[1].ID
	s.Streaming = true
	s.StreamingMessageID = messageID

	s.Stop(a)
	s.finishStream(a, messageID, "test-model")

	if len(s.Payload.Messages) != 1 || s.Payload.Messages[0].Role != models.RoleUser {
		t.Fatalf("messages after stop = %d, want only the author's", len(s.Payload.Messages))
	}
	if s.StreamError != "" {
		t.Fatalf("stopping reported an error: %q", s.StreamError)
	}
}

// The marker has to reach the payload, or reopening the book loses the fact that
// the reply was stopped.
func TestInterruptedMarkerReachesTheDisk(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("停笔")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "半截")
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "接着写"),
		reply,
	}
	projectID := s.Project.ID

	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.Stop(a)
	s.finishStream(a, reply.ID, "test-model")

	waitFor(t, "the marker is on disk", func() bool {
		payload, err := a.store.LoadPayload(projectID)
		if err != nil {
			return false
		}
		for _, id := range payload.InterruptedMessageIDs {
			if id == reply.ID {
				return true
			}
		}
		return false
	})
}

// Regenerating after a stop must not leave the new reply labeled as interrupted.
func TestRegeneratingClearsTheInterruptedMarker(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("停笔")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "半截")
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "接着写"),
		reply,
	}
	s.Payload.InterruptedMessageIDs = []string{reply.ID}

	s.clearInterrupted(reply.ID)
	if s.isInterrupted(reply.ID) {
		t.Fatalf("clearing the marker left it in place")
	}
	if len(s.Payload.InterruptedMessageIDs) != 0 {
		t.Fatalf("markers left = %v", s.Payload.InterruptedMessageIDs)
	}
}
