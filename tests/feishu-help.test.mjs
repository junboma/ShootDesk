import test from 'node:test';
import assert from 'node:assert/strict';
import {feishuFieldHelp,feishuSetupGuideHTML,feishuSyncPermissionsHTML} from '../package/app/www/feishu-help.js';
import {feishuAppConfigHTML} from '../package/app/www/feishu-app.js';
import {staffSyncConfigHTML} from '../package/app/www/staff-integrations.js';
import {field,input,escapeHTML as esc} from '../package/app/www/ui.js';

test('每个可填字段都有具体获取提示和可点击对应入口',()=>{
 const config=feishuAppConfigHTML({appId:'cli_example',tenantKey:'tenant_example',appSecretConfigured:true},{field,input});
 const sync=staffSyncConfigHTML({},{field,input,esc});
 for(const name of ['appId','appSecret','tenantKey','detailBaseUrl','monthlyBudget','pollMinutes','calendarId','baseToken','tableId']){
  const html=['appId','appSecret','tenantKey','detailBaseUrl'].includes(name)?config:sync;
  const label=html.split('</label>').find(part=>part.includes(`name="${name}"`));
  assert.ok(label,name);assert.match(label,/feishu-field-help/);assert.match(label,/class="feishu-doc-link"/);
  assert.match(feishuFieldHelp(name),/target="_blank" rel="noopener noreferrer"/);
 }
 assert.match(config,/凭证与基础信息/);assert.match(config,/data\.tenant\.tenant_key/);
 assert.match(sync,/writer\/owner/);assert.match(sync,/view=/);assert.match(sync,/知识库节点/);
});

test('正式向导区分两个长连接配置页，权限与列类型同实际实现一致',()=>{
 const html=feishuSetupGuideHTML('cli_example')+feishuSyncPermissionsHTML();
 for(const text of ['事件配置','回调配置','im.message.receive_v1','card.action.trigger','im:message.p2p_msg:readonly','im:message:send_as_bot','版本管理与发布','bitable:app:readonly','base:record:create','calendar:calendar.event:delete','八列必须按原名设为文本列'])assert.ok(html.includes(text),text);
 assert.doesNotMatch(html,/base:record:retrieve/);
 assert.match(html,/不需要 HTTP 回调的 Verification Token 或 Encrypt Key/);
 const links=[...html.matchAll(/href="([^"]+)"/g)].map(match=>match[1]);
 for(const href of links){const url=new URL(href);assert.equal(url.protocol,'https:');assert.ok(['open.feishu.cn','applink.feishu.cn'].includes(url.hostname));}
 assert.doesNotMatch(feishuSetupGuideHTML(),/client\/bot\/open/);
 assert.doesNotMatch(feishuSetupGuideHTML('cli_" onload="evil'),/href="[^"]*" onload=/);
});
