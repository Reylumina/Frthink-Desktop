package app

import (
	"slices"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/workspace"
)

func TestSettingsServiceSnapshotNoDrift(t *testing.T) {
	settings := models.NewSettings()
	svc := newSettings(settings)

	// Mutate providers via single-entry helper and verify snapshot matches store.
	svc.mutateProviders(func(list *[]models.ProviderSetting) {
		p := models.NewProviderSetting(models.ProviderDeepSeek)
		p.ID = "prov-1"
		p.Model = "deepseek-chat"
		*list = append(*list, p)
	})

	snap := svc.snapshot()
	if !slices.ContainsFunc(snap.Providers, func(p models.ProviderSetting) bool {
		return p.ID == "prov-1" && p.Model == "deepseek-chat"
	}) {
		t.Fatalf("expected mutated provider in snapshot, got %+v", snap.Providers)
	}

	// Direct store update must also be reflected in snapshot (no dual-truth drift).
	updated := slices.Clone(svc.providers.Peek())
	updated[0].Model = "deepseek-reasoner"
	svc.providers.Set(updated)
	snap = svc.snapshot()
	if snap.Providers[0].Model != "deepseek-reasoner" {
		t.Fatalf("expected snapshot to reflect providers store, got %q", snap.Providers[0].Model)
	}

	// Agents store update must also be reflected in snapshot.
	svc.agents.Update(func(list *[]models.AgentProfile) {
		*list = append(*list, models.AgentProfile{ID: "ag-1", Name: "编辑"})
	})
	svc.addGlobalPreset()
	svc.addAIFlavorRule()
	svc.aiFlavorRules.Update(func(list *[]models.AIFlavorRule) {
		(*list)[0].Text = "禁用排比"
	})
	snap = svc.snapshot()
	if !slices.ContainsFunc(snap.Agents, func(ag models.AgentProfile) bool {
		return ag.ID == "ag-1" && ag.Name == "编辑"
	}) {
		t.Fatalf("expected agents store update in snapshot, got %+v", snap.Agents)
	}
	if len(snap.GlobalPresetItems) != 1 || len(snap.AIFlavorRuleItems) != 1 {
		t.Fatalf("expected preset and flavor rule store updates in snapshot, got presets=%d rules=%d",
			len(snap.GlobalPresetItems), len(snap.AIFlavorRuleItems))
	}
	if snap.EffectiveAIFlavorRules() != "禁用排比" {
		t.Fatalf("EffectiveAIFlavorRules = %q, want %q", snap.EffectiveAIFlavorRules(), "禁用排比")
	}
}

func TestShelfControllerMutateProjectsSyncsStoreAndCounts(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	a := New(workspace.New(st))
	defer a.Close()

	p1 := models.Project{ID: "p1", Title: "Book One", BranchRootID: "p1"}
	p2 := models.Project{ID: "p2", Title: "Book One Branch", BranchRootID: "p1"}
	a.shelf.setProjects([]models.Project{p1, p2})

	if got := len(a.shelf.projectsStore.Peek()); got != 2 {
		t.Fatalf("expected 2 projects in store, got %d", got)
	}
	if got := a.shelf.branchCounts["p1"]; got != 2 {
		t.Fatalf("expected branch count 2 for p1, got %d", got)
	}

	a.shelf.mutateProjects(func(list *[]models.Project) bool {
		now := models.Now()
		(*list)[1].TrashedAt = &now
		return true
	})

	if !a.shelf.projectsStore.Peek()[1].IsTrashed() {
		t.Fatal("expected trashed state synced to projectsStore")
	}
	if got := a.shelf.branchCounts["p1"]; got != 1 {
		t.Fatalf("expected branch count 1 after trashing branch, got %d", got)
	}
}

func TestTaskRegistryWakesTasksRev(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	a := New(workspace.New(st))
	defer a.Close()

	before := a.tasksRev.Peek()
	a.tasks.Start(taskrun.KindTranslation, 1, "全文翻译")
	if a.tasksRev.Peek() <= before {
		t.Fatalf("expected tasksRev to advance on Start: before=%d after=%d", before, a.tasksRev.Peek())
	}

	mid := a.tasksRev.Peek()
	a.tasks.Progress(taskrun.KindTranslation, 1, 2, 5, "translate", "正在翻译")
	if a.tasksRev.Peek() <= mid {
		t.Fatalf("expected tasksRev to advance on Progress: mid=%d after=%d", mid, a.tasksRev.Peek())
	}

	a.tasks.Complete(taskrun.KindTranslation, 1, "翻译完成")
	snap := a.tasks.Snapshot()
	if len(snap) != 1 || snap[0].Status != taskrun.StatusCompleted {
		t.Fatalf("expected completed task snapshot, got %+v", snap)
	}
}
