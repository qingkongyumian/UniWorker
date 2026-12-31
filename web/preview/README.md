# UniWorker 协作工作台与本机 Agent 控制台原型

参考 [frontend-design](https://github.com/anthropics/skills/tree/main/skills/frontend-design) 与 [VoltAgent/awesome-design-md 的 Linear 设计规范](https://github.com/VoltAgent/awesome-design-md/blob/main/design-md/linear.app/DESIGN.md) 设计。主工作台与 `uniworker-agent` 本机管理控制台共用同一套浅色克制视觉体系（瓷白 `#ffffff`、雾灰 `#f6f7f9`、细分隔线 `#e5e7ed`、墨色 `#202430`、单一蓝紫强调色 `#5661c9`）。

## 两个独立单文件原型

1. **UniWorker 协作工作台**：`web/preview.html`（在线：`http://localhost:5272/preview.html`）
   - 工作流：收件箱、全部任务（列表 + 看板分栏）、私聊、执行记录（节点全文检索）、项目（左侧项目进度栏 + 目标与完成度 + 按状态分列的任务进展 + 主管规划 + 资源/成员/节点侧栏）、定时计划（双向关联任务）。
   - 团队与资源：数字员工（保留原版 `BadgeHallView` 3D 挂绳工牌舞台 + 工牌墙 + 目录，实时显示 IM 机器人徽标）、电脑（分栏控制台 + 设备卡片墙，E2EE 配对向导）、Agent（运行时 × 电脑矩阵 + 表格 + 详情抽屉，可只看有实例的电脑）、MCP 服务（分面筛选 + 可展开服务行 + 全局工具表）、技能（卡片库 + 目录/正文/标识三栏阅读器）。标识规则见 [docs/RESOURCE_IDENTITY.md](../../docs/RESOURCE_IDENTITY.md) 与 `server/internal/uwrn`。
   - 系统与治理：**模型与引擎**（多厂商 API Key + 服务端本机 CLI Agent 协同与一键 Key 注入）、**消息机器人**（飞书 / 钉钉 / 企业微信）、**脱敏规则**（实时正则沙盒）、**企业定制**（全局即时生效）、**用户与角色**（角色 = 菜单权限三态 + 数据范围，成员可叠加多角色）、**审计记录**（JSON 展开与 CSV 导出）、**资源标识**（定位符解析器、命名规则表、重名体检）、**个人设置**（设备会话与 PAT 令牌）。
   - **右下角圆形 AI 助手**（`Alt + J`）：可随时切换服务端 API 模型或服务端本机 Agent，内置 `uniworker-mcp` / `uniworkerctl` 全套能力，支持**文字、语音转写与图片/报错截图多模态识别闭环**。

2. **UniWorker 本机 Agent 控制台（`uniworker-agent`）**：`web/agent-preview.html`（在线：`http://localhost:5272/agent-preview.html`）
   - 由 `web/preview/agent_ui.html` 同源生成，并自动写回 `server/cmd/uniworker-agent/localui_html.go`。
   - 告别单列竖屏：采用左侧导航 + 左右分栏工作台，支持概览与零信任网关、已纳管 MCP 分栏管理与策略开关、自动发现按来源筛选与批量导入、本机 Agent/CLI 目录、全文检索日志与 `mcp.d` 热加载模板。
   - 双模兼容：在 `uniworker-agent ui` 下直连真实 Go 接口；独立打开 `agent-preview.html` 时自动进入可交互演示模式。

## 构建与回归测试

```bash
cd web && node preview/build.mjs
cd server && go test ./cmd/uniworker-agent/...
python3 tests/preview.py http://localhost:5272/preview.html
```
