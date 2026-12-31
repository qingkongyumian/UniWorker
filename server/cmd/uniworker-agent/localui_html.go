package main

// localUIHTML is generated from web/preview/agent_ui.html by web/preview/build.mjs.
// It contains no backticks so it can live in a Go raw string.
const localUIHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>UniWorker 本机 Agent 控制台</title>
<style>
:root{--bg:#ffffff;--rail:#f6f7f9;--line:#e5e7ed;--ink:#202430;--quiet:#687084;--violet:#5661c9;--violet-soft:#eceeff;--ok:#0e785e;--ok-bg:#e0f6ed;--warn:#9c5813;--warn-bg:#fff0d9;--err:#b04135;--err-bg:#ffebe8;--code:#1a2030}
*{box-sizing:border-box}
html,body{margin:0;height:100%;font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;color:var(--ink);background:var(--bg);font-variant-numeric:tabular-nums}
button,input,select,textarea{font:inherit;color:inherit}
code,pre,.mono{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
.app{display:flex;height:100dvh;overflow:hidden}
.rail{width:214px;flex:none;background:var(--rail);border-right:1px solid var(--line);display:flex;flex-direction:column;padding:14px 11px;gap:2px;overflow:auto}
.brand{display:flex;align-items:center;gap:9px;padding:4px 8px 14px;font-weight:700;font-size:15.5px;letter-spacing:-0.3px}
.mark{width:28px;height:28px;border-radius:8px;background:var(--violet);color:#fff;display:grid;place-items:center;font-size:13px;font-weight:700;flex:none}
.brand small{display:block;font-weight:400;font-size:11px;color:var(--quiet);margin-top:-2px}
.rail button{border:0;background:transparent;cursor:pointer;display:flex;align-items:center;gap:9px;padding:8px 10px;border-radius:7px;font-size:13.5px;color:#414858;text-align:left;width:100%}
.rail button:hover{background:#ebedf3}
.rail button.on{background:var(--violet-soft);color:#424eb4;font-weight:600}
.rail button b{margin-left:auto;font-size:11.5px;background:#fff;padding:0 6px;border-radius:5px;color:var(--quiet);font-weight:600}
.rail small.sec{padding:12px 10px 4px;font-size:11.5px;color:var(--quiet)}
.rail .back-link{margin-top:auto;display:flex;align-items:center;gap:6px;padding:8px 10px;border-radius:7px;color:#4655bc;text-decoration:none;font-size:12.5px;border:1px solid #dfe2ea;background:#fff}
.rail .back-link:hover{background:#f2f4ff}
.main{flex:1;min-width:0;display:flex;flex-direction:column;overflow:hidden}
.bar{min-height:56px;border-bottom:1px solid var(--line);padding:0 20px;display:flex;align-items:center;gap:10px;flex-wrap:nowrap}
.bar h1{margin:0;font-size:15.5px;font-weight:650;white-space:nowrap}
.sp{flex:1}
.mobile{display:none;border:1px solid var(--line);background:#fff;border-radius:7px;padding:5px 9px;cursor:pointer}
.pill{display:inline-flex;align-items:center;gap:6px;padding:3px 9px;border-radius:99px;font-size:12px;font-weight:600;white-space:nowrap}
.pill::before{content:"";width:6px;height:6px;border-radius:50%;background:currentColor}
.pill.ok{background:var(--ok-bg);color:var(--ok)}
.pill.warn{background:var(--warn-bg);color:var(--warn)}
.pill.err{background:var(--err-bg);color:var(--err)}
.pill.mute{background:#f1f2f6;color:var(--quiet)}
.btn{border:1px solid #dde0e8;background:#fff;color:var(--ink);border-radius:7px;padding:6px 11px;font-size:13px;cursor:pointer;display:inline-flex;align-items:center;gap:5px;white-space:nowrap}
.btn:hover{background:#f2f3f7}
.btn:disabled{opacity:.45;cursor:default}
.btn.primary{background:var(--violet);border-color:var(--violet);color:#fff;font-weight:600}
.btn.primary:hover{background:#4853bc}
.btn.danger{color:var(--err);border-color:#f2c9c4}
.btn.danger:hover{background:var(--err-bg)}
.view{flex:1;min-height:0;overflow:auto;display:none}
.view.on{display:flex;flex-direction:column}
.pad{padding:20px 24px;max-width:1100px;width:100%;margin:0 auto}
.kpis{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:10px;margin:14px 0}
.kpi{border:1px solid var(--line);border-radius:10px;padding:13px 15px;background:#fafbfe}
.kpi span{display:block;font-size:12px;color:var(--quiet);margin-bottom:4px}
.kpi strong{font-size:21px;font-weight:700}
.card{border:1px solid var(--line);border-radius:10px;background:#fff;padding:15px 17px;margin-bottom:12px}
.card h2{margin:0 0 8px;font-size:14.5px;display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}
.sub{color:var(--quiet);font-size:12.5px}
.row{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.between{justify-content:space-between}
.tools{padding:11px 16px;border-bottom:1px solid var(--line);display:flex;align-items:center;gap:8px;flex-wrap:wrap;background:#fff}
.search{flex:1;min-width:160px;max-width:440px;display:flex;align-items:center;gap:6px;border:1px solid #dfe2ea;border-radius:8px;padding:0 10px;height:34px;background:#fff}
.search input{border:0;outline:0;flex:1;min-width:0;background:transparent;font-size:13px}
.seg{display:flex;gap:3px;background:#f0f1f5;padding:3px;border-radius:8px;flex-wrap:wrap}
.seg button{border:0;background:transparent;padding:4px 9px;border-radius:6px;font-size:12px;cursor:pointer;color:#555c6e}
.seg button.on{background:#fff;color:var(--ink);font-weight:600;box-shadow:0 1px 2px rgba(20,25,45,.1)}
.split{flex:1;min-height:0;display:grid;grid-template-columns:340px minmax(0,1fr)}
.list-col{border-right:1px solid var(--line);display:flex;flex-direction:column;min-height:0;overflow:hidden}
.list-body{flex:1;overflow:auto;padding:8px}
.item{width:100%;display:block;text-align:left;border:0;background:transparent;padding:10px 11px;border-radius:8px;cursor:pointer;margin-bottom:3px}
.item:hover{background:#f5f6fa}
.item.on{background:#eff1ff;box-shadow:inset 0 0 0 1px #dce1fc}
.item strong{display:block;font-size:13.5px;margin:2px 0}
.detail-col{overflow:auto;padding:20px 24px;min-width:0}
.pager{border-top:1px solid var(--line);padding:7px 14px;display:flex;align-items:center;gap:6px;font-size:12px;color:var(--quiet);background:#fff}
.pager span.cnt{margin-right:auto}
.switch-row{display:flex;align-items:center;justify-content:space-between;padding:9px 0;border-bottom:1px solid var(--line);gap:10px}
.switch-row:last-child{border-bottom:0}
.chips{display:flex;flex-wrap:wrap;gap:6px;margin-top:8px}
.chip{font:12px ui-monospace,Menlo,Consolas,monospace;padding:3px 8px;border-radius:6px;background:#f3f4f8;border:1px solid #e1e4ee;color:#3d4456}
.chip.ro{background:var(--ok-bg);border-color:#bcead8;color:var(--ok)}
.chip.rw{background:var(--warn-bg);border-color:#f2d8ae;color:var(--warn)}
.tbl-wrap{overflow:auto;border:1px solid var(--line);border-radius:10px;background:#fff}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{padding:10px 12px;border-bottom:1px solid var(--line);text-align:left;vertical-align:middle}
th{font-size:12px;color:var(--quiet);background:#f8f9fc;font-weight:600}
tr:last-child td{border-bottom:0}
.code-box{background:var(--code);color:#e5e9f3;padding:12px 14px;border-radius:8px;font:12px/1.65 ui-monospace,Menlo,Consolas,monospace;white-space:pre-wrap;word-break:break-all;margin:8px 0}
.log-box{flex:1;overflow:auto;background:var(--code);color:#dfe5f2;padding:12px 16px;font:12px/1.65 ui-monospace,Menlo,Consolas,monospace;white-space:pre-wrap;word-break:break-all}
.log-line.WARN{color:#fbbf24}
.log-line.ERROR{color:#f87171}
.log-line.CALL{color:#93c5fd}
.banner{background:#eef1ff;color:#39439a;padding:8px 20px;font-size:12.5px;border-bottom:1px solid #dae0fb;display:none}
.banner.on{display:flex;align-items:center;justify-content:space-between;gap:8px}
.kv{display:grid;grid-template-columns:120px minmax(0,1fr);gap:7px 12px;font-size:13px}
.kv div:nth-child(odd){color:var(--quiet)}
.toast{position:fixed;bottom:22px;left:50%;transform:translateX(-50%);background:#22283a;color:#fff;padding:8px 16px;border-radius:8px;font-size:13px;display:none;z-index:90}
.toast.on{display:block}
dialog{border:0;border-radius:14px;padding:20px 22px;width:min(540px,94vw);box-shadow:0 22px 60px rgba(20,28,58,.28);color:var(--ink)}
dialog::backdrop{background:rgba(18,25,48,.36)}
dialog label{display:grid;gap:4px;margin:10px 0;font-size:13px}
dialog input:not([type=checkbox]),dialog select{border:1px solid #dfe2ea;border-radius:7px;padding:6px 10px;font-size:13px;min-height:34px}
.fields{display:grid;grid-template-columns:1fr 1fr;gap:10px}
.shade{display:none;position:fixed;inset:0;background:rgba(18,25,48,.32);z-index:40}
@media(max-width:860px){
  .rail{position:fixed;inset:0 auto 0 0;z-index:50;display:none}
  .menu .rail{display:flex}
  .menu .shade{display:block}
  .mobile{display:inline-flex}
  .kpis{grid-template-columns:repeat(2,minmax(0,1fr))}
  .split{grid-template-columns:1fr;grid-template-rows:46% 54%}
  .list-col{border-right:0;border-bottom:1px solid var(--line)}
  .pad{padding:14px}
  .fields{grid-template-columns:1fr}
}
</style>
</head>
<body>
<div class="app" id="app">
  <div class="shade" onclick="toggleMenu(false)"></div>
  <aside class="rail">
    <div class="brand">
      <div class="mark">U</div>
      <div>UniWorker Agent<small id="subHost">本机守护进程控制台</small></div>
    </div>
    <button class="on" data-v="overview" onclick="go('overview')">概览与网关</button>
    <button data-v="mcps" onclick="go('mcps')">已纳管 MCP <b id="navMcpCnt">0</b></button>
    <button data-v="discovered" onclick="go('discovered')">自动发现导入 <b id="navDiscCnt">0</b></button>
    <button data-v="agents" onclick="go('agents')">本机 Agent 与 CLI <b id="navAgCnt">0</b></button>
    <small class="sec">运维与配置</small>
    <button data-v="logs" onclick="go('logs')">运行日志</button>
    <button data-v="device" onclick="go('device')">设备与热加载</button>
    <a class="back-link" href="./preview.html">← 返回协作工作台</a>
  </aside>

  <main class="main">
    <header class="bar">
      <button class="mobile" onclick="toggleMenu(true)">菜单</button>
      <h1 id="pageTitle">概览与网关</h1>
      <span class="pill ok" id="connPill">连接中</span>
      <span class="sp"></span>
      <button class="btn" onclick="openAddModal()">+ 添加 MCP</button>
      <button class="btn primary" onclick="probeAll()">立即探活</button>
    </header>
    <div class="banner" id="demoBanner">
      <span>当前为独立交互演示模式（未连接本地 127.0.0.1 守护进程）。所有搜索、筛选、批量导入、策略开关与日志过滤均可直接体验。</span>
      <span class="mono" style="font-size:11.5px">uniworker-agent ui</span>
    </div>

    <section class="view on" id="v-overview">
      <div class="pad">
        <div class="kpis">
          <div class="kpi"><span>已纳管 MCP 在线</span><strong id="kOnline">0 / 0</strong></div>
          <div class="kpi"><span>累计工具调用</span><strong id="kCalls">0</strong></div>
          <div class="kpi"><span>SQL 只读拦截</span><strong id="kBlocked">0</strong></div>
          <div class="kpi"><span>PII 敏感脱敏</span><strong id="kRedacted">0</strong></div>
        </div>
        <div class="card">
          <h2>本机零信任聚合网关 <span class="pill ok">Streamable HTTP · Bearer 鉴权</span></h2>
          <p class="sub" style="margin:0 0 8px">所有已启用 MCP 均通过本地回环地址暴露标准接口，可被本机 Claude Code / Codex / Cursor 等工具安全复用，且强制经过 SQL 只读与 PII 脱敏策略链。</p>
          <div class="code-box" id="gwEndpoint">http://127.0.0.1:19876/mcp</div>
          <div class="row">
            <button class="btn" onclick="copyText(document.getElementById('gwEndpoint').textContent,'网关地址')">复制网关地址</button>
            <button class="btn" onclick="copyText(location.origin+'/.well-known/agent-card.json','Agent Card 地址')">复制 A2A Agent Card</button>
            <button class="btn" onclick="copyText(location.origin+'/.well-known/mcp/server.json','Registry Metadata 地址')">复制 MCP server.json</button>
          </div>
        </div>
        <div class="card">
          <h2>快速入口</h2>
          <div class="row">
            <button class="btn primary" onclick="go('mcps')">管理已纳管 MCP</button>
            <button class="btn" onclick="go('discovered')">查看自动发现待导入</button>
            <button class="btn" onclick="go('agents')">查看本机 Agent 与 CLI</button>
            <button class="btn" onclick="go('logs')">检索运行日志</button>
          </div>
        </div>
      </div>
    </section>

    <section class="view" id="v-mcps">
      <div class="tools">
        <div class="search"><input id="mcpQ" type="search" placeholder="搜索 MCP 名称、工具名或传输命令…" oninput="renderMcps(0)"></div>
        <div class="seg" id="mcpStatusSeg">
          <button class="on" data-s="all" onclick="setMcpStatus('all',this)">全部</button>
          <button data-s="online" onclick="setMcpStatus('online',this)">在线</button>
          <button data-s="error" onclick="setMcpStatus('error',this)">异常</button>
          <button data-s="disabled" onclick="setMcpStatus('disabled',this)">已停用</button>
        </div>
        <select id="mcpTrans" onchange="renderMcps(0)" class="btn" style="padding:5px 8px">
          <option value="all">全部传输</option>
          <option value="stdio">stdio</option>
          <option value="streamable_http">Streamable HTTP</option>
        </select>
      </div>
      <div class="split">
        <div class="list-col">
          <div class="list-body" id="mcpList"></div>
          <div class="pager"><span class="cnt" id="mcpCnt">共 0 条</span><button class="btn" onclick="pageMcp(-1)">上一页</button><span id="mcpPg">1/1</span><button class="btn" onclick="pageMcp(1)">下一页</button></div>
        </div>
        <div class="detail-col" id="mcpDetail"></div>
      </div>
    </section>

    <section class="view" id="v-discovered">
      <div class="tools">
        <div class="search"><input id="discQ" type="search" placeholder="搜索发现的 MCP 名称或来源客户端…" oninput="renderDisc(0)"></div>
        <div class="seg" id="discSrcSeg"></div>
        <span class="sp"></span>
        <button class="btn primary" id="batchImpBtn" onclick="batchImport()" disabled>批量导入已选 (0)</button>
      </div>
      <div class="pad" style="max-width:none;padding-top:14px">
        <div class="tbl-wrap">
          <table>
            <thead><tr><th style="width:42px"><input type="checkbox" id="discAll" onchange="toggleDiscAll(this.checked)"></th><th>MCP 服务</th><th>来源客户端</th><th>传输方式</th><th>默认安全保护</th><th style="text-align:right">操作</th></tr></thead>
            <tbody id="discBody"></tbody>
          </table>
        </div>
        <div class="pager" style="margin-top:10px;border:1px solid var(--line);border-radius:8px"><span class="cnt" id="discCnt">共 0 条</span><button class="btn" onclick="pageDisc(-1)">上一页</button><span id="discPg">1/1</span><button class="btn" onclick="pageDisc(1)">下一页</button></div>
      </div>
    </section>

    <section class="view" id="v-agents">
      <div class="tools">
        <div class="search"><input id="agQ" type="search" placeholder="搜索 Agent 名称、CLI 命令…" oninput="renderAgents()"></div>
        <div class="seg" id="agTypeSeg">
          <button class="on" data-t="all" onclick="setAgType('all',this)">全部</button>
          <button data-t="cli" onclick="setAgType('cli',this)">CLI Agent</button>
          <button data-t="ide" onclick="setAgType('ide',this)">IDE 运行时</button>
          <button data-t="tool" onclick="setAgType('tool',this)">基础工具</button>
        </div>
      </div>
      <div class="pad" style="max-width:none;padding-top:14px">
        <div class="tbl-wrap">
          <table>
            <thead><tr><th>名称</th><th>可执行命令</th><th>类型</th><th>平台调度状态</th><th>说明</th></tr></thead>
            <tbody id="agBody"></tbody>
          </table>
        </div>
      </div>
    </section>

    <section class="view" id="v-logs">
      <div class="tools">
        <div class="search"><input id="logQ" type="search" placeholder="实时检索日志内容、MCP 名称或错误码…" oninput="renderLogs()"></div>
        <div class="seg" id="logCatSeg">
          <button class="on" data-c="all" onclick="setLogCat('all',this)">全部</button>
          <button data-c="net" onclick="setLogCat('net',this)">隧道连接</button>
          <button data-c="call" onclick="setLogCat('call',this)">平台调用</button>
          <button data-c="err" onclick="setLogCat('err',this)">异常拦截</button>
        </div>
        <button class="btn" onclick="copyLogs()">复制日志</button>
        <button class="btn" onclick="downloadLogs()">导出</button>
      </div>
      <div class="log-box" id="logBox"></div>
    </section>

    <section class="view" id="v-device">
      <div class="pad">
        <div class="card">
          <h2>本机守护进程信息</h2>
          <div class="kv">
            <div>设备 Runner ID</div><div class="mono" id="dRid">-</div>
            <div>系统 / 版本</div><div id="dSys">-</div>
            <div>配置文件路径</div><div class="mono" id="dCfg">-</div>
            <div>热加载目录</div><div class="mono" id="dDrop">-</div>
            <div>已发现基础工具</div><div id="dClis">-</div>
          </div>
        </div>
        <div class="card">
          <h2>mcp.d 零重启热加载模板 <button class="btn" onclick="copyText(document.getElementById('tplBox').textContent,'JSON 模板')">复制模板</button></h2>
          <p class="sub" style="margin:0 0 8px">将以下 JSON 文件放入 <code>~/.uniworker/mcp.d/</code> 目录，守护进程将在 2 秒内自动热加载并上报平台，无需重启。</p>
          <div class="code-box" id="tplBox">{
  "mcpServers": {
    "my-readonly-db": {
      "command": "dbx-mcp",
      "args": ["--read-only"],
      "env": { "DB_ALIAS": "prod_ro" }
    }
  }
}</div>
        </div>
      </div>
    </section>
  </main>
</div>

<dialog id="addDlg">
  <h2 style="margin:0 0 10px;font-size:17px">手动添加自定义 MCP</h2>
  <div class="fields">
    <label>服务名称<input id="fn" placeholder="如：erp-query"></label>
    <label>传输方式<select id="ft" onchange="toggleDlgArgs()"><option value="stdio">本地命令 stdio</option><option value="streamable_http">Streamable HTTP</option></select></label>
  </div>
  <label>启动命令或 HTTP 地址<input id="fc" placeholder="dbx-mcp 或 http://127.0.0.1:4000/mcp"></label>
  <label id="faWrap">命令参数（空格分隔）<input id="fa" placeholder="--read-only --limit 1000"></label>
  <div class="row" style="margin:10px 0">
    <label style="display:flex;align-items:center;gap:5px;margin:0"><input type="checkbox" id="f_ro" checked> SQL 只读</label>
    <label style="display:flex;align-items:center;gap:5px;margin:0"><input type="checkbox" id="f_pii" checked> 敏感脱敏</label>
    <label style="display:flex;align-items:center;gap:5px;margin:0"><input type="checkbox" id="f_hitl"> 人工审批</label>
  </div>
  <div class="row" style="justify-content:flex-end;margin-top:14px">
    <button class="btn" onclick="document.getElementById('addDlg').close()">取消</button>
    <button class="btn primary" onclick="submitCustomMcp()">添加并启用</button>
  </div>
</dialog>

<div class="toast" id="toast"></div>

<script>
const ticket = new URLSearchParams(location.hash.slice(1)).get('ticket') || new URLSearchParams(location.search).get('ticket') || sessionStorage.uwAgentTicket || '';
if (ticket) { sessionStorage.uwAgentTicket = ticket; history.replaceState(null, '', '/ui'); }

let liveMode = false;
let state = { name:'', runnerId:'', system:'', version:'', configPath:'', dropInDir:'', connected:true, stats:{calls:0,blocked:0,redacted:0}, mcps:[], discovered:[], agents:[], clis:[], logs:[] };
let mcpStatus = 'all', mcpPage = 0, selectedMcp = '', toolQ = '';
let discSrc = 'all', discPage = 0, discSelected = new Set();
let agType = 'all', logCat = 'all';

const titles = { overview:'概览与网关', mcps:'已纳管 MCP', discovered:'自动发现导入', agents:'本机 Agent 与 CLI', logs:'运行日志', device:'设备与热加载' };

function demoData() {
  const sampleTools = (prefix, rw) => [
    { name: prefix+'_search', readOnly: true, description: '只读检索' },
    { name: prefix+'_get_detail', readOnly: true, description: '读取详情' },
    { name: prefix+'_list_items', readOnly: true, description: '分页列表' },
    ...(rw ? [{ name: prefix+'_update', readOnly: false, description: '写入修改（需审批）' }, { name: prefix+'_delete', readOnly: false, description: '删除（高危）' }] : [])
  ];
  const mcps = [
    ['postgresql-ro','stdio','online',true,'on_demand','dbx-mcp --ro',sampleTools('db',false),true,true,false],
    ['filesystem-work','stdio','online',true,'persistent','fs-mcp --root /data/work',sampleTools('fs',true),false,true,true],
    ['github-corp','stdio','online',true,'on_demand','github-mcp-server',sampleTools('gh',true),false,true,true],
    ['kubernetes-staging','stdio','online',true,'on_demand','k8s-mcp --ctx staging',sampleTools('k8s',true),false,true,true],
    ['playwright-e2e','stdio','online',true,'on_demand','playwright-mcp --headless',sampleTools('browser',true),false,false,false],
    ['grafana-metrics','streamable_http','online',true,'on_demand','https://mcp.xinghe.internal/grafana',sampleTools('grafana',false),false,true,false],
    ['notion-wiki','streamable_http','online',true,'on_demand','https://mcp.xinghe.internal/notion',sampleTools('notion',true),false,true,true],
    ['linear-issues','streamable_http','online',true,'on_demand','https://mcp.xinghe.internal/linear',sampleTools('linear',true),false,true,false],
    ['feishu-docs','streamable_http','online',true,'on_demand','https://mcp.xinghe.internal/feishu',sampleTools('feishu',true),false,true,true],
    ['jenkins-ci','streamable_http','error',true,'on_demand','https://mcp.xinghe.internal/jenkins',sampleTools('ci',true),false,true,true],
    ['archive-vault','stdio','disabled',false,'on_demand','archive-mcp',sampleTools('archive',false),false,true,true],
    ['mysql-analytics','stdio','online',true,'on_demand','dbx-mcp --alias bi',sampleTools('mysql',false),true,true,false],
    ['redis-inspect','stdio','online',true,'on_demand','redis-ro-mcp',sampleTools('redis',false),true,true,false],
    ['s3-reports','streamable_http','online',true,'on_demand','https://mcp.xinghe.internal/s3',sampleTools('s3',false),false,true,false],
    ['jira-legacy','streamable_http','disabled',false,'on_demand','http://10.12.9.8:3200/mcp',sampleTools('jira',true),false,true,true],
    ['sentry-errors','streamable_http','online',true,'on_demand','https://mcp.xinghe.internal/sentry',sampleTools('sentry',false),false,true,false],
  ].map(([name,tr,health,en,lc,exec,tools,ro,pii,hitl]) => ({
    mcpName:name, transport:tr, healthStatus:health, enabled:en, lifecycle:lc, exec:exec, tools:tools,
    lastError: health==='error' ? 'dial tcp 10.12.9.40:443: i/o timeout' : '',
    policy:{ readOnlySql:ro, redactPii:pii, requireHitl:hitl }
  }));

  const srcs = ['Claude Code','Cursor','Codex','VS Code','Antigravity','Qoder','dbx'];
  const discovered = [
    ['erp-readonly','dbx','stdio','dbx-mcp --erp'],
    ['code-search','Claude Code','stdio','ripgrep-mcp'],
    ['figma-spec','Cursor','streamable_http','https://mcp.figma.com'],
    ['slack-bridge','Codex','stdio','slack-mcp'],
    ['bigquery-bi','VS Code','stdio','bq-ro-mcp'],
    ['docker-local','Antigravity','stdio','docker-mcp'],
    ['qoder-release','Qoder','stdio','qoder-release-mcp'],
    ['sqlite-cache','Claude Code','stdio','sqlite-mcp'],
    ['gitlab-mr','Cursor','streamable_http','https://git.xinghe.internal/mcp'],
    ['prometheus-ro','Codex','streamable_http','http://10.12.1.8:9090/mcp'],
    ['confluence-kb','VS Code','streamable_http','https://wiki.xinghe.internal/mcp'],
    ['memory-graph','Antigravity','stdio','memory-mcp'],
    ['qoder-schema','Qoder','stdio','schema-mcp'],
    ['duckdb-local','dbx','stdio','duckdb-mcp'],
  ].map(([name,source,transport,exec]) => ({ name, source, transport, exec, policy:{ readOnlySql:name.includes('db')||name.includes('ro')||name.includes('query'), redactPii:true, requireHitl:false } }));

  const agents = [
    { id:'claude', label:'Claude Code', kind:'cli', binary:'claude' },
    { id:'codex', label:'OpenAI Codex CLI', kind:'cli', binary:'codex' },
    { id:'gemini', label:'Gemini CLI', kind:'cli', binary:'gemini' },
    { id:'cursor-agent', label:'Cursor Agent CLI', kind:'cli', binary:'cursor-agent' },
    { id:'agy', label:'Antigravity CLI', kind:'cli', binary:'agy' },
    { id:'qodercli', label:'Qoder CLI', kind:'cli', binary:'qodercli' },
    { id:'aider', label:'Aider CLI', kind:'cli', binary:'aider' },
    { id:'cursor', label:'Cursor IDE', kind:'ide', binary:'cursor' },
    { id:'qoder', label:'Qoder IDE', kind:'ide', binary:'qoder' },
  ];
  const clis = ['git','python3','go','node','docker','dbx'];

  const logs = [];
  for (let i = 0; i < 42; i++) {
    const m = mcps[i % mcps.length].mcpName;
    if (i % 7 === 0) logs.push('2026-12-31 13:1'+ (i%9) +':02 level=ERROR msg="platform call failed" mcp='+m+' err="ETIMEDOUT after 30000ms"');
    else if (i % 5 === 0) logs.push('2026-12-31 13:1'+ (i%9) +':11 level=WARN msg="sql_readonly_ast blocked DROP statement" mcp=postgresql-ro');
    else if (i % 3 === 0) logs.push('2026-12-31 13:1'+ (i%9) +':28 level=INFO msg="platform call ok" mcp='+m+' tool=search latency=142ms redacted=2');
    else logs.push('2026-12-31 13:1'+ (i%9) +':45 level=INFO msg="tunnel heartbeat e2ee verified" runner=PC-01 slot=1/4');
  }

  return {
    name:'数据工作站 (PC-01)', runnerId:'run_hz01_pc01_88a2', system:'linux/amd64', version:'v1.4.2-zt',
    configPath:'~/.uniworker/agent.yaml', dropInDir:'~/.uniworker/mcp.d', connected:true,
    stats:{ calls:1284, blocked:19, redacted:342 }, mcps, discovered, agents, clis, logs
  };
}

function toast(msg) {
  const el = document.getElementById('toast');
  el.textContent = msg; el.classList.add('on');
  clearTimeout(window._tt); window._tt = setTimeout(() => el.classList.remove('on'), 2400);
}

function copyText(txt, label) {
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(txt).then(() => toast('已复制' + (label||'')), () => toast('复制失败'));
  } else toast('已准备复制：' + txt.slice(0,24));
}

function toggleMenu(show) { document.getElementById('app').classList.toggle('menu', show); }

function go(v) {
  document.querySelectorAll('.rail button[data-v]').forEach(b => b.classList.toggle('on', b.dataset.v === v));
  document.querySelectorAll('.view').forEach(s => s.classList.toggle('on', s.id === 'v-' + v));
  document.getElementById('pageTitle').textContent = titles[v] || v;
  toggleMenu(false);
}

async function api(path, opt) {
  const headers = Object.assign({}, (opt && opt.headers) || {}, { Authorization: 'Bearer ' + ticket });
  const r = await fetch(path, Object.assign({}, opt, { headers }));
  if (!r.ok) throw new Error('HTTP ' + r.status);
  return r.json();
}

async function boot() {
  if (ticket) {
    try {
      const d = await api('/api/status');
      const l = await api('/api/logs?n=200');
      liveMode = true;
      state = Object.assign({}, d, { logs: l.lines || [], dropInDir: d.dropInDir || '~/.uniworker/mcp.d', configPath: d.configPath || '~/.uniworker/agent.yaml' });
    } catch (e) {
      liveMode = false;
      state = demoData();
    }
  } else {
    liveMode = false;
    state = demoData();
  }
  if (!liveMode) document.getElementById('demoBanner').classList.add('on');
  renderAll();
}

function renderAll() {
  const mcps = state.mcps || [];
  const onlineCnt = mcps.filter(m => m.healthStatus === 'online').length;
  document.getElementById('subHost').textContent = state.name || '本机守护进程';
  document.getElementById('kOnline').textContent = onlineCnt + ' / ' + mcps.length;
  document.getElementById('kCalls').textContent = (state.stats && state.stats.calls) || 0;
  document.getElementById('kBlocked').textContent = (state.stats && state.stats.blocked) || 0;
  document.getElementById('kRedacted').textContent = (state.stats && state.stats.redacted) || 0;
  document.getElementById('navMcpCnt').textContent = mcps.length;
  const importedNames = new Set(mcps.map(m => m.mcpName));
  const discRem = (state.discovered || []).filter(x => !importedNames.has(x.name));
  document.getElementById('navDiscCnt').textContent = discRem.length;
  document.getElementById('navAgCnt').textContent = (state.agents || []).length + (state.clis || []).length;

  const pill = document.getElementById('connPill');
  if (!liveMode) { pill.className = 'pill warn'; pill.textContent = '演示模式'; }
  else if (state.connected) { pill.className = 'pill ok'; pill.textContent = 'E2EE 已连接平台'; }
  else { pill.className = 'pill err'; pill.textContent = '离线重连中'; }

  document.getElementById('dRid').textContent = state.runnerId || '-';
  document.getElementById('dSys').textContent = (state.system || '-') + ' · ' + (state.version || '-');
  document.getElementById('dCfg').textContent = state.configPath || '-';
  document.getElementById('dDrop').textContent = state.dropInDir || '-';
  document.getElementById('dClis').textContent = (state.clis || []).join('、') || '无';

  renderDiscSources(discRem);
  renderMcps(mcpPage);
  renderDisc(discPage);
  renderAgents();
  renderLogs();
}

function setMcpStatus(s, btn) {
  mcpStatus = s;
  document.querySelectorAll('#mcpStatusSeg button').forEach(b => b.classList.toggle('on', b === btn));
  renderMcps(0);
}

function filteredMcps() {
  const q = document.getElementById('mcpQ').value.trim().toLowerCase();
  const tr = document.getElementById('mcpTrans').value;
  return (state.mcps || []).filter(m => {
    if (mcpStatus !== 'all') {
      if (mcpStatus === 'disabled' && m.enabled) return false;
      if (mcpStatus !== 'disabled' && m.healthStatus !== mcpStatus) return false;
    }
    if (tr !== 'all' && m.transport !== tr) return false;
    if (q) {
      const hay = (m.mcpName + ' ' + (m.exec||'') + ' ' + (m.tools||[]).map(t => t.name).join(' ')).toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
}

function pageMcp(delta) { mcpPage = Math.max(0, mcpPage + delta); renderMcps(mcpPage); }

function badgeCls(h, en) {
  if (!en) return ['已停用','mute'];
  if (h === 'online') return ['在线','ok'];
  if (h === 'error') return ['异常','err'];
  return ['未探测','warn'];
}

function renderMcps(pg) {
  const list = filteredMcps();
  const size = 8;
  const max = Math.max(1, Math.ceil(list.length / size));
  mcpPage = Math.min(Math.max(0, pg), max - 1);
  const rows = list.slice(mcpPage * size, mcpPage * size + size);
  document.getElementById('mcpCnt').textContent = '共 ' + list.length + ' 条';
  document.getElementById('mcpPg').textContent = (mcpPage + 1) + '/' + max;

  if (!selectedMcp || !list.some(m => m.mcpName === selectedMcp)) selectedMcp = rows[0] ? rows[0].mcpName : '';

  const box = document.getElementById('mcpList');
  box.replaceChildren();
  if (!rows.length) { box.innerHTML = '<div class="sub" style="padding:28px;text-align:center">没有匹配的 MCP 服务</div>'; }
  rows.forEach(m => {
    const b = document.createElement('button');
    b.className = 'item' + (m.mcpName === selectedMcp ? ' on' : '');
    const st = badgeCls(m.healthStatus, m.enabled);
    b.innerHTML = '<div class="row between"><strong>' + esc(m.mcpName) + '</strong><span class="pill ' + st[1] + '">' + st[0] + '</span></div><div class="sub">' + esc(m.transport) + ' · ' + (m.tools||[]).length + ' 个工具</div>';
    b.onclick = () => { selectedMcp = m.mcpName; toolQ = ''; renderMcps(mcpPage); };
    box.appendChild(b);
  });
  renderMcpDetail(list.find(m => m.mcpName === selectedMcp));
}

function renderMcpDetail(m) {
  const col = document.getElementById('mcpDetail');
  if (!m) { col.innerHTML = '<div class="sub" style="padding:48px;text-align:center">请从左侧选择一个 MCP 服务</div>'; return; }
  const st = badgeCls(m.healthStatus, m.enabled);
  const pol = m.policy || {};
  const tools = (m.tools || []).filter(t => !toolQ || t.name.toLowerCase().includes(toolQ.toLowerCase()));
  col.innerHTML =
    '<div class="row between" style="margin-bottom:10px">' +
      '<div><div class="row"><h2 style="margin:0;font-size:20px">' + esc(m.mcpName) + '</h2><span class="pill ' + st[1] + '">' + st[0] + '</span></div>' +
      '<div class="sub">' + esc(m.transport) + ' · ' + esc(m.lifecycle || 'on_demand') + ' · ' + esc(m.exec || '') + '</div></div>' +
      '<div class="row"><button class="btn" onclick="toggleMcp(\'' + escAttr(m.mcpName) + '\',' + (!m.enabled) + ')">' + (m.enabled ? '停用' : '启用') + '</button>' +
      '<button class="btn danger" onclick="deleteMcp(\'' + escAttr(m.mcpName) + '\')">删除</button></div>' +
    '</div>' +
    (m.lastError ? '<div class="card" style="background:var(--err-bg);border-color:#f2c9c4;color:var(--err)"><b>最近探测错误：</b>' + esc(m.lastError) + '</div>' : '') +
    '<div class="card"><h2>本地安全策略（零信任拦截）</h2>' +
      policyRow(m.mcpName, 'readOnlySql', 'SQL 只读 AST 拦截', '禁止 DROP / DELETE / UPDATE 等写操作', !!pol.readOnlySql) +
      policyRow(m.mcpName, 'redactPii', 'PII 敏感信息脱敏', '自动遮罩手机号、身份证、密钥与连接串密码', !!pol.redactPii) +
      policyRow(m.mcpName, 'requireHitl', '调用前需人工审批', '高风险写入工具必须经审批人点击放行', !!pol.requireHitl) +
    '</div>' +
    '<div class="card"><h2>暴露工具清单 (' + (m.tools||[]).length + ') <div class="search" style="max-width:240px;height:30px"><input id="toolFilter" type="search" placeholder="搜索工具名…" value="' + escAttr(toolQ) + '" oninput="toolQ=this.value;renderMcpDetail(state.mcps.find(x=>x.mcpName===selectedMcp))"></div></h2>' +
      '<div class="chips">' + (tools.length ? tools.map(t => '<span class="chip ' + (t.readOnly ? 'ro' : 'rw') + '" title="' + escAttr(t.description||'') + '">' + esc(t.name) + (t.readOnly ? ' · 只读' : ' · 写/审批') + '</span>').join('') : '<span class="sub">无匹配工具</span>') + '</div>' +
    '</div>';
}

function policyRow(name, key, title, desc, on) {
  return '<div class="switch-row"><div><b>' + title + '</b><div class="sub">' + desc + '</div></div>' +
    '<button class="btn ' + (on ? 'primary' : '') + '" onclick="setPolicy(\'' + escAttr(name) + '\',\'' + key + '\',' + (!on) + ')">' + (on ? '已开启' : '未开启') + '</button></div>';
}

async function setPolicy(name, key, val) {
  const m = state.mcps.find(x => x.mcpName === name);
  if (!m) return;
  m.policy = m.policy || {};
  m.policy[key] = val;
  if (liveMode) {
    try { await api('/api/mcp/upsert', { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(Object.assign({ name:m.mcpName, enabled:m.enabled, transport:m.transport, lifecycle:m.lifecycle, policy:m.policy })) }); } catch (e) {}
  }
  toast('已更新「' + name + '」策略');
  renderMcpDetail(m);
}

async function toggleMcp(name, en) {
  const m = state.mcps.find(x => x.mcpName === name);
  if (!m) return;
  m.enabled = en; m.healthStatus = en ? 'online' : 'disabled';
  if (liveMode) { try { await api('/api/mcp/toggle', { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({ name, enabled: en }) }); } catch (e) {} }
  toast((en ? '已启用 ' : '已停用 ') + name);
  renderAll();
}

async function deleteMcp(name) {
  if (!confirm('确认从已纳管列表移除 ' + name + '？（不会删除本机原配置）')) return;
  state.mcps = state.mcps.filter(x => x.mcpName !== name);
  if (liveMode) { try { await api('/api/mcp/' + encodeURIComponent(name), { method:'DELETE' }); } catch (e) {} }
  selectedMcp = '';
  toast('已移除 ' + name);
  renderAll();
}

function renderDiscSources(disc) {
  const seg = document.getElementById('discSrcSeg');
  const srcs = ['all'].concat(Array.from(new Set(disc.map(x => x.source))));
  if (!srcs.includes(discSrc)) discSrc = 'all';
  seg.innerHTML = srcs.map(s => '<button class="' + (discSrc === s ? 'on' : '') + '" onclick="discSrc=\'' + escAttr(s) + '\';renderDisc(0);renderDiscSources(currentDisc())">' + (s === 'all' ? '全部来源' : esc(s)) + '</button>').join('');
}

function currentDisc() {
  const imported = new Set((state.mcps||[]).map(m => m.mcpName));
  return (state.discovered||[]).filter(x => !imported.has(x.name));
}

function filteredDisc() {
  const q = document.getElementById('discQ').value.trim().toLowerCase();
  return currentDisc().filter(x => {
    if (discSrc !== 'all' && x.source !== discSrc) return false;
    if (q && !(x.name + ' ' + x.source + ' ' + x.transport).toLowerCase().includes(q)) return false;
    return true;
  });
}

function pageDisc(d) { discPage = Math.max(0, discPage + d); renderDisc(discPage); }

function renderDisc(pg) {
  const list = filteredDisc();
  const size = 8;
  const max = Math.max(1, Math.ceil(list.length / size));
  discPage = Math.min(Math.max(0, pg), max - 1);
  const rows = list.slice(discPage * size, discPage * size + size);
  document.getElementById('discCnt').textContent = '共 ' + list.length + ' 条';
  document.getElementById('discPg').textContent = (discPage + 1) + '/' + max;
  const body = document.getElementById('discBody');
  body.innerHTML = rows.length ? rows.map(x =>
    '<tr><td><input type="checkbox" ' + (discSelected.has(x.name) ? 'checked' : '') + ' onchange="toggleOneDisc(\'' + escAttr(x.name) + '\',this.checked)"></td>' +
    '<td><b>' + esc(x.name) + '</b><div class="sub mono">' + esc(x.exec || x.transport) + '</div></td>' +
    '<td><span class="chip">' + esc(x.source) + '</span></td>' +
    '<td class="sub">' + esc(x.transport) + '</td>' +
    '<td>' + (x.policy && x.policy.readOnlySql ? '<span class="pill ok">SQL 只读</span> ' : '') + '<span class="pill mute">PII 脱敏</span></td>' +
    '<td style="text-align:right"><button class="btn primary" onclick="importOne(\'' + escAttr(x.name) + '\')">导入</button></td></tr>'
  ).join('') : '<tr><td colspan="6" style="text-align:center;padding:28px" class="sub">当前没有待导入的 MCP 服务</td></tr>';
  updateBatchBtn();
}

function toggleOneDisc(name, ck) { if (ck) discSelected.add(name); else discSelected.delete(name); updateBatchBtn(); }
function toggleDiscAll(ck) { filteredDisc().forEach(x => { if (ck) discSelected.add(x.name); else discSelected.delete(x.name); }); renderDisc(discPage); }
function updateBatchBtn() {
  const b = document.getElementById('batchImpBtn');
  b.textContent = '批量导入已选 (' + discSelected.size + ')';
  b.disabled = discSelected.size === 0;
}

async function importOne(name) {
  const x = (state.discovered||[]).find(d => d.name === name);
  if (!x) return;
  if (liveMode) { try { await api('/api/mcp/import', { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(x) }); } catch (e) {} }
  state.mcps.unshift({ mcpName:x.name, transport:x.transport, healthStatus:'online', enabled:true, lifecycle:'on_demand', exec:x.exec, tools:[{name:x.name+'_query',readOnly:true},{name:x.name+'_run',readOnly:false}], policy:x.policy || { readOnlySql:false, redactPii:true, requireHitl:false } });
  discSelected.delete(name);
  toast('已导入并启用 ' + name);
  renderAll();
}

async function batchImport() {
  const names = Array.from(discSelected);
  for (const n of names) { await importOne(n); }
  document.getElementById('discAll').checked = false;
  toast('已完成批量导入 ' + names.length + ' 个 MCP');
}

function setAgType(t, btn) {
  agType = t;
  document.querySelectorAll('#agTypeSeg button').forEach(b => b.classList.toggle('on', b === btn));
  renderAgents();
}

function renderAgents() {
  const q = document.getElementById('agQ').value.trim().toLowerCase();
  const rows = [].concat(
    (state.agents||[]).map(a => ({ name:a.label, cmd:a.binary, kind:a.kind, status:a.kind==='cli'?'可远程调度':'本机桌面 IDE', desc:a.kind==='cli'?'已上报至 UniWorker 平台':'检测到本地安装，不直接开放无人值守执行' })),
    (state.clis||[]).map(c => ({ name:c, cmd:c, kind:'tool', status:'环境就绪', desc:'基础开发/数据运行时工具' }))
  ).filter(r => (agType === 'all' || r.kind === agType) && (!q || (r.name + ' ' + r.cmd).toLowerCase().includes(q)));
  document.getElementById('agBody').innerHTML = rows.length ? rows.map(r =>
    '<tr><td><b>' + esc(r.name) + '</b></td><td class="mono">' + esc(r.cmd) + '</td>' +
    '<td><span class="chip ' + (r.kind==='cli'?'ro':'') + '">' + (r.kind==='cli'?'CLI Agent':r.kind==='ide'?'IDE':'基础工具') + '</span></td>' +
    '<td><span class="pill ' + (r.kind==='cli'?'ok':'mute') + '">' + r.status + '</span></td><td class="sub">' + r.desc + '</td></tr>'
  ).join('') : '<tr><td colspan="5" style="text-align:center;padding:28px" class="sub">无匹配结果</td></tr>';
}

function setLogCat(c, btn) {
  logCat = c;
  document.querySelectorAll('#logCatSeg button').forEach(b => b.classList.toggle('on', b === btn));
  renderLogs();
}

function currentLogs() {
  const q = document.getElementById('logQ').value.trim().toLowerCase();
  return (state.logs||[]).filter(l => {
    const low = l.toLowerCase();
    if (logCat === 'net' && !/tunnel|heartbeat|e2ee|connect/.test(low)) return false;
    if (logCat === 'call' && !/call|probe|import|mcp/.test(low)) return false;
    if (logCat === 'err' && !/error|warn|blocked|timeout/.test(low)) return false;
    if (q && !low.includes(q)) return false;
    return true;
  });
}

function renderLogs() {
  const box = document.getElementById('logBox');
  const lines = currentLogs();
  box.innerHTML = lines.length ? lines.map(l => {
    const cls = /ERROR/.test(l) ? 'ERROR' : /WARN/.test(l) ? 'WARN' : /call|probe/.test(l) ? 'CALL' : '';
    return '<div class="log-line ' + cls + '">' + esc(l) + '</div>';
  }).join('') : '<div class="sub">无匹配日志</div>';
}

function copyLogs() { copyText(currentLogs().join('\n'), '当前日志'); }
function downloadLogs() {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([currentLogs().join('\n')], { type:'text/plain;charset=utf-8' }));
  a.download = 'uniworker-agent.log'; a.click();
}

async function probeAll() {
  if (liveMode) { try { const r = await api('/api/probe', { method:'POST' }); state.mcps = r.mcps || state.mcps; } catch (e) {} }
  state.logs.unshift('2026-12-31 13:16:00 level=INFO msg="manual probe completed" online=' + state.mcps.filter(m=>m.healthStatus==='online').length + ' total=' + state.mcps.length);
  toast('探活完成：在线 ' + state.mcps.filter(m=>m.healthStatus==='online').length + ' / ' + state.mcps.length);
  renderAll();
}

function openAddModal() { document.getElementById('addDlg').showModal(); }
function toggleDlgArgs() { document.getElementById('faWrap').style.display = document.getElementById('ft').value === 'stdio' ? 'grid' : 'none'; }
async function submitCustomMcp() {
  const name = document.getElementById('fn').value.trim();
  const tr = document.getElementById('ft').value;
  const cmd = document.getElementById('fc').value.trim();
  if (!name || !cmd) { toast('请填写名称和命令/地址'); return; }
  const item = {
    mcpName:name, transport:tr, healthStatus:'online', enabled:true, lifecycle:'on_demand', exec:cmd,
    tools:[{name:name+'_tool',readOnly:document.getElementById('f_ro').checked}],
    policy:{ readOnlySql:document.getElementById('f_ro').checked, redactPii:document.getElementById('f_pii').checked, requireHitl:document.getElementById('f_hitl').checked }
  };
  if (liveMode) { try { await api('/api/mcp/upsert', { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({ name, enabled:true, transport:tr, command:tr==='stdio'?cmd:'', endpoint:tr!=='stdio'?cmd:'', lifecycle:'on_demand', policy:item.policy }) }); } catch (e) {} }
  state.mcps.unshift(item);
  selectedMcp = name;
  document.getElementById('addDlg').close();
  document.getElementById('fn').value = ''; document.getElementById('fc').value = ''; document.getElementById('fa').value = '';
  toast('已添加并启用 ' + name);
  go('mcps');
  renderAll();
}

function esc(s) { return String(s||'').replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;'); }
function escAttr(s) { return esc(s).replace(/'/g,'&#39;'); }

boot();
</script>
</body>
</html>
`
