# 原型 ↔ 正式实现 对照

**比对范围**

- 原型：`web/preview/*`（`app.jsx` / `resources.jsx` / `projects.jsx` / `governance.jsx` / `copilot.jsx` / `hosts.jsx` / `model.js` 种子数据 + localStorage，无后端）
- 正式实现：`server/`（Go：chi + Eino + SQLite/PostgreSQL）与 `web/src/`（React 19 + TS + Vite）

**结论概览**：协作主链路（收件箱 / 任务对话 / 项目与议题 / 自动化 / 审批 / 私聊 / 搜索）、治理四件套（脱敏 / 企业定制 / 审计 / 消息机器人）、边缘执行（本机 Agent、E2EE、MCP 网关、HITL、检查点）已对齐；**资源标识、AI 助手、角色权限模型、技能库 / Agent 矩阵、主管规划**这五块是原型有、代码没有。

## 1. 协作

| 功能 | 原型 | 正式 | 证据 / 说明 |
| --- | --- | --- | --- |
| 收件箱 | ✅ | ✅ | `web/src/App.tsx` inbox；`/api/v1/notices` + `/api/v1/tasks` |
| 任务列表 + 看板 | ✅ | 🟡 | 正式「任务对话」是会话视图（`TasksView` / `Thread`）；看板在「项目与议题」（`WorkView` 状态列 + 时间线），两套模型 |
| 员工私聊 | ✅ | ✅ | `web/src/views/Chats.tsx` |
| 执行记录（节点全文检索） | ✅ | 🟡 | 正式只有任务内的 runs + `runContext` 资源快照；**没有全局执行记录页，也没有节点全文检索** |
| 项目 | ✅ | ✅ | `WorkView`（`work_items` kind=project） |
| 定时计划 + cron 表达式 | ✅ | ✅ | `Operations.tsx` 的 `schedule` 输入（默认 `0 9 * * 1-5`）+ `scheduler.Next` |
| 全局搜索 | ✅ | ✅ | `search` 页 |
| 审批中心 | ✅（任务内放行） | ✅ | `approvals` 页 + `delegate` / `reviewers` |

## 2. 团队与资源

| 功能 | 原型 | 正式 | 证据 / 说明 |
| --- | --- | --- | --- |
| 数字员工 工牌舞台 / 工牌墙 / 目录 | ✅ | ✅ | `BadgeHallView.tsx` + `Staff.tsx` |
| 数字员工 归档 / 恢复 | ✅ | ✅ | `Staff.tsx`「归档员工」+ `api.archived()`（`employee_archives`） |
| 员工记忆 `memory.md` | ✅（字段 + 编辑） | 🟡 | 服务端已注入指令（`runtime.loadMemoryPrompt` + `employeeInstruction`）；**前端没有记忆编辑 UI** |
| 电脑 分栏控制台 / 设备卡片墙 | ✅ | 🟡 | `HostsView.tsx`（列表 + 详情 + 本机 MCP + 探活）；没有「设备卡片墙」视图 |
| 电脑 配对向导 | ✅ | 🟡 | 正式靠 `uniworker-agent join` + 一次性接入令牌（`Modals.tsx`），没有向导 UI |
| Agent「运行时 × 电脑」矩阵 + 表格 + 抽屉 | ✅ | ❌ | 正式没有 Agent 矩阵页；Agent 在正式模型里是 `eino` / `readonly` / 导入档案 |
| MCP 分面筛选 + 可展开行 + 全局工具表 | ✅ | 🟡 | `HostsView` 按电脑列 MCP；`ToolsView` 是外部连接器；**没有全局工具表** |
| 技能库（卡片库 + 阅读器 + 标识抽屉） | ✅ | ❌ | 正式没有技能库页，技能只出现在任务选择器与员工 spec |
| 资源标识（uid / 编号 / handle / 定位符解析器 / 命名规则 / 重名体检） | ✅ | ❌ | `server/internal/uwrn` 只有规则包 + 单测，**没有被 db / handler / runtime 使用**，也没有 UI |

## 3. 系统与治理

| 功能 | 原型 | 正式 | 证据 / 说明 |
| --- | --- | --- | --- |
| 模型与引擎（多厂商 API Key） | ✅ | ✅ | `ModelForm` + `app_settings` |
| 服务端本机 Agent + 一键 Key 注入 | ✅ | ❌ | 服务端没有 `serverAgents` 概念（`grep serverAgents` 无结果） |
| 消息机器人（飞书 / 钉钉 / 企微）+ 发送人映射 + 群聊派单 | ✅ | ✅ | `channels` / `senders` / `relay` |
| 脱敏规则 + 实时正则沙盒 | ✅ | ✅ | `redact` 页 + `/api/v1/guard/redact-test` |
| 企业定制 | ✅ | ✅ | `/api/v1/branding` |
| 用户与角色（菜单三态 + 数据范围） | ✅ | 🟡 | `Members` 只有 成员 / 审批员 / 管理员 + 授权勾选；**没有菜单权限与数据范围模型** |
| 审计记录 | ✅ | ✅ | `AuditView.tsx` |
| 个人设置（设备会话 / 令牌 / 改密） | ✅ | 🟡 | `account` = 偏好 + 会话 + 改密；个人令牌签发在成员 / 权限区 |

