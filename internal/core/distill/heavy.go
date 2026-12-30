package distill

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"frthink/internal/core/models"
)

// WorkspaceProtocolV1 is the v0.8.405 PC Core heavy distillation workspace protocol.
const WorkspaceProtocolV1 = "distill-edit-v1"

// HeavyPipelineVersion is the v0.8.405 online heavy workspace pipeline version.
const HeavyPipelineVersion = "online-heavy-workspace-v2"

// ErrCoreUpgradeRequired is returned when a heavy distillation job lacks the
// required workspace protocol compatibility.
var ErrCoreUpgradeRequired = errors.New("请升级本地 Core 后再新建重型蒸馏，已有任务仍可查询")

// HeavyRawRange marks one raw manuscript segment in a Heavy Distillation plan.
type HeavyRawRange struct {
	StartCP int    `json:"startCp"`
	EndCP   int    `json:"endCp"`
	Chapter string `json:"chapter,omitempty"`
}

// HeavyVolumeMark records one detected volume heading and its starting code point.
type HeavyVolumeMark struct {
	StartCP int    `json:"startCp"`
	Title   string `json:"title"`
}

// HeavyRawProduct holds the multi-product output of one heavy reading pass.
type HeavyRawProduct struct {
	Characters        []models.CharacterCard     `json:"characters,omitempty"`
	Events            []models.EventCard         `json:"events,omitempty"`
	ImitationTemplate string                     `json:"imitationTemplate,omitempty"`
	StyleNotes        string                     `json:"styleNotes,omitempty"`
	Techniques        []string                   `json:"techniques,omitempty"`
	Evidence          []models.WorldEvidenceFact `json:"evidence,omitempty"`
	Warnings          []string                   `json:"warnings,omitempty"`
}

// HeavyMaterialItem is one prioritized material item inside a volume group.
type HeavyMaterialItem struct {
	ID          string   `json:"id"`
	VolumeIndex int      `json:"volumeIndex"`
	Priority    string   `json:"priority"`
	Text        string   `json:"text"`
	Order       int      `json:"order"`
	ProofIDs    []string `json:"proofIds,omitempty"`
}

// HeavyGroup collects heavy distillation material items belonging to one volume.
type HeavyGroup struct {
	VolumeIndex int                 `json:"volumeIndex"`
	Items       []HeavyMaterialItem `json:"items,omitempty"`
}

// HeavyFileMeta identifies a persisted heavy distillation shard.
type HeavyFileMeta struct {
	SourceHash           string `json:"sourceHash"`
	ConfigHash           string `json:"configHash"`
	SelectionFingerprint string `json:"selectionFingerprint"`
	Slot                 string `json:"slot"`
}

// HeavyRefCheck records evidence reference verification for one heavy artifact.
type HeavyRefCheck struct {
	ProvidedIDs   []string `json:"providedIds,omitempty"`
	ValidIDs      []string `json:"validIds,omitempty"`
	QuoteVerified bool     `json:"quoteVerified"`
	Reasons       []string `json:"reasons,omitempty"`
}

// HeavyConfig captures the inputs hashed into a Heavy Distillation configHash.
type HeavyConfig struct {
	Instruction      string
	InputLimit       int
	OutputReserve    int
	ContextTokens    int
	MaxOutputTokens  int
	EvidenceProtocol string
}

var (
	reVolChinese = regexp.MustCompile(`^第[零〇一二三四五六七八九十百千万亿两0-9０１２３４５６７８９]+卷(?:[ \t\x{3000}:：、.．·\-—]+\S.*)?$`)
	reVolShort   = regexp.MustCompile(`^卷[零〇一二三四五六七八九十百千万亿两0-9０１２３４５６７８９]+(?:[ \t\x{3000}:：、.．·\-—]+\S.*)?$`)
	reVolEnglish = regexp.MustCompile(`(?i)^(?:volume|book)[ \t]+\S.*$`)
)

// DetectVolumes scans body line-by-line for Chinese and English volume headings
// (e.g. "第一卷 起风", "卷一", "Volume 1", "Book II").
func DetectVolumes(body string) []HeavyVolumeMark {
	var marks []HeavyVolumeMark
	cp := 0
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		trimmed = strings.TrimSpace(trimmed)
		if trimmed != "" && utf8.RuneCountInString(trimmed) <= 80 {
			if reVolChinese.MatchString(trimmed) || reVolShort.MatchString(trimmed) || reVolEnglish.MatchString(trimmed) {
				marks = append(marks, HeavyVolumeMark{
					StartCP: cp,
					Title:   trimmed,
				})
			}
		}
		cp += utf8.RuneCountInString(line) + 1
	}
	return marks
}

// ConfigHash returns the deterministic SHA-256 hex digest for cfg per v0.8.405.
func ConfigHash(cfg HeavyConfig) string {
	proto := cfg.EvidenceProtocol
	if proto == "" {
		proto = "w3-evidence-v1"
	}
	parts := []string{
		HeavyPipelineVersion,
		proto,
		"1",
		strings.TrimSpace(cfg.Instruction),
		strconv.Itoa(cfg.InputLimit),
		strconv.Itoa(cfg.OutputReserve),
		strconv.Itoa(cfg.ContextTokens),
		strconv.Itoa(cfg.MaxOutputTokens),
	}
	return sha256Hex(strings.Join(parts, "\x00"))
}

// ValidateBinding verifies that job carries a valid DistillationJobBinding
// matching expected and uses a compatible workspace protocol.
func ValidateBinding(job models.DistillationJob, expected models.DistillationJobBinding) error {
	if job.ID == "" {
		return errors.New("任务详情缺少任务标识")
	}
	if job.WorkspaceProtocol != "" && job.WorkspaceProtocol != WorkspaceProtocolV1 {
		return ErrCoreUpgradeRequired
	}
	if job.Binding == nil {
		return errors.New("任务详情缺少绑定信息")
	}
	b := *job.Binding
	if b.ProjectKey == "" || b.VersionKey == "" || b.SelectionHash == "" || b.BaselineHash == "" {
		return errors.New("任务绑定记录无效")
	}
	if expected.ProjectKey != "" && b.ProjectKey != expected.ProjectKey {
		return fmt.Errorf("任务绑定与当前项目不一致")
	}
	if expected.VersionKey != "" && b.VersionKey != expected.VersionKey {
		return fmt.Errorf("任务绑定与当前世界版本不一致")
	}
	if expected.SelectionHash != "" && b.SelectionHash != expected.SelectionHash {
		return fmt.Errorf("任务绑定与当前选区不一致")
	}
	if expected.BaselineHash != "" && b.BaselineHash != expected.BaselineHash {
		return fmt.Errorf("任务绑定与当前书稿或世界资料不一致")
	}
	return nil
}

// BuildHeavyPrompt appends the v0.8.405 heavy distillation instruction blocks
// (first 4000 runes without trimming when non-blank) to body.
func BuildHeavyPrompt(body, distillInstruction, globalPersona string) string {
	var b strings.Builder
	b.WriteString(body)
	if strings.TrimSpace(distillInstruction) != "" {
		b.WriteString("\n【本书蒸馏指令】\n")
		b.WriteString(takeRunes(distillInstruction, MaxInstructionRunes))
		b.WriteString("\n")
	}
	if strings.TrimSpace(globalPersona) != "" {
		b.WriteString("\n【全局人设与分析视角】\n")
		b.WriteString(takeRunes(globalPersona, MaxInstructionRunes))
		b.WriteString("\n")
	}
	return b.String()
}
