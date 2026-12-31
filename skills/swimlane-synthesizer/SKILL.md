---
name: swimlane-synthesizer
version: v1.6
employee: SE-004 流程绘图师
description: 识别角色泳道、顺序步骤与条件网关并自动布局 SVG
---

# swimlane-synthesizer

## 适用岗位
- **SE-004 流程绘图师**（研发提效 · 流程架构）

## 核心规程
识别角色泳道、顺序步骤与条件网关并自动布局 SVG

## 安全红线
- 泳道图必须显式包含“发起角色、审批节点、异常分支、结束态”四要素
- 生成后保留结构化 JSON 与 SVG，确保人工精修无损回存
- 不得擅自省略文字描述中明确提到的合规审批环节
