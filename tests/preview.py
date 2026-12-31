"""Comprehensive Playwright smoke test and screenshot capture for UniWorker & uniworker-agent prototypes."""
from pathlib import Path
import sys

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
SHOT_DIR = ROOT / "docs" / "preview"


def exercise_main(page, url, save_shots=False):
    errors = []
    console_errors = []
    page.on("pageerror", lambda err: errors.append(str(err)))
    page.on("console", lambda msg: console_errors.append(msg.text) if msg.type == "error" else None)
    page.set_default_timeout(4500)

    def nav(label):
        page.locator(".rail > button").filter(has_text=label).first.click()

    page.goto(url)
    page.wait_for_selector(".u8 main header.bar")
    assert page.locator(".u8 main header.bar").count() == 1, f"Missing header on {url}"
    assert "function(" not in page.locator("body").inner_text()[:300], "Raw JS leaked into body!"

    # 1. Responsive check + floating AI orb does not overlap pagination
    for width in [390, 768, 1024, 1440]:
        page.set_viewport_size({"width": width, "height": 900})
        page.wait_for_timeout(150)
        if width < 781:
            page.locator(".entry").filter(has_text="UW-128").first.click()
            page.wait_for_timeout(150)
        assert page.locator(".deliver table tbody tr").count() == 3, f"Expected 3 rows in UW-128 table at {width}px"
        overflow = page.evaluate("document.documentElement.scrollWidth > document.documentElement.clientWidth + 1")
        assert not overflow, f"Horizontal overflow detected at {width}px"
        if save_shots and width == 390:
            page.screenshot(path=str(SHOT_DIR / "phone.png"))
        if width < 781:
            page.locator(".back8").click()

    page.set_viewport_size({"width": 1440, "height": 920})
    page.wait_for_timeout(200)
    assert page.locator(".ai-orb").is_visible(), "Floating AI orb button must be visible"
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "inbox.png"))
        page.screenshot(path=str(SHOT_DIR / "new.png"))

    # 2. Models & Server Agents page
    nav("模型与引擎")
    page.wait_for_selector(".routing-grid")
    page.locator(".routing-grid select").first.select_option("PRV-3:deepseek-v3.2")
    page.wait_for_timeout(150)
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "models.png"))
    page.locator(".gov-pad .tab8 button").filter(has_text="部署服务器本机 Agent").click()
    assert "Claude Code" in page.locator(".provider-grid").inner_text()
    page.locator(".gov-pad .tab8 button").filter(has_text="大模型厂商 API").click()

    # 3. Enterprise IM bots (Feishu / DingTalk / WeCom) -> linked to Digital Employees
    nav("消息机器人")
    page.wait_for_selector(".provider-grid")
    assert "飞书" in page.locator(".provider-grid").inner_text()
    assert "钉钉" in page.locator(".provider-grid").inner_text()
    assert "企业微信" in page.locator(".provider-grid").inner_text()
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "channels.png"))
    page.locator(".provider-card button.primary").filter(has_text="模拟群聊 @派单").first.click()
    assert "来自群聊" in page.locator(".paper8").inner_text()

    # 4. Digital Employees badges show bound IM bots
    nav("数字员工")
    page.wait_for_selector(".stage")
    assert page.locator(".role-rail .rail-pill").count() == 14
    assert "飞书" in page.locator(".stage-top").inner_text(), "IM bot binding badge should appear on SE-001 stage"
    if save_shots:
        page.wait_for_timeout(200)
        page.screenshot(path=str(SHOT_DIR / "staff.png"))

    # 5. Governance: Redaction sandbox, Branding live update, Members, Audit, Account PAT
    nav("脱敏规则")
    assert "已脱敏" in page.locator(".sandbox-out").inner_text()
    assert "[API_KEY_REDACTED]" in page.locator(".sandbox-out").inner_text()
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "governance.png"))

    nav("企业定制")
    page.locator(".brand-form input").first.fill("星河智工")
    page.locator(".brand-form button.primary").click()
    assert "星河智工" in page.locator(".uw-logo").inner_text()
    page.locator(".brand-form input").first.fill("UniWorker")
    page.locator(".brand-form button.primary").click()

    nav("用户与角色")
    page.wait_for_selector(".rm-switch")
    assert page.locator(".rm-switch button").count() == 4
    page.locator(".rm-menu-row").first.locator(".seg8 button").nth(1).click()
    assert "只读" in page.locator(".rm-menu-row").first.inner_text()
    page.locator(".tab8 button").filter(has_text="成员").click()
    page.locator("input[type='search']").fill("林工")
    assert "审批人" in page.locator(".gtable").inner_text()

    page.locator(".rail button.account").click()
    page.locator(".gov-pad input[placeholder*='令牌用途']").fill("CI 自动化测试")
    page.locator(".gov-pad button.primary").filter(has_text="生成令牌").click()
    assert "uw_pat_" in page.locator(".pat-reveal").inner_text()

    # 6. Bottom-right circular AI Copilot: switch engine, voice, image, MCP create & audit
    nav("收件箱")
    page.locator(".ai-orb").click()
    page.wait_for_selector(".ai-panel")
    page.locator(".ai-engine-bar select").select_option("SRV-AG-1")
    page.locator(".ai-input textarea").fill("给 SQL 工程师派个任务：核对今日转化漏斗")
    page.locator(".ai-input button.primary").click()
    assert "uw_create_task" in page.locator(".ai-body").inner_text()

    # Voice input simulated transcription
    page.locator(".ai-input button[aria-label='语音输入']").click()
    page.wait_for_selector(".ai-rec-bar")
    page.wait_for_timeout(300)
    page.locator(".ai-input button[aria-label='语音输入']").click()
    assert "语音" in page.locator(".ai-body").inner_text()

    # Image multimodal recognition
    page.locator(".ai-input button[aria-label='上传图片']").click()
    page.locator(".ai-img-menu button").filter(has_text="示例：报错截图").click()
    page.locator(".ai-input button.primary").click()
    assert "uw_vision_analyze" in page.locator(".ai-body").inner_text()
    if save_shots:
        page.wait_for_timeout(200)
        page.screenshot(path=str(SHOT_DIR / "copilot.png"))

    page.locator(".ai-tabs button").filter(has_text="待办快批").click()
    assert page.locator(".ai-todo-item").count() >= 1
    page.locator(".ai-orb").click()

    # 7. Audit records include recent AI Copilot & model switch actions
    nav("审计记录")
    page.locator("input[type='search']").fill("copilot")
    assert page.locator(".audit-item").count() >= 1

    # 8. HostsConsole: split switch, grid view, probe, MCP drill-down, enroll wizard
    nav("电脑")
    page.wait_for_selector(".hosts-split")
    assert page.locator(".host-item").count() == 6
    page.locator(".host-item").filter(has_text="研发 Mac mini").click()
    assert "macOS 15" in page.locator(".host-hero").inner_text()
    page.locator(".host-item").filter(has_text="数据工作站").click()
    if save_shots:
        page.wait_for_timeout(2800)
        page.screenshot(path=str(SHOT_DIR / "host.png"))
    page.locator(".seg8 button").filter(has_text="设备卡片").click()
    assert page.locator(".fleet-card").count() == 6
    if save_shots:
        page.wait_for_timeout(150)
        page.screenshot(path=str(SHOT_DIR / "hosts-grid.png"))
    page.locator(".fleet-card").filter(has_text="数据工作站").locator("button.primary").click()
    page.locator(".res-card").filter(has_text="PostgreSQL").locator("button.ref8").click()
    assert "db_run_readonly_sql" in page.locator(".record8").inner_text()

    # 9. Redesigned resource views: Projects, Agent matrix + drawer, MCP facets, Skills reader, identity page
    nav("项目")
    page.wait_for_selector(".pj-wrap")
    assert page.locator(".pj-card").count() == 10
    assert page.locator(".pj-lane").count() >= 1
    page.locator(".pj-search input").fill("采购")
    assert page.locator(".pj-card").count() == 1
    page.locator(".pj-search input").fill("")
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "projects.png"))

    nav("Agent")
    page.wait_for_selector(".agent-matrix")
    assert page.locator(".agent-matrix .inst").count() >= 1
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "agents.png"))
    page.locator(".agent-matrix .inst.on").first.click()
    page.wait_for_selector(".drawer .idc")
    assert "uw:" in page.locator(".drawer .idc").inner_text()
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "agent-drawer.png"))
    page.locator(".drawer-hd button[aria-label='关闭详情']").click()
    page.locator(".seg8 button").filter(has_text="表格").click()
    assert page.locator(".gtable tr.click-row").count() >= 1

    nav("MCP 服务")
    page.wait_for_selector(".mcp-main")
    assert page.locator(".mcp-row").count() >= 1
    page.locator(".mcp-head").first.click()
    page.wait_for_selector(".mcp-body .idc")
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "mcp.png"))
    page.locator(".seg8 button").filter(has_text="全部工具").click()
    assert page.locator(".mcp-main .gtable tbody tr").count() >= 1

    nav("技能")
    page.wait_for_selector(".skill-grid")
    assert page.locator(".skill-card").count() >= 1
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "skills.png"))
    page.locator(".skill-card").first.click()
    page.wait_for_selector(".skill-reader")
    page.locator(".reader-bar button").filter(has_text="标识与版本").click()
    page.wait_for_selector(".drawer .idc")
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "skill-reader.png"))
    page.locator(".drawer-hd button").click()
    page.locator(".reader-bar button").filter(has_text="返回技能库").click()
    page.wait_for_selector(".skill-grid")

    nav("资源标识")
    page.wait_for_selector(".idv .laws")
    page.locator(".mini-btn").filter(has_text="路径定位符").click()
    page.wait_for_selector(".resolve-card.ok")
    assert page.locator(".dup-group").count() >= 1
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "identity.png"))

    # 10. Core task flow: Runs search (ETIMEDOUT)
    nav("执行记录")
    page.locator(".queue8 input[type='search']").fill("ETIMEDOUT")
    page.wait_for_timeout(200)
    assert "ETIMEDOUT" in page.locator(".paper8").inner_text()
    if save_shots:
        page.screenshot(path=str(SHOT_DIR / "runs.png"))

    # 11. Global search Ctrl+K
    page.keyboard.press("Control+k")
    page.locator("input[type='search']").fill("销售额")
    page.wait_for_timeout(150)
    assert page.locator(".drow").count() >= 1

    assert not errors, f"Page errors on {url}: {errors}"
    assert not console_errors, f"Console errors on {url}: {console_errors}"


