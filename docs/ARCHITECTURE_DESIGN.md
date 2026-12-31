# UniWorker（通用数字员工平台）详细架构与技术设计文档

> **版本**：v1.2（含多工厂多租户隔离、跨工厂复用迁移与 v3 高质感原型基准）  
> **日期**：2026-12-30  
> **目标技术栈**：`Go 1.26` + `cloudwego/eino (v0.9.24)` + `cloudwego/eino-ext` + `modelcontextprotocol/go-sdk (v1.9.1)` + `PostgreSQL 17 (pgvector)`（单机试点兼容 SQLite）+ `React 19 / TypeScript / Tailwind v4 / shadcn/ui`  
> **需求依据** 内部需求与岗位蓝图，原始附件单独保管。
> **交互原型基准**：prototype/index.html  
> **源码对标仓库**：`reference/`（已浅克隆 `eino`、`eino-ext`、`eino-examples`、`UniEmployee`、`multica`、`paperclip`、`StaffDeck`、`ai-employees`、`Sico`、`AgBox` 共 10 个仓库）

---

## 1. 项目定位、架构总原则与原型澄清

### 1.1 澄清：“为什么刚才原型是 Python 启动的？”

此前交付的 prototype/index.html 是一份 **零后端的纯静态单文件 HTML 交互原型**（仅用于视觉、14 席工牌建模、交互流与双主题定稿评审），`python3 -m http.server 8766` 只是临时用来托管静态文件的 HTTP 命令，**并非平台后端**。

**正式工程架构 100% 是纯 Go**：
- 前端 `React 19 + TypeScript + Tailwind v4 + shadcn/ui` 构建为静态资源 `web/dist/`；
- 后端 `Go 1.26` 通过 `//go:embed` 将 `web/dist/` 内嵌进可执行文件，连同 `CloudWeGo Eino` 运行时、`MCP` 网关、定时调度器与 HTTP/SSE 服务，**编译为单个低内存二进制 `uniworker`**；
- **生产部署零 Python 依赖**（仅在未来个别岗位确需 Python 独有重型库时，才以可选独立容器挂载标准 MCP 协议，主平台常驻内存始终控制在百兆级）。

### 1.2 核心架构总原则

1. **框架负责编排，平台掌控治理**：把 ReAct 循环、流式拼包、Tool Call 解析、有环图、中断恢复交给字节生产验证的 `cloudwego/eino`；把工牌档案、版本快照、任务单状态机、权限重鉴权、审批单、脱敏规则、Token 预算熔断与审计流水 100% 掌控在自有数据库表中。
2. **任务单为一等公民，工牌为治理锚点**：摒弃纯聊天框模式。每次委派生成带唯一 ID 的 `Task`，绑定本企业工牌 `SE-xxx` 及其生效的不可变配置快照 `revision_id`。
3. **配置即代码（Declarative + Immutable Revision）**：新增/修改岗位通过声明式 YAML + `SKILL.md` 完成，单向同步入库生成不可变 `employee_revisions`，杜绝“改了 YAML 不生效”或“历史任务无法复现”。
4. **不可绕过的高危审批与零越权**：所有写操作、生产发布、跨部门拉群、敏感下载均强制经过 `HITLGuardTool` 挂起；审批通过恢复执行时，**必须按原发起人权限重校验**，严禁借用审批人权限，且委派出的子代理强制降级只读。
5. **内网优先与极低内存 Footprint**：单二进制 + PostgreSQL（试点期支持单机 SQLite），不绑 GCP/AWS/K8s 等重云组件，不强依赖 Redis/Kafka/Temporal。

### 1.3 整体三平面系统架构图

```mermaid
flowchart TD
    subgraph Entry["协作与触发层"]
        Web["Web 工位台 (React 19 + //go:embed)"]
        Cron["定时巡检 (robfig/cron/v3)"]
        Hook["Webhook / 开放 API"]
        IM["IM 适配器 (飞书/钉钉/企微 · 长连接)"]
    end

    subgraph Control["控制与治理平面 (Go 1.26 · Chi v5)"]
        Auth["认证与 RBAC / 原发起人上下文"]
        Emp["工牌与版本管理 (SE-xxx + Revision)"]
        TaskSM["统一任务单状态机 (Task Service)"]
        Appr["HITL 审批中心 (TTL / 参数修订 / 重鉴权)"]
        Budget["Token 预算计数与超限熔断"]
        Redact["双层 PII 脱敏引擎 (入模前 + 落库前)"]
    end

    subgraph Runtime["执行平面 (CloudWeGo Eino v0.9.24)"]
        Runner["adk.Runner (Run / Query / ResumeWithParams)"]
        MW["ADK 中间件 (skill / agentsmd / summarization / reduction / patchtoolcalls / dynamictool)"]
        Orch["4 类编排模板 (ChatModelAgent / Workflow / Supervisor / Plan-Execute)"]
        Graph["eino/compose Pregel 有环图引擎 (强类型 State + Branch)"]
        CB["eino/callbacks 全链路切面 (Trace + SSE)"]
    end

    subgraph Infra["连接器与存储底座"]
        MCP["官方 MCP Go SDK (officialmcp 桥接网关)"]
        Ext["内部只读库 / GitLab / 监控 / CRM / OA / VLM"]
        DB["PostgreSQL 17 + pgvector (试点期兼容 SQLite)"]
        CKPT["eino_checkpoints (自定义 JSON Serializer)"]
    end

    Web --> Auth
    Cron --> TaskSM
    Hook --> Auth
    IM --> Auth
    Auth --> Emp
    Auth --> TaskSM
    TaskSM --> Budget
    Budget --> Runner
    Emp --> Orch
    Runner --> MW
    MW --> Orch
    Orch --> Graph
    Graph --> Redact
    Redact --> MCP
    MCP --> Ext
    Graph -->|"HITL 写操作中断"| Appr
    Appr -->|"批准/改参 + 重鉴原发起人"| Runner
    Runner <--> CKPT
    Graph --> CB
    CB --> DB
    CB -->|"SSE 实时推送"| Web
    TaskSM --> DB
    Appr --> DB
```

---

## 2. CloudWeGo Eino (`v0.9.24`) 全景能力映射（源码级核实）

本章所有包路径、类型与方法均已对照本地 `reference/eino`、`eino-ext`、`eino-examples` 源码逐一核实，确保落地开发零 API 猜想。

### 2.1 `eino/adk` 核心 Agent 运行时

| Eino 源码路径 | 核心符号 | 在 UniWorker 中的用途 |
| :--- | :--- | :--- |
| adk/runner.go | `adk.NewRunner` / `Runner.Run` / `Query` / `Resume` / `ResumeWithParams` | 所有数字员工的统一执行入口；产出流式 `AsyncIterator[*AgentEvent]`，通过 `CheckPointStore` 支持持久化中断恢复 |
| adk/chatmodel.go | `adk.NewChatModelAgent` | 单个专岗数字员工的标准运行时载体（绑定人设、模型、白名单工具、中间件） |
| adk/interrupt.go | `Interrupt` / `StatefulInterrupt` / `InterruptCtx` / `ResumeInfo` | 嵌套 Agent 与工具的统一中断上下文传播协议 |
| adk/cancel.go | 递归取消上下文 | 支撑「一键转人工 / 强行终止任务 / 执行超时熔断」时安全回收整条子 Agent 链路 |
| adk/retry_chatmodel.go / failover_chatmodel.go | Retry / Failover 包装器 | 模型网关限流、抖动自动退避重试；主模型故障自动无缝切备模型（如 DeepSeek ↔ Qwen） |

### 2.2 `eino/adk/middlewares` 内置生产级中间件（直接复用，不重复造轮子）

源码实测 eino/adk/middlewares 已内置 8 个中间件，我们直接启用其中 6 个：

| 中间件 | 对应 PRD / 工程价值 |
| :--- | :--- |
| `skill` | 原生按 `SKILL.md` 目录结构**渐进式按需加载**岗位规程（参考示例 middlewares/skill/main.go），直接支撑“改规程只改文档不改代码” |
| `agentsmd` | 原生加载工牌级 `AGENTS.md` 操作契约与红线约束 |
| `summarization` | 长会话/多轮巡检超过上下文阈值时自动折叠摘要，防止 Token 爆炸（替代 `UniEmployee` Python 侧的 `SummarizationMiddleware`） |
| `reduction` | 对超长工具返回（如千行监控日志、大型合同文本）自动瘦身截断或落盘引用 |
| `patchtoolcalls` | 自动修复中断/历史恢复后可能出现的未闭合 `tool_call` 消息配对，防止大模型接口报 `400` |
| `dynamictool` | 当某平台积累数十个 MCP 工具时，按员工白名单动态检索注入所需工具定义，大幅降低 Prompt Token |

### 2.3 `eino/adk/prebuilt` 与 `adk/workflow.go` 多模态编排

| 编排原语 | 源码位置 | 适用岗位场景 |
| :--- | :--- | :--- |
| `Sequential / Parallel / Loop` | adk/workflow.go | 确定性多步流水线，如 `SE-009` 合同预审（脱敏 → 解析 → 并行核查 4 类风险 → 汇总 Diff → HITL 提审） |
| `prebuilt/supervisor` | adk/prebuilt/supervisor | 主从协作小队（Squads），如 `SE-010` 业务哨兵委派只读 `SE-001` SQL 工程师核对回款流水 |
| `prebuilt/planexecute` | adk/prebuilt/planexecute | 多步规划执行与重规划，如 `SE-002` 智能配置师、`SE-003` 自动化测试师 |
| `prebuilt/deep` | adk/prebuilt/deep | 二期深度研究与复杂长程任务 |

### 2.4 `eino/compose`、`eino/callbacks` 与 `eino-ext`

