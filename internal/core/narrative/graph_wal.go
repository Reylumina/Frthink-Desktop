package narrative

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// The story-graph write-ahead log is the iOS frame format: a four-byte magic, a
// big-endian length, then one sealed record. A commit appends what changed instead of
// rewriting the whole graph, a torn last frame is dropped on the next read, and the log
// is folded into the baseline once it would cross GraphWALCompactionThreshold frames.
const (
	// GraphWALMagic marks the start of every frame.
	GraphWALMagic = "FRWL"
	// GraphWALCompactionThreshold is the frame count at which the log is folded into
	// the baseline graph. iOS uses the same number.
	GraphWALCompactionThreshold = 40
	// graphWALHeaderSize is the magic plus the big-endian length.
	graphWALHeaderSize = 8
)

// Errors the log reports so a caller can tell a recoverable tail from a broken file.
var (
	// ErrGraphWALInvalidHeader means the file does not start with the magic.
	ErrGraphWALInvalidHeader = errors.New("剧情线增量日志的文件头无效")
	// ErrGraphWALCorruptedFrame means a frame that is not the last one cannot be read.
	ErrGraphWALCorruptedFrame = errors.New("剧情线增量日志的记录损坏")
)

// GraphWALRecord is one entry of the log: a node to insert or replace, or a new head.
// It is encoded the way Swift's synthesized enum encoding writes it, so a log written
// by either client replays in the other.
type GraphWALRecord struct {
	Node *PlotNode
	Head *string
}

type graphWALEnvelope struct {
	UpsertNode *graphWALValue `json:"upsertNode,omitempty"`
	SetHead    *graphWALValue `json:"setHead,omitempty"`
}

type graphWALValue struct {
	Value json.RawMessage `json:"_0"`
}

// MarshalJSON writes the single-key envelope Swift produces for an enum with an
// associated value.
func (r GraphWALRecord) MarshalJSON() ([]byte, error) {
	if r.Node != nil {
		raw, err := json.Marshal(r.Node)
		if err != nil {
			return nil, err
		}
		return json.Marshal(graphWALEnvelope{UpsertNode: &graphWALValue{Value: raw}})
	}
	if r.Head != nil {
		raw, err := json.Marshal(*r.Head)
		if err != nil {
			return nil, err
		}
		return json.Marshal(graphWALEnvelope{SetHead: &graphWALValue{Value: raw}})
	}
	return nil, fmt.Errorf("剧情线增量日志的记录缺少内容")
}

// UnmarshalJSON accepts both the Swift envelope and a plain object, so a record
// written by an older build or by hand still replays.
func (r *GraphWALRecord) UnmarshalJSON(data []byte) error {
	var envelope graphWALEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	switch {
	case envelope.UpsertNode != nil:
		var node PlotNode
		if err := json.Unmarshal(envelope.UpsertNode.Value, &node); err != nil {
			return err
		}
		r.Node = &node
	case envelope.SetHead != nil:
		var head string
		if err := json.Unmarshal(envelope.SetHead.Value, &head); err != nil {
			return err
		}
		r.Head = &head
	default:
		return fmt.Errorf("剧情线增量日志的记录类型未知")
	}
	return nil
}

// GraphWALReplay reports what one log pass did.
type GraphWALReplay struct {
	// Applied is the number of records that reached the graph.
	Applied int
	// TruncatedTail is true when the file ended in a torn frame, which the caller
	// should cut back to ValidBytes.
	TruncatedTail bool
	// ValidBytes is the length of the frames that read cleanly, so the file can be
	// truncated to it.
	ValidBytes int
}

// EncodeGraphWALFrames builds the bytes for a batch of records. seal is the payload
// cipher, so a frame on disk carries the same envelope as payload.json.
func EncodeGraphWALFrames(records []GraphWALRecord, seal func([]byte) ([]byte, error)) ([]byte, error) {
	if len(records) == 0 {
		return nil, nil
	}
	out := make([]byte, 0, len(records)*64)
	for _, record := range records {
		plain, err := json.Marshal(record)
		if err != nil {
			return nil, err
		}
		sealed, err := seal(plain)
		if err != nil {
			return nil, err
		}
		if len(sealed) == 0 {
			return nil, ErrGraphWALCorruptedFrame
		}
		var length [4]byte
		binary.BigEndian.PutUint32(length[:], uint32(len(sealed)))
		out = append(out, GraphWALMagic...)
		out = append(out, length[:]...)
		out = append(out, sealed...)
	}
	return out, nil
}