def exercise_agent_ui(page, url, save_shots=False):
    errors = []
    console_errors = []
    page.on("pageerror", lambda err: errors.append(str(err)))
    page.on("console", lambda msg: console_errors.append(msg.text) if msg.type == "error" else None)
    page.set_default_timeout(4000)

    page.goto(url)
    page.wait_for_selector(".rail button[data-v='mcps']")
    for width in [390, 1024, 1440]:
        page.set_viewport_size({"width": width, "height": 900})
        page.wait_for_timeout(120)
        overflow = page.evaluate("document.documentElement.scrollWidth > document.documentElement.clientWidth + 1")
        assert not overflow, f"Agent UI overflow at {width}px"

    page.set_viewport_size({"width": 1440, "height": 920})
    page.locator(".rail button[data-v='mcps']").click()
    page.wait_for_timeout(150)
    assert page.locator("#mcpList .item").count() == 8
    page.locator("#mcpQ").fill("postgres")
    assert page.locator("#mcpList .item").count() == 1
    page.locator("#mcpQ").fill("")
    if save_shots:
        page.wait_for_timeout(150)
        page.screenshot(path=str(SHOT_DIR / "agent-ui.png"))

    # Discovered filter + batch import
    page.locator(".rail button[data-v='discovered']").click()
    page.locator("#discSrcSeg button").filter(has_text="Cursor").click()
    page.locator("#discBody input[type='checkbox']").first.check()
    page.locator("#batchImpBtn").click()
    page.locator(".rail button[data-v='mcps']").click()
    page.locator("#mcpQ").fill("figma")
    assert page.locator("#mcpList .item").count() >= 1

    # Agents & CLI search
    page.locator(".rail button[data-v='agents']").click()
    page.locator("#agQ").fill("claude")
    assert "Claude Code" in page.locator("#agBody").inner_text()

    # Logs search
    page.locator(".rail button[data-v='logs']").click()
    page.locator("#logQ").fill("ETIMEDOUT")
    assert "ETIMEDOUT" in page.locator("#logBox").inner_text()

    assert not errors, f"Agent UI page errors on {url}: {errors}"
    assert not console_errors, f"Agent UI console errors on {url}: {console_errors}"


if __name__ == "__main__":
    SHOT_DIR.mkdir(parents=True, exist_ok=True)
    with sync_playwright() as pw:
        browser = pw.chromium.launch()
        main_urls = [(ROOT / "web/preview.html").as_uri(), *sys.argv[1:]]
        for i, url in enumerate(main_urls):
            ctx = browser.new_context(viewport={"width": 1440, "height": 920})
            page = ctx.new_page()
            exercise_main(page, url, save_shots=(i == len(main_urls) - 1))
            ctx.close()
            print(url, "MAIN OK")

        agent_urls = [
            (ROOT / "web/agent-preview.html").as_uri(),
            "http://localhost:5272/agent-preview.html",
        ]
        for i, url in enumerate(agent_urls):
            ctx = browser.new_context(viewport={"width": 1440, "height": 920})
            page = ctx.new_page()
            exercise_agent_ui(page, url, save_shots=(i == len(agent_urls) - 1))
            ctx.close()
            print(url, "AGENT OK")

        browser.close()
        print("All UniWorker & uniworker-agent prototypes OK")
