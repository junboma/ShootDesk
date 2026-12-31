import test from 'node:test';
import assert from 'node:assert/strict';
import { quickReceiptHTML, readQuickReceipt, bookingLifecycle } from '../package/app/www/workflow.js';
import { incomeCalendarEntries, incomeHistoryChanges, incomeEventDescription, incomeHistoryHTML, createDailyIncome, createOptions, incomeCents, dailyIncomeRowsHTML, paymentMethodName, incomeRecordKey, incomeLocationStats, incomeLocationStatsHTML } from '../package/app/www/daily-income.js';

test('点击日历收入先打开只读详情，展示原记录及明确的追加和更正入口',t=>{
 const previous=globalThis.document,handlers={};
 globalThis.document={addEventListener:(type,fn)=>{handlers[type]=fn;}};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const row={id:'saved',date:'2026-12-28',location:'<海边>',ownerId:'p',amountCents:12000,wechatCents:12000,alipayCents:0,events:[{createdAt:'2026-12-28T12:00:00Z',action:'total',wechatCents:12000,alipayCents:0}]};
 let args,writes=0;const esc=text=>String(text).replaceAll('<','&lt;');
 createDailyIncome({getState:()=>({user:{role:'member',workRoles:['photographer'],memberId:'p'},dailyIncome:[row]}),today:()=>'2026-12-28',openEditor:(...values)=>{args=values;},api:()=>{writes++;},esc,money:n=>'¥'+(n/100).toFixed(2),name:()=> '摄影师'});
 handlers.click({target:{closest:()=>({dataset:{incomeView:'saved'}})}});
 assert.equal(args[0],'摄影打野 · 收入详情');assert.equal(args[2],null);assert.equal(args[4],true);
 assert.ok(args[1].includes('¥120.00'));assert.ok(args[1].includes('&lt;海边>'));assert.ok(args[1].includes('data-income-add="saved"'));assert.ok(args[1].includes('data-income-adjust="saved"'));assert.ok(!args[1].includes('<input'));assert.equal(writes,0);
});

test('选择地点或日期保留金额草稿，未编辑时才带入对应记录，保存仍定位新地点',async t=>{
 const previous=globalThis.document;
 const field=(name,value='')=>({name,value,listeners:{},addEventListener(type,fn){this.listeners[type]=fn;}});
 const fields=Object.fromEntries(['date','location','entryMethod','entryAmount','wechatAmount','alipayAmount'].map(name=>[name,field(name)]));
 fields.date.value='2026-12-23';fields.location.value='海边';fields.entryMethod.value='wechat';
 const modeButtons=['entry','total'].map(mode=>({dataset:{incomeMode:mode},classList:{toggle(){}},setAttribute(){}}));
 const chip={dataset:{incomePlace:'公园'}},nodes=new Map(),listeners={};
 const form={elements:{namedItem:key=>fields[key]},querySelector(selector){if(!nodes.has(selector))nodes.set(selector,{});return nodes.get(selector);},querySelectorAll(selector){return selector==='[data-income-mode]'?modeButtons:selector==='[data-income-place]'?[chip]:[];},addEventListener(type,fn){listeners[type]=fn;},dispatchEvent(){}};
 globalThis.document={querySelector:selector=>selector==='#editor-form'?form:{},addEventListener(){}};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const rows=[{id:'a',date:'2026-12-23',location:'海边',ownerId:'p',amountCents:15000,wechatCents:12000,alipayCents:3000,updatedAt:'a',events:[]},{id:'b',date:'2026-12-23',location:'公园',ownerId:'p',amountCents:45000,wechatCents:40000,alipayCents:5000,updatedAt:'b',events:[]}];
 let save;const writes=[];
 const income=createDailyIncome({openEditor:(title,html,callback)=>{save=callback;},api:async(...args)=>writes.push(args),getState:()=>({user:{role:'member',workRoles:['photographer'],memberId:'p'},dailyIncome:rows}),today:()=>'2026-12-23',esc:String,money:n=>'¥'+n/100,name:()=> '摄影师',render(){}});
 income.edit(rows[0]);assert.equal(fields.wechatAmount.value,'120.00');assert.equal(fields.alipayAmount.value,'30.00');
 fields.location.value='公园';fields.location.listeners.change();assert.equal(fields.wechatAmount.value,'400.00');assert.equal(fields.alipayAmount.value,'50.00');
 modeButtons[1].onclick();fields.wechatAmount.value='321';listeners.input({target:fields.wechatAmount});
 fields.location.value='海边';fields.location.listeners.change();assert.equal(fields.wechatAmount.value,'321');assert.equal(fields.alipayAmount.value,'50.00');
 fields.alipayAmount.value='';listeners.change({target:fields.alipayAmount});
 fields.date.value='2026-12-22';fields.date.listeners.change();assert.equal(fields.wechatAmount.value,'321');assert.equal(fields.alipayAmount.value,'');
 modeButtons[0].onclick();fields.entryAmount.value='88.88';chip.onclick();assert.equal(fields.entryAmount.value,'88.88');assert.equal(fields.wechatAmount.value,'321');assert.equal(fields.alipayAmount.value,'');
 modeButtons[1].onclick();fields.date.value='2026-12-23';fields.date.listeners.change();
 await save(new Map(Object.values(fields).map(field=>[field.name,field.value])));
 assert.equal(writes.length,1);assert.equal(writes[0][2].location,'公园');assert.equal(writes[0][2].wechatCents,32100);assert.equal(writes[0][2].alipayCents,0);assert.equal(writes[0][2].expectedUpdatedAt,'b');
 fields.location.value='海边';income.edit(rows[0]);assert.equal(fields.wechatAmount.value,'120.00');assert.equal(fields.alipayAmount.value,'30.00');
});

