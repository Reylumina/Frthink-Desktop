package narrative

import (
	"strings"
	"testing"
)

func TestBookIndexLines(t *testing.T) {
	state := NewMaterializedState("root")
	state.EntityPages["c2"] = EntityPage{
		ID: "c2", Kind: EntityCharacter, Name: "阿岚", Enabled: true,
		Aliases: []string{"岚姐"}, Summary: "码头领航员",
	}
	state.EntityPages["c1"] = EntityPage{
		ID: "c1", Kind: EntityCharacter, Name: "某人", Enabled: true,
	}
	state.EntityPages["off"] = EntityPage{
		ID: "off", Kind: EntityCharacter, Name: "未启用", Enabled: false,
	}
	state.Threads["t2"] = ProspectiveThread{ID: "t2", Goal: "找回密信", State: ThreadReady}
	state.Threads["t1"] = ProspectiveThread{ID: "t1", Goal: "旧案", State: ThreadSatisfied}
	lines := state.BookIndexLines(3)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "[实体:character/c1] 某人") ||
		!strings.Contains(joined, "阿岚（别名：岚姐）：码头领航员") {
		t.Fatalf("entity lines = %v", lines)
	}
	if strings.Contains(joined, "未启用") {
		t.Fatalf("disabled entity leaked: %v", lines)
	}
	if !strings.Contains(joined, "[伏笔:ready/t2] 找回密信") || strings.Contains(joined, "旧案") {
		t.Fatalf("thread lines = %v", lines)
	}
	if len(state.BookIndexLines(1)) != 1 {
		t.Fatalf("cap not applied")
	}
}
