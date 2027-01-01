import test from 'node:test';
import assert from 'node:assert/strict';
import {feishuUsageHTML} from '../package/app/www/feishu-usage.js';
import {staffSyncConfigHTML} from '../package/app/www/staff-integrations.js';
import {settingsPageHTML} from '../package/app/www/settings-page.js';
import {field,input,escapeHTML as esc} from '../package/app/www/ui.js';

test('调用说明区分卡片和三个可选同步，不将本地计数冒充官方额度',()=>{
 const html=feishuUsageHTML();
 for(const text of ['机器人卡片','个人任务','日历邀请','多维表格','没有接入飞书原生审批','不等于一次接口调用','不能当成官方已用量或余额','限时月份','Webhook'])assert.ok(html.includes(text),text);
 assert.match(html,/custom-app-api-call-limit/);assert.match(html,/frequency-control/);
 const config=staffSyncConfigHTML({},{field,input,esc});
 assert.doesNotMatch(config,/<input[^>]*name="confirm"/);
 assert.match(config,/每月请求保护上限/);assert.match(config,/默认60分钟检查一次/);
 assert.match(config,/name="monthlyBudget"[^>]*value="1000000"/);
 assert.match(staffSyncConfigHTML({monthlyBudget:0},{field,input,esc}),/name="monthlyBudget"[^>]*value="0"/);
 for(const name of ['tasks','calendar','bitable'])assert.doesNotMatch(config,new RegExp(`name="${name}"[^>]*checked`));
});

test('工作群广播明确为可选单向通知，保留独立配置入口',()=>{
 const html=settingsPageHTML({user:{role:'admin'},notification:{}},{collaboration:'',maps:'',weather:'',gallery:''});
 assert.match(html,/工作群通知（可选）/);assert.match(html,/不处理接单或审批/);assert.match(html,/data-notification-settings/);
});
