package workspace

import (
	"fmt"

	"frthink/internal/core/roleplay"
)

// LoadRoleplayArchive reads and decodes the encrypted roleplay archive for
// projectID. A missing archive returns (zero, false, nil).
func (s *Service) LoadRoleplayArchive(projectID string) (roleplay.Archive, bool, error) {
	if s == nil || s.store == nil {
		return roleplay.Archive{}, false, fmt.Errorf("workspace store is not initialized")
	}
	raw, err := s.store.LoadRoleplayArchiveRaw(projectID)
	if err != nil {
		return roleplay.Archive{}, false, err
	}
	if len(raw) == 0 {
		return roleplay.Archive{}, false, nil
	}
	arch, err := roleplay.DecodeArchive(raw)
	if err != nil {
		return roleplay.Archive{}, false, err
	}
	return arch, true, nil
}

// SaveRoleplayArchive encodes archive and persists it encrypted and atomically
// via the store's raw roleplay archive slot (also included in .frthink backups).
func (s *Service) SaveRoleplayArchive(projectID string, archive roleplay.Archive) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	raw, err := roleplay.EncodeArchive(archive)
	if err != nil {
		return err
	}
	return s.store.SaveRoleplayArchiveRaw(projectID, raw)
}
