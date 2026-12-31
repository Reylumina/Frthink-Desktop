// Package backup holds the store-level orchestration for full backups:
// snapshot export, streaming import, and the staged rollback that keeps a
// failed restore from leaving half-written books behind.
package backup

import (
	"bytes"
	"fmt"
	"io"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// Source is the UI-thread snapshot a full export reads on its goroutine.
// Settings stays as the archive-shaped map because Android backups and
// desktop local files write different key sets.
type Source struct {
	Projects      []models.Project
	Settings      models.AppSettings
	ActiveID      string
	SettingsValue any
	CorpusValue   any
	Tombstones    []models.ProjectDeletionTombstone
	SharedSources []models.LocalSourceDocument
}

// Document reads every book and encodes the full archive.
func Document(st *store.Store, source Source) ([]byte, int, error) {
	var buffer bytes.Buffer
	err := frarchive.WriteFullJSON(&buffer, Stream(st, source))
	if err != nil {
		return nil, 0, fmt.Errorf("生成全量存档失败：%w", err)
	}
	return buffer.Bytes(), len(source.Projects), nil
}

// Stream builds the per-book and per-source readers a full export streams
// from, loading shared-source content on demand.
func Stream(st *store.Store, source Source) frarchive.FullBackupStream {
	return frarchive.FullBackupStream{
		Settings:          source.SettingsValue,
		Corpus:            source.CorpusValue,
		ActiveProjectID:   source.ActiveID,
		Tombstones:        source.Tombstones,
		ProjectCount:      len(source.Projects),
		SharedSourceCount: len(source.SharedSources),
		ProjectAt: func(index int) (frarchive.ExportProject, error) {
			if index < 0 || index >= len(source.Projects) {
				return frarchive.ExportProject{}, fmt.Errorf("书项目索引越界：%d", index)
			}
			return ReadExportProject(st, source.Settings, source.Projects[index])
		},
		SharedSourceAt: func(index int) (models.LocalSourceDocument, error) {
			if index < 0 || index >= len(source.SharedSources) {
				return models.LocalSourceDocument{}, fmt.Errorf("共享资料索引越界：%d", index)
			}
			doc := source.SharedSources[index]
			if doc.Content == "" {
				content, err := st.LoadSharedSourceContent(doc.ID)
				if err != nil {
					return models.LocalSourceDocument{}, fmt.Errorf("读取共享资料「%s」失败：%w", doc.Name, err)
				}
				doc.Content = content
			}
			return doc, nil
		},
	}
}

// WriteFile streams every book straight to a temporary file beside the
// destination and renames it on success, so a full backup never holds the
// whole archive in memory.
func WriteFile(path string, st *store.Store, source Source) (int, error) {
	err := store.WriteFileAtomic(path, func(w io.Writer) error {
		return frarchive.WriteFullJSON(w, Stream(st, source))
	})
	if err != nil {
		return 0, err
	}
	return len(source.Projects), nil
}

// ReadExportProject is the blocking half of one book's place in a full backup:
// every store read it needs, with the failure named after the book so a message
// says which one stopped the export.
func ReadExportProject(st *store.Store, settings models.AppSettings, project models.Project) (frarchive.ExportProject, error) {
	if project.CoverImagePayload == nil && project.CoverImageExternal {
		cover, err := st.LoadProjectCover(project.ID)
		if err != nil {
			return frarchive.ExportProject{}, fmt.Errorf("读取「%s」封面失败：%w", project.Title, err)
		}
		if cover != "" {
			project.CoverImagePayload = &cover
		}
	}
	if err := checkPayloadPresent(st, project); err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」失败，未生成不完整的备份：%w", project.Title, err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」失败，未生成不完整的备份：%w", project.Title, err)
	}
	if err := EnsurePayloadBody(st, &payload, project.ID); err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」正文失败，未生成不完整的备份：%w", project.Title, err)
	}
	if err := EnsurePayloadChat(st, &payload, project.ID); err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」聊天记录失败，未生成不完整的备份：%w", project.Title, err)
	}
	source, err := st.LoadSource(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的翻译原文失败：%w", project.Title, err)
	}
	translations, err := st.LoadTranslations(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的译文失败：%w", project.Title, err)
	}
	narrativeData, err := st.LoadNarrative(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的剧情线失败：%w", project.Title, err)
	}
	graphData, err := st.LoadStoryGraph(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的剧情线失败：%w", project.Title, err)
	}
	roleplayRaw, err := st.LoadRoleplayArchiveRaw(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的演绎存档失败：%w", project.Title, err)
	}
	return frarchive.ExportProject{
		Project:         project,
		Payload:         payload,
		Universe:        settings.EnabledUniverseEntries(payload.EnabledUniverseEntryIDs),
		Source:          source,
		Translations:    translations,
		Narrative:       narrativeData,
		StoryGraph:      graphData,
		RoleplayArchive: roleplayRaw,
	}, nil
}

func checkPayloadPresent(st *store.Store, project models.Project) error {
	exists, err := st.HasPayload(project.ID)
	if err != nil {
		return fmt.Errorf("打开书项目失败：%w", err)
	}
	if !exists {
		return fmt.Errorf("打开书项目失败：payload.json 不存在")
	}
	return nil
}

// EnsurePayloadBody fills a paged body into payload and applies the canonical
// body convention before an export. Paged storage is authoritative whenever
// its metadata exists, even if a legacy payload still carries an inline tail:
// the complete manuscript is read from the pages so a backup never exports
// only the editor's trailing window.
func EnsurePayloadBody(st *store.Store, payload *models.ProjectPayload, projectID string) error {
	meta, err := st.LoadBodyMeta(projectID)
	if err != nil {
		return err
	}
	if meta == nil {
		if st.HasBodyPages(projectID) {
			return fmt.Errorf("%w: 正文页文件存在，但分页元信息缺失", store.ErrCorrupted)
		}
		if payload.Manuscript != "" {
			payload.NormalizeBodyText(0)
		}
		return nil
	}
	paged := meta.PageCount > 0 && !store.BodyInline(meta.PageCount)
	if !paged && payload.Manuscript != "" {
		payload.NormalizeBodyText(0)
		return nil
	}
	body, exists, err := st.LoadBody(projectID)
	if err != nil {
		return err
	}
	if !exists {
		if paged {
			return fmt.Errorf("%w: 正文分页文件缺失", store.ErrCorrupted)
		}
		return nil
	}
	payload.Manuscript = body
	if len(payload.Chapters) == 0 && len(meta.Chapters) > 0 {
		payload.Chapters = meta.Chapters
	}
	payload.NormalizeBodyText(0)
	return nil
}

// EnsurePayloadChat hydrates sharded chat messages into payload before an
// export so archives always contain the complete inline chat history.
func EnsurePayloadChat(st *store.Store, payload *models.ProjectPayload, projectID string) error {
	if payload.ChatRef == nil || !payload.ChatRef.Migrated || len(payload.Messages) > 0 {
		return nil
	}
	messages, err := st.LoadChatShards(projectID, *payload.ChatRef)
	if err != nil {
		return err
	}
	payload.Messages = messages
	payload.ChatRef = nil
	return nil
}
