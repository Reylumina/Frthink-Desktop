package archive

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"frthink/internal/core/models"
)

// The envelope is what the iOS and Android clients write around the JSON
// document:
//
//	{"format":"writing-workspace-backup","version":1,
//	 "compression":"gzip+base64","createdAt":<ms>,
//	 "payload":"<base64(gzip(utf8(json)))>"}
//
// Desktop exports readable JSON by default. It still reads an envelope, and
// offers the envelope as the compatibility export, so a file from either
// client opens here and a desktop file can open there.
const (
	EnvelopeVersion = 1
	CompressionName = "gzip+base64"
	ProjectFormat   = "writing-workspace-backup"
	FullFormat      = "frthink-full-backup"
	FileExtension   = "frthink"
)

// Envelope is the outer JSON of a .frthink file.
type Envelope struct {
	Format      string `json:"format"`
	Version     int    `json:"version"`
	Compression string `json:"compression"`
	CreatedAt   int64  `json:"createdAt"`
	Payload     string `json:"payload"`
}

func encodeEnvelope(format string, inner any) ([]byte, error) {
	plain, err := json.Marshal(inner)
	if err != nil {
		return nil, err
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(plain); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	envelope := Envelope{
		Format:      format,
		Version:     EnvelopeVersion,
		Compression: CompressionName,
		CreatedAt:   models.Now().UnixMilli(),
		Payload:     base64.StdEncoding.EncodeToString(compressed.Bytes()),
	}
	return json.MarshalIndent(envelope, "", "  ")
}

func openEnvelope(data []byte) ([]byte, Envelope, error) {
	var envelope Envelope
	if len(data) > MaxBytes {
		return nil, envelope, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, envelope, fmt.Errorf("存档信封无法解析：%w", err)
	}
	if envelope.Version != EnvelopeVersion {
		return nil, envelope, fmt.Errorf("不支持的存档版本：%d", envelope.Version)
	}
	if envelope.Compression != CompressionName {
		return nil, envelope, fmt.Errorf("不支持的压缩方式：%s", envelope.Compression)
	}
	if envelope.Format != ProjectFormat && !isFullBackupFormat(envelope.Format) && !strings.HasSuffix(envelope.Format, "-backup") {
		return nil, envelope, fmt.Errorf("不支持的存档类型：%s", envelope.Format)
	}
	compressed, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		return nil, envelope, fmt.Errorf("存档载荷不是有效的 base64：%w", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, envelope, fmt.Errorf("存档载荷不是有效的 gzip：%w", err)
	}
	defer func() { _ = reader.Close() }()
	plain, err := io.ReadAll(io.LimitReader(reader, MaxBytes))
	if err != nil {
		return nil, envelope, fmt.Errorf("存档载荷解压失败：%w", err)
	}
	return plain, envelope, nil
}

func isFullBackupFormat(format string) bool {
	return format == FullFormat || strings.HasSuffix(format, "-full-backup")
}

// decodeArchive accepts a .frthink envelope or the readable JSON document and
// returns the inner JSON. A plain document comes back with a nil envelope.
func decodeArchive(data []byte) ([]byte, *Envelope, error) {
	var probe struct {
		Format  string `json:"format"`
		Payload string `json:"payload"`
	}
	if err := json.Unmarshal(data, &probe); err == nil && probe.Format != "" && probe.Payload != "" {
		plain, envelope, err := openEnvelope(data)
		if err != nil {
			return nil, nil, err
		}
		return plain, &envelope, nil
	}
	return data, nil, nil
}
