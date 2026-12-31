# UniWorker 运行与验收

## 从空环境到第一次执行

1. 配置服务端数据库、JWT 密钥、管理员密码、加密密钥及实际模型端点。使用 HTTPS 或本机回环访问，先在隔离库验证。不要把凭据放入仓库、日志或共享截图。
2. 在系统设置创建普通成员和独立审批员。管理员管理账号、品牌、脱敏、模型、企业消息和授权。审批员仅处理范围内的审批。发起人无法审批自己的请求，即使拥有管理员角色。只有一个账号时，高危操作会等待其他审批人。
3. 在数字员工页创建岗位，配置职责、指令和预算。在外部资源登记文本 Agent、Skill 及模型。模型切换限已授权且当前端点可用的模型。外部 MCP 目录提供登记、探测，不能据此推断工具已接入执行。
4. 在实际电脑上完成宿主机配对。本机管理页默认端口为 WSL 19876、Windows 19877。分别在对应系统检查 MCP 配置、导入、探测及本机策略。确认设备身份、在线状态与工具名，不要因管理页端口冲突重复配对。
5. 在资源全景从账号查可委派员工，从员工查 Agent、模型、技能、宿主机和工具，反向核对共享范围。委派时再缩小本轮选择。先用无副作用的只读任务检查执行回执，再验证撤销授权后不能继续使用。
6. 分别演练缺资料、故障和审批。缺资料在收件箱回复，失败时核对已执行操作再确认重试，待审批时由另一账号审阅参数。审批用 Eino 检查点恢复，通用失败开启新运行。不得为验证补丁重放生产写入。
7. 从议题发起执行后，先核实交付物，再验收议题。仅需讨论时使用员工私聊。上传附件按项目权限共享原文，单个最多 1 MiB，每人最多 200 个且合计 20 MiB，不自动发送给模型。

## 接口和身份

系统设置可分别限制委派与继续、项目修改、自动化、用量分析、对话搜索及令牌签发。数据范围和资源授权还要单独校验。个人安全支持撤销其他设备和个人令牌。关闭签发权限后应另行撤销已发令牌。

命令行从环境变量 UNIWORKER_URL 和 UNIWORKER_TOKEN 读取凭据，使用 HTTPS 或本机回环，结果为 JSON。签发需当前密码，令牌以普通成员权限使用，有效期七天。优先使用 tasks.read，执行操作才需要 tasks.run。通过安全的凭据管理器注入，不把令牌写入命令行。

```sh
uniworkerctl employees
uniworkerctl tasks
uniworkerctl messages "$TASK_ID"
printf '%s' '补充信息' | uniworkerctl reply "$TASK_ID" "$CHECKPOINT"
```

## 企业消息联调

容器从 deploy 上下文构建。非容器运行时，在 deploy/im 执行 npm ci --omit=dev --ignore-scripts，并将 UNIWORKER_IM_BRIDGE 指向 bridge.mjs 的绝对路径。Node 子进程从标准输入接收凭据。管理员保存草稿后先映射身份，再显式启动长连接。内部转入接口只供管理员使用，不应直接暴露给厂商。

| 渠道与 SDK | 要核实的身份与行为 |
|---|---|
| [飞书](https://github.com/larksuite/node-sdk/blob/main/README.md) | tenant_key 和用户 open_id，连接时读取机器人 open_id，群聊要求提及该机器人 |
| [钉钉](https://github.com/open-dingtalk/dingtalk-stream-sdk-nodejs) | 机器人和发送人企业一致，按 senderStaffId 映射，回写地址限制到指定会话接口 |
| [企业微信](https://github.com/WecomTeam/aibot-node-sdk/blob/main/README.md) | 机器人 ID 和 userid，群聊要求文本以 @机器人名称和空格开头，绑定名需与机器人名称一致 |

用测试租户核对已映射成员、未知身份、错误企业、重复事件、群聊未提及、撤销映射及重连。私聊只回传有限文本，超过 90 秒返回任务入口。通过 `/reply 任务号 内容` 续接同一绑定、会话和发送人的任务。群聊只返回任务编号。当前只做了本地事件和模拟桥接验证，真实回写、长连接稳定性与权限范围仍待联调。文件、卡片审批暂未接入。

## 本地验证与发布

从仓库根目录运行，需 Go、Node、前端依赖、Python Playwright 与 Chromium。B 指向临时构建目录，CHROME_BIN 可指定已有浏览器。回归程序使用临时 SQLite、随机凭据和本地模型响应，测试前清除生产环境变量。

```sh
(cd web && npm run build)
(cd server && go test ./... && go vet ./...)
(cd deploy/im && node --check bridge.mjs && npm test)
export B="$(mktemp -d)"
(cd server && go build -o "$B/uw-check" ./cmd/uniworker && go build -o "$B/uniworkerctl" ./cmd/uniworkerctl)
python3 tests/collaboration.py
```

发布前备份一致性数据库快照、配置、密钥、镜像和宿主机版本。在副本演练迁移、重启、撤权、断线和回滚。旧员工配置中的例行任务不再自动以管理员身份注册，按实际负责人重建计划并核对时区和重复触发。暂停旧调度再启用新计划。先灰度一台只读宿主机，按 call ID 关联排队、调用与关闭时间。需要回退时暂停写入和消息入口，保留新增会话，恢复匹配的数据库、程序和宿主机版本，核对未决审批后再开放入口。
