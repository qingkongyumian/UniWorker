import { finalizeIdentity } from './identity'
import { presetCron } from './cron'

export const { employees, skills: initialSkills } = __CATALOG__

export const states = ['待启动', '执行中', '待补充', '待授权', '待验收', '已完成', '已停止', '失败']
export const pending = (t) => [2, 3, 4, 7].includes(t.s)
export const now = () => new Date().toTimeString().slice(0, 8)

export const reportV1 = [
  '本周销售额 **86.4 万元**，较上周减少 11.8 万元。付费搜索贡献了净降幅的 **89.8%**。',
  '',
  '| 渠道 | 上周（万） | 本周（万） | 环比 |',
  '|:--|--:|--:|--:|',
  '| 付费搜索 | 42.6 | 32.0 | −24.9% |',
  '| 自然流量 | 35.2 | 36.8 | +4.5% |',
  '| 社交媒体 | 20.4 | 17.6 | −13.7% |',
  '',
  '先核对付费搜索的预算调整记录和落地页转化率，再决定是否恢复投放。',
].join('\n')

const iconOrder = ['sql', 'cfg', 'qa', 'flow', 'ops', 'mon', 'news', 'book', 'law', 'bell', 'clk', 'mask', 'bill', 'hr']

// Each employee carries its own memory.md: durable notes the runtime loads into every run.
const MEMORY = {
  'SE-001': `# 记忆 · SQL 工程师

## 长期约定
- 销售额口径一律排除内部测试单（订单来源 = test）
- 周报固定「渠道 → 环比 → 归因」三段式

## 待跟进
- 付费搜索 11 月降幅尚未确认是否与预算调整有关（UW-128）`,
  'SE-003': `# 记忆 · 自动化测试师

## 长期约定
- 回归套件只在测试工作站执行，不碰预发
- 失败先对照最近一次发布记录再下结论`,
  'SE-006': `# 记忆 · 服务巡检卫士

## 长期约定
- 只读巡检：重启、清盘、杀进程一律不执行
- P1 异常先起应急工单，再通知值班人

## 已知噪声
- 预发 02:00–02:30 的磁盘告警来自备份，可忽略`,
}

// menu keys mirror the sidebar routes; a role grants none / read / edit per menu
export const MENU_KEYS = ['inbox', 'tasks', 'chats', 'runs', 'projects', 'plans', 'staff', 'hosts', 'agents', 'mcp', 'skills', 'models', 'channels', 'redaction', 'branding', 'members', 'audit', 'identity']
const menuSet = (level, overrides = {}) => Object.fromEntries(MENU_KEYS.map((k) => [k, overrides[k] ?? level]))
const ROLE_ID = { 管理员: 'R-01', 审批人: 'R-02', 普通成员: 'R-03', 访客: 'R-04' }