- **底层图编排 eino/compose**：`NewGraph[I, O]`、`pregel.go`（**原生有环图引擎**）、`dag.go`（无环并行图）、`AddBranch` 条件路由、`WithGenLocalState` / `ProcessState` 强类型原子状态、`WithCheckPointStore`、`WithSerializer`、`WithWriteToCheckPointID`、`StateModifier`。
- **全链路观测 eino/callbacks**：挂载全局 `callbacks.Handler`，统一拦截每个 LLM / Tool / Graph 节点的 `OnStart / OnEnd / OnError / OnEndWithStreamOutput`，经脱敏后实时写入 `trace_events` 并推送至前端 SSE；可选同时开启 `eino-ext/callbacks/langfuse`。
- **官方扩展 eino-ext**：
  - **模型适配器**：`components/model/{openai, deepseek, qwen, ark, ollama, claude, gemini}`（国内主流模型及私有 vLLM 一等支持）。
  - **官方 MCP 桥接**：components/tool/mcp/officialmcp 直接对接 `github.com/modelcontextprotocol/go-sdk/mcp`，支持 Tool 名称前缀隔离、白名单筛选、结果后处理钩子（用于脱敏与截断）。
  - **知识检索**：实现 `components/retriever.Retriever` 接口封装 PostgreSQL `pgvector` + FTS/BM25 混合检索。
  - **二期外部 Harness**：`eino-ext/acp` 可按需衔接本机 Coding / 部署 CLI Agent。

---

## 3. 三大核心难题的 Eino 工程保障方案

针对此前讨论中最关心的 3 个问题——**“复杂有环图 & 状态控制”、“审批中断与改参恢复”、“自托管开箱即用”**——以下给出经过源码核实的工程实现方案。

### 3.1 保障一：复杂有环图 & 细粒度状态控制（Pregel 引擎 + 强类型 State）

`eino/compose` 的 `pregel.go` 原生支持有环图、条件分支回边、强类型状态锁与最大步数上限（防死循环）。以 **`SE-001 SQL 工程师`（生成 → AST 安全校验 → 只读试跑 → 报错自纠回环，最多 3 次）** 为例：

```go
type SQLState struct {
    Question   string   `json:"question"`
    DraftSQL   string   `json:"draft_sql"`
    RetryCount int      `json:"retry_count"`
    LastError  string   `json:"last_error"`
    SchemaHits []string `json:"schema_hits"`
    RowsJSON   string   `json:"rows_json"`
}

g := compose.NewGraph[string, *SQLResult](
    compose.WithGenLocalState(func(ctx context.Context) *SQLState { return &SQLState{} }),
)
_ = g.AddLambdaNode("search_schema", searchSchemaFn)
_ = g.AddLambdaNode("generate_sql", generateSQLFn)
_ = g.AddLambdaNode("ast_and_exec", astGuardAndExecFn) // 只读校验 + 执行
_ = g.AddLambdaNode("format_report", formatReportFn)

_ = g.AddEdge(compose.START, "search_schema")
_ = g.AddEdge("search_schema", "generate_sql")
_ = g.AddEdge("generate_sql", "ast_and_exec")
_ = g.AddBranch("ast_and_exec", compose.NewGraphBranch(
    func(ctx context.Context, res *ExecOutcome) (string, error) {
        if res.OK || res.RetryCount >= 3 {
            return "format_report", nil
        }
        return "generate_sql", nil // 报错回环自纠
    },
    map[string]bool{"format_report": true, "generate_sql": true},
))
_ = g.AddEdge("format_report", compose.END)

// 编译时注入持久化 CheckpointStore 与版本化 JSON 序列化器
runnable, err := g.Compile(ctx,
    compose.WithCheckPointStore(pgStore),
    compose.WithSerializer(versionedJSONSerializer),
    compose.WithMaxRunSteps(12), // 强制熔断防无限循环
)
```

**媲美 LangGraph Time-Travel 的分叉与状态修正能力**：
- 使用 `compose.WithCheckPointID(oldID)` + `compose.WithWriteToCheckPointID(newID)` 实现**从历史检查点分叉重跑**，不破坏原轨迹；
- 使用 `compose.StateModifier` 在恢复执行前受控改写节点 State（例如人工修订某个参数或补充业务说明）。

### 3.2 保障二：高危审批中断、人工改参恢复 & 权限零越权

直接对齐官方示例 review_edit_wrapper.go 与 2_review-and-edit/main.go，将所有写操作/高危 MCP 工具统一包进平台强制的 **`HITLGuardTool` 装饰器**：

```mermaid
sequenceDiagram
    actor Req as 原发起人 (如 销售宋佳)
    participant API as Go 控制面 (Task/Approval)
    participant Run as Eino adk.Runner
    participant Tool as HITLGuardTool (写操作包装器)
    participant DB as PG (eino_checkpoints + approvals)
    actor App as 审批人 (如 法务陆明)

    Req->>API: 创建任务 TW-1041
    API->>Run: Query(ctx[originalRequester=宋佳], WithCheckPointID=chk_1)
    Run->>Tool: 调用 oa_submit_legal_review(args)
    Tool->>Tool: 检查 wasInterrupted == false
    Tool->>Run: tool.StatefulInterrupt(ctx, ReviewEditInfo, storedArgs)
    Run->>DB: 序列化写入 eino_checkpoints(chk_1)
    API->>DB: 写入 approvals(status=pending, original_requester_id=宋佳, interrupt_id)
    API-->>Req: SSE: approval.required (任务置 waiting_approval)

    App->>API: 点击「批准 / 以修订参数恢复」
    API->>API: 1. 校验审批人角色与 pending 状态 (CAS 乐观锁防重复批)
    API->>API: 2. 重新校验原发起人(宋佳)账号有效/岗位授权/未离职
    API->>Run: ResumeWithParams(ctx[requester=宋佳], chk_1, Targets{interrupt_id: editedArgs})
    Run->>DB: 读取 eino_checkpoints(chk_1)
    Run->>Tool: 恢复进入 tool.InvokableRun (不重跑前半段 LLM/检索)
    Tool->>Tool: wasInterrupted==true && isResumeTarget==true -> 执行写操作
    Tool-->>Run: 返回结果并写审计日志
    Run-->>API: 任务置 done，SSE 实时推送完整轨迹与产物
```

**关键防越权约束（吸收 `UniEmployee/policy.py`）**：
1. 审批接口收到决策时，**绝不使用审批人 JWT 作为执行上下文**；恢复时重新加载 `approval.original_requester_id` 的账号状态与最小权限，账号停用或授权收回时直接拒绝恢复。
2. 子代理（`supervisor` 下挂的 sub-agent）构建时通过工具策略拦截器**强制剥离所有 `hitl_required` 写工具**，只保留只读工具。

**根除 `gob` 升级反序列化暗雷的双保险**：
1. **自定义 `versionedJSONSerializer`**：利用 compose/checkpoint.go 提供的 `compose.WithSerializer(Serializer)` 接口，注入带 `schema_version` 头的 JSON 序列化器（禁止使用不透明二进制 `gob` 直接裸存长周期审批），所有自定义中断结构体通过 `schema.RegisterName[T]` 稳定注册，并遵守“结构体字段只增不删”兼容性规范。
2. **业务表独立明文落库**：`approvals`（脱敏参数、修订参数、原发起人、工具名）和 `trace_events` 独立于 Eino checkpoint 存储；即使跨大版本遇到极端不兼容的历史未决审批单，也支持在 UI 一键「安全降级转人工」或「按原明文上下文重跑」。

### 3.3 保障三：自托管开箱即用（60 行极简 `PGCheckPointStore`）

源码 eino/internal/core/interrupt.go 显示 `CheckPointStore` 契约极其干净，只有 2 个必选方法 + 1 个可选删除方法：

```go
type CheckPointStore interface {
    Get(ctx context.Context, checkPointID string) ([]byte, bool, error)
    Set(ctx context.Context, checkPointID string, checkPoint []byte) error
}
```

平台只需 ~60 行 Go 代码即可实现同时兼容 **PostgreSQL (`pgx/v5`)** 与 **SQLite（试点单机）** 的持久化 Store（并在任务终态后按保留策略自动清理过期 Checkpoint，防止表膨胀）。**零 GCP/Vertex 依赖、零额外消息队列、重启进程不丢挂起状态。**

---

## 4. 从 PRD 参考开源项目吸收的设计清单（源码对照）

| 参考项目（本地路径） | 我们直接吸收的设计精华 | 我们规避的坑 / 不照搬的部分 |
| :--- | :--- | :--- |
| **`UniEmployee`**<br>源码 | ① 五层模型 `Employee → Workflow/SOP → Skill → Connector → Tool`<br>② policy.py 审批恢复**重校验原发起人权限** + **子代理强降只读**<br>③ approvals.py 审批单 TTL 自动过期与 pending 队列上限<br>④ SQL AST 级只读校验 + `LIMIT` 上限 | 它 README 自述的坑：**YAML 改完不会自动同步 DB** → 我们改成启动/保存单向生成不可变 `employee_revisions`；不搬它的 Python 运行时与联通演示库 |
| **`multica`**<br>源码 | ① go.mod 纯正 Go 1.26 工程栈：`chi/v5 + pgx/v5 + sqlc + robfig/cron/v3`<br>② 001_init.up.sql `issue` 任务单状态机为一等公民<br>③ `runtime_mode: local \| cloud` 预留未来本机 Runner Daemon | 不照搬其 20+ 种 Coding CLI 适配器，V1 专注企业通用数字员工底座（仅在二期通过 `eino-ext/acp` 接入） |
| **`paperclip`**<br>源码 | ① agents.ts 组织汇报线、月度预算字段（`budgetMonthly` / `spentMonthly`）、超限自动暂停与原因<br>② `agent_config_revisions` 配置变更审计<br>③ heartbeat_runs.ts 异步运行账本与成本核算字段 | 不搬它超重的云多租户 runner 体系，精简为 12 张核心业务表 |
| **`StaffDeck`**<br>源码 | ① `React 18/19 + TypeScript + Tailwind v4 + shadcn/ui` 高信息密度工作台审美<br>② 飞书/钉钉/企微渠道抽象接口 | 不搬其桌面客户端打包与 legacy 包袱 |
| **`ai-employees`**<br>源码 | ① employee.json 声明式岗位契约、只读连接能力声明与例行日程格式 | 不直接靠纯文件运行，纳入 Go 控制面统一鉴权与审计 |
| **`Sico`**<br>源码 | ① Cortex（推理）/ Action（工具）/ Memory（经验）职责三分法<br>② 二期“人工修正结果 → Playbook/Skill 回流”思路 | 不做 GUI 模拟器与模型微调训练链路 |
| **`AgBox`**<br>源码 | ① task.py 简洁的按项目/任务隔离上下文模型，防单 Agent 上下文爆炸 | 补齐其缺失的多人权限、HITL 审批与脱敏审计 |

---

## 5. 平台完整功能矩阵与 14 席蓝图映射

### 5.1 平台 7 大核心模块（P0 vs P1）

