package uwrn

import (
	"strings"
	"testing"
)

func TestNewUIDIsV7AndSortable(t *testing.T) {
	a, b := NewUID(), NewUID()
	if !ValidUID(a) || a[14] != '7' {
		t.Fatalf("not a uuidv7: %s", a)
	}
	if a == b {
		t.Fatal("uids must be unique")
	}
	if a[:8] > b[:8] {
		t.Fatal("time prefix must not go backwards")
	}
}

func TestDeriveUIDIsStableAndScoped(t *testing.T) {
	a := DeriveUID("hz-01", Agent, "AG-101")
	if a != DeriveUID("hz-01", Agent, "AG-101") {
		t.Fatal("derive must be deterministic")
	}
	if a == DeriveUID("hz-01", Host, "AG-101") || a == DeriveUID("hz-02", Agent, "AG-101") {
		t.Fatal("type and workspace must be part of the derivation")
	}
	if !ValidUID(a) || a[14] != '5' {
		t.Fatalf("bad derived uid %s", a)
	}
}

func TestHandleRules(t *testing.T) {
	for _, ok := range []string{"codex", "codex-2", "pc-01", "s3"} {
		if !ValidHandle(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "Codex", "a__b", "-x", "数据工作站", strings.Repeat("a", 64)} {
		if ValidHandle(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func TestSlugifyAndUniqueHandle(t *testing.T) {
	if got := Slugify("Claude Code (服务端)"); got != "claude-code" {
		t.Fatalf("got %q", got)
	}
	if Slugify("数据工作站") != "" {
		t.Fatal("pure CJK names must fall back to code")
	}
	taken := map[string]bool{"codex": true, "codex-2": true}
	if got := UniqueHandle("codex", func(s string) bool { return taken[s] }); got != "codex-3" {
		t.Fatalf("got %q", got)
	}
}

func TestParseRoundTrip(t *testing.T) {
	for _, in := range []string{
		"uw://hz-01/host/data-station",
		"uw://hz-01/host/data-station/agent/codex-2",
		"uw://hz-01/host/data-station/mcp/postgresql/tool/db_run_readonly_sql",
		"uw://hz-01/skill/import/schema-grounding@v1.4",
		"uw://hz-01/employee/se-001",
	} {
		r, err := Parse(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if r.PathForm() != in {
			t.Fatalf("round trip %s -> %s", in, r.PathForm())
		}
	}
	id := "uw:hz-01:agent:" + NewUID()
	r, err := Parse(id)
	if err != nil || r.IDForm() != id || r.Type != Agent {
		t.Fatalf("id form: %+v %v", r, err)
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{
		"", "pc-01", "uw://hz-01", "uw://hz-01/host", "uw://hz-01/nope/x",
		"uw://hz-01/host/a__b", "uw://hz-01/host/x@v1", // only versioned types may carry @version
		"uw:hz-01:agent:not-a-uuid", "uw://hz-01/skill/import",
	} {
		if _, err := Parse(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestToolCallNameDisambiguatesAndCaps(t *testing.T) {
	taken := map[string]bool{}
	first := ToolCallName("pc-01", "filesystem", "read_file", taken)
	taken[first] = true
	second := ToolCallName("pc-02", "filesystem", "read_file", taken)
	if first != "filesystem__read_file" || second != "pc-02__filesystem__read_file" {
		t.Fatalf("got %q %q", first, second)
	}
	long := ToolCallName("h", strings.Repeat("m", 40), strings.Repeat("t", 40), map[string]bool{})
	if len(long) > 64 || long != ToolCallName("h", strings.Repeat("m", 40), strings.Repeat("t", 40), map[string]bool{}) {
		t.Fatalf("long name must be capped and stable: %q", long)
	}
}

func TestSpecsCoverEveryType(t *testing.T) {
	for _, ty := range []Type{Host, Employee, Agent, MCP, Tool, Skill, Project, Task, Run, Plan, Channel, Provider, Member, Rule} {
		if Specs[ty].Type != ty {
			t.Errorf("missing spec for %s", ty)
		}
	}
	if Specs[Agent].Parent != Host || Specs[MCP].Parent != Host || Specs[Tool].Parent != MCP {
		t.Fatal("scope chain broken")
	}
}