export function seed() {
  const hosts = [
    {
      id: 'PC-01',
      name: '数据工作站',
      os: 'Ubuntu 24.04',
      arch: 'x86_64',
      zone: '数据内网',
      visibility: '工作区共享',
      owner: '赵敏',
      path: '/data/analytics',
      slots: 4,
      activeSlots: 1,
      e2ee: true,
      agentVer: 'v1.4.2',
      heartbeat: '刚刚',
      online: true,
    },
    {
      id: 'PC-02',
      name: '研发 Mac mini',
      os: 'macOS 15',
      arch: 'arm64',
      zone: '研发网',
      visibility: '工作区共享',
      owner: '林工',
      path: '/Users/dev/work',
      slots: 4,
      activeSlots: 0,
      e2ee: true,
      agentVer: 'v1.4.2',
      heartbeat: '12 秒前',
      online: true,
    },
    {
      id: 'PC-03',
      name: '预发服务器',
      os: 'Debian 12',
      arch: 'x86_64',
      zone: '预发隔离区',
      visibility: '指定成员',
      owner: '林工',
      path: '/srv/staging',
      slots: 2,
      activeSlots: 1,
      e2ee: true,
      agentVer: 'v1.4.1',
      heartbeat: '8 秒前',
      online: true,
    },
    {
      id: 'PC-04',
      name: '运营笔记本',
      os: 'Windows 11',
      arch: 'x86_64',
      zone: '办公网',
      visibility: '仅自己',
      owner: '林知夏',
      path: 'D:/reports',
      slots: 2,
      activeSlots: 0,
      e2ee: true,
      agentVer: 'v1.4.2',
      heartbeat: '25 秒前',
      online: true,
    },
    {
      id: 'PC-05',
      name: '测试工作站',
      os: 'Windows 11',
      arch: 'x86_64',
      zone: '研发网',
      visibility: '工作区共享',
      owner: '陈曦',
      path: 'D:/tests',
      slots: 3,
      activeSlots: 0,
      e2ee: true,
      agentVer: 'v1.4.0',
      heartbeat: '41 秒前',
      online: true,
    },
    {
      id: 'PC-06',
      name: '归档服务器',
      os: 'Ubuntu 22.04',
      arch: 'x86_64',
      zone: '数据内网',
      visibility: '仅自己',
      owner: '张明',
      path: '/srv/archive',
      slots: 2,
      activeSlots: 0,
      e2ee: true,
      agentVer: 'v1.3.8',
      heartbeat: '2 小时前',
      online: false,
    },
  ]

  const agentSpecs = {
    Codex: { ver: '0.115.0', model: 'GPT-5.4', cmd: 'codex exec --full-auto', kind: 'CLI Agent' },
    'Claude Code': { ver: '2.1.9', model: 'Sonnet 4.6', cmd: 'claude -p --output-format stream-json', kind: 'CLI Agent' },
    'Gemini CLI': { ver: '0.24.1', model: 'Gemini 3 Pro', cmd: 'gemini -p --yolo', kind: 'CLI Agent' },
    'Cursor Agent': { ver: '1.2.4', model: 'Claude 4 Sonnet', cmd: 'cursor-agent --print', kind: 'CLI Agent' },
    'UniWorker Eino': { ver: '1.4.2', model: 'DeepSeek V3.2', cmd: 'eino-graph builtin', kind: '内置工作流' },
  }

  const agentPlan = [
    ['Codex', 'Gemini CLI'],
    ['Claude Code', 'Cursor Agent'],
    ['UniWorker Eino', 'Codex'],
    ['Claude Code', 'UniWorker Eino'],
    ['Codex', 'Cursor Agent'],
    ['UniWorker Eino', 'Gemini CLI'],
  ]

  const agents = hosts.flatMap((h, i) =>
    agentPlan[i].map((name, j) => {
      const spec = agentSpecs[name]
      return {
        id: 'AG-' + (101 + i * 2 + j),
        name,
        host: h.id,
        ver: spec.ver,
        model: spec.model,
        cmd: spec.cmd,
        kind: spec.kind,
        enabled: !(h.id === 'PC-06' && j === 1),
      }
    }),
  )

  // 同一台电脑上第二个同类实例（个人账号），用来演示 handle 自动加后缀
  agents.push({
    id: 'AG-113',
    name: 'Codex',
    handle: 'codex-2',
    host: 'PC-01',
    ver: '0.98.0',
    model: 'GPT-5.3',
    cmd: 'codex exec --profile personal',
    kind: 'CLI Agent',
    enabled: true,
    note: '个人账号实例，版本落后',
  })

  const mcp = [
    {
      id: 'MCP-101',
      name: 'PostgreSQL',
      host: 'PC-01',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'pg-readonly-mcp --dsn env:PG_RO',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'db_run_readonly_sql', hitl: false },
        { name: 'db_search_schema', hitl: false },
        { name: 'db_explain_query', hitl: false },
      ],
    },
    {
      id: 'MCP-102',
      name: 'GitHub',
      host: 'PC-02',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'github-mcp-server',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'list_issues', hitl: false },
        { name: 'get_pull_request', hitl: false },
        { name: 'create_review_comment', hitl: true },
      ],
    },
    {
      id: 'MCP-103',
      name: 'Kubernetes',
      host: 'PC-03',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'k8s-mcp --context staging',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'list_pods', hitl: false },
        { name: 'get_pod_logs', hitl: false },
        { name: 'rollout_restart', hitl: true },
        { name: 'scale_deployment', hitl: true },
      ],
    },
    {
      id: 'MCP-104',
      name: 'Notion',
      host: 'PC-04',
      kind: '外部 HTTP MCP',
      transport: 'Streamable HTTP',
      endpoint: 'https://mcp.xinghe.internal/notion',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'search_pages', hitl: false },
        { name: 'read_page', hitl: false },
        { name: 'update_page', hitl: true },
      ],
    },
    {
      id: 'MCP-105',
      name: 'Playwright',
      host: 'PC-05',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'playwright-mcp --headless',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'browser_snapshot', hitl: false },
        { name: 'browser_click', hitl: false },
        { name: 'run_cart_suite', hitl: false },
      ],
    },
    {
      id: 'MCP-106',
      name: 'Archive',
      host: 'PC-06',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'archive-meta-mcp',
      enabled: true,
      health: '离线',
      tools: [
        { name: 'archive_lookup', hitl: false },
        { name: 'archive_export', hitl: true },
      ],
    },
    {
      id: 'MCP-107',
      name: 'Filesystem',
      host: 'PC-01',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'fs-mcp --root /data/analytics',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'read_file', hitl: false },
        { name: 'list_directory', hitl: false },
        { name: 'write_report', hitl: true },
      ],
    },
    {
      id: 'MCP-108',
      name: 'Linear',
      host: 'PC-02',
      kind: '外部 HTTP MCP',
      transport: 'Streamable HTTP',
      endpoint: 'https://mcp.xinghe.internal/linear',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'get_issue', hitl: false },
        { name: 'search_issues', hitl: false },
      ],
    },
    {
      id: 'MCP-109',
      name: 'Grafana',
      host: 'PC-03',
      kind: '外部 HTTP MCP',
      transport: 'Streamable HTTP',
      endpoint: 'https://mcp.xinghe.internal/grafana',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'list_alerts', hitl: false },
        { name: 'query_range', hitl: false },
      ],
    },
    {
      id: 'MCP-110',
      name: 'Feishu',
      host: 'PC-04',
      kind: '外部 HTTP MCP',
      transport: 'Streamable HTTP',
      endpoint: 'https://mcp.xinghe.internal/feishu',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'read_doc', hitl: false },
        { name: 'send_message', hitl: true },
      ],
    },
    {
      id: 'MCP-111',
      name: 'Jenkins',
      host: 'PC-05',
      kind: '外部 HTTP MCP',
      transport: 'Streamable HTTP',
      endpoint: 'https://mcp.xinghe.internal/jenkins',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'get_build', hitl: false },
        { name: 'run_suite', hitl: true },
      ],
    },
    {
      id: 'MCP-112',
      name: 'S3 对象存储',
      host: 'PC-06',
      kind: '外部 HTTP MCP',
      transport: 'Streamable HTTP',
      endpoint: 'https://mcp.xinghe.internal/s3',
      enabled: false,
      health: '离线',
      tools: [
        { name: 'list_objects', hitl: false },
        { name: 'get_object', hitl: false },
      ],
    },
    // 与 MCP-107 / MCP-101 同名，但在不同电脑上：名称重复，作用域不冲突
    {
      id: 'MCP-113',
      name: 'Filesystem',
      host: 'PC-02',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'fs-mcp --root /Users/dev/work',
      enabled: true,
      health: '在线',
      tools: [
        { name: 'read_file', hitl: false },
        { name: 'list_directory', hitl: false },
        { name: 'write_file', hitl: true },
        { name: 'move_file', hitl: true },
      ],
    },
    {
      id: 'MCP-114',
      name: 'PostgreSQL',
      host: 'PC-06',
      kind: '本机守护进程 MCP',
      transport: 'stdio · ~/.uniworker/mcp.d/',
      endpoint: 'pg-readonly-mcp --dsn env:PG_ARCHIVE',
      enabled: true,
      health: '离线',
      tools: [
        { name: 'db_run_readonly_sql', hitl: false },
        { name: 'db_search_schema', hitl: false },
      ],
    },
  ]

  const staffAgentIdx = [0, 2, 8, 3, 4, 5, 6, 7, 2, 1, 6, 7, 6, 7]
  const staff = employees.map((e, i) => ({
    ...e,
    memory: MEMORY[e.badge] || '',
    agent: agents[staffAgentIdx[i] % agents.length].id,
    icon: iconOrder[i] || 'spark',
    budgetTokens: 2000000,
    usedTokens: 275000 + i * 24300,
  }))

  const skillId = (idx) => initialSkills[idx % initialSkills.length]?.id || ''
  const projectDefs = [
    ['增长分析', '定位增长瓶颈，输出可验证的渠道归因与投放优化策略。', 'git.xinghe.internal/growth/analytics-sql', ['PC-01', 'AG-101', 'MCP-101', 'MCP-107', 'schema-grounding', 'sql-readonly-guard']],
    ['商城 3.0', '完成支付与购物车核心链路升级，覆盖预发发布与回归测试。', 'git.xinghe.internal/mall/checkout-v3', ['PC-03', 'PC-05', 'AG-105', 'AG-109', 'MCP-103', 'MCP-105', 'rolling-deploy-skill', 'testcase-runner']],
    ['运营周报', '每周自动汇总市场动态、竞品价格与客户反馈并形成简报。', 'git.xinghe.internal/ops/weekly-intel', ['PC-04', 'AG-107', 'MCP-104', 'MCP-110', 'intel-dedup-rank', 'briefing-formatter']],
    ['平台稳定性', '持续监控核心服务延迟、夜间告警覆盖率与发布前检查。', 'git.xinghe.internal/infra/sre-checks', ['PC-03', 'AG-106', 'MCP-109', 'host-health-audit', 'anomaly-root-cause']],
    ['知识库升级', '沉淀产品手册、FAQ 缺口与制度问答引用规范。', 'git.xinghe.internal/docs/knowledge-base', ['PC-04', 'AG-108', 'MCP-104', 'hybrid-rag-cite', 'manual-generator']],
    ['客户交付', '标准化交付配置、流程图与验收文档模板。', 'git.xinghe.internal/delivery/templates', ['PC-02', 'AG-103', 'MCP-102', 'prd-to-config-dsl', 'bpmn-validator']],
    ['伙伴计划', '跟踪渠道伙伴激励规则、佣金核算与签约审核。', 'git.xinghe.internal/biz/partner-program', ['PC-02', 'AG-104', 'MCP-108', 'briefing-formatter']],
    ['采购合规', '覆盖供应商合同风险预审、关键条款修订与报销稽核。', 'git.xinghe.internal/legal/procurement', ['PC-02', 'AG-103', 'MCP-102', 'contract-clause-audit', 'redline-diff-writer']],
    ['年度归档', '整理历史项目合同、审批单据与元数据索引以备审计。', 'git.xinghe.internal/admin/archive-2026', ['PC-06', 'AG-111', 'MCP-106', 'archive-meta-search']],
    ['体验优化', '跟进新用户注册漏斗与核心页面转化率优化。', 'git.xinghe.internal/growth/onboarding', ['PC-01', 'PC-04', 'AG-101', 'MCP-101', 'biz-funnel-anomaly']],
  ]

  const projectOverrides = {
    '商城 3.0': { repos: ['git.xinghe.internal/mall/checkout-v3', 'git.xinghe.internal/mall/checkout-e2e'] },
    '伙伴计划': { due: '' },
  }

  const projects = projectDefs.map(([name, goal, repo, resources], i) => {
    const validRes = resources.filter(
      (r) =>
        hosts.some((h) => h.id === r) ||
        agents.some((a) => a.id === r) ||
        mcp.some((m) => m.id === r) ||
        initialSkills.some((s) => s.id === r),
    )
    if (!validRes.some((r) => initialSkills.some((s) => s.id === r))) validRes.push(skillId(i))
    const lead = staff[i % staff.length]
    return {
      id: 'PR-' + (10 + i),
      name,
      goal,
      repos: [repo],
      owner: ['林知夏', '赵敏', '林工', '陈曦'][i % 4],
      lead: lead.id,
      privacy: i % 3 ? '工作区可见' : '仅成员可见',
      members: i % 2 ? ['林知夏', '赵敏', '林工'] : ['林知夏', '陈曦', '张明'],
      due: ['2027-01-31', '2027-02-15', '2027-03-01'][i % 3],
      status: i === 8 ? '暂停' : '进行中',
      resources: validRes,
      color: i % 6,
      planChat: [
        {
          by: '林知夏',
          time: '09:15',
          body: `本阶段围绕「${name}」目标推进：${goal} 请帮我拆解 2–3 条可立即派单的子任务。`,
        },
        {
          by: lead.name,
          emp: lead.id,
          time: '09:16',
          body: `已结合仓库 \`${repo}\` 和当前绑定资源拆解出以下可执行任务，确认后可一键创建并分派给对应数字员工：`,
          proposals: [
            {
              id: `PROP-${i}-1`,
              name: `${name} · 基线数据与口径核对`,
              who: lead.id,
              priority: '高',
              body: `核对「${name}」涉及的数据源、权限边界与当前基线指标，输出结构化核对表。`,
              createdTaskId: '',
            },
            {
              id: `PROP-${i}-2`,
              name: `${name} · 阶段验收清单与回归检查`,
              who: staff[(i + 2) % staff.length].id,
              priority: '普通',
              body: `根据目标「${goal}」整理验收用例与风险点清单，供交付前复核。`,
              createdTaskId: '',
            },
          ],
        },
      ],
      ...projectOverrides[name],
    }
  })

  const plans = [
    {
      id: 'PLAN-1',
      name: '每周销售渠道复盘',
      who: 'SE-001',
      project: 'PR-10',
      freq: '每周一',
      at: '09:00',
      nextRun: '2027-01-04 09:00',
      body: '按渠道汇总本周与上周销售额、订单数与客单价，定位环比异常并给出排查建议。',
      enabled: true,
    },
    {
      id: 'PLAN-2',
      name: '核心服务晨间巡检',
      who: 'SE-006',
      project: 'PR-13',
      freq: '每天',
      at: '08:30',
      nextRun: '2027-01-01 08:30',
      body: '核对核心服务可用率、P95 延迟与夜间告警命中情况，异常项需标注影响面。',
      enabled: true,
    },
    {
      id: 'PLAN-3',
      name: '竞品与行业情报简报',
      who: 'SE-007',
      project: 'PR-12',
      freq: '工作日',
      at: '18:00',
      nextRun: '2026-12-31 18:00',
      body: '去重排序重点竞品定价、产品更新与融资动态，输出 5 条以内重点摘要。',
      enabled: true,
    },
    {
      id: 'PLAN-4',
      name: '研发工时填报核对',
      who: 'SE-011',
      project: 'PR-15',
      freq: '每周五',
      at: '16:30',
      nextRun: '2027-01-01 16:30',
      body: '汇总各项目本周工时登记完整性，列出待补填人员名单。',
      enabled: false,
    },
    {
      id: 'PLAN-5',
      name: '商城购物车夜间回归',
      who: 'SE-003',
      project: 'PR-11',
      freq: '每天',
      at: '02:00',
      nextRun: '2027-01-01 02:00',
      body: '在测试工作站执行购物车满减、叠加优惠券与库存锁定的自动化回归套件。',
      enabled: true,
    },
    {
      id: 'PLAN-6',
      name: '采购合同归档抽检',
      who: 'SE-009',
      project: 'PR-17',
      freq: '每月 1 日',
      at: '10:00',
      nextRun: '2027-01-01 10:00',
      body: '抽检上月新签采购合同的红线条款与签章扫描件，标记风险项。',
      enabled: true,
    },
  ].map((p) => ({ ...p, cron: p.cron || presetCron(p.freq, p.at) }))
  const coreTasks = [
    [
      '分析本周销售额下滑原因',
      0,
      0,
      4,
      '按渠道对比本周和上周的销售额，定位主要原因并给出建议。',
      reportV1,
      'PLAN-1',
    ],
    [
      '发布支付服务至预发环境',
      4,
      1,
      3,
      '发布 pay-api v3.2.1，仅限预发环境。确认健康检查通过后结束。',
      '请求在「预发服务器」调用 Kubernetes MCP 工具 `rollout_restart`：重启预发集群 pay-api 两个实例，预计短暂中断 30 秒，异常时自动回退至 v3.2.0。',
      '',
    ],
    [
      '汇总竞品定价策略变化',
      6,
      2,
      2,
      '整理近一周主要 SaaS 竞品的订阅价格与权益变化。',
      '请补充重点关注的竞品名单和统计截止日期（默认近 7 天还是近 30 天）。',
      'PLAN-3',
    ],
    [
      '大促购物车回归测试',
      2,
      1,
      7,
      '在测试工作站执行满减、叠加优惠券与限时秒杀场景的回归测试。',
      '执行节点 `run_cart_suite` 报 `ETIMEDOUT`：测试环境购物车接口 30000ms 内无响应，未能完成用例校验。',
      'PLAN-5',
    ],
    [
      '核对巡检告警通知范围',
      5,
      3,
      2,
      '更新商城夜间值班告警策略，避免非核心告警半夜叫醒。',
      '请确认夜间接收组名单（SRE 值班组 / 支付研发组）以及 P2 告警是否延迟到次日 08:30 汇总发送。',
      'PLAN-2',
    ],
    [
      '梳理新用户注册流程',
      3,
      9,
      4,
      '梳理新用户从注册到首次下单的关键节点与流失埋点。',
      '已完成主链路泳道图核对：\n\n1. 注册页访问\n2. 手机验证码校验\n3. 领取新人优惠券\n4. 加入购物车\n5. 提交订单并支付\n\n建议优先补齐第 3 步“未领券直接离开”的流失原因埋点。',
      '',
    ],
    [
      '分析新客留存率',
      0,
      0,
      1,
      '对比付费搜索、自然流量、社交媒体三个渠道的次日与 7 日留存率。',
      '',
      'PLAN-1',
    ],
    [
      '整理行业简报 · 本周',
      6,
      2,
      5,
      '汇总本周 AI 协作与研发效能行业重点动态。',
      '本周监测 5 家头部平台，其中 3 家推出按用量付费套餐，2 家开放自托管守护进程模式。',
      'PLAN-3',
    ],
    [
      '检查库存服务可用性',
      5,
      3,
      0,
      '核对库存同步延迟 P99 及过去 24 小时失败重试率。',
      '',
      'PLAN-2',
    ],
  ]

  const fillerTopics = [
    ['合同红线比对', 8, 7, 'PLAN-6'],
    ['发布前健康巡检', 5, 3, 'PLAN-2'],
    ['整理工时明细', 10, 5, 'PLAN-4'],
    ['生成产品手册', 7, 4, ''],
    ['核查费用单据', 12, 7, ''],
    ['统计访问趋势', 0, 0, 'PLAN-1'],
  ]

  const tasks = [
    ...coreTasks,
    ...Array.from({ length: 101 }, (_, i) => {
      const [label, whoIdx, projIdx, plan] = fillerTopics[i % 6]
      const s = [4, 5, 5, 5, 5, 1, 0, 5, 5, 2][i % 10]
      const text =
        s === 2
          ? '请确认本期统计口径与是否包含测试账号数据。'
          : '本期核对已完成，关键指标与基线一致，无高危异常项。'
      return [`${label} · 第 ${i + 1} 期`, whoIdx, projIdx, s, '按项目验收标准核对本期数据并输出简明结论。', text, plan]
    }),
  ].map(([name, w, p, s, body, text, plan], i) => {
    const id = 'UW-' + (128 - i)
    const time = new Date(Date.UTC(2026, 11, 31, 10, 42) - i * 1277000).toISOString().slice(11, 19)
    return {
      id,
      name,
      who: staff[w].id,
      project: projects[p].id,
      body,
      text: s === 0 || s === 1 ? '' : text,
      s,
      time,
      priority: i % 4 === 0 ? '高' : i % 7 === 0 ? '紧急' : '普通',
      due: i < 12 ? '2027-01-08' : '',
      plan: plan || '',
      events: [],
      versions: [],
      rev: [4, 5].includes(s) ? 1 : 0,
      approval: s === 3 ? text : '',
      approvalMeta:
        s === 3
          ? { host: 'PC-03', mcp: 'Kubernetes', tool: 'rollout_restart', risk: '高风险 · 将触发预发集群滚动重启' }
          : null,
      draft: '',
      feedback: '',
    }
  })

  const chats = [
    {
      id: 'CH-101',
      who: 'SE-001',
      title: '付费搜索口径与归因确认',
      updated: '10:35',
      messages: [
        { role: 'user', time: '10:31', text: '本周付费搜索下滑 24.9%，是流量少了还是转化率掉了？' },
        {
          role: 'assistant',
          time: '10:32',
          text: '建议拆成两步核对：\n\n- 先查 `sales_weekly` 与 `ad_clicks_daily` 关联口径，确认点击量是否同步下降\n- 再对比移动端落地页的下单转化率与支付成功率\n\n如果要我直接跑只读 SQL 出完整归因表，可以直接点右上角「转为任务」。',
        },
        { role: 'user', time: '10:35', text: '好的，顺便记得过滤内部测试账号。' },
      ],
    },
    {
      id: 'CH-102',
      who: 'SE-009',
      title: '供应商框架协议付款周期风险',
      updated: '09:48',
      messages: [
        { role: 'user', time: '09:46', text: '对方把预付款比例从 30% 提到了 50%，违约金上限删除了，怎么谈？' },
        {
          role: 'assistant',
          time: '09:48',
          text: '这两条都触碰采购合规红线：\n\n1. **预付款比例**：建议坚持 30% 签约款 + 40% 上线验收款 + 30% 质保尾款\n2. **违约责任**：删除上限属于单方免责风险，建议恢复不低于合同总额 **10%** 的违约上限\n\n需要生成正式修订批注稿时，可转为任务并上传原合同附件。',
        },
      ],
    },
    {
      id: 'CH-103',
      who: 'SE-006',
      title: '夜间告警降噪方案讨论',
      updated: '昨天',
      messages: [
        { role: 'user', time: '21:12', text: '最近夜间 P2 告警太吵了，怎么按服务级别收敛？' },
        {
          role: 'assistant',
          time: '21:14',
          text: '推荐按影响面分两档：\n\n- **P0/P1**（支付、下单、库存不可用）：即时电话 + 飞书值班群\n- **P2**（单实例抖动、非核心定时任务）：静默聚合，次日 08:30 输出晨间巡检摘要',
        },
      ],
    },
    {
      id: 'CH-104',
      who: 'SE-003',
      title: '优惠券叠加边界用例梳理',
      updated: '昨天',
      messages: [
        { role: 'user', time: '16:20', text: '大促期间满减券 + 品类券 + 会员折扣怎么防金额算成负数？' },
        {
          role: 'assistant',
          time: '16:22',
          text: '重点补 4 条断言用例：\n\n- 实付金额下限锁死 `>= 0.01` 元\n- 互斥券组同时勾选时后端返回明确错误码\n- 部分退款后剩余金额按实付比例精确分摊\n- 高并发下单最后 1 张券扣减幂等校验',
        },
      ],
    },
  ]

  const providers = [
    {
      id: 'PRV-1',
      name: 'Anthropic',
      vendor: 'Anthropic',
      baseUrl: 'https://api.anthropic.com/v1',
      keyMask: 'sk-ant-••••8c31',
      models: ['claude-sonnet-4-6', 'claude-opus-4-6'],
      capabilities: ['文本推理', '视觉图像', '代码协同'],
      enabled: true,
      latencyMs: 210,
      note: '复杂分析与代码任务主力厂商',
    },
    {
      id: 'PRV-2',
      name: 'OpenAI',
      vendor: 'OpenAI',
      baseUrl: 'https://api.openai.com/v1',
      keyMask: 'sk-proj-••••49fa',
      models: ['gpt-5.4', 'gpt-5.4-mini', 'whisper-large-v3'],
      capabilities: ['文本推理', '视觉图像', '语音转写'],
      enabled: true,
      latencyMs: 185,
      note: '多模态与语音转写默认通道',
    },
    {
      id: 'PRV-3',
      name: 'DeepSeek',
      vendor: 'DeepSeek',
      baseUrl: 'https://api.deepseek.com/v1',
      keyMask: 'sk-ds-••••71e0',
      models: ['deepseek-v3.2', 'deepseek-r1'],
      capabilities: ['文本推理', '高性价比回退'],
      enabled: true,
      latencyMs: 142,
      note: '低延迟高性价比回退通道',
    },
    {
      id: 'PRV-4',
      name: 'Google Gemini',
      vendor: 'Google',
      baseUrl: 'https://generativelanguage.googleapis.com/v1beta/openai',
      keyMask: 'AIza••••92Kp',
      models: ['gemini-3-pro', 'gemini-3-flash'],
      capabilities: ['文本推理', '长上下文多模态'],
      enabled: true,
      latencyMs: 230,
      note: '超长文档与日志汇总首选',
    },
    {
      id: 'PRV-5',
      name: '通义千问 · 百炼',
      vendor: 'Alibaba',
      baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
      keyMask: 'sk-ali-••••3b12',
      models: ['qwen3-max', 'qwen-vl-max', 'paraformer-v2'],
      capabilities: ['文本推理', '视觉图像', '语音转写'],
      enabled: true,
      latencyMs: 96,
      note: '国内低延迟中文与语音通道',
    },
    {
      id: 'PRV-6',
      name: '内网私有 vLLM 集群',
      vendor: 'Private',
      baseUrl: 'http://10.20.4.18:8000/v1',
      keyMask: '免外网出站（内网 mTLS）',
      models: ['qwen3-72b-instruct'],
      capabilities: ['涉密不出域'],
      enabled: false,
      latencyMs: 48,
      note: '涉密合同与内网财务单据备用',
    },
  ]

  const modelRouting = {
    primary: 'PRV-1:claude-sonnet-4-6',
    fallback: 'PRV-3:deepseek-v3.2',
    multimodal: 'PRV-2:gpt-5.4',
    speech: 'PRV-2:whisper-large-v3',
    defaultServerAgent: 'SRV-AG-1',
    strategy:
      '混合协同（轻量问答与 IM 秒回走内置 Eino + 主模型 API；多步编码/文件分析派发服务端本机 Claude Code / Codex；内网专属工具走配对电脑 Agent）',
  }

  const serverAgents = [
    {
      id: 'SRV-AG-0',
      name: 'UniWorker 内置 Eino 引擎',
      binary: 'in-process',
      version: '1.4.2',
      path: '进程内直连',
      credentialMode: 'follow_primary',
      providerId: 'PRV-1',
      sandboxDir: '无需外部沙盒',
      slots: 32,
      activeSlots: 3,
      enabled: true,
      kind: '内置引擎',
      desc: '直接调用当前激活的服务端主模型 API，适合 IM 秒回、轻量问答、结构化审批摘要。',
    },
    {
      id: 'SRV-AG-1',
      name: 'Claude Code（服务端本机）',
      binary: 'claude',
      version: '2.1.9',
      path: '/usr/local/bin/claude',
      credentialMode: 'inject_server_key',
      providerId: 'PRV-1',
      sandboxDir: '/var/lib/uniworker/sandboxes',
      slots: 6,
      activeSlots: 1,
      enabled: true,
      kind: '本机 CLI Agent',
      desc: '适合多文件分析、代码生成、报告编写与复杂工具编排，可一键复用服务端 Anthropic Key。',
    },
    {
      id: 'SRV-AG-2',
      name: 'Codex CLI（服务端本机）',
      binary: 'codex',
      version: '0.115.0',
      path: '/usr/local/bin/codex',
      credentialMode: 'inject_server_key',
      providerId: 'PRV-2',
      sandboxDir: '/var/lib/uniworker/sandboxes',
      slots: 6,
      activeSlots: 1,
      enabled: true,
      kind: '本机 CLI Agent',
      desc: '适合自动化脚本、回归测试排查与补丁审阅，可注入服务端 OpenAI API Key。',
    },
    {
      id: 'SRV-AG-3',
      name: 'Gemini CLI（服务端本机）',
      binary: 'gemini',
      version: '0.24.1',
      path: '/usr/local/bin/gemini',
      credentialMode: 'inject_server_key',
      providerId: 'PRV-4',
      sandboxDir: '/var/lib/uniworker/sandboxes',
      slots: 4,
      activeSlots: 0,
      enabled: true,
      kind: '本机 CLI Agent',
      desc: '擅长超长日志检索与多模态文档解读，可复用服务端 Gemini API Key。',
    },
  ]

  const channels = [
    {
      id: 'IMB-101',
      channel: 'feishu',
      name: '飞书 · 数据分析助手',
      appOrBotId: 'cli_a68f9012c',
      secretConfigured: true,
      defaultEmployeeId: 'SE-001',
      routeMode: 'per_employee',
      connMode: '长连接 Stream（免公网）',
      groupTrigger: '仅 @ 机器人时响应并支持自动建单',
      cardApproval: true,
      enabled: true,
      status: '长连接已就绪',
      messagesReceivedCnt: 184,
      mappings: [
        { external: 'ou_zhaomin_881', user: '赵敏', role: '数据分析师' },
        { external: 'ou_linzhixia_01', user: '林知夏', role: '管理员' },
      ],
    },
    {
      id: 'IMB-102',
      channel: 'dingtalk',
      name: '钉钉 · 预发发布值班号',
      appOrBotId: 'dingoa9812x',
      secretConfigured: true,
      defaultEmployeeId: 'SE-005',
      routeMode: 'per_employee',
      connMode: '长连接 Stream（免公网）',
      groupTrigger: '仅 @ 机器人响应，高危发布推送互动审批卡',
      cardApproval: true,
      enabled: true,
      status: '长连接已就绪',
      messagesReceivedCnt: 92,
      mappings: [{ external: 'dt_lingong_12', user: '林工', role: '审批人' }],
    },
    {
      id: 'IMB-103',
      channel: 'wecom',
      name: '企业微信 · 合同法务预审专员',
      appOrBotId: 'ww_bot_7731',
      secretConfigured: true,
      defaultEmployeeId: 'SE-009',
      routeMode: 'per_employee',
      connMode: 'Webhook 加密回调',
      groupTrigger: '私聊直达 & 群内 @ 响应，附件自动转任务',
      cardApproval: true,
      enabled: true,
      status: '回调正常',
      messagesReceivedCnt: 67,
      mappings: [{ external: 'wx_zhangming_04', user: '张明', role: '普通成员' }],
    },
    {
      id: 'IMB-104',
      channel: 'feishu',
      name: '飞书 · 星河 AI 总前台',
      appOrBotId: 'cli_a68f0001a',
      secretConfigured: true,
      defaultEmployeeId: 'SE-014',
      routeMode: 'workspace_router',
      connMode: '长连接 Stream（免公网）',
      groupTrigger: '按语义智能分派给 14 位数字员工',
      cardApproval: true,
      enabled: true,
      status: '长连接已就绪',
      messagesReceivedCnt: 412,
      mappings: [{ external: 'ou_chenxi_99', user: '陈曦', role: '普通成员' }],
    },
  ]

  const redactionRules = [
    {
      id: 'RED-1',
      name: '中国大陆手机号',
      category: '个人隐私',
      pattern: '(?<!\\d)1[3-9]\\d{9}(?!\\d)',
      replacement: '[手机号已脱敏]',
      scope: '入模 / 出站 / 日志',
      hitsToday: 128,
      enabled: true,
    },
    {
      id: 'RED-2',
      name: '二代身份证号',
      category: '个人隐私',
      pattern: '(?<!\\d)[1-9]\\d{5}(?:19|20)\\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\\d|3[01])\\d{3}[0-9Xx](?!\\d)',
      replacement: '[身份证号已脱敏]',
      scope: '入模 / 出站 / 归档',
      hitsToday: 14,
      enabled: true,
    },
    {
      id: 'RED-3',
      name: '银行卡号（16-19 位）',
      category: '金融凭证',
      pattern: '(?<!\\d)\\d{16,19}(?!\\d)',
      replacement: '[银行卡号已脱敏]',
      scope: '入模 / 出站 / 归档',
      hitsToday: 9,
      enabled: true,
    },
    {
      id: 'RED-4',
      name: '大模型与云厂商 API Key',
      category: '密钥凭证',
      pattern: 'sk-[A-Za-z0-9_-]{16,}',
      replacement: '[API_KEY_REDACTED]',
      scope: '全局强制',
      hitsToday: 37,
      enabled: true,
    },
    {
      id: 'RED-5',
      name: '数据库连接串密码',
      category: '密钥凭证',
      pattern: '(postgres(?:ql)?|mysql|redis):\\/\\/[^:\\s]+:([^@\\s]+)@',
      replacement: '$1://***:***@',
      scope: '全局强制',
      hitsToday: 22,
      enabled: true,
    },
    {
      id: 'RED-6',
      name: '内部邮箱地址',
      category: '企业联系',
      pattern: '[A-Za-z0-9._%+-]+@xinghe\\.(?:com|internal)',
      replacement: '[内部邮箱已脱敏]',
      scope: '外发报告',
      hitsToday: 63,
      enabled: false,
    },
    {
      id: 'RED-7',
      name: 'Bearer Token 令牌',
      category: '密钥凭证',
      pattern: 'Bearer\\s+[A-Za-z0-9._-]{16,}',
      replacement: 'Bearer [TOKEN_REDACTED]',
      scope: '全局强制',
      hitsToday: 19,
      enabled: true,
    },
  ]

  const branding = {
    platformName: 'UniWorker',
    orgName: '星河科技',
    workspaceName: '演示工作区',
    badgeTitle: '数字员工工牌',
    logoText: 'U',
    accent: '#5661c9',
    subtitle: '企业级数字员工与多端 Agent 协同工作台',
    notice: '内部生产数据受脱敏护栏保护，高风险操作须经审批人确认。',
    support: 'it-ai@xinghe.internal',
  }

  const members = [
    ['U-01', '林知夏', 'linzhixia@xinghe.internal', '平台效率部', '管理员', '已启用', '全部工作区与模型配置', '10 分钟前'],
    ['U-02', '林工', 'lingong@xinghe.internal', '基础架构组', '审批人', '已启用', '预发发布与主机权限审批', '25 分钟前'],
    ['U-03', '赵敏', 'zhaomin@xinghe.internal', '增长数据组', '普通成员', '已启用', '增长分析、数据工作站', '刚刚'],
    ['U-04', '陈曦', 'chenxi@xinghe.internal', '质量保障部', '普通成员', '已启用', '商城 3.0、测试工作站', '1 小时前'],
    ['U-05', '张明', 'zhangming@xinghe.internal', '采购与行政部', '普通成员', '已启用', '采购合规、年度归档', '2 小时前'],
    ['U-06', '周宁', 'zhouning@xinghe.internal', '法务合规部', '审批人', '已启用', '合同红线与外发脱敏审批', '今天 09:12'],
    ['U-07', '许妍', 'xuyan@xinghe.internal', '商业运营部', '普通成员', '已启用', '运营周报、知识库升级', '昨天 19:40'],
    ['U-08', '苏航', 'suhang@xinghe.internal', '支付研发组', '普通成员', '已启用', '商城 3.0、平台稳定性', '昨天 17:05'],
    ['U-09', '何川', 'hechuan@xinghe.internal', 'SRE 运维组', '审批人', '已启用', '平台稳定性、Kubernetes MCP', '今天 08:50'],
    ['U-10', '顾言', 'guyan@xinghe.internal', '财务共享中心', '普通成员', '已启用', '智能报销助理、费用单据', '昨天 14:22'],
    ['U-11', '韩雪', 'hanxue@xinghe.internal', '综合行政部', '普通成员', '已启用', '制度百事通、档案管家', '2 天前'],
    ['U-12', '沈涛', 'shentao@xinghe.internal', '外部审计顾问', '访客', '已启用', '仅限年度归档只读', '3 天前'],
    ['U-13', '陆离', 'luli@xinghe.internal', '客户交付部', '普通成员', '已停用', '账号离职冻结', '14 天前'],
    ['U-14', '唐墨', 'tangmo@xinghe.internal', '安全合规部', '管理员', '已启用', '审计记录、脱敏策略治理', '今天 10:02'],
  ].map(([id, name, email, dept, role, status, scope, lastLogin]) => ({
    id,
    name,
    email,
    dept,
    role,
    roles: [ROLE_ID[role]],
    status,
    scope,
    lastLogin,
  }))

  const roles = [
    {
      id: 'R-01',
      name: '管理员',
      desc: '平台配置、模型与密钥、机器人、审计与脱敏策略的最终负责人',
      builtin: true,
      dataScope: 'all',
      projects: [],
      menus: menuSet('edit'),
    },
    {
      id: 'R-02',
      name: '审批人',
      desc: '放行高危 MCP 调用与外发内容，不改平台配置',
      builtin: true,
      dataScope: 'dept',
      projects: [],
      menus: menuSet('read', { inbox: 'edit', tasks: 'edit', chats: 'edit', models: 'none', channels: 'none', branding: 'none', members: 'none' }),
    },
    {
      id: 'R-03',
      name: '普通成员',
      desc: '派发任务、查看交付物，只能使用授权范围内的资源',
      builtin: true,
      dataScope: 'own',
      projects: [],
      menus: menuSet('read', { inbox: 'edit', tasks: 'edit', chats: 'edit', models: 'none', channels: 'none', redaction: 'none', branding: 'none', members: 'none', audit: 'none', identity: 'none' }),
    },
    {
      id: 'R-04',
      name: '访客',
      desc: '只读，且只看指定项目',
      builtin: true,
      dataScope: 'projects',
      projects: ['PR-18'],
      menus: menuSet('none', { inbox: 'read', tasks: 'read', runs: 'read', projects: 'read', staff: 'read', skills: 'read' }),
    },
  ]

  const auditSeeds = [
    ['模型与引擎', 'model.routing.switch', '模型路由', 'PRIMARY', '默认主模型切换为 Anthropic / claude-sonnet-4-6，回退 DeepSeek V3.2', '关注', '林知夏', '10.12.0.14'],
    ['模型与引擎', 'server.agent.key_inject', '服务端 Agent', 'SRV-AG-1', '已向 Claude Code 注入服务端 Anthropic API Key（加密传递，不落明文）', '关注', '林知夏', '10.12.0.14'],
    ['消息机器人', 'channel.im.connected', 'IM 机器人', 'IMB-101', '飞书机器人「数据分析助手」Stream 长连接就绪，关联 SE-001 SQL 工程师', '普通', '林知夏', '10.12.0.14'],
    ['消息机器人', 'channel.im.connected', 'IM 机器人', 'IMB-102', '钉钉机器人「预发发布值班号」长连接就绪，开启高危发布审批卡片', '普通', '林工', '10.12.4.8'],
    ['高危审批', 'approval.requested', '任务', 'UW-127', '部署机器人请求调用 Kubernetes / rollout_restart（pay-api staging）', '高危', '部署机器人', '10.12.8.21'],
    ['任务与验收', 'task.artifact.submitted', '任务', 'UW-128', 'SQL 工程师提交交付物「销售归因报告 v1」，等待人工验收', '普通', 'SQL 工程师', '10.12.1.5'],
    ['电脑与 MCP', 'runner.mcp.probe', '电脑', 'PC-01', '数据工作站探活完成：PostgreSQL / Filesystem 在线', '普通', '系统', '10.12.1.5'],
    ['安全脱敏', 'guard.rule.hit', '脱敏规则', 'RED-4', '出站拦截 1 处 API Key（sk-ant-***），已自动替换为 [API_KEY_REDACTED]', '高危', '脱敏网关', '10.12.0.1'],
    ['安全脱敏', 'guard.rule.toggle', '脱敏规则', 'RED-6', '管理员暂停「内部邮箱地址」外发脱敏规则', '关注', '唐墨', '10.12.2.30'],
    ['账号与令牌', 'auth.login', '成员', 'U-01', '林知夏通过密码登录工作区（Chrome · macOS）', '普通', '林知夏', '10.12.0.14'],
    ['电脑与 MCP', 'runner.enroll', '电脑', 'PC-05', '测试工作站完成 Ed25519 + AES-GCM 配对上线', '普通', '陈曦', '10.12.5.12'],
    ['任务与验收', 'task.failed', '执行记录', 'RUN-8215', '大促购物车回归测试执行失败：ETIMEDOUT 30000ms', '关注', '自动化测试师', '10.12.5.12'],
  ]
  const audits = [
    ...auditSeeds,
    ...Array.from({ length: 24 }, (_, i) => {
      const base = auditSeeds[i % auditSeeds.length]
      return [
        base[0],
        base[1],
        base[2],
        `${base[3]}-${i + 1}`,
        `${base[4]}（历史记录 #${i + 1}）`,
        base[5],
        base[6],
        base[7],
      ]
    }),
  ].map(([category, action, targetType, targetId, detail, risk, actor, ip], i) => ({
    id: 'AUD-' + (9040 - i),
    time: new Date(Date.UTC(2026, 11, 31, 13, 10) - i * 1940000).toISOString().replace('T', ' ').slice(0, 19),
    category,
    action,
    targetType,
    targetId,
    detail,
    risk,
    actor,
    ip,
    payload: { action, targetType, targetId, actor, ip, workspace: 'hz-01', detail },
  }))

  const account = {
    name: '林知夏',
    email: 'linzhixia@xinghe.internal',
    role: '管理员',
    dept: '平台效率部',
    shortcut: 'Alt + J',
    browserAlert: true,
    soundAlert: false,
    sessions: [
      { id: 'SES-1', device: 'Chrome 132 · Windows 11', ip: '10.12.0.14', lastActive: '当前设备', current: true },
      { id: 'SES-2', device: 'Safari · macOS 15', ip: '10.12.3.88', lastActive: '今天 09:21', current: false },
      { id: 'SES-3', device: 'uniworkerctl CLI · Ubuntu', ip: '10.12.1.5', lastActive: '昨天 22:14', current: false },
    ],
    tokens: [
      { id: 'PAT-1', name: '本地脚本 uniworkerctl', prefix: 'uw_pat_92a1••••', scope: 'tasks.run', expires: '2027-01-30', created: '2026-12-25' },
      { id: 'PAT-2', name: 'CI 只读巡检', prefix: 'uw_pat_41f8••••', scope: 'tasks.read', expires: '2027-03-01', created: '2026-12-01' },
    ],
  }

  const copilot = {
    engine: 'PRV-1:claude-sonnet-4-6',
    messages: [
      {
        role: 'assistant',
        time: now().slice(0, 5),
        engineLabel: 'Anthropic / claude-sonnet-4-6',
        tool: 'uw_list_pending',
        text: '你好，我是 **UniWorker AI 助手**。我已接入内部 `uniworker-mcp` / `uniworkerctl` 全套能力，支持 **文字、语音、图片数据** 闭环操作：\n\n- 查待办并直接 **验收通过 / 放行授权**\n- 一句话 **派发新任务** 或 **按报错截图识别建单**\n- 查询失败运行、配对电脑状态或 **切换服务端主模型**\n\n点击上方下拉框即可在 **服务端 API 模型** 与 **服务端本机 Agent（如 Claude Code）** 之间随时切换。',
      },
    ],
  }

  const db = {
    hosts,
    staff,
    agents,
    mcp,
    projects,
    tasks,
    runs: [],
    plans,
    chats,
    providers,
    modelRouting,
    serverAgents,
    channels,
    redactionRules,
    branding,
    members,
    roles,
    audits,
    account,
    copilot,
    skills: [
      ...initialSkills.map((s) => ({ ...s, ns: 'builtin', source: '内置', fp: undefined })),
      {
        id: 'import:schema-grounding',
        name: 'schema-grounding',
        version: 'v1.0',
        desc: '外部导入的表结构检索规程（与内置同名，来自数据组的二次改写）',
        source: '导入',
        body: '\n\n# schema-grounding（导入版）\n\n## 核心规程\n先读取数据字典再生成 SQL，缺失字段必须追问。\n\n## 与内置版的差异\n- 额外要求在结果中附带口径说明\n- 不使用向量检索，仅按数据字典精确匹配\n\n## 安全红线\n- 仅生成只读 SQL\n- 不得输出手机号、身份证原文\n',
      },
      {
        id: 'import:report-writer',
        name: 'report-writer',
        version: 'v2.1',
        desc: '周报与归因报告的写作模板，导入自运营部共享仓库',
        source: '导入',
        body: '\n\n# report-writer\n\n## 适用场景\n每周经营复盘、渠道归因、异常说明。\n\n## 核心规程\n1. 先给结论与关键数字\n2. 再给分渠道对比表\n3. 最后给可执行的下一步\n\n## 安全红线\n- 报告不得包含未脱敏的客户信息\n',
      },
    ],
  }

  // Reverse chronological so latest tasks land at the top of db.runs
  tasks
    .slice()
    .reverse()
    .filter((t) => t.s !== 0)
    .forEach((t) => start(db, t, t.time, { silent: true }))

  // Enrich top flagship task timelines with realistic collaboration history
  const t128 = db.tasks.find((t) => t.id === 'UW-128')
  if (t128) {
    const r128 = db.runs.find((r) => r.task === 'UW-128')
    t128.events = [
      { time: '10:42:00', by: '系统', body: '由定时计划「每周销售渠道复盘」（PLAN-1）自动创建并指派给 SQL 工程师' },
      { time: '10:42:01', by: 'SQL 工程师', run: r128?.id, body: '发起执行：分配「数据工作站」工作目录 `/data/analytics`，加载技能 `schema-grounding`、`sql-readonly-guard`' },
      { time: '10:42:02', by: 'SQL 工程师', run: r128?.id, body: '调用 PostgreSQL MCP `db_run_readonly_sql` 获取各渠道周销售汇总，生成交付物 **销售归因报告 v1** 并提交待验收' },
      { time: '10:45:12', by: '赵敏', comment: true, body: '付费搜索降幅挺明显，@SQL 工程师 请确认下这次口径有没有排除内部测试单？' },
    ]
  }
  const t127 = db.tasks.find((t) => t.id === 'UW-127')
  if (t127) {
    const r127 = db.runs.find((r) => r.task === 'UW-127')
    t127.events = [
      { time: '10:20:00', by: '林工', body: '创建任务并指派给 部署机器人（目标环境：预发隔离区）' },
      { time: '10:20:01', by: '部署机器人', run: r127?.id, body: '触发安全护栏：调用 `Kubernetes / rollout_restart` 属于高风险操作，已暂停执行并等待人工授权' },
    ]
  }
  const t126 = db.tasks.find((t) => t.id === 'UW-126')
  if (t126) {
    const r126 = db.runs.find((r) => r.task === 'UW-126')
    t126.events = [
      { time: '09:59:00', by: '系统', body: '由定时计划「竞品与行业情报简报」（PLAN-3）创建' },
      { time: '09:59:01', by: '行业情报员', run: r126?.id, body: '缺少关键输入：请补充重点关注的竞品名单和统计周期，回复后立即继续执行' },
    ]
  }
  const t125 = db.tasks.find((t) => t.id === 'UW-125')
  if (t125) {
    const r125 = db.runs.find((r) => r.task === 'UW-125')
    t125.events = [
      { time: '09:38:00', by: '系统', body: '由定时计划「商城购物车夜间回归」（PLAN-5）触发' },
      { time: '09:38:30', by: '自动化测试师', run: r125?.id, body: '执行失败：测试环境接口连接超时（`ETIMEDOUT`），可在执行记录中查看完整堆栈或重新执行' },
    ]
  }

  finalizeIdentity(db)
  return db
}