// ReplayGraphWAL applies the log to a graph. open is the payload cipher's Open. A frame
// that fails to read is treated as a torn tail when it is the last one, and as
// corruption otherwise, which is the rule iOS applies.
func ReplayGraphWAL(data []byte, open func([]byte) ([]byte, error), graph *StoryGraph) (GraphWALReplay, error) {
	replay := GraphWALReplay{}
	if len(data) == 0 {
		return replay, nil
	}
	if len(data) < len(GraphWALMagic) || string(data[:len(GraphWALMagic)]) != GraphWALMagic {
		return replay, ErrGraphWALInvalidHeader
	}
	if graph.Nodes == nil {
		graph.Nodes = map[string]PlotNode{}
	}
	offset := 0
	for offset < len(data) {
		if len(data)-offset < graphWALHeaderSize {
			replay.TruncatedTail = true
			break
		}
		if string(data[offset:offset+len(GraphWALMagic)]) != GraphWALMagic {
			replay.TruncatedTail = true
			break
		}
		length := int(binary.BigEndian.Uint32(data[offset+len(GraphWALMagic) : offset+graphWALHeaderSize]))
		if length <= 0 || length > len(data)-offset-graphWALHeaderSize {
			replay.TruncatedTail = true
			break
		}
		start := offset + graphWALHeaderSize
		end := start + length
		isLast := end == len(data)
		plain, err := open(data[start:end])
		if err != nil {
			if isLast {
				replay.TruncatedTail = true
				break
			}
			return replay, ErrGraphWALCorruptedFrame
		}
		var record GraphWALRecord
		if err := json.Unmarshal(plain, &record); err != nil {
			if isLast {
				replay.TruncatedTail = true
				break
			}
			return replay, ErrGraphWALCorruptedFrame
		}
		applyGraphWALRecord(record, graph)
		replay.Applied++
		offset = end
	}
	replay.ValidBytes = offset
	return replay, nil
}

// InspectGraphWAL counts the frames that read cleanly without decrypting them, and
// reports whether the file ends in bytes that are not a frame.
func InspectGraphWAL(data []byte) (count int, hasTrailingGarbage bool) {
	offset := 0
	for offset+graphWALHeaderSize <= len(data) {
		if string(data[offset:offset+len(GraphWALMagic)]) != GraphWALMagic {
			return count, true
		}
		length := int(binary.BigEndian.Uint32(data[offset+len(GraphWALMagic) : offset+graphWALHeaderSize]))
		if length <= 0 || length > len(data)-offset-graphWALHeaderSize {
			return count, true
		}
		count++
		offset += graphWALHeaderSize + length
	}
	return count, offset < len(data)
}

// applyGraphWALRecord is the replay rule for one record. A head that names a node the
// graph does not hold is ignored, so a half-written log cannot point the graph at
// nothing.
func applyGraphWALRecord(record GraphWALRecord, graph *StoryGraph) {
	switch {
	case record.Node != nil:
		node := *record.Node
		if node.ID == "" {
			return
		}
		graph.Nodes[node.ID] = node
	case record.Head != nil:
		if _, ok := graph.Nodes[*record.Head]; ok {
			graph.HeadNodeID = *record.Head
		}
	}
}

// DiffGraphWALRecords lists what the log has to carry to turn previous into current.
// appendable is false when the two graphs cannot be bridged by additions alone: a node
// the previous graph had is gone, or the root changed, so the caller must rewrite the
// baseline.
func DiffGraphWALRecords(previous, current StoryGraph) (records []GraphWALRecord, appendable bool) {
	if current.RootNodeID != "" && previous.RootNodeID != "" && current.RootNodeID != previous.RootNodeID {
		return nil, false
	}
	for id := range previous.Nodes {
		if _, ok := current.Nodes[id]; !ok {
			return nil, false
		}
	}
	ids := make([]string, 0, len(current.Nodes))
	for id := range current.Nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		node := current.Nodes[id]
		before, ok := previous.Nodes[id]
		if ok && plotNodesEqual(before, node) {
			continue
		}
		nodeCopy := node
		records = append(records, GraphWALRecord{Node: &nodeCopy})
	}
	if current.HeadNodeID != previous.HeadNodeID {
		head := current.HeadNodeID
		records = append(records, GraphWALRecord{Head: &head})
	}
	return records, true
}

// plotNodesEqual compares two nodes by their persisted shape.
func plotNodesEqual(left, right PlotNode) bool {
	leftJSON, errLeft := json.Marshal(left)
	rightJSON, errRight := json.Marshal(right)
	if errLeft != nil || errRight != nil {
		return false
	}
	return string(leftJSON) == string(rightJSON)
}
