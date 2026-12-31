// Package rbac holds the menu-permission and data-scope rules. The menu keys match the prototype;
// pages the formal app has on top of the prototype are listed too, otherwise they could not be
// governed by a role.
package rbac

import "strings"

// Level is the three-state menu permission: invisible / read-only / editable.
type Level int

const (
	None Level = iota
	Read
	Edit
)

func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "read":
		return Read
	case "edit":
		return Edit
	default:
		return None
	}
}

func (l Level) String() string {
	switch l {
	case Read:
		return "read"
	case Edit:
		return "edit"
	default:
		return "none"
	}
}

// Max returns the stronger of two levels; a user holding several roles gets the maximum.
func Max(a, b Level) Level {
	if b > a {
		return b
	}
	return a
}

// Scope is the four-state data scope.
type Scope string

const (
	ScopeAll      Scope = "all"
	ScopeDept     Scope = "dept"
	ScopeOwn      Scope = "own"
	ScopeProjects Scope = "projects"
)

// Rank orders scopes from widest to narrowest; several roles combine to the widest.
func (s Scope) Rank() int {
	switch s {
	case ScopeAll:
		return 3
	case ScopeDept:
		return 2
	case ScopeOwn:
		return 1
	default:
		return 0
	}
}

type MenuItem struct {
	Key   string
	Label string
}

type MenuGroup struct {
	Title string
	Items []MenuItem
}

// MenuGroups is the single source of truth for menu keys. The first 18 keys are the prototype's.
var MenuGroups = []MenuGroup{
	{Title: "工作流", Items: []MenuItem{
		{"inbox", "收件箱"},
		{"tasks", "全部任务"},
		{"chats", "私聊"},
		{"runs", "执行记录"},
		{"projects", "项目"},
		{"plans", "定时计划"},
		{"approvals", "审批中心"},
		{"search", "全局搜索"},
		{"analytics", "用量分析"},
	}},
	{Title: "团队与资源", Items: []MenuItem{
		{"staff", "数字员工"},
		{"hosts", "电脑"},
		{"agents", "Agent"},
		{"mcp", "MCP 服务"},
		{"skills", "技能"},
		{"resources", "资源全景"},
		{"connectors", "外部资源"},
	}},
	{Title: "系统与治理", Items: []MenuItem{
		{"models", "模型与引擎"},
		{"channels", "消息机器人"},
		{"redaction", "脱敏规则"},
		{"branding", "企业定制"},
		{"members", "用户与角色"},
		{"audit", "审计记录"},
		{"identity", "资源标识"},
		{"setup", "配置向导"},
		{"account", "个人安全"},
	}},
}

// Keys lists every menu key in display order.
var Keys = func() []string {
	out := []string{}
	for _, g := range MenuGroups {
		for _, it := range g.Items {
			out = append(out, it.Key)
		}
	}
	return out
}()

// Label returns the display label of a menu key.
func Label(key string) string {
	for _, g := range MenuGroups {
		for _, it := range g.Items {
			if it.Key == key {
				return it.Label
			}
		}
	}
	return key
}

// Preset is a built-in role. The presets are chosen so that turning enforcement on does not change
// today's behaviour: admin keeps everything, the other two keep the workflow and lose governance.
type Preset struct {
	Code  string
	Name  string
	Desc  string
	Menus map[string]Level
	Scope Scope
}

func menusFor(workflow, resources, governance, approvals Level) map[string]Level {
	m := map[string]Level{}
	for _, k := range Keys {
		switch k {
		case "inbox", "tasks", "chats", "runs", "projects", "plans", "search", "analytics":
			m[k] = workflow
		case "approvals":
			m[k] = approvals
		case "staff", "hosts", "agents", "mcp", "skills", "resources", "connectors":
			m[k] = resources
		case "account":
			m[k] = Edit // 个人安全是自助入口，任何角色都要能改自己的密码
		default:
			m[k] = governance
		}
	}
	return m
}

// Builtins are seeded on first start; they can be copied and archived but not edited in place.
var Builtins = []Preset{
	{Code: "R-01", Name: "管理员", Desc: "全部菜单可编辑，全部数据", Menus: menusFor(Edit, Edit, Edit, Edit), Scope: ScopeAll},
	{Code: "R-02", Name: "审批员", Desc: "工作流与审批可编辑，资源只读", Menus: menusFor(Edit, Read, None, Edit), Scope: ScopeAll},
	{Code: "R-03", Name: "成员", Desc: "工作流可编辑，审批只读，资源只读", Menus: menusFor(Edit, Read, None, Read), Scope: ScopeAll},
}

// PresetFor maps a legacy users.role value to the built-in role code.
func PresetFor(legacyRole string) string {
	switch strings.ToLower(strings.TrimSpace(legacyRole)) {
	case "admin":
		return "R-01"
	case "approver":
		return "R-02"
	default:
		return "R-03"
	}
}

// MenuSet renders a preset's menu levels as the JSON-friendly map stored on the role.
func MenuSet(p Preset) map[string]string {
	out := map[string]string{}
	for k, v := range p.Menus {
		out[k] = v.String()
	}
	return out
}
