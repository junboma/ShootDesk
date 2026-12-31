# fnOS 安装与 CLI 验收

普通手动测试优先通过飞牛应用中心上传 FPK 并完成安装向导。重复安装测试、设备端调试和自动化流程可以使用 fnOS 设备上的 `appcenter-cli`。

以下命令在 fnOS 测试设备上执行。本项目应用标识为 `lumotionflow`，FPK 构建方法见项目 README；本机 Windows 的构建和单元测试不代表 NAS 安装已经验证。

## 从 FPK 安装

将构建好的 `lumotionflow.fpk` 复制到测试设备，然后执行：

```bash
appcenter-cli install-fpk lumotionflow.fpk
```

本项目仅通过飞牛桌面统一网关打开，不再提供公开套餐展示端口；安装、升级及配置向导均不要求填写端口或客片路径。

v0.3.2 仍只接受当前数据库标识与 schema 5；不提供旧库或旧备份升级。若现有 data 不符，请先停止应用，在向导或应用配置中明确选择清空并输入确认文字，完成后从应用中心启动。安装后在“设置与备份 → 客片存储”点击“选择目录”。账号在应用首次打开后初始化，数据库使用内置 SQLite；无需额外传入数据库或端口字段。

套餐选择“导出图片”保存 PNG 后发送，或填写已有飞书文档链接；无需为套餐额外配置域名或端口。

CLI 的通用 `--env` 能力可参考官方文档，当前包可选数据初始化字段为 `wizard_data_action`（默认 `keep`，确认清空为 `reset`）及 `wizard_data_confirm`（清空时为 `清空应用数据`）；其他安装字段不需要填写。任何含密码、Token 的其他测试环境文件都应放在 `.local/` 或仓库外，不纳入源码、FPK、日志或截图，不能放入 `package/`。

## 从设备本地目录安装

先在开发机按 README 构建 Linux 服务程序，再将完整应用包目录复制到 fnOS 测试设备。进入包含 `manifest`、`cmd/`、`wizard/`、`app/` 的目录执行：

```bash
cd /path/to/project/package
appcenter-cli install-local
```

本项目的包根目录是 `package/`，不是包含 `backend/` 和 `scripts/` 的仓库根目录。`install-local` 完成本地打包和安装；它不能替代本项目的 Go 编译步骤。默认保留数据，无须额外参数；选择清空需使用上述确认字段；通用 `--env` 能力不代表本应用需要向导参数。

## 安装位置与应用管理

查看默认安装位置：

```bash
appcenter-cli default-volume
```

需要调整测试设备的默认安装位置时，例如指定卷 1：

```bash
appcenter-cli default-volume 1
```

该设置影响设备的默认安装位置，应根据实际测试卷选择。查看应用并管理本项目：

```bash
appcenter-cli list
appcenter-cli stop lumotionflow
appcenter-cli start lumotionflow
```

安装回调只准备文件及运行权限并退出；实际服务由 fnOS 在 START 上下文调用 `cmd/main start` 启动。手动停启命令用于验证生命周期；停止期间应用暂时不可访问。

## 发布前实机验收

1. 使用同一份最终签名 FPK 在干净的 fnOS 测试环境安装，记录包版本、SHA256、系统及客户端版本；检查说明向导、桌面及手机统一网关入口。手机目录选择和授权需飞牛 App 1.34.0 及以上。本包不应要求套餐公开端口或额外业务安装字段。
2. 核对安装后的 `cmd/`、`target/bin/`、`target/www/`、`manifest` 的实际 owner、mode 与 ACL，确认服务程序和 hook 能按平台方式执行，其他普通 NAS 用户不能修改程序和前端。Windows fnpack 的归档位不能替代此项实测，也不能单凭归档位断言安装失败。
3. 完成管理员初始化及各角色登录；验证统一网关、客片根目录授权与当前 NAS 用户 ACL，包含撤销读取/写入权限后立即拒绝操作，以及不在预约范围内的客户资料不可见。
4. 验证停止、启动、设备重启和带数据升级后的账号、预约、附件及配置。升级或卸载前导出业务备份并验证可恢复性，另行备份外部客片文件。当前附件故障的恢复前诊断快照与完整备份分别核对。
5. 验证后台媒体处理：首次访问进入处理中、生成后复用缓存，视频播放与拖动进度。未安装 FFmpeg、关闭 GPU、可用 VAAPI 与硬件失败回退按本机实际能力记录，见 [后台媒体处理](后台媒体处理.md)。
6. 按启用的真实飞书范围验证绑定、接单/拒单、改期/取消、岗位回填和外部资源同步；未开启的可选范围不应自动创建远端内容。
7. 备份后单独验证卸载时的数据处理，不将本地单元测试、普通 Linux/QEMU 或编译成功记为 fnOS 实机验收通过。

## 依据

- 用户提供的官方 CLI 说明：[appcenter-cli](https://developer.fnnas.com/docs/cli/appcentercli)。
- 项目实际字段与行为：`package/manifest`、`package/wizard/install`、`package/app/setup.sh`、`package/cmd/install_callback`。

本文记录操作方法；尚未在连接的 fnOS 设备上执行上述安装及验收。