| 模块 | P0（MVP 必交付，对齐已确认原型） | P1（二期生态扩展） |
| :--- | :--- | :--- |
| **1. 工牌大厅与声明式档案** | 4 大类 14 席工牌展示、认领与自由命题（颁发新 `SE-0XX`）、YAML/表单双模编辑、不可变 `Revision` 快照回滚 | Git 仓库双向 PR 同步、部门级模板市场 |
| **2. 任务工位与状态机** | 统一任务单、`todo / in_progress / waiting_approval / done / blocked / failed` 状态流转、5 列看板、SSE 实时步骤与产物抽屉、一键转人工 | 多员工并行协作看板（Squads 子任务树） |
| **3. HITL 审批中心** | 写操作强拦截、审批单 TTL 自动过期、pending 上限、**支持修改参数后恢复**、**恢复重鉴原发起人权限** | 审批卡片多端同步更新、双人会签 |
| **4. 多端 IM 渠道网关** | 统一 `ChannelAdapter` 接口 + **优先打通公司主力 IM 1 家（长连接入站 + 流式回复 + 交互审批卡片）** | 补齐其余 2 家 IM、`SE-010` 自动建群与 `SE-007` 定时群推模板 |
| **4. MCP 网关与安全护栏** | `officialmcp` 统一纳管 MCP Server、工具白名单（只读 vs HITL）、双层 PII 脱敏引擎（含在线演练器）、SQL AST 只读校验 | 远程 OAuth 个人连接器授权透传、Docker/OpenSandbox 隔离沙箱 |
| **5. 全链路 Trace 与审计** | 每次 Run 记录绑定 `revision_id` + `checkpoint_id`、耗时瀑布图、脱敏入出参、不可篡改审计表 | 接入 Langfuse / OpenTelemetry 统一大盘 |
| **6. Token 预算与验收指标** | 每工牌月度 Token 配额、80% 预警、100% 自动熔断暂停；PRD 5 项硬指标看板（闭环率/返工率/均耗/拦截率/耗时） | 部门成本分摊报表、ROI 自动对比 |
| **7. 自动化与产物工作台** | Cron 定时巡检与 Webhook 触发；14 类岗位结构化产物渲染（SQL+图表、可精修 SVG 泳道图、合同 Diff、体检报告、脱敏双栏预览等） | 人工修正结果回流 Playbook / `SKILL.md` 自动进化 |

### 5.2 四大类 · 14 席蓝图到 4 种 Eino 模板的映射

证明平台“真通用”的核心：**14 个岗位全部收敛到 4 种 Eino 运行模板**。以后新增第 15 席只需新增一份 YAML + `SKILL.md` + 挂接已有 MCP 工具，**零改动 Go 核心代码**：

| 分类（席位数） | 工牌与岗位 | Eino 编排模板 | 核心 MCP / 工具依赖 | 关键 HITL 审批点 |
| :--- | :--- | :--- | :--- | :--- |
| **研发提效（5）** | `SE-001` SQL 工程师 | `compose.Graph`（有环自纠） | 只读业务库 MCP + AST 校验 | 大批量 CSV 导出 |
| | `SE-002` 智能配置师 | `planexecute` | 文档解析 MCP + CI/CD MCP | 写入测试/生产配置 |
| | `SE-003` 自动化测试师 | `planexecute` + Routine | CI/CD MCP + 文档 MCP | 提交正式缺陷单 |
| | `SE-004` 流程绘图师 | `compose.Graph`（结构化 JSON→SVG） | SVG 布局器 + 知识库 MCP | 发布至团队 Wiki |
| | `SE-005` 部署机器人 | `workflow` + `HITL` | CI/CD MCP + 监控 MCP | 生产灰度发布/变更 |
| **交付运维（2）** | `SE-006` 服务巡检卫士 | `ChatModelAgent` + Cron | 监控告警 MCP + IM MCP | 创建 P1 应急工单 |
| | `SE-007` 行业情报员 | `workflow` + Cron | 知识库 MCP + 资讯采集 + IM | 全员/业务群群发 |
| **商务法务（2）** | `SE-008` 产品知识专家 | `ChatModelAgent`（RAG+引用） | 知识库 RAG MCP | 无（纯只读） |
| | `SE-009` 合同预审员 | `workflow` + `HITL` | 文档解析 MCP + 法务规则库 + OA | 提交 OA 法务正式审 |
| **职能支持（5）** | `SE-010` 业务哨兵 | `supervisor` + Cron | CRM/ERP MCP + 只读 `SE-001` + IM | 拉起跨部门催办群 |
| | `SE-011` 工时管家 | `ChatModelAgent` + Cron | ERP 工时 MCP + IM MCP | 批量提醒 / 调整工时 |
| | `SE-012` 档案管家 | `ChatModelAgent` + 脱敏护栏 | 文档归档 MCP + 脱敏引擎 | 签发敏感件下载链接 |
| | `SE-013` 智能报销助理 | `workflow`（VLM+查重）+ `HITL` | VLM 解析 MCP + 财务系统 MCP | 正式提交财务报销流 |
| | `SE-014` 制度百事通 | `ChatModelAgent`（RAG+引用） | 知识库 RAG MCP + IM 路由 | 无（纯只读） |

---

## 6. 核心数据模型（PostgreSQL 17 DDL）与 API / SSE 契约

### 6.1 任务单状态机

```mermaid
stateDiagram-v2
    [*] --> todo : 人工指派 / Cron / Webhook
    todo --> in_progress : Worker 认领并校验预算
    in_progress --> waiting_approval : HITLGuardTool 触发 StatefulInterrupt
    waiting_approval --> in_progress : 批准/改参 + 重鉴原发起人权限
    waiting_approval --> blocked : 驳回 / TTL 过期
    in_progress --> blocked : 一键转人工 / 规则冲突
    in_progress --> done : Run 成功 + 固化 Artifact
    in_progress --> failed : 超时 / 熔断 / 不可恢复错误
    blocked --> todo : 人工处理后重新投递
    done --> [*]
    failed --> [*]
```

### 6.2 核心 16 张数据库表清单

| 表名 | 关键字段 | 索引 / 约束重点 |
| :--- | :--- | :--- |
| `users` | `id`, `username`, `display_name`, `role`, `dept`, `password_hash`, `status`, `created_at` | `UNIQUE(username)`；账号停用即时阻断审批恢复 |
| `employees` | `id`, `badge` (`SE-001`), `name`, `category`, `role`, `archetype`, `execution_mode` (`builtin_eino/local_daemon/remote_mcp`), `network_zone`, `status`, `supervisor_id`, `co_creator`, `active_revision_id`, `monthly_token_limit`, `spend_month`, `used_tokens`, `pause_reason` | `UNIQUE(badge)`；预算字段原子累加触发 80% 预警 / 100% 暂停 |
| `employee_revisions` | `id`, `employee_id`, `ver`, `yaml_spec`, `parsed_config_json`, `change_note`, `created_by`, `created_at` | 不可变追加表；`UNIQUE(employee_id, ver)` |
| `tasks` | `id` (`TW-1042`), `employee_id`, `revision_id`, `execution_mode`, `network_zone`, `runner_id`, `title`, `prompt`, `status`, `priority`, `trigger_source`, `requester_id`, `assignee_user_id`, `checkpoint_id`, `total_tokens`, `duration_ms`, `created_at`, `updated_at` | `INDEX(status, updated_at)`、`INDEX(employee_id, created_at DESC)`；状态流转用 `CHECK` 约束 |
| `task_runs` | `id`, `task_id`, `employee_id`, `revision_id`, `checkpoint_id`, `attempt`, `status`, `model`, `prompt_tokens`, `completion_tokens`, `cost_cents`, `error_msg`, `started_at`, `finished_at` | 支撑单任务成本归集与重试追踪 |
| `trace_events` | `id`, `run_id`, `task_id`, `seq`, `step_name`, `kind` (`system/llm/tool/hitl/error`), `latency_ms`, `tokens`, `redacted_input`, `redacted_output`, `created_at` | `UNIQUE(run_id, seq)`；所有入出参**落库前必过脱敏引擎** |
| `eino_checkpoints` | `checkpoint_id`, `task_id`, `schema_version`, `payload_bytes`, `expires_at`, `updated_at` | Eino `CheckPointStore` 持久化专用；终态任务按策略异步清理 |
| `approvals` | `id` (`AP-8801`), `task_id`, `run_id`, `employee_id`, `checkpoint_id`, `interrupt_id`, `original_requester_id`, `tool_name`, `risk_level`, `summary`, `redacted_args_json`, `edited_args_json`, `status`, `decision_note`, `decided_by`, `decided_at`, `expires_at` | `INDEX(status, expires_at)`；决策使用 `WHERE status = 'pending'` CAS 原子更新防并发双批 |
| `artifacts` | `id`, `task_id`, `employee_id`, `type`, `title`, `payload_json`, `version`, `updated_by`, `created_at` | 支持 `SE-004` 泳道图等产物人工精修产生新 version |
| `mcp_connectors` | `id`, `name`, `transport` (`http/stdio`), `endpoint`, `auth_ref`, `enabled`, `tools_policy_json`, `updated_at` | 凭证只存 `auth_ref`（环境变量/密钥管理键），永不明文入库 |
| `knowledge_buckets` / `knowledge_chunks` | `bucket_id`, `employee_id` / `allowed_depts`, `doc_name`, `chunk_text`, `metadata_json`, `embedding vector(1536)`, `fts_tsv tsvector` | HNSW 向量索引 + GIN 全文索引，按 `bucket_id` 强隔离 |
| `redaction_rules` / `audit_logs` | `rule_id`, `name`, `pattern`, `replacement`, `enabled`, `hits_count` / `actor_id`, `action`, `resource_type`, `resource_id`, `detail_json`, `ip`, `created_at` | `audit_logs` 只追加禁止 UPDATE/DELETE |
| `im_bindings` | `id`, `channel` (`feishu/dingtalk/wecom`), `app_or_bot_id`, `external_tenant_key`, `secret_ref`, `route_mode` (`hub/per_employee`), `default_employee_id`, `enabled`, `config_revision`, `updated_at` | `UNIQUE(channel, app_or_bot_id)`；密钥只存 `secret_ref` |
| `im_user_identities` | `id`, `user_id`, `channel`, `external_account_scope`, `external_user_id`, `display_name_cache`, `created_at` | `UNIQUE(channel, external_account_scope, external_user_id)`；禁用可变昵称做权限键 |
| `im_inbox_events` | `id`, `binding_id`, `external_msg_id`, `chat_id`, `chat_type`, `sender_ext_id`, `payload_json`, `task_id`, `status`, `received_at` | `UNIQUE(binding_id, external_msg_id)`；先落库后 ACK，彻底防丢消息与重复建单 |
| `runners` | `id`, `name`, `kind` (`local_daemon/edge_mcp`), `network_zone`, `capabilities_json`, `status` (`online/offline/busy`), `owner_user_id`, `token_hash`, `last_heartbeat_at`, `created_at` | 跨网络反向 WSS 节点注册表；`INDEX(network_zone, status)` |

