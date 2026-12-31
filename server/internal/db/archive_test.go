package db

import (
	"path/filepath"
	"testing"
)

// Archiving must hide a resource from the working lists and still allow a full restore.
func TestArchiveAndRestore(t *testing.T) {
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()

	plan := Plan{ID: "p-1", Owner: "u-1", Title: "每周复盘", Prompt: "汇总渠道数据", Due: 1893456000}
	if err := st.CreatePlan(ctx, plan, ""); err != nil {
		t.Fatal(err)
	}
	live, err := st.Plans(ctx, "u-1", 0)
	if err != nil || len(live) != 1 {
		t.Fatalf("plan not listed: %v %v", live, err)
	}
	if err := st.SetPlanArchived(ctx, "p-1", "u-1", true); err != nil {
		t.Fatal(err)
	}
	if live, err = st.Plans(ctx, "u-1", 0); err != nil || len(live) != 0 {
		t.Fatalf("archived plan still listed: %v %v", live, err)
	}
	if got, err := st.ArchivedPlans(ctx, "u-1"); err != nil || len(got) != 1 || got[0].Title != "每周复盘" {
		t.Fatalf("archived plan missing: %v %v", got, err)
	}
	if err := st.SetPlanArchived(ctx, "p-1", "u-1", false); err != nil {
		t.Fatal(err)
	}
	if live, err = st.Plans(ctx, "u-1", 0); err != nil || len(live) != 1 {
		t.Fatalf("restored plan not listed: %v %v", live, err)
	}
	if err := st.SetPlanArchived(ctx, "missing", "u-1", true); err == nil {
		t.Fatal("archiving an unknown plan should fail")
	}

	if err := st.AddProfile(ctx, "skill", "import:grounding", "先读数据字典再生成 SQL"); err != nil {
		t.Fatal(err)
	}
	names, err := st.Profiles(ctx, "skill")
	if err != nil || len(names) != 1 {
		t.Fatalf("profile not listed: %v %v", names, err)
	}
	if err := st.SetProfileArchived(ctx, "skill", "import:grounding", true); err != nil {
		t.Fatal(err)
	}
	if names, err = st.Profiles(ctx, "skill"); err != nil || len(names) != 0 {
		t.Fatalf("archived profile still grantable: %v %v", names, err)
	}
	if body, err := st.Profile(ctx, "skill", "import:grounding"); err != nil || body == "" {
		t.Fatalf("archived profile body must stay readable: %q %v", body, err)
	}
	if err := st.SetProfileArchived(ctx, "skill", "import:grounding", false); err != nil {
		t.Fatal(err)
	}
	if names, err = st.Profiles(ctx, "skill"); err != nil || len(names) != 1 {
		t.Fatalf("restored profile not listed: %v %v", names, err)
	}

	if _, err := st.CreateIMBinding(ctx, IMBinding{ID: "im-1", Channel: "feishu", Name: "数据分析助手", AppOrBotID: "app-1", Status: "disabled"}, ""); err != nil {
		t.Fatal(err)
	}
	binds, err := st.ListIMBindings(ctx, false)
	if err != nil || len(binds) != 1 {
		t.Fatalf("binding not listed: %v %v", binds, err)
	}
	if err := st.SetIMBindingArchived(ctx, "im-1", true); err != nil {
		t.Fatal(err)
	}
	if binds, err = st.ListIMBindings(ctx, false); err != nil || len(binds) != 0 {
		t.Fatalf("archived binding still routable: %v %v", binds, err)
	}
	if binds, err = st.ListIMBindings(ctx, true); err != nil || len(binds) != 1 || binds[0].Name != "数据分析助手" {
		t.Fatalf("archived binding missing: %v %v", binds, err)
	}
	if err := st.SetIMBindingArchived(ctx, "im-1", false); err != nil {
		t.Fatal(err)
	}
	if binds, err = st.ListIMBindings(ctx, false); err != nil || len(binds) != 1 {
		t.Fatalf("restored binding not listed: %v %v", binds, err)
	}
}