export function start(db, t, time = now(), opts = {}) {
  const e = db.staff.find((x) => x.id === t.who) || db.staff[0]
  const a = db.agents.find((x) => x.id === e.agent) || db.agents[0]
  const h = db.hosts.find((x) => x.id === a.host) || db.hosts[0]
  const m = db.mcp.find((x) => x.host === h.id && x.enabled)
  const r = {
    id: 'RUN-' + (8120 + db.runs.length),
    task: t.id,
    name: t.name,
    who: e.id,
    agent: a.id,
    host: h.id,
    project: t.project,
    trigger: t.plan ? `定时计划 ${t.plan}` : opts.reason ? '退回修改重跑' : '人工启动',
    time,
    model: a.model,
    state: '执行中',
    nodes: [],
    skill: e.skills[0]?.name || '',
    server: m?.name || '',
  }
  db.runs.unshift(r)
  const input = [t.body, t.feedback ? `退回修改意见：${t.feedback}` : ''].filter(Boolean).join('\n\n')
  addNode(r, '接收任务', input, `已在「${h.name}」（${h.os} · ${h.zone}）分配工作目录 ${h.path}\nE2EE 隧道已验证，并发槽位 1/${h.slots}`, 124, '成功', '环境分配', 180)
  addNode(
    r,
    '加载技能与授权',
    `员工：${e.name} (${e.id})\nAgent：${a.name} (${a.cmd})\n技能：${e.skills.map((k) => `${k.name} ${k.ver}`).join(', ') || '默认指令'}`,
    `已校验工具白名单与安全红线（${e.guardrails?.length || 0} 条生效）\n可用 MCP：${m ? `${m.name} (${m.transport})` : '无本机 MCP'}\n员工记忆：${e.memory ? `已载入 memory.md（${e.memory.length} 字）` : '无'}`,
    310,
    '成功',
    '技能加载',
    420,
  )

  if (t.s === 7) {
    addNode(
      r,
      '执行测试',
      `Playwright MCP · run_cart_suite\n目标地址：https://test-mall.internal/api/cart/checkout\n用例：满减叠加优惠券 / 秒杀锁库存`,
      'Error: ETIMEDOUT after 30000ms\n  at Socket.onTimeout (playwright-mcp/cart.js:142:11)\n  at TCPConnectWrap.afterConnect\n建议检查测试环境服务健康状态或重试执行。',
      30000,
      '失败',
      '异常堆栈',
      910,
    )
  } else if (t.s === 2) {
    addNode(r, '等待补充', `已读取任务上下文：\n${input}`, t.text || '需要用户补充关键范围信息。', 250, '等待', '人工澄清', 640)
  } else if (t.s === 3) {
    addNode(
      r,
      '请求授权',
      `MCP 工具调用请求：Kubernetes / rollout_restart\n参数：{"namespace":"staging","deployment":"pay-api","image":"pay-api:v3.2.1"}`,
      t.text || t.approval || '高风险操作需人工确认。',
      250,
      '等待',
      '审批拦截',
      580,
    )
  } else if (t.s === 1) {
    addNode(r, '执行任务', input, 'Agent 正在流式执行中，等待工具返回与结果汇总…', 0, '执行中', '模型推理', 310)
  } else {
    if (t.id === 'UW-128') {
      addNode(
        r,
        '查询销售数据',
        'PostgreSQL / db_run_readonly_sql\nSELECT channel, prev_amount, curr_amount\nFROM sales_weekly_summary\nWHERE week_id = \'2026-W53\'\nLIMIT 1000;',
        '共返回 3 行（耗时 412ms，已脱敏校验）：\n付费搜索: 上周 42.6万 -> 本周 32.0万 (-24.9%)\n自然流量: 上周 35.2万 -> 本周 36.8万 (+4.5%)\n社交媒体: 上周 20.4万 -> 本周 17.6万 (-13.7%)',
        1542,
        '成功',
        'MCP 调用',
        1260,
      )
    } else {
      addNode(
        r,
        '处理数据',
        `${m ? `${m.name} MCP` : '内置分析器'}\n任务输入：${input}`,
        '已完成数据源核对与规则校验，未发现越权访问或敏感字段泄露。',
        782,
        '成功',
        'MCP 调用',
        880,
      )
    }
    const deliverInput = `上游节点摘要：已完成全部校验与指标计算\n模型：${a.model}\n交付格式：Markdown 报告`
    addNode(r, '提交结果', deliverInput, t.text || '已完成交付。', 820, '成功', '产物提交', 1120)
  }

  if (!opts.silent) {
    t.events.push({
      time,
      run: r.id,
      by: e.name,
      body: opts.reason ? `退回修改后重新发起执行（${r.id}）` : `发起执行（${r.id}）`,
    })
  }
  return r
}