### 6.3 核心 REST API 与 SSE 事件契约

| 分组 | 方法与路径 | 说明 |
| :--- | :--- | :--- |
| 认证 | `POST /api/v1/auth/login` / `GET /api/v1/auth/me` | JWT 登录与当前用户上下文 |
| 工牌 | `GET /api/v1/employees` / `GET /api/v1/employees/{id}` | 查询 4 大类工牌与详情 |
| 认领/命题 | `POST /api/v1/employees` / `POST /api/v1/employees/{id}/claim` | 自由命题发新工牌 / 认领既有蓝图席位 |
| 声明式版本 | `PUT /api/v1/employees/{id}/spec` / `GET /api/v1/employees/{id}/revisions` | 校验 YAML 并生成不可变 Revision 快照 |
| 任务工位 | `GET /api/v1/tasks` / `POST /api/v1/tasks` / `GET /api/v1/tasks/{id}` | 创建并异步调度 Eino Runner 执行 |
| 实时流 | `GET /api/v1/tasks/{id}/events` (**SSE**) | 推送：`step.started`, `token.delta`, `tool.called`, `approval.required`, `artifact.updated`, `run.completed`, `run.failed` |
| 人工接管 | `POST /api/v1/tasks/{id}/handoff` / `POST /api/v1/tasks/{id}/cancel` | 触发 Eino 递归取消并转人工阻塞态 |
| 审批中心 | `GET /api/v1/approvals` / `POST /api/v1/approvals/{id}/decision` | 支持 `approve` / `edit_and_approve` / `reject` |
| 产物精修 | `PATCH /api/v1/artifacts/{id}` | 如 `SE-004` 泳道图手工精修节点回存 |
| Trace/审计 | `GET /api/v1/traces` / `GET /api/v1/traces/{runId}` | 瀑布图与脱敏载荷查询 |
| 网关与脱敏 | `GET/PATCH /api/v1/connectors` / `POST /api/v1/guard/redact-test` | MCP 连接器开关、白名单与脱敏演练 |
| 验收指标 | `GET /api/v1/metrics/overview` | 实时聚合闭环率、介入率、拦截率、Token 消耗与 ROI |

---

## 7. 多端 IM 统一接入设计（飞书 / 钉钉 / 企业微信）

针对本企业真实使用场景——群聊 `@` 提问（`SE-008` 产品知识专家、`SE-014` 制度百事通）、定时简报群推（`SE-007` 行业情报员）、异常自动拉群闭环（`SE-010` 业务哨兵）以及移动端一键审批（`HITL` 卡片）——**三家 IM 全部采用原生 Go「长连接模式（WebSocket / Stream）」，彻底摆脱公网 IP、域名、SSL 证书与内网穿透依赖。**

### 7.1 三家 IM 的 Go 长连接 SDK 选型与能力对比

| 平台 | 推荐 Go SDK / 协议 | 接入凭证与模式 | 流式回复 | 交互审批卡片回调 | 主动建群 / 群推 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **飞书 / Lark** | `github.com/larksuite/oapi-sdk-go/v3`（内置 `larkws`） | `App ID + App Secret`<br>WebSocket 长连接 | CardKit 流式打字机卡片 | `card.action.trigger`（3s 内回包并原位更新卡片） | 原生 OpenAPI 支持（`SE-010` 建群 / `SE-007` 推送） |
| **钉钉** | `github.com/open-dingtalk/dingtalk-stream-sdk-go`<br>+ `github.com/alibabacloud-go/dingtalk` | `Client ID + Client Secret`<br>Stream 长连接（五零接入） | `Card.Streaming.Write` AI 流式卡片 | 卡片回调设 `STREAM` 模式直推 Go 服务 | 原生 OpenAPI 支持群发与主动更新 |
| **企业微信** | 智能机器人 WebSocket 长连接<br>`wss://openws.work.weixin.qq.com`<br>（`wecom-aibot-go-sdk` 或薄封装官方 WS 帧） | `BotID + Secret`<br>WebSocket 长连接（免 AES 加解密） | 支持 Markdown 逐字流式推送 | `template_card_event` 回调 + `aibot_respond_update_msg` 原位刷新 | 主动建群/通讯录同步按需补接企微自建应用 OpenAPI |

> **关键设计判断**：不要像早期项目那样强绑 Python 第三方多渠道桥接包。在 Go 里通过统一接口并行挂载 3 套轻量长连接客户端，每条连接内存占用仅 **数 MB**，与主平台 `uniworker` 同进程共享任务状态机、Eino Runner 与 DB 事务，且彻底免去公网 Webhook 验签和跨进程 IPC 复杂性。

### 7.2 统一 `ChannelAdapter` Go 接口抽象

确保 Eino 运行时与核心任务/审批状态机**完全感知不到**底层是飞书、钉钉还是企业微信：

```go
type ChannelKind string // "feishu" | "dingtalk" | "wecom"

type InboundMessage struct {
    BindingID      string
    Channel        ChannelKind
    ExternalMsgID  string   // 入站幂等键（绝不用 header.event_id）
    AccountScope   string   // channel + app_or_bot_id + external_tenant_key
    ExternalUserID string   // 稳定 open_id / user_id（禁止用昵称）
    ChatID         string
    ChatType       string   // "p2p" | "group"
    MentionedBot   bool
    Text           string
    Attachments    []AttachmentRef
}

type CardActionEvent struct {
    BindingID      string
    Channel        ChannelKind
    ApprovalID     string
    Action         string   // "approve" | "reject" | "handoff"
    OperatorExtID  string
    FormValues     map[string]string
    MessageRef     string   // 用于原位更新卡片防重复点击
}

type ChannelAdapter interface {
    Kind() ChannelKind
    Start(ctx context.Context, onMsg func(context.Context, InboundMessage) error, onCard func(context.Context, CardActionEvent) error) error
    SendStreamStart(ctx context.Context, chatID, replyTo string, title string) (msgRef string, err error)
    SendStreamChunk(ctx context.Context, msgRef string, delta string, finished bool) error
    SendApprovalCard(ctx context.Context, targetExtUserID string, card ApprovalCardPayload) (msgRef string, err error)
    UpdateApprovalCard(ctx context.Context, msgRef string, status string, note string) error
    CreateGroup(ctx context.Context, name string, memberExtIDs []string) (chatID string, err error) // SE-010 业务哨兵
    Stop(ctx context.Context) error
}
```

### 7.3 群聊 `@` → 任务执行 → IM 卡片审批恢复全链路

```mermaid
sequenceDiagram
    actor User as 业务同事 (飞书/钉钉/企微)
    participant IM as IM 长连接网关 (ChannelAdapter)
    participant DB as PG (im_inbox_events + tasks + approvals)
    participant Eino as Eino adk.Runner
    actor Boss as 审批负责人 (IM 移动端)

    User->>IM: 群聊 @SE-009 预审合同 / @SE-014 查年假制度
    IM->>DB: 1. 校验 @机器人 & 幂等写入 im_inbox_events(UNIQUE binding_id+external_msg_id)
    DB-->>IM: 提交成功后再返回 wire ACK (防丢消息/防重投重复建单)
    IM->>IM: 映射 im_user_identities -> 内部 users.id (未绑定则引导扫码/工号绑定)
    IM->>DB: 创建统一任务单 Task(status=in_progress, requester=User)
    IM-->>User: 推送「正在处理中」流式卡片占位
    IM->>Eino: 异步启动 Run (携带 OriginalRequester 上下文)
    Eino-->>IM: 流式吐出思考摘要 / 进度 / 产物
    IM-->>User: 实时刷新流式卡片 (打字机体验)
    alt 命中高危工具 (HITLGuardTool)
        Eino->>DB: 持久化 eino_checkpoints + approvals(status=pending)
        IM-->>Boss: 推送带「批准 / 驳回 / 详情修订」按钮的交互审批卡片
        Boss->>IM: 手机点击「批准」按钮
        IM->>DB: 校验审批人权限 + CAS 更新 approvals(pending->approved)
        IM->>Eino: 按原发起人(User)重鉴权后 ResumeWithParams 续跑
        IM-->>Boss: 原位刷新审批卡片为「已批准 · 由 XXX 于 HH:MM 处置」（防重复点击）
        Eino-->>IM: 执行完成并生成最终 Artifact
    end
    IM-->>User: 更新最终答复卡片 + 附 Web 工作台详情深链
```

### 7.4 14 席工牌的两种 IM 路由模式（可按阶段平滑切换）

| 路由模式 | 交互形态 | 优缺点与适用阶段 |
| :--- | :--- | :--- |
| **模式 A：统一总台机器人（试点推荐）** | 只需在飞书/钉钉/企微建 **1 个**机器人「企业智能总台」；同事发 `/SE-001 统计 Q4 回款`、`/合同预审` 或自然语言自动路由至对应 `SE-xxx` 工牌 | **零建号审批负担**，1 天就能让全员体验全部 14 席 |
| **模式 B：一岗位一独立机器人工牌（推广期）** | 每个高频核心岗位独立绑定 `im_bindings`（如 `@SE-009 合同预审员`、`@SE-014 制度百事通`、`@SE-006 服务巡检卫士`），各自拥有独立头像、名称与群聊权限 | **“数字同事”心智最强**，与本企业工牌海报 1:1 呼应；底层复用同一套 `ChannelAdapter` |

### 7.5 生产级可靠性与安全防坑约束（吸收 `StaffDeck` 实战经验）

