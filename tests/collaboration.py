"""Isolated browser regression against a local Eino-compatible test fixture."""

import threading, http.server, json, os, subprocess, tempfile, secrets, time, urllib.request, socket
from pathlib import Path
from playwright.sync_api import sync_playwright


class Mock(http.server.BaseHTTPRequestHandler):
    n = 0

    def do_POST(self):
        Mock.n += 1
        d = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        print("inference", Mock.n, "tools", len(d.get("tools", [])), flush=True)
        if Mock.n == 2:
            assert d["model"] == "regression-alt"
            assert "请补充地区" in str(d)
            assert "杭州" in str(d)
        if Mock.n == 9:
            assert "私聊答复一" in str(d)
        msg = [
            '[ASK] {"question":"请补充地区","multiple":false,"options":["杭州","上海"]}',
            "杭州已收到",
            "",
            "重试成功",
            "议题交付物",
            "",
            "周期报告完成",
            "私聊答复一",
            "私聊答复二",
        ][Mock.n - 1]
        data = json.dumps(
            {
                "id": "test",
                "model": "fixture",
                "object": "chat.completion",
                "choices": [
                    {
                        "index": 0,
                        "message": {"role": "assistant", "content": msg},
                        "finish_reason": "stop",
                    }
                ],
            }
        ).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(data)


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Mock)
threading.Thread(target=server.serve_forever, daemon=True).start()

