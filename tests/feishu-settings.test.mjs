import test from 'node:test';
import assert from 'node:assert/strict';
import {feishuSettingsHTML,createFeishuSettings} from '../package/app/www/feishu-settings.js';
const esc=value=>String(value??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('"','&quot;');
const state={revision:1,user:{role:'admin',memberId:'me'},members:[],bookings:[]};
const view={enabled:true,appReady:true,bindings:2,pendingBindings:1,used:3,runtime:{status:'connected'},config:{tasks:true,calendar:true,bitable:true,monthlyBudget:1000,calendarId:'cal',baseToken:'base',tableId:'table'}};
test('设置直接展示总开关和三个独立功能，未知状态不允许误操作',()=>{
 const html=feishuSettingsHTML(state,view,esc);assert.equal((html.match(/role="switch"/g)||[]).length,4);
 for(const key of ['service','tasks','calendar','bitable'])assert.match(html,new RegExp(`data-feishu-feature="${key}"`));
 assert.match(html,/关闭多维表格不影响任务和日历/);assert.match(html,/人员绑定与邀请/);assert.match(html,/同步设置与调用保护/);
 const loading=feishuSettingsHTML(state,null,esc);assert.equal((loading.match(/data-feishu-feature="[^"]+" disabled/g)||[]).length,4);
 const member=feishuSettingsHTML({...state,user:{role:'assistant'}},view,esc);assert.doesNotMatch(member,/role="switch"|data-feishu-app-settings/);
});
test('关闭多维表格只提交该项开关，不覆盖任务日历或资源预算',async t=>{
 const previous=globalThis.document,events={};t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 globalThis.document={addEventListener:(name,handler)=>{events[name]=handler;},querySelector:()=>null};
 const calls=[];let current=structuredClone(view);const button={dataset:{feishuFeature:'bitable'},getAttribute:()=> 'true',disabled:false,isConnected:true};
 const controller=createFeishuSettings({api:async(route,method,payload)=>{calls.push({route,method,payload});if(method==='POST'){current.config.bitable=false;return {revision:2};}return structuredClone(current);},getState:()=>state,active:()=>true,esc,reload:async()=>true,toast(){},openEditor(){throw Error('disabling must not open a config form');}});
 await controller.refresh();await events.click({target:{closest:()=>button}});const writes=calls.filter(call=>call.method==='POST');assert.equal(writes.length,1);
 assert.deepEqual(writes[0].payload,{action:'sync-toggle',feature:'bitable',enabled:false,expectedEnabled:true});assert.equal(current.config.tasks,true);assert.equal(current.config.calendar,true);
});
