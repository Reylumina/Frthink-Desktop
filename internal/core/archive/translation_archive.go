package archive

import (
	"frthink/internal/core/models"
)

type archivedTranslation struct {
	ID         string       `json:"id"`
	Owner      string       `json:"owner"`
	Project    string       `json:"project"`
	Target     string       `json:"target"`
	SourceHash string       `json:"sourceHash"`
	Segment    *int         `json:"segment,omitempty"`
	Index      *int         `json:"index,omitempty"`
	Payload    string       `json:"payload"`
	Text       string       `json:"text"`
	ChunkHash  string       `json:"chunkHash,omitempty"`
	UpdatedAt  *models.Date `json:"updatedAt,omitempty"`
}

func archiveTranslation(segment models.TranslationSegment) archivedTranslation {
	position := new(segment.Segment)
	chunkHash := segment.ChunkHash
	if chunkHash == "" {
		chunkHash = segment.SourceHash
	}
	return archivedTranslation{
		ID:         segment.ID,
		Owner:      segment.Owner,
		Project:    segment.Project,
		Target:     segment.Target,
		SourceHash: segment.SourceHash,
		Segment:    position,
		Index:      position,
		Payload:    segment.Payload,
		Text:       segment.Payload,
		ChunkHash:  chunkHash,
		UpdatedAt:  new(segment.UpdatedAt),
	}
}

func importArchivedTranslation(raw archivedTranslation) (models.TranslationSegment, bool) {
	if raw.SourceHash == "" {
		return models.TranslationSegment{}, false
	}
	position := 0
	if raw.Index != nil {
		position = *raw.Index
	} else if raw.Segment != nil {
		position = *raw.Segment
	}
	payload := raw.Payload
	if payload == "" {
		payload = raw.Text
	}
	updated := models.Now()
	if raw.UpdatedAt != nil {
		updated = *raw.UpdatedAt
	}
	chunkHash := raw.ChunkHash
	if chunkHash == "" {
		chunkHash = raw.SourceHash
	}
	segment := models.TranslationSegment{
		ID:         raw.ID,
		Owner:      raw.Owner,
		Project:    raw.Project,
		Target:     raw.Target,
		SourceHash: raw.SourceHash,
		ChunkHash:  chunkHash,
		Segment:    position,
		Payload:    payload,
		UpdatedAt:  updated,
	}
	if segment.ID == "" {
		segment.ID = models.NewID()
	}
	if segment.Target == "" || segment.Target == "zh-CN" {
		segment.Target = models.DefaultTranslationTarget
	}
	return segment, true
}

// Export builds a one-project JSON payload. universe should contain the
// shared entries enabled for this project; others are filtered out. source
// and translations carry the translation workspace, which lives beside the
// payload in separate encrypted files.
