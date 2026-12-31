package store

import "path/filepath"

const roleplayArchiveRawFile = "roleplay-archive.raw.json"

// LoadRoleplayArchiveRaw reads the raw roleplayArchive JSON preserved from an
// imported Android backup. A missing file returns nil.
func (s *Store) LoadRoleplayArchiveRaw(projectID string) ([]byte, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return nil, err
	}
	data, exists, err := s.readEncryptedFile(filepath.Join(dir, roleplayArchiveRawFile))
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	return data, nil
}

// SaveRoleplayArchiveRaw writes raw roleplayArchive JSON encrypted and
// atomically so Android roleplay data round-trips through desktop losslessly.
func (s *Store) SaveRoleplayArchiveRaw(projectID string, data []byte) error {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(filepath.Join(dir, roleplayArchiveRawFile), data)
}
