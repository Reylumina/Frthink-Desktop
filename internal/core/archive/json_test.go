package archive

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProjectJSONExportMatchesAndroidFormat(t *testing.T) {
	project, payload, universe := sampleProject(t)
	payload.SharedSourceIDs = []string{"shared-1"}
	data, err := ExportProjectJSON(project, payload, universe, "原文", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	if env.Format != ProjectFormat || env.Version != EnvelopeVersion || env.Compression != CompressionName || env.Payload == "" {
		t.Fatalf("unexpected wrapper = %+v", env)
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	var doc Payload
	if err := json.Unmarshal(plain, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Projects) != 1 || doc.Projects[0].Title != project.Title {
		t.Fatalf("JSON document = %+v", doc)
	}
	if ids := doc.Projects[0].Snapshot.SharedSourceIDs; len(ids) != 1 || ids[0] != "shared-1" {
		t.Fatalf("shared source ids = %+v", ids)
	}
}

func TestFullJSONExportMatchesAndroidFormat(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := ExportFullJSON(
		map[string]any{"ownerID": "owner-1"},
		[]ExportProject{{Project: project, Payload: payload, Universe: universe}},
		project.ID,
		map[string]any{"enabled": true},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	if env.Format != FullFormat || env.Version != EnvelopeVersion || env.Compression != CompressionName || env.Payload == "" {
		t.Fatalf("unexpected wrapper = %+v", env)
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(plain, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["activeProjectId"] != project.ID {
		t.Fatalf("activeProjectId = %v", doc["activeProjectId"])
	}
	projects, ok := doc["projects"].([]any)
	if !ok || len(projects) != 1 {
		t.Fatalf("projects = %#v", doc["projects"])
	}
	if _, ok := doc["settings"].(map[string]any); !ok {
		t.Fatalf("settings = %#v", doc["settings"])
	}
}

// A single-book JSON is not a full backup, and a full backup is not a single
// book: each parser refuses the other shape.
func TestProjectJSONAsFullBackupIsRejected(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := ExportProjectJSON(project, payload, universe, "原文", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFull(data); err == nil || !strings.Contains(err.Error(), "单本书") {
		t.Fatalf("a project JSON as a full backup = %v", err)
	}
}

func TestFullJSONStillRoundTrips(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := ExportFullJSON(
		map[string]any{"ownerID": "owner-1"},
		[]ExportProject{{Project: project, Payload: payload, Universe: universe}},
		project.ID,
		map[string]any{"enabled": true},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	full, err := ParseFull(data)
	if err != nil {
		t.Fatalf("the full JSON did not read back: %v", err)
	}
	if len(full.Projects) != 1 || full.ActiveProjectID != full.Projects[0].Project.ID {
		t.Fatalf("full = %+v", full)
	}
	if _, err := Parse(data); err == nil || !strings.Contains(err.Error(), "全量备份") {
		t.Fatalf("a full JSON as a project backup = %v", err)
	}
}