B = str(Path(os.environ["B"]).resolve())
with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    base = f"http://127.0.0.1:{sock.getsockname()[1]}"
pw = secrets.token_hex(24)
with tempfile.TemporaryDirectory(dir=B) as tmp:
    env = dict(
        os.environ,
        UNIWORKER_JWT_SECRET=secrets.token_hex(32),
        UNIWORKER_ADMIN_PASSWORD=pw,
        UNIWORKER_ADDR=base.split("//")[1],
        UNIWORKER_DB_DSN=tmp + "/data.db",
        UNIWORKER_PUBLIC_URL=base,
        UNIWORKER_LLM_API_KEY="fixture",
        UNIWORKER_LLM_BASE_URL=f"http://127.0.0.1:{server.server_port}/v1",
        UNIWORKER_LLM_DEFAULT_MODEL="fixture",
        UNIWORKER_SKILLS_DIR=os.getcwd() + "/skills",
        UNIWORKER_AUTH_STRICT="true",
    )
    proc = subprocess.Popen(
        [B + "/uw-check"],
        cwd=tmp,
        env=env,
        stdout=subprocess.DEVNULL,
        stderr=open(B + "/ui-server.log", "w"),
    )
    try:
        with sync_playwright() as w:
            browser = w.chromium.launch(
                executable_path=os.getenv("CHROME_BIN"), args=["--no-proxy-server"]
            )
            page = browser.new_page(viewport={"width": 1440, "height": 900})
            page.set_default_timeout(10000)
            errors = []
            page.on(
                "requestfailed",
                lambda r: (
                    print(
                        "failure", r.method, r.url.split("?")[0], r.failure, flush=True
                    )
                    if r.failure != "net::ERR_ABORTED"
                    else None
                ),
            )
            page.on(
                "response",
                lambda r: (
                    print("HTTP", r.status, r.url.split("?")[0], flush=True)
                    if r.status >= 400
                    else None
                ),
            )
            page.on("pageerror", lambda e: errors.append(str(e)[:120]))
            page.on(
                "console",
                lambda m: errors.append(m.text[:110]) if m.type == "error" else None,
            )
            for _ in range(60):
                try:
                    with urllib.request.urlopen(
                        base + "/healthz", timeout=1
                    ) as response:
                        if response.status == 200:
                            break
                except OSError:
                    time.sleep(0.1)
            page.goto(base)
            page.fill("[name=user]", "admin")
            page.fill("[name=password]", pw)

            def click(s):
                page.get_by_role("button", name=s, exact=True).first.click()

            click("登录")

            def nav(s):
                page.locator("nav button").filter(has_text=s).first.click()

            nav("数字员工")
            click("+ 创建员工")
            page.locator(".dialog input").first.fill("验收岗位")
            page.locator(".dialog textarea").first.fill("测试工作区流程")
            page.locator(".dlg-foot .btn-primary").click()
            page.wait_for_selector(".dialog", state="hidden")
            nav("数字员工")
            click("管理员工")
            page.fill("[name=duty]", "测试工作区流程二")
            click("保存为新版本")
            page.wait_for_selector("summary:has-text('更新岗位与预算')")
            page.once("dialog", lambda d: d.accept("复制岗位"))
            click("复制已保存的岗位")
            page.wait_for_function(
                'document.querySelector(".dialog input[name=name]")?.value==="复制岗位"'
            )
            page.once("dialog", lambda d: d.accept())
            click("归档员工")
            click("恢复员工")
            page.wait_for_function(
                'document.querySelector(".dialog input[name=name]")?.value==="复制岗位"'
            )
            page.once("dialog", lambda d: d.accept())
            click("归档员工")
            page.wait_for_selector("button:has-text('恢复员工')")
            click("关闭")
            nav("资源全景")
            page.locator(".grant").last.wait_for()
            page.locator(".grant").filter(has_text="anomaly-root-cause").locator(
                "input"
            ).last.click()
            page.locator(".grant").filter(has_text="anomaly-root-cause").locator(
                "input:checked"
            ).wait_for()
            page.once("dialog", lambda d: d.accept("regression-alt"))
            click("登记备用模型")
            alt = page.locator(".grant").filter(has_text="regression-alt")
            alt.locator("input").last.click()
            alt.locator("input:checked").wait_for()
            page.screenshot(path=B + "/resources.png")
            nav("收件箱")
            click("+ 委派任务")
            page.locator(".dialog textarea").fill("给我一个分析")
            page.locator("fieldset input:checked").first.wait_for()
            assert page.locator("fieldset input:checked").count() == 1
            click("派发")
            page.wait_for_selector(".thread textarea:visible")
            assert "请补充地区" in page.inner_text(".thread")
            assert not page.locator("details.execution").last.evaluate("el=>el.open")
            nav("收件箱")
            click("查看对话 →")
            click("调整本轮资源")
            page.locator(".thread select").filter(
                has_text="regression-alt"
            ).select_option("regression-alt")
            click("杭州")
            assert page.locator(".thread textarea").input_value() == "杭州"
            click("发送并继续")
            page.wait_for_selector('article:text("杭州已收到")')
            page.locator(".thread textarea").fill("下一步")
            click("发送并继续")
            page.wait_for_selector('button:text("确认并重试")')
            page.on("dialog", lambda d: d.accept())
            click("确认并重试")
            page.wait_for_selector('article:text("重试成功")')
            page.screenshot(path=B + "/thread.png")
            page.locator("summary:has-text('执行详情')").first.click()
            page.locator("summary:has-text('产物历史')").click()
            click("读取上一版")
            page.wait_for_selector("pre:has-text('杭州已收到')")
            click("回到最新版")
            nav("项目与议题")
            click("项目")
            click("＋ 新建项目")
            page.fill('[placeholder="标题"]', "私有验收项目")
            click("保存项目")
            click("创建议题")
            page.fill('[placeholder="标题"]', "验证独立生命周期")
            page.locator(".work-dialog label").filter(has_text="数字员工").locator(
                "select"
            ).select_option(index=1)
            page.locator(".work-dialog input[type=date]").first.fill("2027-01-01")
            page.locator(".work-dialog input[type=date]").last.fill("2027-01-12")
            click("保存议题")
            page.locator(".work-dialog summary:has-text('附件')").click()
            page.locator(".work-dialog input[type=file]").set_input_files(
                {"name": "note.txt", "mimeType": "text/plain", "buffer": b"sample only"}
            )
            click("预览")
            page.wait_for_selector("pre:has-text('sample only')")
            click("删除附件")
            page.wait_for_selector("pre:has-text('sample only')", state="hidden")
            page.locator('.work-dialog textarea[placeholder^="发表讨论"]').fill(
                "讨论内容"
            )
            click("发表评论")
            page.wait_for_selector(".work-comment")
            click("置顶")
            page.wait_for_selector("text=已置顶")
            click("选择资源并执行")
            click("启动本次执行")
            page.wait_for_selector('article:text("议题交付物")')
            nav("项目与议题")
            page.wait_for_selector('.work-open:has-text("运行已完成")')
            assert "进行中" in page.inner_text(".work-open")
            page.locator(".work-open").first.click()
            click("验收完成")
            page.wait_for_selector('.work-dialog p:has-text("已完成")')
            click("关闭")
            view = page.locator(".work-page select").filter(has_text="甘特图")
            view.select_option("甘特图")
            page.wait_for_selector("button.schedule-row")
            view.select_option("表格")
            page.wait_for_selector(".gantt tbody td")
            nav("收件箱")
            page.locator(
                '.uw-row:has-text("验证独立生命周期") button:has-text("归档通知")'
            ).click()
            page.get_by_text("归档", exact=True).first.click()
            page.locator(
                '.uw-row:has-text("验证独立生命周期") button:has-text("恢复提醒")'
            ).click()
            page.keyboard.press("Control+k")
            page.fill('[placeholder^="搜索项目"]', "杭州已收到")
            page.wait_for_selector('p:has-text("杭州已收到")')
            nav("用量分析")
            page.wait_for_selector("tbody tr")
            nav("自动化")
            page.locator("summary:has-text('新建自动化')").click()
            click("周期")
            page.select_option("[name=output]", "report")
            page.fill("[name=title]", "例行检查")
            page.fill("[name=prompt]", "只读检查")
            click("保存并启用")
            page.locator('summary:has-text("例行检查")').click()
            click("立即执行")
            click("重试投递")
            page.locator("summary:has-text('查看报告')").click()
            page.wait_for_selector("pre:has-text('周期报告完成')")
            assert Mock.n == 7
            click("暂停")
            click("恢复")
            page.locator(
                'summary:has-text("例行检查"):not(:has-text("已暂停"))'
            ).wait_for()
            click("删除")
            page.locator('summary:has-text("例行检查")').wait_for(state="hidden")
            page.locator(".settings-nav summary").click()
            nav("用户与角色")
            page.fill("[name=username]", "tester")
            page.fill("[name=displayName]", "测试成员")
            member_pw = secrets.token_hex(12)
            page.fill("[name=password]", member_pw)
            click("创建用户")
            page.wait_for_selector('.grant:has-text("测试成员")')
            nav("企业消息")
            page.fill("[name=name]", "测试绑定")
            page.fill("[name=appOrBotId]", "test")
            click("保存草稿")
            page.wait_for_selector('.uw-row:has-text("测试绑定")')
            page.locator(".uw-row details summary").first.click()
            page.fill("[name=external]", "member-local")
            page.locator("[name=userId]").select_option(label="测试成员")
            click("绑定并允许转入")
            page.wait_for_selector("text=允许内部转入")
            page.wait_for_selector("text=member-local → 测试成员")
            click("解除映射")
            page.wait_for_selector("text=member-local → 测试成员", state="hidden")
            nav("外部资源")
            page.locator("main details summary").first.click()
            page.fill("[name=name]", "support-agent-v1")
            page.locator("select[name=kind]").select_option("agent")
            page.fill("[name=body]", "仅用于本地回归测试")
            click("导入并等待授权")
            page.wait_for_selector('.toast:has-text("已导入")')
            page.locator("select[name=kind]").select_option("agent")
            page.locator("select").filter(has_text="空白").select_option(
                "import:support-agent-v1"
            )
            page.wait_for_function(
                'document.querySelector("textarea[name=body]").value.includes("本地回归")'
            )
            nav("资源全景")
            page.locator("text=import:support-agent-v1").first.wait_for()
            page.locator(".settings-nav summary").click()
            nav("个人安全")
            page.wait_for_selector("text=当前设备", state="attached")
            page.locator("summary:has-text('创建命令行令牌')").click()
            page.fill("[name=label]", "回归客户端")
            page.fill("[name=password]", pw)
            click("生成令牌")
            token = page.locator("textarea[readonly]").input_value()
            headers = {"Authorization": "Bearer " + token}
            assert (
                page.request.get(base + "/api/v1/tasks", headers=headers).status == 200
            )
            assert (
                page.request.post(
                    base + "/api/v1/tasks", headers=headers, data={}
                ).status
                == 403
            )
            assert (
                page.request.get(base + "/api/v1/users", headers=headers).status == 403
            )
            if Path(B + "/uniworkerctl").exists():
                cli = subprocess.run(
                    [B + "/uniworkerctl", "tasks"],
                    env=dict(os.environ, UNIWORKER_TOKEN=token, UNIWORKER_URL=base),
                    capture_output=True,
                    check=True,
                )
                assert len(json.loads(cli.stdout)) == 2
            click("撤销")
            page.locator(".uw-row:has-text('回归客户端')").wait_for(state="hidden")
            assert (
                page.request.get(base + "/api/v1/tasks", headers=headers).status == 401
            )
            nav("员工私聊")
            page.fill('[placeholder="输入私聊消息"]', "保密讨论")
            click("发送私聊")
            page.wait_for_selector("article:has-text('私聊答复一')")
            page.fill('[placeholder="输入私聊消息"]', "补充")
            click("发送私聊")
            page.wait_for_selector("article:has-text('私聊答复二')")
            click("固定私聊")
            page.wait_for_selector("button:has-text('取消固定')")
            click("归档私聊")
            page.wait_for_selector("article:has-text('私聊答复二')", state="hidden")
            click("快速对话")
            page.wait_for_selector(".quick-chat article")
            click("收起对话")
            click("退出")
            page.fill("[name=user]", "tester")
            page.fill("[name=password]", member_pw)
            click("登录")
            page.wait_for_selector('.uw-card:has-text("暂无待办")')
            nav("任务对话")
            page.wait_for_selector("text=暂无任务记录")
            assert "重试成功" not in page.inner_text("body")
            nav("项目与议题")
            page.wait_for_selector("text=没有符合条件的议题")
            assert "验证独立生命周期" not in page.inner_text("body")
            nav("员工私聊")
            assert page.locator("select[aria-label=私聊列表] option").count() == 1
            print("errors", errors)
            assert not errors
            print("PASS")
    finally:
        proc.terminate()
        proc.wait(8)
        server.shutdown()
