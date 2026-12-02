package app

import (
	"encoding/json"
	"errors"
	"fmt"

	"frthink/internal/core/narrative"
	"frthink/internal/core/store"
)

// persistStoryGraph writes a graph through its write-ahead log. A commit appends the
// nodes it added or changed plus a head record, so a save no longer rewrites the whole
// graph; once the log would reach the compaction threshold, or a change cannot be
// expressed as additions, the baseline is rewritten and the log removed. The replay
// path in openStoryGraph mirrors this, and the two rules together are what keeps a
// crashed save from losing the last commit.
func persistStoryGraph(st *store.Store, projectID string, currentJSON []byte) error {
	var current narrative.StoryGraph
	if err := json.Unmarshal(currentJSON, &current); err != nil {
		return fmt.Errorf("剧情线格式无效：%w", err)
	}
	baseline, err := st.LoadStoryGraph(projectID)
	if err != nil {
		return err
	}
	wal, err := st.LoadStoryGraphWAL(projectID)
	if err != nil {
		return err
	}
	previous, replay, err := replayStoryGraph(baseline, wal, graphLogOpen(st))
	if err != nil {
		// A log that cannot be read is not a reason to keep the book stuck: the
		// baseline is still good, so the save rewrites it and starts a new log.
		replay = narrative.GraphWALReplay{}
		previous = narrative.StoryGraph{}
	}
	records, appendable := narrative.DiffGraphWALRecords(previous, current)
	count, garbage := narrative.InspectGraphWAL(wal)
	baselineMissing := len(baseline) == 0
	if !appendable || baselineMissing || garbage || count+len(records) >= narrative.GraphWALCompactionThreshold {
		return writeStoryGraphBaseline(st, projectID, current)
	}
	if len(records) == 0 {
		return nil
	}
	if replay.TruncatedTail {
		if err := st.TruncateStoryGraphWAL(projectID, int64(replay.ValidBytes)); err != nil {
			return err
		}
	}
	frames, err := narrative.EncodeGraphWALFrames(records, graphLogSeal(st))
	if err != nil {
		return err
	}
	return st.AppendStoryGraphWAL(projectID, frames)
}

// openStoryGraph rebuilds the graph from its baseline and the log on top of it. A torn
// tail is ignored here; the next save cuts it off before appending.
func openStoryGraph(st *store.Store, projectID string, baseline []byte) (narrative.StoryGraph, error) {
	wal, err := st.LoadStoryGraphWAL(projectID)
	if err != nil {
		return narrative.StoryGraph{}, err
	}
	graph, _, err := replayStoryGraph(baseline, wal, graphLogOpen(st))
	return graph, err
}

// graphLogSeal and graphLogOpen follow the store's cipher; a store built without one,
// as the tests and a debug build do, passes the bytes through, matching
// writeEncryptedFile.
func graphLogSeal(st *store.Store) func([]byte) ([]byte, error) {
	if st.Cipher == nil {
		return func(plain []byte) ([]byte, error) { return plain, nil }
	}
	return st.Cipher.Seal
}

// graphLogOpen is the read half of graphLogSeal.
func graphLogOpen(st *store.Store) func([]byte) ([]byte, error) {
	if st.Cipher == nil {
		return func(sealed []byte) ([]byte, error) { return sealed, nil }
	}
	return st.Cipher.Open
}
func replayStoryGraph(baseline, wal []byte, open func([]byte) ([]byte, error)) (narrative.StoryGraph, narrative.GraphWALReplay, error) {
	var graph narrative.StoryGraph
	if len(baseline) > 0 {
		if err := json.Unmarshal(baseline, &graph); err != nil {
			return narrative.StoryGraph{}, narrative.GraphWALReplay{}, err
		}
	}
	if len(wal) == 0 {
		return graph, narrative.GraphWALReplay{}, nil
	}
	replay, err := narrative.ReplayGraphWAL(wal, open, &graph)
	if err != nil {
		if errors.Is(err, narrative.ErrGraphWALInvalidHeader) {
			// Without a header the log holds nothing readable, so the baseline stands
			// alone and the save replaces the log.
			return graph, replay, nil
		}
		return narrative.StoryGraph{}, replay, err
	}
	return graph, replay, nil
}

// writeStoryGraphBaseline replaces the baseline graph and clears the log, which is how
// a compaction or a change the log cannot express is written.
func writeStoryGraphBaseline(st *store.Store, projectID string, graph narrative.StoryGraph) error {
	data, err := json.Marshal(graph.WithoutCheckpoints())
	if err != nil {
		return err
	}
	if err := st.SaveStoryGraph(projectID, data); err != nil {
		return err
	}
	return st.RemoveStoryGraphWAL(projectID)
}
