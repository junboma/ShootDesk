# ShootDesk 飞书 M0 接入测试

独立开发工具，默认生成离线卡片。未接入 ShootDesk 数据库，不代表正式业务机器人已经完成。

```bash
go test ./...
go run .
go run . --connect
go run . --connect --send-test --timeout 5m
```

仅连接需环境变量 `FEISHU_APP_ID`、`FEISHU_APP_SECRET`。明确发送一张测试卡片时还需同企业／应用下的 `FEISHU_TENANT_KEY`、`FEISHU_TEST_OPEN_ID`。不要在命令行参数、聊天、仓库文件或日志填写凭据。

完整创建、权限和测试步骤见 [飞书企业应用配置与测试](../../docs/飞书企业应用配置与测试.md)，源码核对与验证边界见 [M0 记录](../../docs/reference/feishu/m0-integration.md)。

已编译的 Linux amd64 工具可复制到 NAS 的私有测试目录，以普通用户运行：

```bash
chmod +x ./feishu-probe-linux-amd64
./feishu-probe-linux-amd64
./feishu-probe-linux-amd64 --connect
./feishu-probe-linux-amd64 --connect --send-test --timeout 5m
```

默认无网络；只有 `--connect --send-test` 才向指定人员发送测试卡片。不开放端口。测试时限为 10 秒到 15 分钟；Ctrl+C 关闭。收到匹配回调后仍保持到时限，方便检查客户端更新和重复点击；此结果不替代人工核对实际手机／桌面卡片和 NAS 网络。

官方 Go SDK v3.17.0 及依赖许可见 [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt)。

0.2.45 起工具也随 NAS 安装包交付。应用通过 `--managed --connect --hold --timeout 15m` 启动，发送模式额外指定 `--send-test`；配置由私有 stdin JSON 提供，stdout 仅输出结构化状态。父服务保持 stdin 打开，EOF 时结束会话，防止服务退出后留下诊断连接。此模式不读取环境凭据；手动 CLI 环境变量方式保持原行为。普通用户直接在应用设置页操作即可，不应手工拼接含密钥的命令。
