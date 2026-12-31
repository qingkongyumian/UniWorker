---
name: release-preflight-check
version: v1.3
employee: SE-005 部署机器人
description: 核验镜像摘要、环境变量、回滚 Tag 与变更窗
---

# release-preflight-check

## 适用岗位
- **SE-005 部署机器人**（研发提效 · 自动化部署）

## 核心规程
核验镜像摘要、环境变量、回滚 Tag 与变更窗

## 安全红线
- 所有生产环境部署、镜像切换、数据库迁移必须 100% 挂起等待人工审批
- 部署前必须执行健康检查与回滚快照确认，缺少回滚点直接阻塞
- 密钥与部署凭证仅通过网关注入，严禁打印在 Trace 日志中