1. **先落库后 ACK 原则**：飞书/钉钉回调在 `im_inbox_events` 事务提交完成后再返回成功 ACK；幂等键严格采用消息本身 ID（`message_id` / `msgId`），绝不使用可能随重投变化的事件头 `event_id`。
2. **稳定身份键与租户锁定**：严格使用 `(channel, app_or_bot_id, external_tenant_key, external_user_id)` 关联内部账号 `users.id`，绝不使用显示昵称；首次事件锁定 `external_tenant_key` 后禁止凭证跨租户漂移。
3. **群聊最小权限原则**：群聊默认**仅响应显式 `@` 当前机器人的消息**，不申请读取全群历史消息的敏感权限。
4. **审批卡片安全边界**：
   - 卡片按钮回调**必须在服务端重新校验点击者是否拥有该工具/岗位的审批角色**（防止群聊卡片被非审批人转发误点）；
   - 通过 `WHERE status = 'pending'` CAS 乐观锁防连点与多端重复批，处置后立即原位刷新卡片禁用按钮；
   - 复杂参数修订场景（如 `SE-009` 改合同 Diff、`SE-005` 改灰度比例），卡片按钮提供「去 Web 工作台修订参数后批准」深链，保持移动端简洁、复杂审核严谨。
5. **敏感内容出域保护**：所有发往 IM 群聊的消息与卡片同样强制经过 `guard.Redact()`，涉密原文不直接甩进大群，改为带水印的 Web 受控查看链接。

---

## 8. 多 Agent 互调、零信任 Edge Daemon（uniworker-agent）与多地宿主机管控

> **核心定位**：`uniworker-agent` 不再只是一个“临时数据库代理脚本”，而是对齐 `Cloudflare Tunnel` + `Teleport` + `Docker MCP Gateway` + `multica Daemon` 的 **企业级零信任 Edge Daemon / Local MCP Gateway**。它在宿主电脑或客户内网以纯出站 `:443` 方式保持连接，统一承载**宿主机 CLI Agent 保活发现**与**多 MCP 安全反向桥接**，实现零入站端口、零虚拟网卡冲突、全链路双层加密与国际标准互发现。

### 8.1 三种 Agent 调用模式（内部互调 + 宿主机双引擎 + 双向协议）

| 调用模式 | 运行机制与源码依据 | 适用岗位与场景 |
| :--- | :--- | :--- |
| **1. 平台内部 Agent 互调**（默认主力） | 基于 Eino `adk/prebuilt/supervisor` 或 `adk.NewAgentTool` 同进程委派，共享 Trace 与预算链路，网关**强制将子代理降级为只读** | `SE-010 业务哨兵` 调只读 `SE-001 SQL 工程师` 查数，以及绝大多数问答/分析/审核岗位 |
| **2. 宿主机双引擎调度（本地 CLI Agent + 任意本地 MCP Server）**（对标 `multica` + `Docker MCP Gateway`） | 复用同一份 Go 代码交叉编译轻量 `uniworker-agent`（~8–12 MB 单二进制），**双引擎托管**：<br>① 本机已装 CLI Agent（**Claude Code / Codex / OpenCode / Cursor / 本地脚本**）发现、保活与任务调度；<br>② 本机任意 MCP Server（如连客户 VPN 的 `dbx`、K8s、Git、Jira、文档等 `stdio` / `HTTP` / `SSE` 工具）按需唤起与安全反向桥接 | `SE-001` 借开发者本机 VPN 查客户库、`SE-005` 部署机器人、`SE-003` 自动化测试师、`SE-002` 智能配置师及开发者本机接单 |
| **3. 双向标准协议互调**（对标 `UniEmployee`） | ① **入站 `/mcp/agent`**：基于 `modelcontextprotocol/go-sdk` 暴露 `list_employees`、`get_employee`、`invoke_employee`、`get_employee_run`、`cancel_employee_run`（受个人令牌 Scope 与员工发布范围控制），直接兑现 `SE-001` 作为其他 AI 助手后台搭档；<br>② **出站 Remote MCP**：将 Dify/Coze/Python 异构服务注册为标准 MCP Connector | 跨系统 AI 协同、IDE 插件调平台员工 |

### 8.2 跨公网 / 内网 / 客户 VPN 反向加密隧道架构

> **核心铁律**：UniWorker 中心平台**永远不主动连入**开发者电脑或客户内网，而是由工作区侧的 `uniworker-agent` **主动发起纯应用层出站 `wss://:443` 反向长连接**，零入站端口、零公网 IP、零内网穿透工具。

- **为什么不采用 Tailscale 虚拟网卡模式？**  
  Tailscale 等 Mesh VPN 依赖系统级 TUN 虚拟网卡并改写路由表，而企业常见的客户 VPN（EasyConnect / AnyConnect / FortiClient / Sangfor）普遍禁止双 TUN 网卡共存，极易互相踢掉线或劫持默认路由。`uniworker-agent` 对标 **Cloudflare Tunnel (`cloudflared`) / Teleport**，只走纯应用层出站 `wss://:443`：
  - 分流 VPN 场景下：访问客户数据库走 VPN，连远程 UniWorker 走默认网关，100% 和平共处；
  - 全局 VPN 场景下：只要允许出站 `:443`（或经企业 HTTP 代理），依然稳定建链；
  - 一旦客户 VPN 断开，健康探活自动上报 `vpn_unavailable`，避免远端任务挂死。

```mermaid
flowchart LR
    Center["UniWorker 中心控制面\n(公网或内网 · Go 1.26 · /ws/daemon)"]
    DevPC["办公网开发机 (NAT 后 + 客户 VPN)\nuniworker-agent (~8-12 MB 单二进制)\nCLI 引擎 + 多 MCP 桥接 (dbx / K8s / Git)"]
    CustDB["客户内网数据库 / 业务系统\n(仅经本机客户 VPN 可达)"]
    CustNet["隔离生产网 / 客户机房 (禁入站)\nuniworker-agent (system 模式)\n反向 MCP 隧道 (只读 DB / 监控 / K8s)"]

    DevPC ==>|"主动出站 wss://:443\nEd25519 鉴权 + X25519/AES-256-GCM E2EE\n上报 zone=cust-vpn / CLI / MCP"| Center
    CustNet ==>|"主动出站 wss://:443\n心跳保活 + 上报 zone=prod-hz"| Center
    Center -.->|"沿加密长连接下发\nmcp_call / CLI 任务 / 定时唤起"| DevPC
    DevPC -->|"本地 SQL 只读 AST + PII 脱敏\n走客户 VPN 路由"| CustDB
    Center -.->|"反向转发只读巡检/SQL/部署指令\n结果本地脱敏后加密回传"| CustNet
```

- **当前仓库实现现状**：[uniworker-agent/main.go](../server/cmd/uniworker-agent/main.go) 与 [daemonws/hub.go](../server/internal/daemonws/hub.go) 已完成反向 WS 注册、15s 心跳、指数退避重连与基础 CLI 探测骨架；本节定义的目标架构将在后续 Phase 1 补全零信任鉴权、E2EE 加密、多 MCP 探测桥接与中心管控能力。

### 8.3 宿主机双引擎发现与多 MCP 可扩展架构

1. **宿主机 CLI Agent 发现与保活**（借鉴 multica/server/internal/daemon/daemon.go）：
   - 自动扫描宿主机 `PATH` 与常见安装目录中的 CLI Agent（`claude`、`codex`、`opencode`、`cursor`、`git`、`docker`、`python3`、`go`、`node`），上报版本与可执行状态；
   - 继承成熟 Daemon 运行保障：**心跳保活**、**并发槽上限 `max_concurrent_tasks`**（防宿主机打满）、**`pending_work` 低延迟唤醒提示**（新任务入队时通过长连接推送提示，避免盲目高频轮询）、**空闲看门狗**（防止卡死任务占满槽位）以及**自更新重启交接**（新二进制替换后安全退出由原生监督器拉起）。
2. **多 MCP 统一桥接网关**（对标 `Docker MCP Gateway`，支持 `stdio` / `streamable_http` / `sse`）：
   - **自动发现 + 显式授权**：`uniworker-agent discover` 自动扫描 `~/.cursor/mcp.json`、`~/.claude.json`、`~/.codex/config.toml`、`~/.config/claude/claude_desktop_config.json` 与 `PATH` 中的 MCP 工具，**默认拒绝未授权暴露**，经用户交互勾选后写入 `~/.uniworker/agent.yaml`（可为每个 MCP 单独标注 `zone`、`readOnly`、`lifecycle`、`policy`）；
   - **命名空间隔离**：上报至 UniWorker 的工具统一命名为 `<runner_id>.<mcp_name>.<tool_name>`（如 `pc_zhang.dbx.query`、`pc_zhang.k8s.get_pods`），几十个 MCP 零冲突；
   - **可插拔本地策略拦截链（Policy Pipeline）**——所有安全边界**下沉到宿主机本地执行**（即使远端大模型遭遇 Prompt Injection 或账号异常也无法绕过）：
     - `sql_readonly_ast`：复用 [guard/guard.go](../server/internal/guard/guard.go) 在本地拦截一切 `INSERT/UPDATE/DELETE/DDL`/多语句拼接并强制 `LIMIT`；
     - `pii_redact`：结果离开宿主机前先做本地 PII 脱敏（手机号、身份证、银行卡、密钥）；
     - `path_jail`：文件/代码类 MCP 限定允许目录白名单，禁止读取 `~/.ssh`、`.env` 等敏感路径；
     - `require_hitl`：高危/写工具强制挂起走 UniWorker Eino HITL 审批（并可选本机二次确认）；
     - `max_bytes` / `rate_limit`：限制单次响应体上限（如默认 `64 KB` / `LIMIT 200`）与调用频率。

### 8.4 零信任与双层加密通信（公网 / 内网通吃）

复用 `golang.org/x/crypto`（零新增重型依赖），构建四道零信任防线：

1. **零静态密钥入网（一次性配对码 + Ed25519 设备身份）**：  
   控制台签发 **5 分钟有效、单次消费** 的 Enrollment Token；`uniworker-agent join` 时在本地生成 **Ed25519 密钥对**（私钥仅存本机受限目录 `0600` / Windows ACL，Phase 2 支持 DPAPI / TPM），服务端仅保存公钥；后续每次重连走 **Challenge-Response 签名鉴权**，无明文长效 Token 落盘。
2. **传输层强制 TLS 1.3 (`wss://`)**：  
   生产环境默认强制 `wss://` 并拒绝明文 `ws://`（仅本地调试允许显式 `--insecure-dev`）；支持私有 CA 根证书与 **证书指纹固定（Cert Pinning）** 防内网/公网中间人劫持，以及可选 mTLS。
