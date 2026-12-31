---
name: config-diff-verifier
version: v1.0
employee: SE-002 智能配置师
description: 对比目标环境基线，输出变更影响范围与回滚脚本
---

# config-diff-verifier

## 适用岗位
- **SE-002 智能配置师**（研发提效 · 自动化配置）

## 核心规程
对比目标环境基线，输出变更影响范围与回滚脚本

## 安全红线
- 生成脚本默认仅输出 Dry-Run Diff，禁止直接写入生产配置库
- 提交测试/生产环境配置前强制触发 HITL 人工审核卡点
- 必须检查枚举值冲突与历史配置回滚语句完整性
