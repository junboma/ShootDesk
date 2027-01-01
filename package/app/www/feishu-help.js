import {escapeHTML as esc} from './ui.js';

// Verified public documentation and stable consoles. Do not invent signed-in
// application subpage routes: each field supplies the corresponding menu path.
const root='https://open.feishu.cn/';
const docs={
 developer:root+'app', explorer:root+'api-explorer', admin:'https://www.feishu.cn/admin', course:root+'document/course', workspace:'/app/lumotionflow',
 setup:root+'document/uAjLw4CM/uMzNwEjLzcDMx4yM3ATM/develop-a-card-interactive-bot/faqs',
 customBot:root+'document/ukTMukTMukTM/ucTM5YjL3ETO24yNxkjN',
 tenant:root+'document/uAjLw4CM/ukTMukTMukTM/tenant-v2/tenant/query',
 events:root+'document/ukTMukTMukTM/uYDNxYjL2QTM24iN0EjN/event-subscription-configure-/request-url-configuration-case',
 callbacks:root+'document/uAjLw4CM/ukTMukTMukTM/event-subscription-guide/callback-subscription/configure-callback-request-address',
 publish:root+'document/home/introduction-to-custom-app-development/self-built-application-development-process',
 availability:root+'document/home/introduction-to-scope-and-authorization/availability',
 calendarPrimary:root+'document/server-docs/calendar-v4/calendar/primary',
 calendarList:root+'document/uAjLw4CM/ukTMukTMukTM/reference/calendar-v4/calendar/list',
 calendarCreate:root+'document/server-docs/calendar-v4/calendar-event/create',
 calendarAttendees:root+'document/server-docs/calendar-v4/calendar-event-attendee/create',
 task:root+'document/task-v2/overview', taskRead:root+'document/task-v2/task/get',
 base:root+'document/server-docs/docs/bitable-v1/bitable-overview',
 baseTables:root+'document/server-docs/docs/bitable-v1/app-table/list',
 baseCreate:root+'document/server-docs/docs/bitable-v1/app-table-record/create',
 baseRead:root+'document/server-docs/docs/bitable-v1/app-table-record/get',
 baseAccess:root+'document/uAjLw4CM/ugTN1YjL4UTN24CO1UjN/trouble-shooting/how-to-add-permissions-to-app',
 wiki:root+'document/ukTMukTMukTM/uUDN04SN0QjL1QDN/wiki-v2/space/get_node',
 quota:root+'document/platform-notices/platform-updates-/custom-app-api-call-limit',
 frequency:root+'document/server-docs/api-call-guide/frequency-control'
};
export function feishuDocLink(name,label){
 const href=docs[name];if(!href)throw Error('未知飞书文档入口');
 return `<a class="feishu-doc-link" href="${href}" target="_blank" rel="noopener noreferrer">${esc(label)} ↗</a>`;
}
const links=items=>`<span class="feishu-help-links">${items.map(([key,label])=>feishuDocLink(key,label)).join('')}</span>`;
const fields={
 appId:['开发者后台 → 选择当前企业及自建应用 → 基础信息 → 凭证与基础信息 → 应用凭证。复制 App ID，必须与下方密钥来自同一应用。',[['developer','打开开发者后台'],['setup','查看凭据位置']]],
 appSecret:['与 App ID 在同一应用的“凭证与基础信息”页面获取。仅提交到本系统服务端，保存后不回显；已有密钥可留空保留。更换应用须填写对应的新密钥，人员需重新绑定。',[['developer','打开开发者后台'],['setup','查看应用配置']]],
 tenantKey:['API 调试台 → 选择当前应用 → 搜索“获取企业信息” → 使用应用身份 tenant_access_token 调试 GET /tenant/v2/tenant/query。需 tenant:tenant:readonly。只复制 data.tenant.tenant_key，不是 display_id、企业名称或员工 ID。',[['explorer','打开 API 调试台'],['tenant','获取企业信息文档']]],
 detailBaseUrl:['填写员工设备能访问并登录的 NAS 根地址，例如 https://nas.example.com。也可粘贴本应用 /app/lumotionflow 入口（会自动去掉该后缀）。不要带其他路径、查询参数或 # 片段；系统会追加预约路径。留空只是不显示“查看详情”跳转，不影响飞书内接单；详情仍需本系统登录。',[['workspace','打开当前系统入口，复制地址']]],
 monthlyBudget:['飞书管理后台 → 费用中心 → 权益数据 → API 调用次数，核对本企业当月总量和已用量，并给其他自建应用预留额度。这里是本系统保护值，不是官方余额。',[['admin','查看企业权益入口'],['quota','官方月额度说明']]],
 pollMinutes:['仅“个人任务”开启时使用；默认60分钟检查一次飞书待办完成状态，不是每分钟调用60次。修改或取消任务等业务同步按队列处理，不等待此检查间隔。',[['taskRead','任务状态读取文档']]],
 calendarId:['API 调试台 → 选择同一应用及 tenant_access_token → 搜索“查询主日历信息”，复制应用主日历返回的 calendar_id；需机器人能力及 calendar:calendar:read。也可查询已有日历列表，选本应用具有 writer/owner 权限的日历。只填 ID，不填网页链接；应用主日历不是员工个人主日历。',[['explorer','打开 API 调试台'],['calendarPrimary','获取应用主日历 ID'],['calendarList','查询已有日历']]],
 baseToken:['打开目标多维表格，常规地址 /base/<app_token>?table=<table_id> 中 /base/ 后一段是 app_token；只填写 Token。/wiki/ 后是知识库节点 Token，不能直接填入；需按文档取得 obj_type=bitable 对应的 obj_token。当前系统不会自动转换整条链接。',[['base','查看 app_token 获取方式'],['wiki','知识库节点转换说明']]],
 tableId:['在目标数据表中复制地址的 table= 参数，通常以 tbl 开头；不要复制 view= 的视图 ID。没有此参数时，在 API 调试台使用当前应用调用“列出数据表”，取目标表的 table_id。系统不会自动建表或建列。',[['explorer','打开 API 调试台'],['baseTables','列出数据表文档']]],
 notificationWebhook:['选择飞书时：打开要接收广播的工作群 → 群设置 → 群机器人 → 添加机器人 → 自定义机器人，复制其 Webhook。它与上方企业应用是两种入口，无需填写 App ID；其他服务商应使用各自的官方群 Webhook。',[['customBot','飞书群机器人创建步骤']]],
 notificationSecret:['飞书自定义机器人的安全设置 → 签名校验，复制该机器人的签名密钥；不要填写企业应用的 App Secret。未使用签名校验可留空；已有密钥留空保留。关键词、IP等群安全策略仍需在飞书端匹配。',[['customBot','查看群机器人安全设置']]]
};
export function feishuFieldHelp(name){
 const field=fields[name];if(!field)throw Error('未知飞书配置字段');
 return `<span class="feishu-field-help">${esc(field[0])}${links(field[1])}</span>`;
}

