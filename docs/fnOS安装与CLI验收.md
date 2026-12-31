# fnOS 安装与 CLI 验收

普通手动测试优先通过飞牛应用中心上传 FPK 并完成安装向导。重复安装测试、设备端调试和自动化流程可以使用 fnOS 设备上的 `appcenter-cli`。

以下命令在 fnOS 测试设备上执行。本项目应用标识为 `shootdesk`，FPK 构建方法见项目 README；本机 Windows 的构建和单元测试不代表 NAS 安装已经验证。

## 从 FPK 安装

将构建好的 `shootdesk.fpk` 复制到测试设备，然后执行：

```bash
appcenter-cli install-fpk shootdesk.fpk
```

本项目仅通过飞牛桌面统一网关打开，不再提供公开套餐展示端口；安装、升级及配置向导均不要求填写端口或客片路径。

安装后在“设置与备份 → 客片存储”点击“选择目录”。既有根目录保持不变。账号在应用首次打开后初始化，数据库使用内置 SQLite；不要传入旧的 `wizard_public_port`、`wizard_gallery_root` 或通用示例中的数据库／端口字段。

套餐选择“导出图片”保存 PNG 后发送，或填写已有飞书文档链接；无需为套餐额外配置域名或端口。旧套餐分享链接升级后停用，原记录以已撤销形式保留在历史备份中。

CLI 的通用 `--env` 能力可参考官方文档，当前包没有需要传入的业务安装字段。任何含密码、Token 的其他测试环境文件都应放在 `.local/` 或仓库外，不纳入源码、FPK、日志或截图，不能放入 `package/`。

## 从设备本地目录安装

先在开发机按 README 构建 Linux 服务程序，再将完整应用包目录复制到 fnOS 测试设备。进入包含 `manifest`、`cmd/`、`wizard/`、`app/` 的目录执行：

```bash
cd /path/to/project/package
appcenter-cli install-local
```

本项目的包根目录是 `package/`，不是包含 `backend/` 和 `scripts/` 的仓库根目录。`install-local` 完成本地打包和安装；它不能替代本项目的 Go 编译步骤。需要明确传入安装向导配置时，使用前面的 `install-fpk --env` 流程。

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
appcenter-cli stop shootdesk
appcenter-cli start shootdesk
```

本项目安装回调会启动服务。手动停启命令用于验证生命周期；停止期间应用暂时不可访问。

## 发布前实机验收

1. 在干净的 fnOS 测试设备通过应用中心安装 FPK，检查向导、默认端口及桌面入口。另行使用 CLI 和环境文件验证重复安装流程，记录设备系统版本、包版本和安装结果。
2. 完成独立账号初始化，检查各角色登录、统一网关鉴权、客片目录授权及 NAS ACL；确认套餐端口只暴露预期的公开内容。
3. 验证停止、启动、设备重启和升级后的数据及配置。升级或卸载测试前导出业务备份，并另外备份外部客片文件。
4. 验证后台媒体处理：首次访问立即进入处理中、生成后复用缓存；长视频处理期间图片仍可生成缩略图；原视频支持播放和拖动进度。
5. 分别验证未安装 FFmpeg、关闭 GPU、可用 VAAPI，以及硬件处理失败的场景。检查视频封面和低码率预览、CPU 回退、应用账号的设备访问权限及日志；详细范围见 [后台媒体处理](后台媒体处理.md)。
6. 单独验证卸载时的数据处理，不将本地单元测试或编译成功记为实机验收通过。

## 依据

- 用户提供的官方 CLI 说明：[appcenter-cli](https://developer.fnnas.com/docs/cli/appcentercli)。
- 项目实际字段与行为：`package/manifest`、`package/wizard/install`、`package/app/setup.sh`、`package/cmd/install_callback`。

本文记录操作方法；尚未在连接的 fnOS 设备上执行上述安装及验收。