test('按地点排名只计最终金额，保留日结与已知单数，日均按有收入日期计算',()=>{
 const rows=[
  {id:'a1',location:'海边',date:'2026-12-20',amountCents:10000,wechatCents:10000,alipayCents:0,events:[{action:'entry'},{action:'entry'}]},
  {id:'a2',location:'海边',date:'2026-12-21',amountCents:20000,wechatCents:15000,alipayCents:5000,events:[{action:'entry'},{action:'total',wechatCents:15000,alipayCents:5000}]},
  {id:'b',location:'公园',date:'2026-12-20',amountCents:50000,wechatCents:0,alipayCents:50000,events:[{action:'entry'}]},
  {id:'old',date:'2026-12-20',amountCents:12000,wechatCents:12000,alipayCents:0,events:[{action:'total',wechatCents:12000}]},
  {id:'zero',location:'海边',date:'2026-12-22',amountCents:0,wechatCents:0,alipayCents:0,events:[{action:'total',wechatCents:0,alipayCents:0}]}
 ];
 const result=incomeLocationStats(rows);assert.deepEqual(result.map(row=>row.location),['公园','海边','']);
 assert.equal(result[1].amountCents,30000);assert.equal(result[1].orders,2);assert.equal(result[1].settlements,1);assert.equal(result[1].days,2);assert.equal(result[1].averageCents,15000);
 assert.equal(result.reduce((sum,row)=>sum+row.amountCents,0),92000);
 assert.equal(incomeRecordKey('2026-12-20',' 海边 '),incomeRecordKey('2026-12-20','海边'));assert.notEqual(incomeRecordKey('2026-12-20','海边'),incomeRecordKey('2026-12-20','公园'));
 const esc=text=>String(text).replaceAll('<','&lt;').replaceAll('"','&quot;'),money=n=>'¥'+(n/100).toFixed(2);
 const html=incomeLocationStatsHTML([...rows,{...rows[0],location:'<img src=x>'}],{esc,money});assert.ok(html.includes('未填地点'));assert.ok(html.includes('地点收入排行'));assert.ok(!html.includes('<img src=x>'));assert.ok(html.includes('日均 ¥150.00'));
});