export function feishuSetupGuideHTML(appId=''){
 const bot=appId?`<a class="feishu-doc-link" href="https://applink.feishu.cn/client/bot/open?appId=${encodeURIComponent(appId)}" target="_blank" rel="noopener noreferrer">打开当前机器人会话 ↗</a>`:'';
 return `<details class="settings-note feishu-setup-guide"><summary>正式接入步骤、权限和故障核对</summary><p>可以复用已发布的企业自建应用。卡片由系统生成，不需要模板 ID；本流程不需要 HTTP 回调的 Verification Token 或 Encrypt Key。</p><ol><li><strong>凭据与机器人：</strong>开发者后台选择当前应用 → 应用能力 → 添加应用能力 → 机器人。保存同应用的 App ID、App Secret 和企业 tenant_key。${links([['developer','打开开发者后台'],['setup','查看完整配置步骤']])}</li><li><strong>基础权限：</strong>开发配置 → 权限管理 → API 权限，应用身份需 <code>im:message.p2p_msg:readonly</code> 和 <code>im:message:send_as_bot</code>。后者已覆盖本系统卡片发送和更新，无需为了卡片另开通讯录或群消息读取。手动获取企业标识另需 <code>tenant:tenant:readonly</code>。${links([['setup','查看基础权限说明']])}</li><li><strong>先建立连接：</strong>首次保存完整 App ID、App Secret 和 tenant_key 后自动开启基础协作，等待长连接建立；如曾手动停止，请再开启；NAS需能访问飞书公网。长连接接收不需要配置NAS公网回调地址。显示“已连接”只证明连接建立，不代表发布、权限和回调全部正确。</li><li><strong>事件和回调分别保存：</strong>开发配置 → 事件与回调 → 事件配置，选择“使用长连接接收事件”，保存并订阅 <code>im.message.receive_v1</code>；使用机器人菜单时另订阅 <code>application.bot.menu_v6</code>；再到“回调配置”选择“使用长连接接收回调”，保存并添加 <code>card.action.trigger</code>。不是旧版 <code>card.action.trigger_v1</code>。${links([['events','事件长连接文档'],['callbacks','卡片回调配置文档']])}</li><li><strong>发布与可用范围：</strong>应用发布 → 版本管理与发布，确认权限、机器人、事件及回调的当前版本已发布，实际工作人员在可用范围内。改完后台配置后按企业流程重新发布。${links([['publish','版本发布说明'],['availability','可用范围说明']])}</li><li><strong>员工绑定与正式预约：</strong>在“人员绑定与邀请”私下发邀请，员工在当前机器人单聊发送，管理员核准身份。独立绑定不要求员工开本系统账号。随后创建协作预约；历史预约须逐单启用。${bot}</li></ol><p>待办、日历、多维表格按需单独启用，保存本地编号不代表远端授权已经验证。其他程序同时运行同一应用的长连接可能分走事件，排查时只保留本系统连接。</p></details>`;
}

