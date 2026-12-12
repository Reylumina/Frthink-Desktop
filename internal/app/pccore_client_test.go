package app

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
)

func TestPCCoreDistillClientRunsJobAndReturnsPatch(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	const token = "00000000000000000000000000000000"
	srv := pccore.NewServer(nil, nil, "test", func(
		ctx context.Context,
		text string,
		baseline *models.DistillationBaseline,
		onProgress func(done, total int, stage string),
	) (models.VerifiedPatch, error) {
		onProgress(1, 2, "extracting")
		onProgress(2, 2, "merging")
		return models.VerifiedPatch{
			SchemaVersion: models.DistillationPatchSchemaVersion,
			Characters:    []models.CharacterPatch{{ID: "c1", Name: "林渊", AppendOnly: true}},
		}, nil
	})
	if err := srv.Start(port, token, "loopback"); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	client := newPCCoreDistillClient(fmt.Sprintf("127.0.0.1:%d", port), token)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var progress []string
	patch, err := client.distill(ctx, "正文", &models.DistillationBaseline{
		SourceID:     "book-1",
		SourceSHA256: "abc",
	}, func(done, total int, stage string) {
		progress = append(progress, fmt.Sprintf("%d/%d %s", done, total, stage))
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(patch.Characters) != 1 || patch.Characters[0].Name != "林渊" {
		t.Fatalf("patch = %+v", patch)
	}
	if len(progress) == 0 {
		t.Fatal("no progress reported")
	}
}