export function addNode(r, name, input, output, ms, state = '成功', kind = '执行节点', tokens = 0) {
  const base = new Date('2026-12-31T' + (r.time.length === 8 ? r.time : '10:00:00') + 'Z').getTime()
  const stamp = base + r.nodes.reduce((n, x) => n + (x.ms || 0), 0)
  r.nodes.push({
    name,
    kind,
    input,
    output,
    ms,
    tokens,
    state,
    time: new Date(stamp).toISOString().slice(11, 23),
  })
  r.state = state
}

// Archive instead of delete: the uid and code stay, so an archived resource can be restored.
export const isArchived = (o) => !!o?.archived

export function setArchived(db, kind, obj, archived, save) {
  obj.archived = archived
  obj.archivedAt = archived ? now() : ''
  appendAudit(db, '资源归档', `${kind}.${archived ? 'archive' : 'restore'}`, kind, obj.id, `${archived ? '归档' : '恢复'} ${kind}「${obj.name}」`, '关注')
  save(`${archived ? '已归档' : '已恢复'}「${obj.name}」`)
}

export function appendAudit(db, category, action, targetType, targetId, detail, risk = '普通', actor = '林知夏') {
  if (!db.audits) db.audits = []
  db.audits.unshift({
    id: 'AUD-' + (9041 + db.audits.length),
    time: new Date().toISOString().replace('T', ' ').slice(0, 19),
    category,
    action,
    targetType,
    targetId,
    detail,
    risk,
    actor,
    ip: '10.12.0.14',
    payload: { category, action, targetType, targetId, actor, detail },
  })
}
