# UniWorker · 通用数字员工平台

把岗位（数字员工）、技能、工具与模型装进一个可治理的任务执行平台：每次委派都是一张**任务单**，由工牌绑定的运行时在受控的电脑与 MCP 上执行，全程可审批、可脱敏、可审计。

## 1. 整体架构

| 平面 | 组件 | 代码位置 |
| --- | --- | --- |
| 协作与触发 | Web 工作台、定时巡检、IM 机器人（飞书 / 钉钉 / 企微）、开放 API、MCP 网关 | `web/`、`server/internal/handler`、`scheduler`、`channel`、`mcpgateway` |
| 编排与治理 | 任务单状态机、Eino 运行时、授权与审批、脱敏、检查点、审计 | `server/internal/runtime`、`guard`、`auth`、`db` |
| 执行边缘 | 电脑上的 `uniworker-agent`（E2EE 隧道）、本机 CLI Agent、本机 MCP | `server/cmd/uniworker-agent`、`server/internal/daemonws` |

服务端是单个 Go 二进制 `uniworker`（`chi` + `cloudwego/eino`，前端静态资源内嵌）；边缘是装在员工电脑上的 `uniworker-agent`。

## 2. 数据流向

```
入口                    编排与治理                         执行边缘                     落库与回流
Web 工作台 ─┐
定时计划 ───┼─► 任务单 ─► 装载工牌快照/技能/授权 ─► Eino 运行时 ─► daemonws(E2EE) ─► uniworker-agent ─┐
IM 机器人 ──┤   (Task)      脱敏 · 选模型 · 工具白名单        │                          本机 CLI Agent │
MCP 网关 ───┘                                                │                          本机 MCP ──────┤
  /mcp/agent                                                 └─► 高危工具 → 审批单（挂起）              │
                                                                    恢复时按原发起人权限重校验 ──────────┤
                                                                                                          ▼
                                                        检查点 · 审计流水 · 交付物 ─► SSE /api/v1/events ─► 工作台 / IM
```

1. **入口**：工作台（`/api/v1/*`）、定时计划（`scheduler`）、IM 机器人（`channel` 长连接）、MCP 网关（`/mcp/agent`，供 Cursor / Claude Code 等外部助手调用平台员工）。
2. **建单**：`runtime.Engine.StartTask` 按工牌取员工与配置快照，装配技能与授权（授权键按 `agent:` / `skill:` / `host:` / `tool:` 前缀判定），出站文本先过脱敏。
3. **编排**：`executeEinoRun` 跑 Eino 图 / ReAct，工具分内置工具与边缘 MCP 工具。
4. **下发**：经 `daemonws`（Ed25519 设备身份 + X25519 协商的加密 WebSocket）到目标电脑的 `uniworker-agent`，由它调本机 CLI Agent 或本机 MCP。
5. **拦截**：命中高危工具时生成审批单并挂起（`/api/v1/approvals`）；`ResumeApproval` 恢复时按**原发起人**权限重校验，不借用审批人权限。
6. **落库**：检查点（中断恢复，默认保留 14 天）、审计流水、交付物。
7. **回流**：SSE `/api/v1/events` 推给工作台，IM 侧回推；任务可取消、可转交。

## 3. 配置

