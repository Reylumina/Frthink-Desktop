package pccore

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
}