export function feishuSyncPermissionsHTML(){
 return `<details class="settings-note"><summary>待办、日历、表格各需要哪些权限？</summary><p><strong>待办：</strong><code>task:task:write</code> 可覆盖本系统的创建、读取、更新和删除；仅 writeonly 不能检查完成状态。任务描述中的系统标记勿修改，个人备注会尽量保留。${links([['task','任务权限与使用说明']])}</p><p><strong>日历：</strong>查询应用主日历需 <code>calendar:calendar:read</code>；日程需 <code>calendar:calendar.event:create</code>、<code>calendar:calendar.event:read</code>、<code>calendar:calendar.event:update</code>、<code>calendar:calendar.event:delete</code>，或官方支持的相应宽权限。目标日历需给予应用写权限，日程由本应用创建并管理。邀请不等于员工已接受，不代替设置其个人提醒。${links([['calendarCreate','日程权限说明'],['calendarAttendees','参与人邀请说明']])}</p><p><strong>多维表格：</strong>新增与更新需 <code>base:record:create</code>、<code>base:record:update</code>。当前异常资源核验使用 GET 单条记录，另需该接口支持的 <code>bitable:app:readonly</code>，或 <code>bitable:app</code> 等相应宽权限；不能把 search 接口的窄权限当作本 GET 接口的权限。${links([['baseCreate','记录写入权限'],['baseRead','单记录读取权限']])}</p><p><strong>表格本身也要授权：</strong>所有者或可管理者打开目标表格 → 右上“…” → “…更多” → “添加文档应用”，选中本应用。找不到应用时核对应用已发布、所有者在应用可用范围、已有相应云文档权限；开启高级权限时还需核对应用可管理及企业权益。API权限不能代替文档授权。${links([['baseAccess','添加文档应用步骤']])}</p><p>八列必须按原名设为文本列：预约编号、拍摄主题、开始时间、结束时间、地点、人员、状态、执行进度。“开始时间/结束时间”也用文本，“人员”不是人员类型。系统不会自动建列或修改列类型。</p></details>`;
}