test('新建入口随页面变化，打野不依赖排班，协作人员不能记账',()=>{
 assert.deepEqual(createOptions('schedule').map(row=>row[0]),['booking','income','block']);
 assert.deepEqual(createOptions('schedule',{canBook:false}).map(row=>row[0]),['income']);
 assert.deepEqual(createOptions('customers').map(row=>row[0]),['customer']);
 assert.deepEqual(createOptions('media').map(row=>row[0]),['media']);
 assert.deepEqual(createOptions('revenue').map(row=>row[0]),['income']);
 assert.deepEqual(createOptions('contracts').map(row=>row[0]),['photo','video']);
 assert.deepEqual(createOptions('schedule',{financial:false}),[]);
 assert.deepEqual(createOptions('settings'),[]);
});

test('打野金额保留到分，微信支付宝与预约未记录渠道各自显示',()=>{
 assert.equal(incomeCents('12.35'),1235);assert.equal(incomeCents('',true),0);
 for(const value of ['-1','1.001','1e3','1000000.01',''])assert.throws(()=>incomeCents(value));
 assert.equal(paymentMethodName('wechat'),'微信');assert.equal(paymentMethodName('alipay'),'支付宝');assert.equal(paymentMethodName(), '未记录');
 const esc=text=>String(text).replaceAll('<','&lt;'),money=n=>'¥'+(n/100).toFixed(2);
 const html=dailyIncomeRowsHTML([{id:'d',ownerId:'p',date:'2026-12-23',amountCents:1235,wechatCents:1000,alipayCents:235}],{esc,money,name:()=>'<客户>'});
 assert.ok(html.includes('微信 ¥10.00'));assert.ok(html.includes('支付宝 ¥2.35'));assert.ok(html.includes('¥12.35'));assert.ok(!html.includes('<客户>'));
 const form=new FormData();form.set('quickReceiptMode','paid');form.set('quickReceiptDate','2026-12-23');form.set('quickReceiptMethod','wechat');assert.equal(readQuickReceipt(form).method,'wechat');
});

test('新建预约不展示交付步骤，补录已拍摄显示；旧交付进度不会因隐藏而清空',()=>{
 assert.equal(bookingLifecycle('pending','untracked',true).showDelivery,false);
 assert.equal(bookingLifecycle('pending','untracked',true).label,'新建预约');
 assert.equal(bookingLifecycle('completed','untracked',true).label,'补录历史拍摄');
 assert.equal(bookingLifecycle('completed','untracked',true).showDelivery,true);
 assert.equal(bookingLifecycle('confirmed','untracked').label,'待拍摄');
 assert.equal(bookingLifecycle('confirmed','retouching').showDelivery,true);
 assert.deepEqual(bookingLifecycle('completed','selecting').next,['retouching','进入后期制作']);
 assert.deepEqual(bookingLifecycle('completed','ready').next,['delivered','确认已交付']);
 assert.equal(bookingLifecycle('completed','delivered').next,null);
 assert.equal(bookingLifecycle('cancelled','retouching').showDelivery,false);
 assert.equal(bookingLifecycle('cancelled','retouching').next,null);
});

test('报价下快捷收款只在明确点选后提交本次实收，金额保留到分',()=>{
 const data=new FormData();assert.equal(readQuickReceipt(data),null);
 data.set('quickReceiptMode','paid');data.set('quickReceiptDate','2026-12-23');
 assert.deepEqual(readQuickReceipt(data),{mode:'paid',date:'2026-12-23'});
 data.set('quickReceiptMode','partial');data.set('quickReceiptAmount','12.35');
 assert.deepEqual(readQuickReceipt(data),{mode:'partial',date:'2026-12-23',amountCents:1235});
 for(const value of ['0','-1','1.001','']){data.set('quickReceiptAmount',value);assert.throws(()=>readQuickReceipt(data));}
 const ctx={esc:String,money:n=>'¥'+n/100,today:'2026-12-23',canRecord:true};
 const html=quickReceiptHTML({id:'b',pricing:{mode:'custom',totalCents:10000}},[{bookingId:'b',type:'receipt',amountCents:3000}],ctx);
 assert.ok(html.includes('部分收款'));
 assert.ok(html.includes('已有净收款 ¥30'));
 assert.ok(!quickReceiptHTML({},[],{...ctx,canRecord:false}).includes('data-receipt-choice'));
});
import { workspaceTasks, continuationOptions, workspaceHTML, taskListHTML } from '../package/app/www/workflow.js';

