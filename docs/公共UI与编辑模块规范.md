# 公共 UI 与编辑模块规范

从 0.2.61 起，共同控件有明确归属；保持原生 JavaScript，不依赖前端运行时框架。

## 样式与标记

主页面按 `ui-tokens.css` → `ui.css` → 业务样式加载。地图独立文档同样加载公共基础，再加载自身业务样式。

- `ui-tokens.css`：背景、纸面、正文、弱化文字、分隔线、品牌色、焦点色、控件高度、字号与圆角。新增公共值先核对已有变量。
- `ui.css`：按钮、图标按钮、输入、字段、表单、公共弹窗、工具栏、卡片、空状态与反馈，以及这些控件的响应式变体。本次从旧样式表迁出108条公共规则，旧位置删除。
- `style.css`、`mobile.css`、`workflow.css`、`responsive.css`：业务布局、日历密度、特定页面规则。新增选择器使用业务范围，不能在此重新定义裸 `.button` 或公共 `.dialog-actions` 来修补其他页面。
- `ui.js`：既有 field/input/select/textarea/empty/button 生成及统一转义。业务模块继续提供字段语义，不把付款、恢复、审批等不同动作压成一个通用表单流程。

公共 `.button` 是次级按钮，`.primary` 是主操作，`.danger` 是破坏性操作，`.small` 是紧凑变体。桌面默认38px、紧凑32px；窄屏默认44px，触控设备操作按钮至少44px。特定弹窗/控件可有更高尺寸；日历标签不是操作按钮。使用原生 disabled 与 aria-busy 表达状态，保留 focus-visible。

新增页面先复用公共控件，业务 CSS 只写其布局。合同打印、套餐图片、地图及厂商文档保持明确作用域；不要让应用主体规则意外更改导出。

## 编辑会话与请求

`createEditorSession` 拥有当前弹窗、可编辑草稿基线、提交/继续回调、警告和关闭清理。只读窗口不建立业务副本；写入窗口保留独立基线。`openEditor` 作为现有业务编辑器 adapter 保持调用方式。

异步回填应捕获当前 token，再通过 isCurrent 检查。地图选点已使用该约束并在会话释放时关闭选择窗口；协议来源/origin/token 校验仍由地图 adapter 完成。需要释放 URL/监听等资源时注册 onDispose，避免改弹窗标题来认定会话。

`createApiClient` 负责请求编码与现有冲突合并政策，通过会话读取/推进基线。成功上传只在确认为本次连续修订时推进；敏感操作仍要求原有人工核对。旧会话的409不会弹出新合并窗口或自动重试。业务模块保留业务验证及 payload。

## 验证入口

- `scripts/test.ps1`：Node 行为回归、Go 测试与 vet。
- `scripts/qa-ui-system.mjs`：本机模拟 HTTP、7页面×6屏宽、6组编辑器尺寸、保存失败保留与重试。可通过 PLAYWRIGHT_MODULE 指定已有 Playwright 的模块URL，截图默认写入系统临时目录。
- `scripts/qa-provider-config.mjs`：配置字段在4种宽度下回填和重开。

浏览器本地模拟不等于真实 fnOS 宿主或真实飞书验收。新增公共样式时同时检查键盘、长中文、320px窄屏与独立地图文档。
