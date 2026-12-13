package pccore

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func (s *Server) findProject(projectID string) (models.Project, error) {
	projects, err := s.store.LoadProjects()
	if err != nil {
		return models.Project{}, err
	}
	for _, p := range projects {
		if p.ID == projectID {
			return p, nil
		}
	}
	return models.Project{}, errors.New("project not found")
}

func (s *Server) loadProjectBodyText(projectID string, payload models.ProjectPayload) (string, error) {
	if s.store.HasBodyPages(projectID) {
		text, exists, err := s.store.LoadBody(projectID)
		if err != nil {
			return "", err
		}
		if exists {
			return text, nil
		}
	}
	return payload.Manuscript, nil
}

func (s *Server) hasDeletionTombstone(projectID string) bool {
	if s.store == nil || projectID == "" {
		return false
	}
	items, err := s.store.LoadDeletionTombstones()
	if err != nil {
		return false
	}
	for _, item := range items {
		if item.ProjectID == projectID {
			return true
		}
	}
	return false
}

// handleTombstones exchanges permanent-delete tombstones with a paired
// client. The merge keeps the newer markedAt per project, so replaying an
// older list is harmless and a later delete still wins.
func (s *Server) handleTombstones(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.LoadDeletionTombstones()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "tombstones_error", err.Error())
			return
		}
		if items == nil {
			items = []models.ProjectDeletionTombstone{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tombstones": items})
	case http.MethodPost:
		var body struct {
			Tombstones []models.ProjectDeletionTombstone `json:"tombstones"`
		}
		if !decodeJSONBody(w, r, &body) {
			return
		}
		merged, err := s.store.MergeDeletionTombstones(body.Tombstones)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "tombstones_save_error", err.Error())
			return
		}
		if merged == nil {
			merged = []models.ProjectDeletionTombstone{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tombstones": merged})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) handleBodySyncSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	if err := store.ValidProjectID(projectID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_project_id", err.Error())
		return
	}
	s.bodySyncMu.Lock()
	defer s.bodySyncMu.Unlock()
	proj, err := s.findProject(projectID)
	if err != nil {
		if s.hasDeletionTombstone(projectID) {
			writeJSON(w, http.StatusOK, models.BodySyncSession{
				CoreIdentity: "frthink-pc-core",
				ProjectID:    projectID,
				DocumentID:   projectID,
				Deleted:      true,
				Creation:     time.Now().UnixMilli(),
			})
			return
		}
		writeJSONError(w, http.StatusNotFound, "project_not_found", err.Error())
		return
	}
	payload, err := s.store.LoadPayload(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "payload_error", err.Error())
		return
	}
	body, err := s.loadProjectBodyText(projectID, payload)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "body_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.BodySyncSession{
		CoreIdentity: "frthink-pc-core",
		ProjectID:    projectID,
		DocumentID:   projectID,
		BaseVersion:  proj.Revision,
		BaseText:     body,
		LocalText:    body,
		Deleted:      proj.IsTrashed(),
		Creation:     time.Now().UnixMilli(),
	})
}

func (s *Server) handleBodySyncLocks(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	if err := store.ValidProjectID(projectID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_project_id", err.Error())
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.bodySyncMu.Lock()
		locks, err := s.store.LoadBodyLocks(projectID)
		s.bodySyncMu.Unlock()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "locks_error", err.Error())
			return
		}
		if locks == nil {
			locks = []models.BodyLockSnapshot{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"locks": locks})
	case http.MethodPost:
		var body struct {
			Locks []models.BodyLockSnapshot `json:"locks"`
		}
		if !decodeJSONBody(w, r, &body) {
			return
		}
		for _, lk := range body.Locks {
			if lk.Start < 0 || lk.Start >= lk.End {
				writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid lock range: start must be >= 0 and < end")
				return
			}
		}
		s.mu.RLock()
		openCheck := s.isProjectOpen
		s.mu.RUnlock()
		if openCheck != nil && openCheck(projectID) {
			writeJSONError(w, http.StatusConflict, "project_open_in_desktop", "桌面端正在编辑该项目，请先关闭或保存后再更新正文锁")
			return
		}
		s.bodySyncMu.Lock()
		defer s.bodySyncMu.Unlock()
		proj, err := s.findProject(projectID)
		if err != nil {
			if s.hasDeletionTombstone(projectID) {
				writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止更新正文锁")
				return
			}
			writeJSONError(w, http.StatusNotFound, "project_not_found", err.Error())
			return
		}
		if proj.IsTrashed() {
			writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止更新正文锁")
			return
		}
		if body.Locks == nil {
			body.Locks = []models.BodyLockSnapshot{}
		}
		if err := s.store.SaveBodyLocks(projectID, body.Locks); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "locks_save_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"locks": body.Locks})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) handleBodySyncOperations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	if err := store.ValidProjectID(projectID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_project_id", err.Error())
		return
	}
	var op models.BodySyncOperation
	if !decodeJSONBody(w, r, &op) {
		return
	}

	s.mu.RLock()
	openCheck := s.isProjectOpen
	s.mu.RUnlock()
	if openCheck != nil && openCheck(projectID) {
		writeJSONError(w, http.StatusConflict, "project_open_in_desktop", "桌面端正在编辑该项目，请先关闭或保存后再同步")
		return
	}

	s.bodySyncMu.Lock()
	defer s.bodySyncMu.Unlock()

	proj, err := s.findProject(projectID)
	if err != nil {
		if s.hasDeletionTombstone(projectID) {
			writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止恢复待同步正文")
			return
		}
		writeJSONError(w, http.StatusNotFound, "project_not_found", err.Error())
		return
	}
	if proj.IsTrashed() {
		writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止恢复待同步正文")
		return
	}
	payload, err := s.store.LoadPayload(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "payload_error", err.Error())
		return
	}
	body, err := s.loadProjectBodyText(projectID, payload)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "body_error", err.Error())
		return
	}
	locks, err := s.store.LoadBodyLocks(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "locks_error", err.Error())
		return
	}
	newBody, newVer, recovery, err := store.ApplyBodySyncOperation(body, proj.Revision, locks, op)
	if errors.Is(err, store.ErrBodyLocked) {
		writeJSONError(w, http.StatusLocked, "body_locked", err.Error())
		return
	}
	if recovery != nil {
		s.mu.RLock()
		handler := s.onBodyConflict
		s.mu.RUnlock()
		if handler != nil {
			handler(projectID, *recovery)
		}
		writeJSON(w, http.StatusConflict, models.BodySyncSession{
			CoreIdentity:   "frthink-pc-core",
			ProjectID:      projectID,
			DocumentID:     projectID,
			BaseVersion:    proj.Revision,
			BaseText:       body,
			LocalText:      body,
			Conflict:       true,
			RemoteConflict: recovery.Remote,
			Recovery:       recovery,
		})
		return
	}
	payload.Manuscript = newBody
	payload.Chapters = models.ScanChapters(newBody)
	proj.Revision = newVer
	if s.store.HasBodyPages(projectID) {
		if err := s.store.SaveBody(projectID, newBody, payload.Chapters); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "save_body_error", err.Error())
			return
		}
		payload.Manuscript = ""
	}
	if err := s.store.SavePayload(projectID, payload); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "save_payload_error", err.Error())
		return
	}
	if err := s.store.SaveProject(proj); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "save_project_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.BodySyncSession{
		CoreIdentity: "frthink-pc-core",
		ProjectID:    projectID,
		DocumentID:   projectID,
		BaseVersion:  newVer,
		BaseText:     newBody,
		LocalText:    newBody,
	})
}