const base = { id:'b', kind:'shoot', title:'写真', status:'confirmed', start:'2026-12-26T10:00', end:'2026-12-26T11:00', editable:true, pricing:{mode:'custom',totalCents:69900}, deliveryStatus:'retouching' };
const state = (bookings, payments = [], role='admin') => ({user:{role,workRoles:role==='photographer'?['photographer']:[],name:'测试'},bookings,payments});
const esc = v => String(v ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const context = {esc,name:()=> '摄影师',customer:()=>({name:'客户'}),money:n=>'¥'+(n/100).toFixed(2),manager:false};

test('待收款跨日期汇总净收款，排除取消、互勉、未报价和不可编辑预约', () => {
  const s = state([base, ...[{status:'cancelled'},{pricing:{mode:'mutual',totalCents:0}},{pricing:{mode:'none'}},{editable:false},{kind:'block'}].map((changes,i)=>({...base,id:'skip'+i,...changes}))], [{bookingId:'b',type:'receipt',amountCents:20000},{bookingId:'b',type:'refund',amountCents:10000}]);
  const tasks = workspaceTasks(s);
  assert.deepEqual(tasks.due.map(b=>b.id),['b']);
  assert.equal(tasks.dueCents,59900);
  assert.equal(workspaceTasks({...s,payments:[{bookingId:'b',type:'receipt',amountCents:80000}]}).dueCents,0);
});

test('交付待办与拍摄、资金分别判断，未记录阶段单独提醒', () => {
  const tasks = workspaceTasks(state([{...base,pricing:{mode:'mutual',totalCents:0}}, {...base,id:'old',status:'completed',deliveryStatus:'untracked'}, {...base,id:'done',deliveryStatus:'delivered'}, {...base,id:'future',deliveryStatus:'untracked'}, {...base,id:'cancel',status:'cancelled'}]));
  assert.deepEqual(tasks.delivery.map(b=>b.id),['b']);
  assert.deepEqual(tasks.untracked.map(b=>b.id),['old']);
});

test('协作人员仅得到本人确认待办，财务和交付聚合不泄露', () => {
  const s=state([{...base,canConfirm:true}],[],'makeup');
  assert.equal(workspaceTasks(s).confirm.length,1);
  assert.equal(workspaceTasks(s).due.length,0);
  assert.equal(workspaceTasks(s).delivery.length,0);
  const html=workspaceHTML({state:s,esc,roleNames:{makeup:'化妆师'},canSchedule:false,icons:{}});
  assert.ok(html.includes('data-work-task="confirm"'));
  assert.ok(!html.includes('data-work-task="due"'));
  assert.ok(!html.includes('data-nav="customers"'));
  assert.ok(!html.includes('data-nav="revenue"'));
});

test('连续建档仅保留摄影师与日期，不传递客户、需求、报价或完成状态', () => {
  const data = new FormData();
  for(const [key,value] of Object.entries({photographerId:'p1',start:'2026-12-26T10:00',title:'原客户',customerId:'secret',notes:'private',priceChoice:'custom',customAmount:'699',deliveryStatus:'delivered',templateChecklist:'私有清单'})) data.set(key,value);
  assert.deepEqual(continuationOptions(data),{person:'p1',day:'2026-12-26'});
});

test('待办搜索计数、文本转义和直接操作遵守权限', () => {
  const s=state([{...base,title:'<script>甲'}, {...base,id:'b2',title:'乙'}]);
  const html=taskListHTML(s,'due','甲',context);
  assert.ok(html.includes('匹配 1 / 2 项'));
  assert.ok(html.includes('&lt;script&gt;'));
  assert.ok(!html.includes('<script>'));
  assert.ok(!html.includes('data-payment-booking'));
  assert.ok(taskListHTML(s,'due','甲',{...context,manager:true}).includes('data-payment-booking="b"'));
  assert.ok(taskListHTML(s,'delivery','甲',context).includes('data-delivery-booking="b"'));
});

test('地点核对历史显示中文和元，不展示内部编号或sum等处理代码',()=>{
 const money=n=>'¥'+(n/100).toFixed(2),esc=text=>String(text).replaceAll('<','&lt;');
 const event={createdAt:'2026-12-29T02:37:00Z',action:'total',wechatCents:24000,alipayCents:0,notes:'地点核对（sum），来源记录 13dca082662ab88af1f，原金额 12000 分'};
 let html=incomeHistoryHTML([event],{esc,money},true);
 assert.ok(html.includes('微信'));assert.ok(!html.includes('本次调整'));assert.ok(!html.includes('合并收入'));assert.ok(!html.includes('13dca'));assert.ok(!html.includes('sum'));assert.ok(!html.includes('12000 分'));
 const duplicate={...event,wechatCents:12000,notes:'地点核对（duplicate），来源记录 abc123，原金额 12000 分'};
 assert.ok(incomeEventDescription(duplicate,money).note.includes('保留此处 ¥120.00'));
 const outgoing={...event,wechatCents:0,notes:'地点核对（sum），归入记录 abc123，地点：<不问东西>'};
 html=incomeHistoryHTML([outgoing],{esc,money},true);assert.ok(!html.includes('本次调整'));assert.ok(!html.includes('收入转出'));assert.ok(!html.includes('abc123'));
 assert.equal(incomeEventDescription({action:'entry'},money).label,'逐单记');
});
test('全部登记流水持续显示且渠道金额突出，合并只显示转入额，不显示调整说明',()=>{
 const events=[{action:'total',wechatCents:12000,alipayCents:0},{action:'total',wechatCents:24000,alipayCents:0,notes:'地点核对（sum），来源记录 abc，原金额 12000 分'},{action:'entry',wechatCents:0,alipayCents:3000},{action:'total',wechatCents:20000,alipayCents:3000}];
 const changes=incomeHistoryChanges(events);assert.deepEqual(changes.map(row=>row.wechatCents+row.alipayCents),[12000,12000,3000,-4000]);
 assert.equal(changes.reduce((sum,row)=>sum+row.wechatCents+row.alipayCents,0),23000);
 const html=incomeHistoryHTML(events,{esc:String,money:n=>'¥'+(n/100).toFixed(2)});
 assert.equal((html.match(/class="income-history-event"/g)||[]).length,4);assert.ok(html.includes('¥30.00'));assert.equal((html.match(/¥120.00/g)||[]).length,2);assert.ok(!html.includes('¥240.00'));assert.ok(!html.includes('本次调整'));assert.ok(!html.includes('日总额'));
});
test('日历逐条展开登记并携带对应事件编号，合并显示转入金额',()=>{
 const row={id:'day',ownerId:'p',date:'2026-12-28',location:'海边',amountCents:24000,events:[{id:'first',action:'total',wechatCents:12000,alipayCents:0},{id:'merge',action:'total',wechatCents:24000,alipayCents:0,notes:'地点核对（sum），来源记录 x，原金额 12000 分'}]};
 const rows=incomeCalendarEntries([row]);assert.equal(rows.length,2);assert.deepEqual(rows.map(row=>row.amountCents),[12000,12000]);assert.deepEqual(rows.map(row=>row.eventId),['first','merge']);assert.ok(rows.every(row=>row.id==='day'&&row.location==='海边'));
});