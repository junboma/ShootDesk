import test from 'node:test';
import assert from 'node:assert/strict';
import {createStaff} from '../package/app/www/staff.js';
import {planWrite} from '../package/app/www/conflicts.js';
import {staffIntegrationsHTML,staffSyncConfigHTML} from '../package/app/www/staff-integrations.js';
const esc=v=>String(v??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('"','&quot;');
function harness(t,role='coordinator'){
 const previous=globalThis.document,listeners={};globalThis.document={addEventListener(type,fn){listeners[type]=fn;}};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const me={id:'me',memberId:'me',name:'工作人员',role,workRoles:['photographer'],active:true};
 const state={revision:10,members:[me,{id:'p',name:'摄影师<script>',role:'photographer',workRoles:['photographer'],active:true}],user:me,bookings:[{id:'b',kind:'shoot',title:'<客户拍摄>',start:'2026-12-31T09:00',end:'2026-12-31T10:00',status:'pending',editable:true,photographerId:'p',staffManaged:true,staffVersion:'task_v1',updatedAt:'original',awaitingIds:['p']}],customers:[]};
 const calls=[],editors=[];const view={enabled:true,bound:false,runtime:{status:'connected'},requests:[{id:'r',ownerId:'me',approverId:'me',status:'pending',version:'request_v1',booking:state.bookings[0]}],total:1,offset:0,audit:[{createdAt:'now',actorName:'甲',action:'无法接单',reason:'<原因>'}],unbound:[],jobs:[]};
 const center=createStaff({api:async(route,method,payload)=>{calls.push({route,method,payload});return method==='POST'?{revision:11,staff:{id:'new_request'}}:view;},getState:()=>state,openEditor(...args){editors.push(args);},field:(label,control)=>`<label>${label}${control}</label>`,input:(key,value='',type='text',attrs='')=>`<input name="${key}" value="${esc(value)}" ${attrs}>`,select:(key,value,rows)=>`<select name="${key}">${rows.map(([k,v])=>`<option value="${k}">${esc(v)}</option>`).join('')}</select>`,textarea:()=>'',esc,reload:async()=>true,toast(message){throw Error(message);},manager:()=>['admin','coordinator'].includes(role),admin:()=>role==='admin'});
 const click=async(action,id)=>listeners.click({target:{closest:()=>({dataset:{staff:action,id},hasAttribute:()=>false})}});
 return {center,click,calls,editors,state};
}
test('协作中心显示正式状态、申请与任务，转义文本并按角色显示管理动作',async t=>{
 const h=harness(t);await h.center.center();const html=h.editors.at(-1)[1];assert.match(html,/协作服务<strong>已开启/);assert.match(html,/确认预约/);assert.match(html,/客户指定人员/);assert.match(html,/&lt;客户拍摄>/);assert.doesNotMatch(html,/<客户拍摄>|<script>/);
});

test('化妆主导人使用同一协作流程，不获得管理员绑定和投递记录入口',async t=>{
 const h=harness(t,'member');Object.assign(h.state.user,{workRoles:['makeup'],businessAccess:true});h.state.bookings[0].photographerId='me';
 await h.center.center();const html=h.editors.at(-1)[1];
 assert.match(html,/data-staff="new"/);assert.match(html,/data-staff="reschedule"/);assert.match(html,/data-staff="request-approve"/);
 assert.doesNotMatch(html,/data-staff="invite-code"|data-staff="job-filter"/);
});
test('网页预约申请先保存草稿，稳定提交编号不因重复保存改变',async t=>{
 const h=harness(t);await h.center.center();await h.click('new');const save=h.editors.at(-1)[2];const data=new FormData();for(const [key,value] of Object.entries({title:'测试',photographerId:'me',start:'2026-12-31T09:00',end:'2026-12-31T10:00',responsibleId:'me',approverId:'me'}))data.set(key,value);
 await save(data);await save(data);const writes=h.calls.filter(c=>c.method==='POST');assert.equal(writes[0].payload.action,'request-draft');assert.ok(writes[0].payload.requestId);assert.equal(writes[0].payload.requestId,writes[1].payload.requestId);assert.deepEqual(writes[0].payload.booking.assistantIds,[]);
});
test('网页改期先展示新旧摘要，确认后才提交原预约版本',async t=>{
 const h=harness(t);await h.center.center();await h.click('reschedule','b');const edit=h.editors.at(-1);const data=new FormData();data.set('start','2026-12-31T11:00');data.set('end','2026-12-31T12:00');data.set('location','新地点');const next=await edit[2](data);assert.equal(h.calls.filter(c=>c.method==='POST').length,0);next();assert.match(h.editors.at(-1)[1],/新安排/);const confirm=new FormData();confirm.set('confirm','确认');await h.editors.at(-1)[2](confirm);const write=h.calls.at(-1).payload;assert.equal(write.action,'reschedule');assert.equal(write.version,'original');assert.equal(write.start,'2026-12-31T11:00');
});
test('普通成员没有整单审批改期入口，协作命令依赖实体版本安全重试',async t=>{
 const h=harness(t,'assistant');h.state.bookings[0].editable=false;h.state.bookings[0].assigned=true;await h.center.center();const html=h.editors.at(-1)[1];assert.doesNotMatch(html,/data-staff="request-approve"|data-staff="reschedule"|data-staff="service"/);
 const payload={action:'accept',id:'b',version:'task_v1'};assert.deepEqual(planWrite({route:'staff',method:'POST',payload,baseline:{revision:1},latest:{revision:2}}).payload,payload);
 assert.equal(planWrite({route:'staff',method:'POST',payload:{action:'request-draft'},baseline:{},latest:{}}),null);
});

test('网页取消先展示参与人员和收退款金额，尚未确认前不提交',async t=>{
 const h=harness(t);h.state.payments=[{bookingId:'b',type:'receipt',amountCents:12345},{bookingId:'b',type:'refund',amountCents:2345},{bookingId:'other',type:'receipt',amountCents:999999}];await h.center.center();await h.click('cancel','b');const html=h.editors.at(-1)[1];assert.match(html,/已登记收款：¥123.45/);assert.match(html,/已退款：¥23.45/);assert.match(html,/净收款：¥100.00/);assert.match(html,/摄影师&lt;script>/);assert.doesNotMatch(html,/<script>|9999.99/);assert.equal(h.calls.filter(c=>c.method==='POST').length,0);
});

test('重新发起确认与重发通知明确分开，并携带原预约版本',async t=>{
 const h=harness(t);await h.center.center();assert.match(h.editors.at(-1)[1],/data-staff="restart-confirmation"/);await h.click('restart-confirmation','b');assert.match(h.editors.at(-1)[1],/所有人员均需重新确认/);const form=new FormData();form.set('confirm','确认');await h.editors.at(-1)[2](form);const request=h.calls.at(-1).payload;assert.equal(request.action,'restart-confirmation');assert.equal(request.version,'original');assert.equal(request.confirm,'确认');
});

test('联动配置只在明确保存后提交，不默认启用或硬编码官方额度',async t=>{
 const h=harness(t,'admin');await h.center.center();await h.click('sync-config');
 const html=h.editors.at(-1)[1];assert.match(html,/不等于|不会读取或增加飞书套餐额度/);assert.doesNotMatch(html,/name="(?:tasks|calendar|bitable)" checked/);
 assert.equal(h.calls.filter(c=>c.method==='POST').length,0);
 const form=new FormData();for(const [key,value] of Object.entries({monthlyBudget:'8000',pollMinutes:'120',confirm:'确认',calendarId:'calendar_example',baseToken:'base_example',tableId:'table_example',tasks:'on'}))form.set(key,value);
 await h.editors.at(-1)[2](form);const p=h.calls.at(-1).payload;assert.equal(p.action,'sync-config');assert.equal(p.config.tasks,true);assert.equal(p.config.calendar,false);assert.equal(p.config.bitable,false);assert.equal(p.config.monthlyBudget,8000);assert.equal(p.config.pollMinutes,120);
});

test('普通员工界面不展示邀请申请、远端资源编号与管理表配置',()=>{
 const state={members:[{id:'p',name:'工作人员'}]},view={bindingRequests:[{id:'i',name:'人员<script>',openId:'private_open_id'}],external:{config:{baseToken:'private_base'},jobs:[{id:'j',kind:'task',memberId:'p',status:'uncertain',remoteId:'private_remote_id',error:'<script>unsafe</script>'}]}};
 const plain=staffIntegrationsHTML(view,state,esc,false);assert.doesNotMatch(plain,/private_|data-staff="invite-code"|data-staff="sync-config"/);assert.match(plain,/data-staff="sync-check"/);
 const managed=staffIntegrationsHTML(view,state,esc,true);assert.doesNotMatch(managed,/<script>/);assert.match(managed,/&lt;script>/);assert.match(managed,/核实未创建/);
});

test('网页岗位回填携带确认轮次，只提交本人执行结果',async t=>{
 const h=harness(t,'photographer');Object.assign(h.state.bookings[0],{photographerId:'me',status:'confirmed',awaitingIds:[],staffRound:'round_current'});
 await h.center.center();assert.match(h.editors.at(-1)[1],/data-staff="work-complete"/);await h.click('work-complete','b');
 const form=new FormData();form.set('notes','灯光准备完成');await h.editors.at(-1)[2](form);
 const p=h.calls.at(-1).payload;assert.deepEqual(p,{action:'work-complete',id:'b',round:'round_current',notes:'灯光准备完成'});assert.equal(h.state.bookings[0].status,'confirmed');
});
