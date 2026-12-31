package pccore

import (
	"crypto/sha256"
	"encoding/hex"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"

	"frthink/internal/core/models"
)

const (
	patchTaskIDHeader  = "X-Frthink-Task-Id"
	patchReceiptHeader = "X-Frthink-Receipt"
)

var (
	errPatchMissingHeader   = errors.New("PC Core 补丁响应缺少请求头")
	errPatchDuplicateHeader = errors.New("PC Core 补丁响应包含重复请求头")
	errPatchTaskMismatch    = errors.New("PC Core 补丁收据的任务标识不一致")
	errPatchInvalidReceipt  = errors.New("PC Core 补丁收据格式无效")
	errPatchReceiptMismatch = errors.New("PC Core 补丁收据与响应内容不一致")
	errPatchInvalidJSON     = errors.New("PC Core 补丁响应 JSON 无效")
)

type patchTaskID string

// patchReceipt is the SHA-256 of the exact response body; hex appears only at the HTTP boundary.
type patchReceipt [sha256.Size]byte

func newPatchReceipt(body []byte) patchReceipt {
	return patchReceipt(sha256.Sum256(body))
}

func (r patchReceipt) String() string {
	return hex.EncodeToString(r[:])
}

func parsePatchReceipt(raw string) (patchReceipt, error) {
	const hexLen = sha256.Size * 2
	// Android v0.8.405 m4656u only requires the SHA-256 prefix; suffix stays legal.
	if len(raw) < hexLen || !isLowerHex64(raw[:hexLen]) {
		return patchReceipt{}, fmt.Errorf("%w：%q", errPatchInvalidReceipt, raw)
	}
	var receipt patchReceipt
	_, _ = hex.Decode(receipt[:], []byte(raw[:hexLen]))
	return receipt, nil
}

// encodePatch marshals the bare VerifiedPatch once and signs those exact bytes.
func encodePatch(patch models.VerifiedPatch) ([]byte, patchReceipt, error) {
	body, err := jsonv2.Marshal(&patch)
	if err != nil {
		return nil, patchReceipt{}, fmt.Errorf("编码 PC Core 补丁响应失败：%w", err)
	}
	return body, newPatchReceipt(body), nil
}

// writePatch reports whether headers were committed so callers never append a second JSON error.
func writePatch(response http.ResponseWriter, taskID patchTaskID, patch models.VerifiedPatch) (wroteHeader bool, err error) {
	body, receipt, err := encodePatch(patch)
	if err != nil {
		return false, err
	}
	header := response.Header()
	header.Set("Content-Type", "application/json")
	header.Set(patchTaskIDHeader, string(taskID))
	header.Set(patchReceiptHeader, receipt.String())
	response.WriteHeader(http.StatusOK)
	if _, err := response.Write(body); err != nil {
		return true, fmt.Errorf("写入 PC Core 补丁响应失败：%w", err)
	}
	return true, nil
}

func headerValue(header http.Header, key string) (string, error) {
	values := header.Values(key)
	if len(values) == 0 {
		return "", fmt.Errorf("%w：%s", errPatchMissingHeader, key)
	}
	if len(values) > 1 {
		return "", fmt.Errorf("%w：%s（%d 个）", errPatchDuplicateHeader, key, len(values))
	}
	return values[0], nil
}

// decodePatch verifies the receipt before decoding so an unverified patch is never returned.
func decodePatch(taskID patchTaskID, header http.Header, body []byte) (models.VerifiedPatch, error) {
	gotTask, err := headerValue(header, patchTaskIDHeader)
	if err != nil {
		return models.VerifiedPatch{}, err
	}
	if patchTaskID(gotTask) != taskID {
		return models.VerifiedPatch{}, fmt.Errorf("%w：got %q, want %q", errPatchTaskMismatch, gotTask, taskID)
	}
	rawReceipt, err := headerValue(header, patchReceiptHeader)
	if err != nil {
		return models.VerifiedPatch{}, err
	}
	receipt, err := parsePatchReceipt(rawReceipt)
	if err != nil {
		return models.VerifiedPatch{}, err
	}
	if bodyReceipt := newPatchReceipt(body); receipt != bodyReceipt {
		return models.VerifiedPatch{}, fmt.Errorf("%w：receipt=%s bodySha256=%s", errPatchReceiptMismatch, receipt, bodyReceipt)
	}
	var patch models.VerifiedPatch
	if err := jsonv2.Unmarshal(body, &patch); err != nil {
		return models.VerifiedPatch{}, fmt.Errorf("%w：%w", errPatchInvalidJSON, err)
	}
	return patch, nil
}
