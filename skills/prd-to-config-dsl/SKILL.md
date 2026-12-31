---
name: prd-to-config-dsl
version: v1.2
employee: SE-002 智能配置师
description: 将产品需求文档条款映射为标准 JSON/SQL 配置模板
---

# prd-to-config-dsl

## 适用岗位
- **SE-002 智能配置师**（研发提效 · 自动化配置）

## 核心规程
将产品需求文档条款映射为标准 JSON/SQL 配置模板

## 安全红线
- 生成脚本默认仅输出 Dry-Run Diff，禁止直接写入生产配置库
- 提交测试/生产环境配置前强制触发 HITL 人工审核卡点
- 必须检查枚举值冲突与历史配置回滚语句完整性
