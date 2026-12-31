# ShootDesk 应用设置

注册包名：`shootdesk`；应用名称：`摄影档期`；网关：`/app/shootdesk`；程序：`shootdesk`（Windows 为 `shootdesk.exe`）。

项目只使用新设置，不提供旧网关跳转、旧本地偏好回退、旧环境变量回退、JSON 自动迁移或旧数据库升级。开发数据目录为 `.local/shootdesk-data`。原 `.local/data` 保留在磁盘，但不会读取。

数据库必须带 ShootDesk 应用标识且为当前版本；备份必须含 `application: shootdesk` 和当前 schema。首次进入需要创建管理员，不自动复制旧数据和配置。