## 4. AI 助手

| 功能 | 原型 | 正式 | 证据 / 说明 |
| --- | --- | --- | --- |
| 右下角圆形助手（引擎切换 / 三页签 / 语音 / 图片 / 支持的命令 / Esc 关闭） | ✅ | ❌ | `web/src` 里没有 copilot 组件（`grep "AI 助手\|ai-orb"` 无结果） |

## 5. 任务详情

| 功能 | 原型 | 正式 | 证据 / 说明 |
| --- | --- | --- | --- |
| 执行方切换（数字员工 + 执行 Agent） | ✅ | ✅ | 本轮新增：`GET/POST /api/v1/tasks/{id}/execution` + `Thread` 的「执行方」卡片 |
| 实时日志 | ✅ | ✅ | 本轮新增：`openTaskSSE` 订阅 `/api/v1/tasks/{id}/events` |
| 改派 / 验收 / 退回 / 授权放行 / 补充信息 | ✅ | ✅ | `Thread` reply + `approvals` |
| 附件 | ✅ | ✅ | `Attachments.tsx`（永久删除，带权限与审计） |
| 评论（归档 + 恢复） | ✅ | ✅ | 本轮：`remove` 保留正文、`unremove` 恢复、他人不可见 |
| 交付物 / 版本 | ✅ | ✅ | artifact |

## 6. 项目

| 功能 | 原型 | 正式 | 证据 / 说明 |
| --- | --- | --- | --- |
| 目标 / 进度 / KPI 头卡 + 按状态分列 | ✅ | 🟡 | `WorkView` 有状态列与时间线，没有 KPI 头卡 |
| 主管规划（对话拆解 + 一键创建任务） | ✅ | ❌ | 正式没有 |
| 项目搜索 / 项目内任务搜索 | ✅ | ✅ | `WorkView` 搜索（标题 / 正文 / 标签 / 讨论） |
| 多代码仓库 | ✅ | ❌ | `work_items` 没有 repo 字段 |
| 长期项目（不设截止） | ✅ | ✅ | `due` 可空，列表显示「未排期」 |
| 暂停 / 恢复项目 | ✅ | 🟡 | 工作项有归档 / 恢复，没有「暂停」状态 |
| 归档 / 恢复（项目 / 计划 / 绑定 / 发送人 / 档案 / 评论 / 员工） | ✅ | ✅ | 本轮 + 已有 |

## 7. 平台能力

| 功能 | 原型 | 正式 | 证据 / 说明 |
| --- | --- | --- | --- |
| MCP 网关 `/mcp/agent` | ✅（助手内置工具） | ✅ | `internal/mcpgateway` |
| E2EE 边缘通道 | ✅ | ✅ | `internal/daemonws`（Ed25519 + X25519） |
| HITL 审批 + 检查点 | ✅ | ✅ | `hitl_tool.go` / `checkpoint.go` |
| 本机 Agent 控制台 | ✅ | ✅ | `uniworker-agent` + `web/preview/agent_ui.html` |
| 用量分析 | ❌ | ✅ | 正式多出来的 `analytics` 页 |

## 重点缺口（建议顺序）

1. **资源标识落地**：`uwrn` 规则包已经写好但没接入——uid / handle / 定位符是授权、审计、外键的基础，原型里已经按它做了 UI。
2. **AI 助手**：正式前端完全没有；服务端已有任务 SSE 与 MCP 网关，缺的是前端组件。
3. **角色权限模型**：菜单三态 + 数据范围（原型已做），正式只有三种固定角色。
4. **技能库 / Agent 矩阵 / 全局工具表**：资源多了以后没法管理。
5. **主管规划**：原型里的对话拆解 + 一键建任务。
6. **员工记忆的前端编辑**：服务端已注入，缺 UI。
7. 零散：多代码仓库、全局执行记录页（节点检索）、服务端本机 Agent。

## 实现方式不同但等价（不必强行对齐）

- 看板：原型在「全部任务」，正式在「项目与议题」（工作项模型）。
- Agent 概念：原型是「本机 CLI Agent vs 服务端 Agent」，正式是 `eino` / `readonly` / 导入档案 + 宿主机与工具选择。
- 电脑配对：原型是向导 UI，正式是 CLI `join` + 一次性令牌。