3. **应用层端到端加密（E2EE 前向保密）**：  
   每次隧道握手执行临时 **X25519 ECDH + HKDF-SHA256** 密钥协商，每条 `mcp_call` / `mcp_result` / `task_dispatch` 载荷使用 **AES-256-GCM** 加密，附带递增序号 `seq` 与时间戳防重放；即使公网/内网中间经过 Nginx、CDN、SLB 或 WAF 终结了 HTTPS，代理层仍看不到任何 SQL 语句与客户数据。
4. **归属人隔离、临时租约与一键熔断**：  
   设备强绑定 `owner_user_id`，默认策略为 **`owner_only`**（其他同事登录同一 UniWorker 也看不到、调不到你电脑的 `dbx`）；支持显式共享名单与临时租约模式（如 `uniworker-agent bridge --only dbx --ttl 2h` 到点自动断桥）；中心控制台与本机均可一键吊销设备公钥。

### 8.5 国际通用互发现标准（不绑定单一平台）

采用 **“本机受控回环暴露 + 云端标准中心聚合”** 双轨标准，**绝不在局域网裸奔广播端口**：

- **本机受控标准端点**（可选开启，仅监听 `127.0.0.1:<port>`，强制随机 Bearer Token）：
  - **MCP Streamable HTTP (`/mcp`)**：把本机纳管的多 MCP 聚合成单一标准端点，供本机 Cursor / Claude Code / OpenCode / 其他第三方 Agent 统一复用，并共享同一套本地只读与脱敏策略；
  - **A2A Agent Card (`/.well-known/agent-card.json`)**：对齐 Google / Linux Foundation **Agent2Agent (A2A)** 规范，声明节点身份、能力、技能清单与鉴权方案；
  - **MCP Registry 元数据 (`/.well-known/mcp/server.json`)**：对齐官方 MCP Registry `server.json` Schema，支持标准客户端自动解析工具与传输方式。
- **云端中心标准聚合**：远程 UniWorker 中心按 RBAC 与 `owner_only` 规则，将在线边缘能力聚合至中心的 `/.well-known/agent-card.json` 与 `/mcp/agent`，让外部合规系统按国际标准发现并委派任务，同时**永不暴露宿主机真实 IP**。

### 8.6 极速安装、Win/Linux 原生自启与“极简本地 Web 替代重型 GUI”

1. **单二进制分发与一行配对安装**：  
   UniWorker 中心内置交叉编译产物分发（`linux/amd64`、`linux/arm64`、`windows/amd64`，单二进制约 **8–12 MB**，零 Python / Node 依赖）以及 `/install/agent.sh` 与 `/install/agent.ps1` 安装脚本。控制台生成带 5 分钟配对码的一行命令：
   - **Linux / macOS**：
     ```bash
     curl -fsSL https://uni.yourcompany.com/install/agent.sh | sh -s -- \
       join --server wss://uni.yourcompany.com/ws/daemon --token uw_enroll_xxxx --autostart
     ```
   - **Windows PowerShell**（无需管理员 UAC）：
     ```powershell
     irm https://uni.yourcompany.com/install/agent.ps1 | iex
     uniworker-agent join --server wss://uni.yourcompany.com/ws/daemon --token uw_enroll_xxxx --autostart
     ```
