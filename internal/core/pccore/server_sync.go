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

func (s *Server) loadPagedBody(projectID string) (text string, exists bool, err error) {
	if !s.store.HasBodyPages(projectID) {
		return "", false, nil
	}
	return s.store.LoadBody(projectID)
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
func (s *Server) handleTombstonesGet(w http.ResponseWriter, _ *http.Request) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	items, err := s.store.LoadDeletionTombstones()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "tombstones_error", err.Error())
		return
	}
	if items == nil {
		items = []models.ProjectDeletionTombstone{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tombstones": items})
}

func (s *Server) handleTombstonesPost(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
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
}

func (s *Server) bodySyncProjectID(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return "", false
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	if err := store.ValidProjectID(projectID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_project_id", err.Error())
		return "", false
	}
	return projectID, true
}

func (s *Server) handleBodySyncSession(w http.ResponseWriter, r *http.Request) {
	projectID, ok := s.bodySyncProjectID(w, r)
	if !ok {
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
	body, paged, err := s.loadPagedBody(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "body_error", err.Error())
		return
	}
	if !paged {
		payload, payloadErr := s.store.LoadPayload(projectID)
		if payloadErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "payload_error", payloadErr.Error())
			return
		}
		body = payload.Manuscript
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

func (s *Server) handleBodySyncLocksGet(w http.ResponseWriter, r *http.Request) {
	projectID, ok := s.bodySyncProjectID(w, r)
	if !ok {
		return
	}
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
}

func (s *Server) handleBodySyncLocksPost(w http.ResponseWriter, r *http.Request) {
	projectID, ok := s.bodySyncProjectID(w, r)
	if !ok {
		return
	}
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
}

func (s *Server) handleBodySyncOperations(w http.ResponseWriter, r *http.Request) {
	projectID, ok := s.bodySyncProjectID(w, r)
	if !ok {
		return
	}
	var op models.BodySyncOperation
	if !decodeJSONBody(w, r, &op) {
		return
	}
	if s.projectOpenForBodySync(projectID) {
		writeJSONError(w, http.StatusConflict, "project_open_in_desktop", "桌面端正在编辑该项目，请先关闭或保存后再同步")
		return
	}

	s.bodySyncMu.Lock()
	defer s.bodySyncMu.Unlock()

	proj, err := s.findProject(projectID)
	if err != nil {
		s.writeBodySyncProjectError(w, projectID, err)
		return
	}
	if proj.IsTrashed() {
		writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止恢复待同步正文")
		return
	}
	state, errCode, err := s.loadBodySyncState(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, errCode, err.Error())
		return
	}
	s.applyBodySyncOperation(w, projectID, proj, state, op)
}

func (s *Server) projectOpenForBodySync(projectID string) bool {
	s.mu.RLock()
	openCheck := s.isProjectOpen
	s.mu.RUnlock()
	return openCheck != nil && openCheck(projectID)
}

func (s *Server) writeBodySyncProjectError(w http.ResponseWriter, projectID string, err error) {
	if s.hasDeletionTombstone(projectID) {
		writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止恢复待同步正文")
		return
	}
	writeJSONError(w, http.StatusNotFound, "project_not_found", err.Error())
}

type bodySyncState struct {
	body    string
	payload models.ProjectPayload
	locks   []models.BodyLockSnapshot
}

func (s *Server) loadBodySyncState(projectID string) (bodySyncState, string, error) {
	body, paged, err := s.loadPagedBody(projectID)
	if err != nil {
		return bodySyncState{}, "body_error", err
	}
	payload, err := s.store.LoadPayload(projectID)
	if err != nil {
		return bodySyncState{}, "payload_error", err
	}
	if !paged {
		body = payload.Manuscript
	}
	locks, err := s.store.LoadBodyLocks(projectID)
	if err != nil {
		return bodySyncState{}, "locks_error", err
	}
	return bodySyncState{body: body, payload: payload, locks: locks}, "", nil
}

func (s *Server) applyBodySyncOperation(w http.ResponseWriter, projectID string, proj models.Project, state bodySyncState, op models.BodySyncOperation) {
	newBody, newVer, recovery, err := store.ApplyBodySyncOperation(state.body, proj.Revision, state.locks, op)
	if errors.Is(err, store.ErrBodyLocked) {
		writeJSONError(w, http.StatusLocked, "body_locked", err.Error())
		return
	}
	if recovery != nil {
		s.notifyBodyConflict(projectID, *recovery)
		writeJSON(w, http.StatusConflict, models.BodySyncSession{
			CoreIdentity:   "frthink-pc-core",
			ProjectID:      projectID,
			DocumentID:     projectID,
			BaseVersion:    proj.Revision,
			BaseText:       state.body,
			LocalText:      state.body,
			Conflict:       true,
			RemoteConflict: recovery.Remote,
			Recovery:       recovery,
		})
		return
	}
	s.saveBodySyncResult(w, projectID, proj, state.payload, newBody, newVer)
}

func (s *Server) notifyBodyConflict(projectID string, recovery models.BodyRecoveryPoint) {
	s.mu.RLock()
	handler := s.onBodyConflict
	s.mu.RUnlock()
	if handler != nil {
		handler(projectID, recovery)
	}
}

func (s *Server) saveBodySyncResult(w http.ResponseWriter, projectID string, proj models.Project, payload models.ProjectPayload, newBody string, newVer int) {
	payload.Manuscript = newBody
	payload.NormalizeBodyText(0)
	newBody = payload.Manuscript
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
