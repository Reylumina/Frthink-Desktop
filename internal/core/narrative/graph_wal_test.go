package narrative

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// fakeSeal is a reversible stand-in for the payload cipher: the frame format does not
// depend on the encryption, and the real cipher is exercised through the store.
func fakeSeal(plain []byte) ([]byte, error) {
	out := make([]byte, 0, len(plain)+4)
	return append(append(out, 'E', 'N', 'C', ':'), plain...), nil
}

func fakeOpen(sealed []byte) ([]byte, error) {
	if len(sealed) < 4 || string(sealed[:4]) != "ENC:" {
		return nil, errors.New("not sealed")
	}
	return sealed[4:], nil
}

func walNode(id, summary string) PlotNode {
	return PlotNode{
		ID: id, BranchLabel: "手记", Summary: summary,
		SecondaryCausalParentIDs: []string{}, Delta: PlotNodeDelta{},
		CreatedAt: models.DateFromMillis(1000),
	}
}

// A log written by this client carries the envelope Swift's enum encoding produces, so
// a log from either client replays in the other.
func TestTheLogUsesTheSwiftEnumEnvelope(t *testing.T) {
	head := "n2"
	records := []GraphWALRecord{{Node: plotNodePtr(walNode("n1", "码头"))}, {Head: &head}}
	data, err := EncodeGraphWALFrames(records, fakeSeal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), GraphWALMagic) {
		t.Fatalf("the frames do not start with the magic: %q", data[:8])
	}
	plain := string(data[len(GraphWALMagic)+4:])
	if !strings.HasPrefix(plain, "ENC:") {
		t.Fatalf("the frame is not sealed: %q", plain)
	}
	body := strings.TrimPrefix(plain, "ENC:")
	if !strings.HasPrefix(body, `{"upsertNode":{"_0":`) || !strings.Contains(body, `"setHead":{"_0":"n2"}`) {
		t.Fatalf("the envelope does not match Swift: %s", plain)
	}
}

// Replaying the log applies the nodes and the head it carries, and ignores a head that
// names nothing, so a half-written log cannot point the graph at a missing node.
func TestReplayAppliesNodesAndTheHead(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "初始节点", models.DateFromMillis(1))
	missing := "does-not-exist"
	head := "n1"
	records := []GraphWALRecord{
		{Node: plotNodePtr(walNode("n1", "码头"))},
		{Head: &missing},
		{Head: &head},
	}
	data, err := EncodeGraphWALFrames(records, fakeSeal)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := ReplayGraphWAL(data, fakeOpen, &graph)
	if err != nil {
		t.Fatal(err)
	}
	if replay.Applied != 3 || replay.TruncatedTail {
		t.Fatalf("replay = %+v", replay)
	}
	if _, ok := graph.Nodes["n1"]; !ok {
		t.Fatalf("the node was not applied: %+v", graph.Nodes)
	}
	if graph.HeadNodeID != "n1" {
		t.Fatalf("head = %q", graph.HeadNodeID)
	}
}

// A frame cut short by a crash is dropped, and the offset of the last good frame is
// reported so the caller can truncate the file.
func TestATornTailIsDropped(t *testing.T) {
	records := []GraphWALRecord{
		{Node: plotNodePtr(walNode("n1", "码头"))},
		{Node: plotNodePtr(walNode("n2", "账房"))},
	}
	data, err := EncodeGraphWALFrames(records, fakeSeal)
	if err != nil {
		t.Fatal(err)
	}
	graph := NewStoryGraph("root", "主线", "初始节点", models.DateFromMillis(1))
	replay, err := ReplayGraphWAL(data[:len(data)-6], fakeOpen, &graph)
	if err != nil {
		t.Fatal(err)
	}
	if !replay.TruncatedTail {
		t.Fatalf("the torn tail was accepted: %+v", replay)
	}
	if replay.Applied != 1 {
		t.Fatalf("applied = %d", replay.Applied)
	}
	if _, ok := graph.Nodes["n2"]; ok {
		t.Fatalf("the torn record was applied")
	}
	if replay.ValidBytes <= 0 || replay.ValidBytes >= len(data)-6 {
		t.Fatalf("valid bytes = %d", replay.ValidBytes)
	}
}

// A frame that fails in the middle of the file is corruption, not a torn tail: dropping
// it would silently lose a commit that is followed by newer ones.
func TestABrokenMiddleFrameIsReported(t *testing.T) {
	data, err := EncodeGraphWALFrames([]GraphWALRecord{
		{Node: plotNodePtr(walNode("n1", "码头"))},
		{Node: plotNodePtr(walNode("n2", "账房"))},
	}, fakeSeal)
	if err != nil {
		t.Fatal(err)
	}
	// Break the seal of the first frame, leaving the second one intact.
	firstPayload := len(GraphWALMagic) + 4
	data[firstPayload] = 'X'
	graph := NewStoryGraph("root", "主线", "初始节点", models.DateFromMillis(1))
	if _, err := ReplayGraphWAL(data, fakeOpen, &graph); !errors.Is(err, ErrGraphWALCorruptedFrame) {
		t.Fatalf("err = %v", err)
	}
}