2. **复用操作系统原生自启机制**（借鉴 multica/server/cmd/multica/cmd_daemon_autostart.go 实践经验）：
   - **开发机默认「用户态登录自启」**（`--service-mode=user`）：Windows 写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`（免 UAC，自动继承当前用户环境变量、SSH Agent 与用户态客户 VPN）；Linux 写入 `systemd --user` unit（无 `systemd --user` 会话时回退 XDG `~/.config/autostart/*.desktop`），并在注册时快照当前 Shell `PATH` 防止找不到用户目录 CLI。所有自启项均写入**归属标记**，拒绝静默覆盖用户手写配置；
   - **机房 / 无头服务器「系统级服务」**（显式 `--service-mode=system`）：Linux `/etc/systemd/system/uniworker-agent.service` / Windows Service，以受限专用账号运行。
3. **本地管理界面选型：内嵌极简 Web UI 替代重型 GUI**（最大限度复用系统浏览器与原生能力）：

   | 方案 | 安装包增量 | 平时后台额外内存 | 跨平台复用度 | 结论 |
   | :--- | :---: | :---: | :---: | :--- |
   | Electron 桌面托盘 | +100–150 MB | +150–250 MB | 需维护独立打包 | **放弃**（过于笨重） |
   | WebView2 / Tauri 托盘 | +5–15 MB（Win 依赖系统 WebView2） | +40–80 MB | Linux 依赖 GTK/WebKit2 | 不作为默认 |
   | **Go `net/http` + `//go:embed` 极简本地 Web UI** | **+~30 KB** | **0 MB**（浏览器关闭即释放；Daemon 常驻 **< 15 MB**） | **Win / Linux 100% 统一** | **默认采用** |

   - **交互方式**：平时无界面静默常驻；用户执行 `uniworker-agent ui`（或点击可选的极薄纯 Win32 `Shell_NotifyIconW` 托盘图标）时，生成一次性票据并调用 OS 原生默认浏览器打开 `http://127.0.0.1:<port>/ui?ticket=xxxx`（仅绑回环、防 CSRF/DNS Rebinding）。
   - **系统原生通知复用**：Linux 复用 `notify-send`，Windows 复用 PowerShell/WinRT 原生 Toast 或极薄 Win32 托盘气泡提示高危调用确认与 VPN 掉线提醒，零额外 UI 框架依赖。

### 8.7 轮询、双向定时调度与按需唤起（Wake-on-Demand）

| 机制 | 设计方案 | 解决的工程痛点 |
| :--- | :--- | :--- |
| **按需唤起（`on_demand` 懒加载）** | `stdio` 类 MCP 默认注册时仅拉起一次执行 `tools/list` 缓存 Schema 即关闭子进程；收到 `mcp_call` 时瞬间拉起，空闲 N 分钟（默认 5m）自动回收；支持少数高频工具设为 `persistent` | 宿主机纳管 20+ 个 MCP 时，平时常驻内存依然 **< 15 MB**，不占 CPU 与句柄 |
| **分 MCP 独立健康轮询** | 按 MCP 单独配置轻量探活间隔（如 `dbx` 每 30s 探活连通性与 VPN 路由）；客户 VPN 断开立即上报 `vpn_unavailable`，恢复后自动切回 `online` | 彻底避免远端任务在客户 VPN 已断时傻等超时 |
| **双向定时调度与低延迟唤醒** | ① **云端定时唤起**：UniWorker 中心 `cron` 到点经加密隧道唤起本机 MCP 巡检（如每早 9:00 只读体检）；<br>② **本机定时采集**：`uniworker-agent` 内置轻量 `robfig/cron/v3` 定时执行本地探测并将脱敏摘要上报中心（断网本地缓冲、重连补传）；<br>③ **`pending_work` 提示**：中心派单时即时推送唤醒帧，兼顾低延迟与低空闲功耗 | 同时满足中心统一编排、高频本地探针与弱网可靠投递 |

### 8.8 UniWorker 中心「多地宿主机与边缘隧道」可视化管控台设计

对照参考 multica/packages/views/runtimes/components/runtimes-page.tsx 与 runtime-detail.tsx 的宿主机治理维度，**吸收机制但绝不照抄 UI**，原创融入本企业 ESI 深海青黑 + 极光绿双主题设计体系：

| 维度 | 从 `multica` 借鉴的管理机制 | UniWorker 原创升级与差异化设计 |
| :--- | :--- | :--- |
| **节点组织与态势** | 按宿主机（Machine）聚合旗下多个 CLI Runtime | 新增顶部 **「多地 Zone 态势总览」**，按 `network_zone`（办公网 / 客户 VPN / 隔离生产机房）聚合在线宿主机、E2EE 加密覆盖率、在线 MCP 工具数与 CLI 数 |
| **健康度衍生** | 基于心跳时间窗衍生 `online / recently_lost / offline / long_offline` | 新增 **`vpn_degraded`（宿主机在线但客户 VPN/下游 MCP 探活失败）** 状态，精准区分“电脑离线”与“VPN 断开” |
| **详情管控能力** | 并发槽上限 `max_concurrent_tasks`、可见性与共享编辑、远端配对引导、远端重启/版本检查 | 升级为 **「双引擎管控抽屉」**：同时展示宿主机 CLI Agent 与全部桥接 MCP Server；单 MCP 可视化开关、策略标签（`只读 AST / 本地脱敏 / HITL / on_demand`）、VPN 探活日志、一键 `tools/list` 测试探测与一键吊销 Ed25519 公钥 |
| **接入体验** | 弹窗展示 CLI 安装引导命令 | **「生成一次性配对命令」向导**：选定 `zone`、租约 TTL 与默认策略，一键复制带 5 分钟配对码的 Linux `curl | sh` 与 Windows `irm | iex` 命令 |

### 8.9 扩展数据库表与字段设计

在既有 16 张核心表基础上，扩展以下表结构以支撑零信任 Edge Daemon 与多 MCP 治理：

- **`runners` 表新增字段**：`public_key`（Ed25519 公钥）、`os_arch`（如 `windows/amd64` / `linux/amd64`）、`agent_version`、`visibility`（`owner_only` | `shared` | `org`）、`shared_with_json`、`max_concurrent_tasks`（默认 `2`）、`e2ee_enabled`（布尔）、`health_state`（`online` | `recently_lost` | `vpn_degraded` | `offline`）、`lease_expires_at`（可空，临时租约）。
- **新增 `runner_enroll_tokens` 表**：`id`、`token_hash`、`owner_user_id`、`network_zone`、`default_visibility`、`ttl_seconds`、`expires_at`、`consumed_at`、`consumed_runner_id`（一次性消费防重放）。
- **新增 `runner_mcp_servers` 表**：`id`、`runner_id`、`mcp_name`、`transport`（`stdio` | `streamable_http` | `sse`）、`lifecycle`（`on_demand` | `persistent`）、`tools_schema_json`、`policies_json`（只读 AST / 脱敏 / path_jail / HITL / max_bytes）、`health_status`（`online` | `vpn_unavailable` | `error` | `disabled`）、`last_probe_at`、`last_error`、`enabled`。
- **断线重连与兜底**：延续 multica/server/internal/daemonws 指数退避重连与服务端心跳超时标离线机制；极端纯离线物理隔离专网则直接部署整套单二进制 `uniworker` + 本地模型。

---

## 9. 工程目录结构与 6 条安全红线

### 9.1 Monorepo 目录结构

```text
UniWorker/
├── server/                        # Go 1.26 主服务（编译后单二进制）
│   ├── cmd/uniworker/main.go      # 入口：迁移 + Embed 前端 + HTTP/SSE + Cron + 分发脚本
│   ├── cmd/uniworker-agent/       # ★ 零信任 Edge Daemon（~8-12 MB Win/Linux 单二进制）
│   │   ├── main.go                # join / discover / bridge / ui / service CLI
│   │   ├── discovery.go           # 本机 CLI 与多 MCP 配置自动探测（Cursor/Claude/Codex）
│   │   ├── bridge.go              # 多 MCP 统一桥接（on_demand 懒加载 / 本地策略链 / 探活）
│   │   ├── autostart.go           # OS 原生自启（Win Run / Linux systemd --user & XDG）
│   │   └── localui.go             # //go:embed 极简本地 Web UI + A2A/MCP 标准发现端点
│   ├── internal/
│   │   ├── daemonws/              # ★ 反向 WSS 隧道 Hub（Ed25519 鉴权 + X25519/AES-256-GCM E2EE + MCP/CLI 转发）
│   │   ├── config/                # 环境变量与 YAML 校验
│   │   ├── db/                    # pgx/v5 连接池、SQLite 兼容层、migrations/、sqlc 生成代码
│   │   ├── auth/                  # JWT、RBAC、OriginalRequester 上下文传递
│   │   ├── channel/               # ★ 飞书 / 钉钉 / 企业微信统一长连接网关
│   │   │   ├── adapter.go         # ChannelAdapter 接口与标准化消息/卡片模型
│   │   │   ├── router.go          # 总台路由 / 一岗位一工牌绑定 + 先落库后 ACK
│   │   │   ├── feishu/            # oapi-sdk-go/v3 (larkws + CardKit + 建群)
│   │   │   ├── dingtalk/          # dingtalk-stream-sdk-go (Stream + AI 卡片)
│   │   │   └── wecom/             # 企微智能机器人 WS 长连接 + 模板卡片
│   │   ├── employee/              # 工牌服务、YAML 同步与 Revision 快照
│   │   ├── task/                  # 任务状态机、异步调度、SSE Hub
│   │   ├── approval/              # 审批 CAS 决策、TTL 过期、重鉴权恢复
│   │   ├── runtime/               # ★ Eino v0.9.24 核心封装
│   │   │   ├── factory.go         # 按 archetype 构建 4 类 Eino Agent/Graph
│   │   │   ├── checkpoint.go      # PG/SQLite CheckPointStore + versionedJSONSerializer
│   │   │   ├── hitl_tool.go       # HITLGuardTool 强制装饰器
│   │   │   ├── callbacks.go       # 全链路 Trace + Token 计数 + 脱敏切面
│   │   │   ├── templates/         # sql_graph.go / contract_flow.go / sentinel_sup.go / rag.go
│   │   │   └── mcp_gateway.go     # officialmcp 连接池、白名单筛选与结果截断
│   │   ├── guard/                 # PII 双层脱敏规则引擎 + SQL AST 只读校验
│   │   ├── knowledge/             # pgvector + FTS 混合检索实现 retriever.Retriever
│   │   ├── metrics/               # 5 项 PRD 验收指标与 Token 预算熔断
│   │   ├── scheduler/             # robfig/cron/v3 定时巡检调度
│   │   └── handler/               # Chi v5 REST + SSE Handlers
│   └── webdist/                   # //go:embed 构建产物目标目录
├── web/                           # React 19 + TypeScript + Vite + Tailwind v4 + shadcn/ui
├── employees/                     # 14 席声明式种子档案 (se-001.yaml ~ se-014.yaml)
├── skills/                        # 岗位规程 SKILL.md 目录（供 Eino skill middleware 加载）
├── deploy/                        # Dockerfile / docker-compose.yml / nginx.conf / .env.example
├── prototype/                     # 已定稿交互原型 (1:1 视觉与交互基准)
└── docs/                          # 本架构文档与运维手册
```

### 9.2 六条不可妥协的安全红线

1. **审批恢复零提权**：`approval` 决策后必须重新校验 `original_requester_id` 当前账号状态与资源授权，严禁使用审批人身份执行工具。
2. **子代理强制只读**：所有 `supervisor` 委派出的 sub-agent 在组装时强过滤 `hitl_required` 工具，只允许读操作。
3. **双层 PII 脱敏**：所有数据在“送往大模型 API 前”和“写入 `trace_events` / 日志前”均强制通过 `guard.Redact()`，API Key、密码、证件号、银行卡绝不明文落盘。
4. **SQL 强制 AST 只读 + 上限**：`SE-001` 查询工具经 SQL 解析器拒绝一切写/DDL/多语句拼接，强制追加 `LIMIT 1000` 与 10 秒服务端超时，使用独立只读 DB 账号。
5. **凭证网关注入**：MCP / 数据库 / K8s / OA 凭据仅存在于后端环境变量或密钥服务中，绝不出现在 System Prompt、YAML 正文或工具出参里。
6. **双熔断保护**：单任务硬限制 `WithMaxRunSteps` 与执行超时；单工牌月度 Token 达 `80%` 预警、达 `100%` 自动熔断暂停并通知主管。

---

## 10. 部署架构、内存预算与运维方案

### 10.1 三种部署形态

| 部署模式 | 适用阶段 | 组件构成 | 预估常驻内存 |
| :--- | :--- | :--- | :--- |
| **模式 A：单机极简试点** | 立项演示 / 内部小范围试用 | 单个 `uniworker` Go 二进制（内嵌前端）+ **SQLite WAL**（零 Docker 依赖） | **~60 – 120 MB** |
| **模式 B：企业内网生产（推荐）** | 本企业 14 席正式上线 | `uniworker` 容器 + `pgvector/pgvector:pg17` + `nginx` (HTTPS) + 按需外部 MCP 容器 | **~300 – 500 MB** |
| **模式 C：高可用多副本** | 千人规模 / 多部门并发 | 多副本无状态 `uniworker`（PG `FOR UPDATE SKIP LOCKED` 领单）+ 托管 PG + 独立沙箱 Runner | 按副本线性扩展 |

### 10.2 Go + Eino vs Python 真实内存对比（含内嵌前端）

| 指标 | Go 1.26 + Eino 单二进制 | Python FastAPI + LangGraph |
| :--- | :---: | :---: |
| 空载常驻内存 (RSS) | **25 – 50 MB** | 350 – 650 MB |
| 并发 20 路 SSE + 定时巡检 | **110 – 220 MB** | 900 MB – 1.8 GB+（多 Worker 倍增） |
| 容器镜像体积 | **~35 MB**（distroless / alpine） | 800 MB – 2.2 GB |
| 冷启动耗时 | **< 0.5 s** | 4 – 12 s |

### 10.3 模式 B 标准 `docker-compose.yml` 蓝图

```yaml
services:
  postgres:
    image: pgvector/pgvector:pg17
    container_name: uniworker-pg
    restart: unless-stopped
    environment:
      POSTGRES_DB: uniworker
      POSTGRES_USER: ${PG_USER:-uniworker}
      POSTGRES_PASSWORD: ${PG_PASSWORD:?PG_PASSWORD required}
    volumes:
      - uniworker_pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${PG_USER:-uniworker} -d uniworker"]
      interval: 5s
      timeout: 3s
      retries: 10
    deploy:
      resources:
        limits:
          memory: 512m

  uniworker:
    image: uniworker:v1.0.0
    container_name: uniworker-app
    restart: unless-stopped
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      UNIWORKER_ADDR: ":8080"
      UNIWORKER_DB_DRIVER: postgres
      UNIWORKER_DB_DSN: "postgres://${PG_USER:-uniworker}:${PG_PASSWORD}@postgres:5432/uniworker?sslmode=disable"
      UNIWORKER_JWT_SECRET: ${JWT_SECRET:?JWT_SECRET required}
      # 兼容 DeepSeek / Qwen / 内网 vLLM / Ollama（均走 OpenAI 兼容接口）
      UNIWORKER_LLM_BASE_URL: ${LLM_BASE_URL}
      UNIWORKER_LLM_API_KEY: ${LLM_API_KEY}
      UNIWORKER_LLM_DEFAULT_MODEL: ${LLM_DEFAULT_MODEL:-deepseek-chat}
      UNIWORKER_APPROVAL_TTL_SECONDS: "86400"
      UNIWORKER_CHECKPOINT_RETENTION_DAYS: "14"
    volumes:
      - ./employees:/app/employees:ro
      - ./skills:/app/skills:ro
    ports:
      - "127.0.0.1:8080:8080"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
      interval: 10s
      timeout: 3s
      retries: 5
    deploy:
      resources:
        limits:
          memory: 256m

volumes:
  uniworker_pgdata:
```

### 10.4 内网模型对接与运维保障

- **模型适配零绑定**：通过 `eino-ext/components/model/openai` 与 `deepseek/qwen` 适配器对接公网 API 或企业内网 **vLLM / SGLang / Ollama**；配置 `failover_chatmodel` 主备双路。
- **备份与恢复**：每日 `pg_dump` 备份 PostgreSQL（保留 30 天）；`employees/*.yaml` 与 `skills/*/SKILL.md` 纳入 Git 版本控制，灾备重建时秒级同步。
- **可观测告警**：暴露 `/metrics`（Prometheus 格式：运行中任务数、审批堆积数、Checkpoint 反序列化失败数、Token 消耗速率、MCP 调用 P99 耗时）与 `/healthz`、`/readyz`。

---

## 11. 分阶段实施与验收路线图（4 周交付）

### 11.0 现状实事求是盘点（真落地 vs 待去壳补实）与当前执行目标（Active Goal）

> **当前 Active Goal（2026-12-30）**：**M4 Phase 1 —— 零信任加密 Edge Daemon（`uniworker-agent`）+ 多 MCP 按需桥接（含真实 stdio DB MCP 联调）+ 国际标准互发现 + 多地宿主机可视化管控 + 真实出站 MCP 探测**。

| 模块 / 能力 | 2026-12-30 盘点状态 | 真实情况说明 |
| :--- | :---: | :--- |
| Eino `adk.Runner` + `DBCheckPointStore` + `HITLGuardTool` 挂起/重启恢复 + 原发起人重鉴权 | **真落地** | 已通过真实单测与重启恢复验证，SQLite/PG 16 表完整落库 |
| Pregel 有环 SQL 自纠错图（`sql_graph.go`）+ 只读 SQL AST + PII 双层脱敏 | **真落地** | 在内置演示数仓表上真实执行 `SELECT` 并拦截写语句 |
| OpenAI 兼容真模型适配（`eino-ext/components/model/openai`）+ 离线确定性 Fallback | **真落地** | 填 API Key + Base URL 即可直连 DeepSeek / Qwen / vLLM / Ollama |
| 入站标准 MCP 网关（`/mcp/agent`） | **真落地** | 基于官方 `modelcontextprotocol/go-sdk v1.9.1` 暴露员工工具 |
| `uniworker-agent` 与 `/ws/daemon` 反向隧道 | **半壳 → 本期去壳** | 此前仅有注册/15s 心跳/重连与基础 CLI 扫描；**本期 M4 Phase 1 补全** Ed25519 + X25519/AES-256-GCM E2EE、一次性配对码、多 MCP `on_demand` 桥接、本地 SQL AST/脱敏、Win/Linux 自启与本地极简 Web UI |
| 出站 MCP 连接器（`mcp_connectors`） | **半壳 → 本期去壳** | 此前仅前端展示与开关；**本期 M4 Phase 1 补全** 新增真实 Streamable HTTP MCP 与官方 SDK `ListTools()` 实时探测 |
| 部分业务写工具（`k8s_prod_rollout`、`oa_submit_legal_review`、`ticket_create_p1`、`doc_parse_contract` 等） | **演示模拟（待后续接入真实系统）** | 目前在 `tools_builtin.go` 中返回模拟 JSON，需后续按公司真实 K8s / OA / 合同解析 / 工单接口逐个替换 |
| 三家 IM 通道（飞书 / 钉钉 / 企微） | **路由真落地 / 长连接 SDK 待接** | `im_inbox_events` 幂等落库与演练器已真跑通，真实 `larkws` / `dingtalk-stream` / 企微 WS 收发 SDK 待配真实应用凭证后接入 |

| 里程碑 | 周期 | 核心交付内容 | 退出 / 验收标准 |
| :--- | :--- | :--- | :--- |
| **M1 · Go + Eino 底座闭环** | 第 1 周 | 初始化 `server/` Go 1.26 工程、15 张表自动迁移、`PG/SQLite CheckPointStore` + `versionedJSONSerializer`、`HITLGuardTool`、原发起人重鉴权、14 席 YAML/SKILL 初始化 | 通过单测与集成测试：**中断挂起 → 进程重启 → 批准/改参恢复不丢状态、不重跑前半段、越权调用 100% 拦截** |
| **M2 · 前端 1:1 落地、核心 MCP 与首家 IM** | 第 2 周 | 用 `React 19 + TS + Tailwind v4 + shadcn/ui` 1:1 移植 prototype/index.html 7 大视图；打通 SSE、脱敏网关、`SQL/合同/泳道图/巡检` 真实工具链；并接入 **统一 `ChannelAdapter` + 公司主力 IM 1 家（长连接 `@` 问答 + 交互审批卡片）** | 与已确认原型双主题并排核对无缩水；至少 4 类编排模板跑通真实模型输出；IM 群聊 `@` 提问与卡片审批闭环实测通过 |
| **M3 · 全岗位共创验收、多端 IM 与生产交付** | 第 3–4 周 | 开放「认领工牌 / 自由命题」流程让 14 席核心开发者与业务共创者分批验收；按需补齐其余 2 家 IM 适配器、`SE-010` 建群与 `SE-007` 定时群推；打包单二进制与 Docker Compose 交付包 | 满足 PRD 5 项硬指标：任务闭环率 ≥ 85%、介入率 ≤ 15%、高危审批拦截率 100%、常驻内存 < 500 MB、单条命令完成内网部署 |
| **M4 · 零信任 Edge Daemon 与多地宿主机管控** | 第 4–5 周（分 Phase 1/2） | **Phase 1**：一次性配对码 + Ed25519 + X25519/AES-256-GCM E2EE 反向隧道；`discover` 多 MCP 桥接（`stdio`/`HTTP`/`SSE` + `on_demand` + 本地 SQL AST/脱敏）；本机 `127.0.0.1` `/mcp` + A2A `agent-card.json` + MCP `server.json`；Win/Linux 一键安装脚本与用户态/系统态自启；中心「多地 Zone 态势总览」与双引擎管控抽屉。<br>**Phase 2**：可选极薄纯 Win32 系统托盘图标与本地二次确认弹窗；Windows DPAPI/TPM 与 Linux Secret Service 密钥保护；企业 IdP OIDC 设备签发 | 宿主机（开客户 VPN）单命令接入远程 UniWorker，E2EE 加密调用本机 `dbx`/多 MCP 跑通端到端测试；`uniworker-agent` 常驻 RSS < 15 MB，零入站端口，不影响客户 VPN；Win/Linux 双端交叉编译通过 |

---

## 12. 多工厂多租户隔离与跨工厂复用迁移架构

### 12.1 现状坦诚说明

当前运行中的 Go + SQLite 后端（截至 2026-12-30）仍是**单工作区结构**，尚未引入 `factory_id` 多租户隔离。若后续需要服务多家工厂或不同客户现场，必须按本节改造，**绝不能仅靠前端切换菜单假装多租户**。

### 12.2 三层架构与硬隔离边界

| 层级 | 定位与内容 | 隔离规则 |
| :--- | :--- | :--- |
| **1. 平台标准模板库（Org Library）** | 14 席标准数字员工工牌蓝图、通用 `SKILL.md`、通用脱敏规则、审批风控模板、编排流程 | 全局只读模板，**零密钥、零客户业务数据、零设备身份** |
| **2. 工厂工作区（Factory Workspace）** | 每个工厂/客户现场为一个独立租户（如 `示例一厂 HZ-01`、`示例二厂 SZ-02`、`华南客户现场 GD-03`） | 强隔离边界：员工配置、任务、审批、Trace、Checkpoint、脱敏命中、审计日志、IM 机器人、预算全部按 `factory_id` 硬隔离；同一账号可通过 `factory_members` 加入多个工厂并拥有不同角色（`factory_admin` / `approver` / `member`） |
| **3. 边缘宿主机与连接器** | `uniworker-agent` 配对码、Ed25519 设备身份、本地桥接的 `dbx` / Qoder / 自定义 MCP 与 IM 凭证 | 每个配对码强绑定目标 `factory_id`；`A 工厂` 的宿主机与客户 VPN 数据库对 `B 工厂` **完全不可见、不可调用** |

- **全链路上下文强校验**：REST API、SSE 订阅、Eino `CheckPointStore` 恢复、入站 `/mcp/agent` 及反向隧道 `CallMCP` 均从已鉴权会话提取 `active_factory_id`，并在数据库查询层强制携带 `WHERE factory_id = ?`。

### 12.3 跨工厂复用与一键迁移（同平台克隆 + 跨机房 `.uwpkg` 蓝图包）

接入新工厂时，无需从零重配 14 席数字员工，支持**两种迁移方式**：
1. **同平台一键克隆**（新工厂与老工厂在同一套 UniWorker 内）：选择来源工厂 → 勾选要复用的资产 → 自动创建新工厂并生成「新厂待绑定清单」。
2. **跨机房 / 离线导出导入 `.uwpkg` 蓝图包**（新工厂独立部署在客户内网）：从老厂导出脱敏后的声明式蓝图包（JSON/TAR，含 SHA-256 校验与导出预览），在新厂导入时先做 **Diff 差异预览**，确认后一键落库。

#### 可复用资产 vs 强制自动剥离项（防串厂泄密红线）

| 资产类别 | 迁移策略 | 说明 |
| :--- | :---: | :--- |
| 数字员工工牌、职责、红线与 YAML 快照 | ✅ **可复用** | 完整继承，支持按需勾选部分岗位 |
| `SKILL.md` 规程、通用知识库模板、Cron 定时模板 | ✅ **可复用** | 自动重置定时任务为「待启用」，防止新厂未绑定就误跑 |
| 脱敏规则、审批风控阈值、MCP 工具白名单契约 | ✅ **可复用** | 只保留契约（如需要 `query_sql` 只读工具），不带具体连接串 |
| 模型 API Key、数据库密码、IM AppSecret | 🔒 **强制剥离** | 导出/克隆时绝不写入，需在新厂重新录入 |
| 原厂宿主机 Ed25519 设备身份与反向隧道 | 🔒 **强制剥离** | 新厂必须重新签发一次性配对码接入新厂宿主机 |
| 原厂任务、审批、Trace、审计与客户业务数据 | 🔒 **强制剥离** | 新厂从干净空白业务账本起步，零数据污染 |

#### 新厂「待绑定差异清单（Binding Checklist）」
每次克隆或导入完成后，新工厂顶部自动生成一个可核销的 3 步上线清单（逐项完成后自动消失）：
1. **接入新厂宿主机**：签发绑定新 `factory_id` 的配对码并勾选本厂 `dbx` / 业务 MCP；
2. **绑定模型与外部连接器**：填入本厂大模型接口地址、密钥与业务数据库只读地址；
3. **绑定 IM 机器人与审批人**：配置本厂群聊机器人并指派高危操作审批角色。

### 12.4 多工厂扩展表结构（后续 M5 落地）

- **`factories`**：`id`, `code`（如 `HZ-01`）, `name`, `region`, `status`（`active` / `onboarding` / `archived`）, `cloned_from_factory_id`, `onboarding_checklist_json`, `monthly_token_budget`, `created_at`
- **`factory_members`**：`id`, `factory_id`, `user_id`, `role`（`factory_admin` / `approver` / `member`）, `created_at`, `UNIQUE(factory_id, user_id)`
- **`factory_blueprints`**：`id`, `name`, `version`, `source_factory_id`, `manifest_json`（脱敏后的可复用资产包）, `sha256`, `created_by`, `created_at`
- **既有业务表迁移**：`employees`, `tasks`, `approvals`, `artifacts`, `mcp_connectors`, `redaction_rules`, `audit_logs`, `im_bindings`, `runners`, `runner_enroll_tokens`, `eino_checkpoints` 均增加 `factory_id TEXT NOT NULL DEFAULT 'hz-01'` 并建立联合索引。