### 3.1 服务端环境变量

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `UNIWORKER_ADDR` | `:8080` | 监听地址 |
| `UNIWORKER_DB_DRIVER` | `sqlite` | `sqlite` 或 `postgres` |
| `UNIWORKER_DB_DSN` | `./data/uniworker.db` | postgres 时默认 `postgres://uniworker@127.0.0.1:5432/uniworker?sslmode=disable` |
| `UNIWORKER_JWT_SECRET` | 开发默认值 | 生产必须改 |
| `UNIWORKER_SECRET_KEY` | 空 | 加密落库的 API Key；缺省回退到 JWT secret |
| `UNIWORKER_ADMIN_PASSWORD` | 空 | 初始管理员口令 |
| `UNIWORKER_AUTH_STRICT` | `false` | 严格鉴权；生产建议 `true`（同时关闭演示 SSO 与演示口令） |
| `UNIWORKER_ALLOW_DEMO_SSO` / `UNIWORKER_SEED_DEMO_PASSWORDS` | 跟随 `AUTH_STRICT` 取反 | 演示开关 |
| `UNIWORKER_EMPLOYEES_DIR` / `UNIWORKER_SKILLS_DIR` | `../employees` / `../skills` | 声明式岗位与技能目录 |
| `UNIWORKER_LLM_BASE_URL` / `_API_KEY` / `_DEFAULT_MODEL` | 空 | OpenAI 兼容网关（DeepSeek / Qwen / vLLM / Ollama）；留空则不启用平台模型任务 |
| `UNIWORKER_PUBLIC_URL` | `http://127.0.0.1:8080` | 生成 MCP 网关地址等 |
| `UNIWORKER_CORS_ORIGINS` | 空 | 逗号分隔 |
| `UNIWORKER_APPROVAL_TTL_SECONDS` / `_PENDING_LIMIT` | `86400` / `100` | 审批单有效期与积压上限 |
| `UNIWORKER_CHECKPOINT_RETENTION_DAYS` | `14` | 检查点保留天数 |
| `UNIWORKER_BACKUP_DIR` / `_CRON` / `_RETAIN` | `./data/backups` / `0 3 * * *` / `14` | 备份 |
| `UNIWORKER_OIDC_ISSUER` / `_CLIENT_ID` / `_CLIENT_SECRET` / `_REDIRECT_URL` | 空 | 企业 SSO |
| `UNIWORKER_ALLOW_PRIVATE_PROBE` | `false` | 是否允许探测内网地址 |

边缘 agent：`UNIWORKER_URL`（服务端地址）、`UNIWORKER_TOKEN`（配对令牌）、`UNIWORKER_IM_BRIDGE`（IM 桥接，可选）。

### 3.2 声明式文件

- `employees/*.yaml`：`metadata`（badge / name / category / role / archetype / status / supervisor）+ `spec`（duty、runtime、budget、schedule、knowledgeBuckets、skills、toolsAllowlist、guardrails）。单向同步入库，生成不可变配置快照。
- `employees/<id>/memory.md`：该数字员工的长期记忆（口径、约定、待跟进）。执行任务时注入指令，跨任务保留；单份上限 8000 字，超出截断。
- `skills/*/SKILL.md`：front-matter（name / version / employee / description）+ 正文规程。已发布版本不可变，改内容即新版本。

### 3.3 平台内配置（工作台里改，实时生效）

模型与引擎、消息机器人、脱敏规则、企业定制、用户与角色（角色 = 菜单权限三态 + 数据范围）、审计记录。资源命名与定位规则见 [docs/RESOURCE_IDENTITY.md](docs/RESOURCE_IDENTITY.md)。

### 3.4 部署

`deploy/compose.yaml`：容器内 `:8080`，映射 `80` / `8080`，SQLite 落 `/app/data`。生产建议 PostgreSQL 17 + `UNIWORKER_AUTH_STRICT=true` + OIDC。变量样例见 `deploy/.env.example`。

## 4. 常用命令

```bash
make test                                # go test ./...
make build                               # 前端构建 + uniworker / uniworker-agent 二进制
make run                                 # 本地起服务端
cd web && node preview/build.mjs         # 重建交互原型 web/preview.html
cd server && go test ./internal/uwrn/... # 资源标识规则
python3 tests/preview.py http://localhost:5272/preview.html   # 原型回归（需 playwright）
```

## 5. 文档索引

| 文档 | 内容 |
| --- | --- |
| [docs/ARCHITECTURE_DESIGN.md](docs/ARCHITECTURE_DESIGN.md) | 详细架构、Eino 能力映射、数据模型与 API/SSE 契约、IM 接入、边缘守护、部署与路线图 |
| [docs/EXECUTION_PATHS.md](docs/EXECUTION_PATHS.md) | 从空环境到第一次执行、接口与身份、IM 联调、发布 |
| [docs/RESOURCE_IDENTITY.md](docs/RESOURCE_IDENTITY.md) | 资源标识、定位符与命名规则 |
| [docs/PRODUCTION_ISSUES.md](docs/PRODUCTION_ISSUES.md) | 正式环境问题与验收记录 |
| [docs/REFACTOR.md](docs/REFACTOR.md) / [docs/MULTICA_PARITY.md](docs/MULTICA_PARITY.md) / [docs/UX_REVIEW.md](docs/UX_REVIEW.md) | 重构记录、能力对标、原型复核 |
| [web/preview/README.md](web/preview/README.md) | 交互原型与本机 Agent 控制台说明 |
