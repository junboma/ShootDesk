# 飞书应用机器人 M0 接入验证

以下记录描述独立诊断阶段。0.2.55 已另外实现正式协作，参见 [正式协作交付](../../飞书正式协作交付-0.2.55.md)；不要把下文“M0 不操作预约”理解为当前主程序没有正式业务入口。

状态：本地协议验证通过；用户已提供真实单聊测试成功截图，确认投递、操作人校验、卡片点击回调及卡片更新。断网、重启、多客户端等其余验收仍待完成。此阶段不实现绑定、接单、拒单、审批或改派，不代表 M1—M6 已完成。

## 用户实际测试补记

用户在配置正确 tenant_key 后反馈“测试成功了”，截图可见绿色“测试操作已接收；未改变任何业务数据”提示，以及最新测试卡片更新为已收到操作、验证按钮消失。据此记录此次真实单聊投递、回调校验、提示和卡片更新已通过。未取得客户端具体版本及完整设备日志，不据此宣称断线重连、停止／重启、跨客户端或正式预约业务已经验收。下文早期“待创建／待联调”保留为初始阶段背景，以本补记为当前状态。

0.2.45 新增设置页启动诊断：主程序读取管理员保存的配置，通过私有 stdin 管道启动随包 `bin/feishu-probe --managed`，以 JSON 接收脱敏状态。默认不启动；连接与发送分别由管理员按钮触发。子进程环境不含 NAS API token，凭据不进入 argv、日志、业务备份或状态响应。会话最多 15 分钟；配置保存、恢复备份及应用正常停止会终止会话；父进程退出导致管道 EOF 时，诊断程序也主动关闭连接。主程序未引入完整 SDK，仍由独立 helper 持有 SDK 连接。

新增本地验证覆盖：管理员权限、保存配置后停止会话、禁止并发测试、连接模式不发送、状态脱敏、真实子进程 stdin 传递与取消回收、托管模式不读取父进程环境及结构化错误；既有官方 dispatcher、WebSocket 模拟与操作人校验测试继续适用。安装包同时校验主程序与 helper 为 Linux amd64 ELF，并初始化两者执行权限。

## 实现与隔离

独立工具位于 `tools/feishu-probe/`，拥有自己的 Go module，固定官方 `github.com/larksuite/oapi-sdk-go/v3 v3.17.0`。SDK 标签对应提交 `c0b5b49832e017650d922c8f6f36313bbba2885c`，模块校验记录在工具的 `go.sum` 中。未将完整生成式 SDK 引入当前生产程序，也未增加 fnOS 开放权限、NAS 监听端口或公网回调地址。

工具默认只输出一张离线 JSON 卡片，不读取环境凭据、不联网。`--connect` 仅验证出站连接；只有同时明确使用 `--send-test` 才向环境变量指定的一名测试人员发送测试卡片。本文与教程中的命令不代表已经执行真实发送。

运行期只保留本次随机标识、指定测试人员及飞书返回的消息关联；不读取 ShootDesk SQLite，不建立业务账号绑定。App Secret 只从进程环境读取，不打印、不写文件。SDK 原始日志及原始错误正文不转发到控制台。连接最长 15 分钟，取消和到期都关闭 SDK。诊断模式关闭自动重连，断开即明确报告；生产阶段的有限退避重连另行实现。

## 已核对的官方来源