// A file that does not start with the magic is rejected outright.
func TestAForeignFileIsRejected(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "初始节点", models.DateFromMillis(1))
	if _, err := ReplayGraphWAL([]byte("PK\x03\x04something"), fakeOpen, &graph); !errors.Is(err, ErrGraphWALInvalidHeader) {
		t.Fatalf("err = %v", err)
	}
}

// Inspect counts frames without decrypting them and flags a tail that is not a frame.
func TestInspectCountsFramesAndFlagsGarbage(t *testing.T) {
	data, err := EncodeGraphWALFrames([]GraphWALRecord{
		{Node: plotNodePtr(walNode("n1", "码头"))},
		{Node: plotNodePtr(walNode("n2", "账房"))},
	}, fakeSeal)
	if err != nil {
		t.Fatal(err)
	}
	if count, garbage := InspectGraphWAL(data); count != 2 || garbage {
		t.Fatalf("inspect = %d/%v", count, garbage)
	}
	if count, garbage := InspectGraphWAL(append(append([]byte(nil), data...), "junk"...)); count != 2 || !garbage {
		t.Fatalf("inspect with a tail = %d/%v", count, garbage)
	}
	if count, garbage := InspectGraphWAL(nil); count != 0 || garbage {
		t.Fatalf("inspect of nothing = %d/%v", count, garbage)
	}
}

// The diff carries the nodes that changed and the new head, and refuses to describe a
// graph the log cannot reach by additions alone.
func TestTheDiffDescribesWhatChanged(t *testing.T) {
	base := NewStoryGraph("root", "主线", "初始节点", models.DateFromMillis(1))
	next := base
	next.Nodes = map[string]PlotNode{"root": base.Nodes["root"], "n1": walNode("n1", "码头")}
	next.HeadNodeID = "n1"
	records, appendable := DiffGraphWALRecords(base, next)
	if !appendable {
		t.Fatal("an added node was reported as unappendable")
	}
	if len(records) != 2 || records[0].Node == nil || records[1].Head == nil {
		t.Fatalf("records = %+v", records)
	}

	// The same graph twice carries nothing.
	if records, appendable := DiffGraphWALRecords(next, next); !appendable || len(records) != 0 {
		t.Fatalf("records = %+v appendable = %v", records, appendable)
	}

	// A removed node cannot be expressed as an addition.
	pruned := base
	if _, appendable := DiffGraphWALRecords(next, pruned); appendable {
		t.Fatal("a removed node was reported as appendable")
	}

	// A different root needs a new baseline.
	moved := next
	moved.RootNodeID = "other"
	if _, appendable := DiffGraphWALRecords(next, moved); appendable {
		t.Fatal("a changed root was reported as appendable")
	}
}

// The record round-trips through its own JSON, which is what a replay relies on.
func TestARecordRoundTrips(t *testing.T) {
	head := "n1"
	node := walNode("n1", "码头")
	for _, record := range []GraphWALRecord{{Node: &node}, {Head: &head}} {
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		var decoded GraphWALRecord
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("%s: %v", data, err)
		}
		if record.Node != nil {
			if decoded.Node == nil || decoded.Node.ID != node.ID || decoded.Node.Summary != node.Summary {
				t.Fatalf("decoded node = %+v", decoded.Node)
			}
			continue
		}
		if decoded.Head == nil || *decoded.Head != head {
			t.Fatalf("decoded head = %+v", decoded.Head)
		}
	}
}

// A frame length of zero or one larger than the file would make the reader loop spin or
// read out of bounds; both are treated as a torn tail.
func TestAnImpossibleLengthEndsTheReplay(t *testing.T) {
	frame := make([]byte, 8)
	copy(frame, GraphWALMagic)
	binary.BigEndian.PutUint32(frame[4:], 1_000_000)
	graph := NewStoryGraph("root", "主线", "初始节点", models.DateFromMillis(1))
	replay, err := ReplayGraphWAL(frame, fakeOpen, &graph)
	if err != nil {
		t.Fatal(err)
	}
	if !replay.TruncatedTail || replay.Applied != 0 || replay.ValidBytes != 0 {
		t.Fatalf("replay = %+v", replay)
	}
}

func plotNodePtr(node PlotNode) *PlotNode { return &node }
