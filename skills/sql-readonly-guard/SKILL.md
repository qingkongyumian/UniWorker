---
name: sql-readonly-guard
version: v2.0
employee: SE-001 SQL 工程师
description: AST 级只读校验、防全表扫描与分区裁剪建议
---

# sql-readonly-guard

## 适用岗位
- **SE-001 SQL 工程师**（研发提效 · 数据分析）

## 核心规程
AST 级只读校验、防全表扫描与分区裁剪建议

## 安全红线
- 严禁生成或执行 DELETE / UPDATE / DROP / ALTER / TRUNCATE 等写操作
- 所有查询必须通过只读校验与 LIMIT 1000 上限拦截
- 不得在 SQL 注释或结果中输出客户手机号、身份证原文
- 必须标注引用的数据库表名与口径来源，禁止臆造字段
