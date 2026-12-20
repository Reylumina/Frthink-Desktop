package pccore

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func TestBodySyncTombstoneReturnsDeletedAndConflict(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	proj := models.NewProject("已彻底删除的书")
	if err := st.SaveProject(proj); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteProject(proj.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordDeletionTombstone(proj.ID); err != nil {
		t.Fatal(err)
	}

	srv := NewServer(st, nil, "test", nil)
	h := srv.Handler()

	// Session endpoint should report Deleted=true instead of 404.
	req := httptest.NewRequest(http.MethodGet, "/v1/body-sync/session?projectId="+proj.ID, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET session status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var sess models.BodySyncSession
	if err := json.Unmarshal(rec.Body.Bytes(), &sess); err != nil {
		t.Fatal(err)
	}
	if !sess.Deleted {
		t.Fatalf("expected session.Deleted=true for tombstoned project")
	}

	// Operations endpoint should return 409 project_deleted instead of 404.
	body, _ := json.Marshal(models.BodySyncOperation{
		ID:          "op1",
		BaseVersion: 1,
		Start:       0,
		End:         0,
		Replacement: "resurrect",
	})
	opReq := httptest.NewRequest(http.MethodPost, "/v1/body-sync/operations?projectId="+proj.ID, bytes.NewReader(body))
	opRec := httptest.NewRecorder()
	h.ServeHTTP(opRec, opReq)
	if opRec.Code != http.StatusConflict {
		t.Fatalf("POST operations status = %d, want 409: %s", opRec.Code, opRec.Body.String())
	}

	// Locks endpoint should also reject tombstoned project with 409.
	lkBody, _ := json.Marshal(map[string]any{"locks": []models.BodyLockSnapshot{{ID: "lk1", Start: 0, End: 5}}})
	lkReq := httptest.NewRequest(http.MethodPost, "/v1/body-sync/locks?projectId="+proj.ID, bytes.NewReader(lkBody))
	lkRec := httptest.NewRecorder()
	h.ServeHTTP(lkRec, lkReq)
	if lkRec.Code != http.StatusConflict {
		t.Fatalf("POST locks on tombstoned project status = %d, want 409: %s", lkRec.Code, lkRec.Body.String())
	}
}

func TestBodySyncLocksValidationAndMaxBody(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := st.CreateProject("锁测试")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, nil, "test", nil)
	h := srv.Handler()

	// Invalid lock range (Start >= End) -> 400.
	badBody, _ := json.Marshal(map[string]any{"locks": []models.BodyLockSnapshot{{ID: "lk1", Start: 5, End: 5}}})
	req := httptest.NewRequest(http.MethodPost, "/v1/body-sync/locks?projectId="+proj.ID, bytes.NewReader(badBody))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid lock range status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	// Open project -> 409.
	srv.SetProjectOpenCheck(func(id string) bool { return id == proj.ID })
	goodBody, _ := json.Marshal(map[string]any{"locks": []models.BodyLockSnapshot{{ID: "lk1", Start: 0, End: 5}}})
	req = httptest.NewRequest(http.MethodPost, "/v1/body-sync/locks?projectId="+proj.ID, bytes.NewReader(goodBody))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("open project locks status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	srv.SetProjectOpenCheck(nil)

	// Valid lock succeeds.
	req = httptest.NewRequest(http.MethodPost, "/v1/body-sync/locks?projectId="+proj.ID, bytes.NewReader(goodBody))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid locks status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// Oversized JSON body -> 413.
	oversized := `{"tombstones":[{"projectId":"` + strings.Repeat("a", maxJSONBodyBytes+16) + `","markedAt":1}]}`
	req = httptest.NewRequest(http.MethodPost, "/v1/tombstones", strings.NewReader(oversized))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413: %s", rec.Code, rec.Body.String())
	}
}

func TestBodySyncSessionReadsPagedManuscriptBeforePayload(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := st.CreateProject("分页同步")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("分页正文。", store.BodyPageSize) // more than two pages
	if err := st.SaveBody(proj.ID, body, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(st.ProjectDir(proj.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}

	srv := NewServer(st, nil, "test", nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/body-sync/session?projectId="+proj.ID, nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session status = %d: %s", rec.Code, rec.Body.String())
	}
	var session models.BodySyncSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.BaseText != body || session.LocalText != body {
		t.Fatalf("session text length = %d / %d, want %d", len(session.BaseText), len(session.LocalText), len(body))
	}
}
