# Linux 目录打开修复 · 0.2.41

用户报告：0.2.40 客片页显示“应用无权读取根目录”，预览不可用，并同时出现目录未授权提示。

## 已复现的原因

0.2.40 的 Linux 安全遍历使用 `O_RDONLY` 打开每一级目录。系统给应用授予某个下级目录的访问资格时，上级个人目录可能只允许穿过，不允许列举。直接打开下级图片可以成功，但逐级以读取方式打开上级目录会得到 `EACCES`，进而被包装成“应用无权读取根目录”。这属于应用实现的兼容问题，不能仅根据该错误判定 NAS 授权已撤销。

已在真实 Linux 内核的隔离虚拟机中复现相同错误。进程以 UID/GID 1000 运行，测试将上级目录设为 `0111`、客片目录设为 `0700`，模拟“可穿过但不可列举”的目录关系。测试中的 NAS 授权与 ACL adapter 返回允许；实际 Linux 文件权限由内核执行。

修复前的原始反馈：

```text
=== RUN   TestGalleryNativeTraversalOnlyAncestorRead
authorized leaf behind traversal-only parent: status=403 body={"error":"应用无权读取根目录"}
--- FAIL: TestGalleryNativeTraversalOnlyAncestorRead
SHOOTDESK_LINUX_TEST_FAIL exit status 1
```

测试还确认：同一非 root 用户直接打开目标图片成功，列举上级目录确实被拒绝。因此权限夹具有效，而失败发生在应用逐级打开路径的环节。

## 修改

- [gallery_open_linux.go](../backend/gallery_open_linux.go)：中间目录使用 `O_PATH | O_DIRECTORY | O_CLOEXEC | O_NOFOLLOW`。它们只用于路径遍历；最后的实际目标仍按原读取方式打开。保留目录边界、逐级拒绝链接、应用授权、当前 NAS 用户 ACL 和业务范围检查，不修改 NAS ACL，不使用 root 运行应用。
- [gallery_directory.go](../backend/gallery_directory.go)：文件系统打开失败与平台授权失败分开处理。读取权限错误返回 403、路径缺失返回 404、其他底层问题返回 503；日志只记录 `[gallery-filesystem]` 操作名、原生错误码及类别，不记录 NAS 路径或凭据。
- [gallery.test.mjs](../tests/gallery.test.mjs)：文件系统错误提示不得声称“未授权/已撤销”，也不误导用户去重新授权。
- [gallery_traversal_linux_test.go](../backend/gallery_traversal_linux_test.go)：新增真实非 root Linux 回归：上级仅可穿过时读取/列举下级客片、新建/上传/重命名/删除，以及实际目标不可读时仍拒绝。

## 验证证据

仅改变中间目录打开标志后，相同读取测试由红变绿；随后补充错误分类与完整回归。

```text
--- PASS: TestGalleryNativeTraversalOnlyAncestorRead
--- PASS: TestGalleryNativeTraversalOnlyAncestorMutations
--- PASS: TestGalleryNativeDeniedLeafRemainsDenied
SHOOTDESK_LINUX_TEST_PASS
```

- 隔离 QEMU 虚拟机，Linux `6.12.115-0-virt`，后端测试以 UID/GID 1000 执行；只启用客体回环网络供 httptest 使用，没有连接用户 NAS，也未挂载主机用户数据盘。
- Linux 后端主包 190 个顶层测试通过，无失败、无跳过。包含 0.2.40 在 Windows 跳过的 7 个父目录替换竞态，以及缓存、精选范围、后台句柄、上传阶段复核、HEAD/Range、日志恢复和业务权限测试。`cmd/packtool` 的测试由下述 Windows 全量流程运行，未将其计入 Linux 190 项。
- Windows `scripts/test.ps1`：Go 全量测试、go vet、前端语法和 148 项 Node 测试通过。
- Linux amd64 go vet 与官方签名打包、归档内容哈希、布局及证书一致性检查通过；没有宣称独立验证 fnOS 信任链。
- 真正没有读取目标目录权限的场景仍返回 403，原生错误日志记录 errno=13。没有以放宽最终目标权限来让复现转绿。

复现与测试日志保存在开发机 `.local/bug-041/linux-red.log`、`linux-green.log`、`linux-gallery.log`、`linux-all.log`。回归测试可在非 root Linux 开发环境的 backend 目录运行：

```bash
go test -count=1 -run 'TestGalleryNative|TestGalleryDirectoryRejectsAncestorReplacementDuringACL' .
```

虚拟机内核和开发工具只用于验证，不进入安装包，不是 NAS 新增运行依赖。

## 规范与限制

按根目录 [llms-full.txt](../llms-full.txt) 的路径安全 FAQ、授权概览、共享授权、文件 ACL 和 fnpack 章节核对：应用目录授权不代替当前 NAS 用户权限；访问目录前检查权限，防范链接与目录替换；签名后不修改安装包。

Linux 内核实际执行验证不等于飞牛系统验收。fnOS 的真实授权结果、共享资源 ACL、安装升级和具体挂载仍需用户设备确认；本次没有连接 NAS。也未验证实际 GPU 编解码或真实飞书投递。

## 测试包

[shootdesk-0.2.41-signed.fpk](../dist/shootdesk-0.2.41-signed.fpk)，6,981,453 字节。

SHA256：`bba5927d90b7673fe807acaad4178d0295991cd0726b2d77153a71395874aa4c`。

保留现有业务数据与根目录配置，使用应用中心覆盖升级后刷新页面进行设备验证。官方 Windows fnpack 归档模式提示仍沿用既有说明，不能单凭该提示断言安装成功或失败。
