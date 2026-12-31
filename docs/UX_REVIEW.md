# UniWorker 协作工作台原型、本机 Agent UI 与 Multica 功能复核

- **主工作台原型**：[web/preview.html](../web/preview.html) · [在线预览](http://localhost:5272/preview.html)
- **`uniworker-agent` 本机控制台原型**：[web/agent-preview.html](../web/agent-preview.html) · [在线预览](http://localhost:5272/agent-preview.html)（同源写回 [localui_html.go](../server/cmd/uniworker-agent/localui_html.go)）
- **最新截图**：[收件箱](preview/inbox.png) · [模型与引擎](preview/models.png) · [消息机器人](preview/channels.png) · [右下角 AI 助手](preview/copilot.png) · [脱敏规则](preview/governance.png) · [数字员工工牌](preview/staff.png) · [电脑分栏控制台](preview/host.png) · [电脑卡片墙](preview/hosts-grid.png) · [执行记录](preview/runs.png) · [本机 Agent UI](preview/agent-ui.png) · [手机端](preview/phone.png)

## 一、核心概念与新增能力

### 1. 统一术语
- **任务 / 定时计划 / 执行记录 / 动态 / 评论 / 私聊**（不再使用“议题 / 讨论”或弹窗评论）。
- 定时计划是重复派工规则；每次触发或试运行都会生成一条独立任务，计划与任务双向可跳。

### 2. 服务端模型与本机 Agent 协同（`模型与引擎`）
- 支持同时接入多家厂商 API（Anthropic、OpenAI、DeepSeek、Google Gemini、通义千问及内网私有 vLLM），随时热切换**主推理模型、备选回退模型、视觉多模态模型与语音转写模型**。
- 支持纳管部署服务器本机安装的 CLI Agent（`Claude Code`、`Codex CLI`、`Gemini CLI` 及 `内置 Eino 引擎`），支持一键注入并复用服务端 API Key 或使用宿主机独立凭证，切换即记审计并同步至右下角 AI 助手。

### 3. 企业消息机器人接入（`消息机器人`）
- 支持 **飞书、钉钉、企业微信** 机器人（Stream 长连接免公网 IP / Webhook 回调），支持「专属员工直连」与「工作区总前台智能分发」两种模式、外部账号映射、互动审批卡片回写与一键模拟群聊 `@派单`。
- 绑定结果实时同步至原版 3D 数字员工工牌（`已绑 飞书机器人` 等徽标自动点亮）。

### 4. 右下角圆形 AI 闭环助手（`Alt + J`）
- 替代原“快速对话”，常驻右下角且为分页器与评论发送按钮预留安全边距，避免遮挡。
- 顶部下拉可随时切换驱动引擎（任意服务端 API 模型或服务端本机 Agent）。
- 内置 `uniworker-mcp` / `uniworkerctl` 全套能力，支持在对话和「待办快批」Tab 内直接查待办、派发新任务、验收交付物、放行高危授权、查报错运行、切换主模型。
- 完整支持 **文字 + 语音（录音动态波形与转写）+ 图片/报错截图（多模态识别并一键按结果创建任务）**。

### 5. 企业治理与个人设置
- **脱敏规则**：支持规则检索、分类筛选、启停与编辑，内置实时正则脱敏测试沙盒。
- **企业定制**：平台名、企业名、工牌抬头、Logo 缩写与强调色实时联动侧栏、工牌与登录页预览。
- **用户与角色**：管理员 / 审批人 / 普通成员 / 访客四类角色，支持搜索、筛选、分页与停启。
- **审计记录**：覆盖模型切换、Key 注入、IM 派单、高危授权、脱敏拦截与 AI 助手工具调用，支持展开 JSON 与导出 CSV。
- **个人设置**：通知与快捷键偏好、活跃登录设备会话撤销、个人访问令牌（PAT）签发（单次明文展示）与吊销。

### 6. 全新 `uniworker-agent` 本机管理控制台
- 彻底废弃原深色单列竖屏页面，重做为 **左侧分组导航 + 右侧多视图/左右分栏工作台**：
  - 概览与零信任网关（一键复制 `/mcp`、`agent-card.json`、`server.json`）
  - 已纳管 MCP 左右分栏（搜索、状态/传输筛选、分页、零信任策略实时开关、工具级检索）
  - 自动发现导入（按 Claude Code / Cursor / Codex / VS Code / Antigravity / Qoder / dbx 来源筛选 + 批量勾选导入）
  - 本机 Agent 与 CLI 目录（搜索 + 类型筛选）
  - 运行日志（关键字实时检索 + 分类筛选 + 导出）
  - 设备信息与 `mcp.d` 零重启热加载模板

## 二、对照 Multica 与真实代码的评估要点

此前 [MULTICA_PARITY.md](MULTICA_PARITY.md) 的 204 项统计仍显著高估了当前正式版的实际可用性。正式重构仍需优先补齐以下 P0 缺口：

| 优先级 | 问题 | 通过标准 |
|---|---|---|
| P0 | `work.go` 允许在无成功运行及产物版本的情况下直接标记已完成 | 严格绑定运行 ID、产物版本、验收人与结论；拦截并发与未交付验收 |
| P0 | 退回重做仅截取最近 4 条讨论 | 结构化保存修改要求与基准版本，保留历史版本对照 |
| P0 | `App.tsx` 启动写死 `setFactoryId('hz-01')` | 支持真实多工作区切换与数据/SSE 隔离 |
| P0 | 正式后端尚未接入本机 CLI Agent（Claude Code / Codex / Gemini CLI）执行适配器 | 在服务端与守护进程打通真实 CLI 调度、API Key 安全注入与流式回传 |
| P1 | `WorkView.tsx` 启动任务后强行跳转运行对话页 | 同一任务页收敛要求、交付物、动态、评论、执行日志与验收 |
| P2 | GitHub App / PR 差异审阅缺失 | 未接入真实代码审阅前不宣称具备与 Multica 等价的代码协作能力 |

## 三、本轮验证结果

- `cd web && node preview/build.mjs`：成功生成 `web/preview.html`、`web/agent-preview.html` 并同源写回 `server/cmd/uniworker-agent/localui_html.go`。
- `cd server && go test ./cmd/uniworker-agent/...`：全部通过。
- `tests/preview.py`（Playwright）：主工作台与 `uniworker-agent` 控制台在 `file://` 与 `http://localhost:5272/` 双端全部通过（多视口零横向溢出、零 `pageerror` / console error，覆盖模型切换、IM 模拟派单与工牌徽标联动、脱敏沙盒、企业定制实时联动、用户与角色、PAT 令牌、AI 小助手切换引擎/语音/图片多模态/MCP 建单、审计检索、以及 `agent-preview.html` 的 MCP 分栏/批量导入/Agent 检索/日志检索）。
- `cd web && npx tsc --noEmit && npm run build`：正式前端编译通过。

> [!NOTE]
> `web/preview.html` 与独立打开的 `web/agent-preview.html` 为交互演示模式（本地状态模拟）；`uniworker-agent ui` 启动的本机控制台会自动连接真实 Go 守护进程 API。
