import test from 'node:test';
import assert from 'node:assert/strict';
import {feishuAppConfigHTML} from '../package/app/www/feishu-app.js';
import {createFeishuSettings} from '../package/app/www/feishu-settings.js';
import {settingsPageHTML} from '../package/app/www/settings-page.js';
import {field,input,escapeHTML} from '../package/app/www/ui.js';

test('企业应用配置仅提供正式凭据和可选详情地址，无测试人员或卡片模板配置',()=>{
 const html=feishuAppConfigHTML({appId:'cli_real',tenantKey:'tenant_real',appSecretConfigured:true,testOpenId:'retired-recipient',appSecret:'never-render'},{field,input});
 for(const name of ['appId','appSecret','tenantKey','detailBaseUrl'])assert.match(html,new RegExp(`name="${name}"`));
 assert.match(html,/当前企业标识/);assert.match(html,/卡片由程序生成/);
 assert.doesNotMatch(html,/name="testOpenId"|retired-recipient|never-render|测试企业|测试卡片高级|name="cardId"/);
 assert.match(html,/name="appSecret" type="password" value=""/);
 assert.match(html,/value="cli_real"/);assert.match(html,/value="tenant_real"/);
});

test('正式配置打开不发消息，保存只提交当前四项配置并复核管理员身份',async t=>{
 const previous=globalThis.document;let listener;
 globalThis.document={addEventListener:(_name,callback)=>listener=callback,querySelector:()=>null};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const state={revision:1,user:{memberId:'admin',role:'admin'},feishuApp:{appId:'cli_real',tenantKey:'tenant_real'}};
 let dialog;const calls=[];
 createFeishuSettings({api:async(...args)=>{calls.push(args);return {};},getState:()=>state,active:()=>true,openEditor:(...args)=>dialog=args,field,input,esc:escapeHTML,reload:async()=>{},toast:()=>{}});
 const button={dataset:{feishuAppSettings:''},isConnected:true,disabled:false};
 await listener({target:{closest:()=>button}});assert.equal(calls.length,0);assert.equal(dialog[0],'飞书企业应用配置');
 const data=new Map([['appId','cli_real'],['appSecret',''],['tenantKey','tenant_real'],['detailBaseUrl','']]);
 await dialog[2](data);assert.deepEqual(calls,[['settings','PATCH',{feishuAppConfig:{appId:'cli_real',appSecret:'',tenantKey:'tenant_real',detailBaseUrl:'',clear:false}}]]);
 state.user.role='member';await assert.rejects(dialog[2](data),/当前账号已变化/);assert.equal(calls.length,1);
});

test('设置页保留正式卡片与人员入口，移除独立测试面板',()=>{
 const html=settingsPageHTML({user:{role:'admin'}},{collaboration:'<div id="formal-collaboration"></div>',maps:'',weather:'',gallery:''});
 assert.match(html,/formal-collaboration/);assert.doesNotMatch(html,/feishu-diagnostics|feishu-app-test|undefined/);
 assert.equal((html.match(/class="settings-section"/g)||[]).length,4);
 const member=settingsPageHTML({user:{role:'member'}},{collaboration:'',maps:'',weather:'',gallery:''});
 assert.doesNotMatch(member,/data-notification-settings|id="restore-file"/);
});
