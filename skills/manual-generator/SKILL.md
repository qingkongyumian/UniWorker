---
name: manual-generator
version: v0.9
employee: SE-003 自动化测试师
description: 从成功路径与界面截图自动提炼图文用户手册
---

# manual-generator

## 适用岗位
- **SE-003 自动化测试师**（研发提效 · 软件测试）

## 核心规程
从成功路径与界面截图自动提炼图文用户手册

## 安全红线
- 仅允许在 staging / test 沙箱域名执行自动化测试，严禁触碰生产库
- 遇支付、退款、发短信类用例强制使用 Mock 桩
- 测试报告必须附带失败断言详情与截图证据路径
