package archive

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProjectJSONExportIsReadable(t *testing.T) {
	project, payload, universe := sampleProject(t)
	payload.SharedSourceIDs = []string{"shared-1"}
	data, err := ExportProjectJSON(project, payload, universe, "原文", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "gzip") || strings.Contains(string(data), "base64") {
		t.Fatalf("JSON export still carries an archive envelope: %s", data[:80])
	}
	var doc Payload
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Projects) != 1 || doc.Projects[0].Title != project.Title {
		t.Fatalf("JSON document = %+v", doc)
	}
	if ids := doc.Projects[0].Snapshot.SharedSourceIDs; len(ids) != 1 || ids[0] != "shared-1" {
		t.Fatalf("shared source ids = %+v", ids)
	}
}

func TestFullJSONExportIsReadable(t *testing.T) {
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
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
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

// The compatibility export is still the gzip+base64 envelope the iOS and
// Android clients open, and the reader accepts it without giving up readable
// JSON.
func TestProjectEnvelopeStillRoundTrips(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := ExportProjectEnvelope(project, payload, universe, "原文", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"compression": "gzip+base64"`) ||
		!strings.Contains(string(data), ProjectFormat) {
		t.Fatalf("the envelope header is missing: %s", data[:120])
	}
	backups, err := Parse(data)
	if err != nil {
		t.Fatalf("the envelope did not read back: %v", err)
	}
	if len(backups) != 1 || backups[0].Project.Title != project.Title {
		t.Fatalf("backups = %+v", backups)
	}
	if _, err := ParseFull(data); err == nil || !strings.Contains(err.Error(), "单本书") {
		t.Fatalf("a project envelope as a full backup = %v", err)
	}
}

func TestFullEnvelopeStillRoundTrips(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := ExportFullEnvelope(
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
		t.Fatalf("the full envelope did not read back: %v", err)
	}
	if len(full.Projects) != 1 || full.ActiveProjectID != project.ID {
		t.Fatalf("full = %+v", full)
	}
	if _, err := Parse(data); err == nil || !strings.Contains(err.Error(), "全量备份") {
		t.Fatalf("a full envelope as a project backup = %v", err)
	}
}