| 能力 | 官方来源 | 核对结果与使用方式 |
| --- | --- | --- |
| Go SDK 与许可 | [官方仓库 v3.17.0](https://github.com/larksuite/oapi-sdk-go/tree/v3.17.0) | 独立模块固定版本，MIT 许可；使用 `core`、`service/im/v1`、`event/dispatcher`、`ws` |
| 出站长连接 | [ws/client_lifecycle.go](https://github.com/larksuite/oapi-sdk-go/blob/v3.17.0/ws/client_lifecycle.go)、[ws/client_message.go](https://github.com/larksuite/oapi-sdk-go/blob/v3.17.0/ws/client_message.go) | `Start(ctx)` 接收事件帧，调用 dispatcher `Do` 并回写结果；`CloseAndWait` 等待连接及后台处理释放 |
| 卡片回调 | [callback_dispatch.go](https://github.com/larksuite/oapi-sdk-go/blob/v3.17.0/event/dispatcher/callback_dispatch.go)、[callback/model.go](https://github.com/larksuite/oapi-sdk-go/blob/v3.17.0/event/dispatcher/callback/model.go) | `OnP2CardActionTrigger` 注册 `card.action.trigger`，读取 Header、Operator、Action、Context，返回 toast 与 raw card |
| 发送／更新 | [IM v1 resource.go](https://github.com/larksuite/oapi-sdk-go/blob/v3.17.0/service/im/v1/resource.go)、[model.go](https://github.com/larksuite/oapi-sdk-go/blob/v3.17.0/service/im/v1/model.go) | `POST /open-apis/im/v1/messages` 使用 open_id、interactive、JSON content 和 uuid；更新入口为 `PATCH /open-apis/im/v1/messages/:message_id`，本工具使用回调内卡片响应，未将 PATCH 实现为可靠生产队列 |
| 最小发送权限 | [发送消息](https://open.feishu.cn/document/server-docs/im-v1/message/create) | 配置机器人能力、`im:message:send_as_bot`，测试人员在应用可用范围；实际授权由企业控制台确认 |
| 卡片教程 | [官方教程](https://open.feishu.cn/document/uAjLw4CM/uMzNwEjLzcDMx4yM3ATM/develop-a-card-interactive-bot/introduction) 及项目正文快照 | 自建应用、机器人、发布与交互回调；不能使用群 Webhook 替代个人可信事件 |
| fnOS | 根目录 `llms-full.txt` 的统一网关、privilege 与生命周期章节 | 生产 ShootDesk 仍走原 Unix Socket 和当前用户鉴权。飞书测试工具不模拟 NAS 身份、不请求文件 ACL |

长连接回调的可信传输由官方 SDK 使用企业应用凭据建立；应用仍验证预期 app_id、tenant_key、operator.open_id、消息 ID 和本次随机标识。本工具的 dispatcher **不能注册为无验证的 HTTP Webhook**。以后若改用 HTTP，需要另外按官方文档接入验签、解密、挑战和时效校验。

## 本地测试

`go test ./...` 覆盖：

- 默认离线、无密钥读取；不完整配置或无界时长拒绝运行。
- 官方 dispatcher 解析卡片回调，重复及并发点击只处理一次。
- 错误企业、应用、操作人、操作人企业、消息、本次标识、事件类型及缺失结构拒绝，不返回卡片内容。
- 模拟 IM 发送检查 HTTP、业务 code、消息关联；HTTP 200 业务失败不判为成功，原始服务端错误和凭据不透出。
- 本地模拟飞书 bootstrap 和 WebSocket protobuf 事件帧，使用真实 SDK 接收 `card.action.trigger` 并回传 toast/card，然后关闭并等待后台处理结束。

这些是本地模拟结果，不能证明飞书控制台发布、真实人员可达、实际回调时限或 NAS 出站网络已经通过。

## M0 仍待完成

用户尚未创建企业自建应用。按 [配置与测试](../../飞书企业应用配置与测试.md) 完成创建、权限、事件／回调接收配置和发布，然后在测试企业与测试人员中验证真实单聊、点击操作人、卡片更新、手机／桌面表现、重复点击、关闭与断网。

回调处理保持本地且不等待任何网络调用；暂不根据尚未核验的线上配额、错误码清单和应答时限设计生产重试。生产接入前需记录实际应用控制台对应协议、频率限制及 SDK 升级差异。M1 另需迁移预览和本轮已确认的拒单、客户指定、自动取消规则；不得在旧预约上静默启用自动取消。
