import test from 'node:test';
import assert from 'node:assert/strict';
import {ledgerModel,annualLedger,ledgerHTML} from '../package/app/www/ledger.js';
import {ledgerModel as oldModel,annualLedger as oldAnnual,ledgerHTML as oldHTML} from './fixtures/ledger-baseline-070.mjs';
// Ignore the intentional scope selector and the income action moved to the calendar.
const labels=html=>html.replaceAll("摄影打野","零散收入").replaceAll("打野收入","零散收入").replaceAll("打野","零散").replaceAll("拍摄项目","预约项目").replaceAll("摄影师","主导人员");
const withoutScopeBar=html=>labels(html).replace(/<div class="ledger-scope segmented"[^]*?<\/div>/,'').replace(/<button type="button" data-income-new>[^]*?<\/button>/g,'').replace('<div class="ledger-quick-actions"></div>','');

// Frozen pre-refactor oracle protects financial semantics, including every
// detail and month. Seeded cases make failures reproducible.
function fixture(seed){
 const next=n=>{seed=(Math.imul(seed,1664525)+1013904223)>>>0;return seed%n;};
 const date=()=>`${2023+next(5)}-${String(1+next(12)).padStart(2,'0')}-${String(1+next(28)).padStart(2,'0')}`;
 const owners=['p','q','r'];
 const bookings=Array.from({length:90},(_,i)=>({id:`b${i}`,title:`主题 ${i}`,kind:next(8)?'shoot':'block',editable:next(7)!==0,photographerId:owners[next(3)],start:date()+'T10:00',status:['pending','confirmed','completed','cancelled'][next(4)],pricing:next(6)?{mode:['none','mutual','custom','package'][next(4)],totalCents:next(100000)}:null,costs:Array.from({length:next(4)},()=>({category:'场地',payee:'人员',status:next(2)?'paid':'unpaid',amountCents:next(30000)}))}));
 const payments=Array.from({length:260},(_,i)=>({id:`p${i}`,bookingId:`b${next(100)}`,photographerId:owners[next(3)],date:date(),type:next(4)?'receipt':'refund',method:['wechat','alipay','unknown',undefined][next(4)],amountCents:next(60000),notes:'跨期登记'}));
 const dailyIncome=Array.from({length:80},(_,i)=>({id:`d${i}`,ownerId:owners[next(3)],date:date(),amountCents:next(10000),wechatCents:next(5000),alipayCents:next(5000),events:[{action:'entry',wechatCents:999999}]}));
 return {bookings,payments,dailyIncome};
}
test('账本新旧实现逐字段一致：多角色、跨年收退款、取消成本及互勉',()=>{
 for(let seed=1;seed<=10;seed++)for(const user of [{role:'admin'},{role:'coordinator'},{role:'photographer',memberId:'p'},{role:'assistant',memberId:'p'},{role:'makeup',workRoles:['photographer'],memberId:'q'},null]){
  const state={...fixture(seed),user},before=structuredClone(state);
  for(const year of ['2024','2026'])assert.deepEqual(annualLedger(state,year),oldAnnual(state,year),`annual seed=${seed} role=${user?.role} year=${year}`);
  for(const [from,to] of [['2024-02-01','2024-02-29'],['2025-12-15','2026-03-12'],['2026-01-01','2026-12-31'],['2026-12-31','2026-01-01']])assert.deepEqual(ledgerModel(state,from,to),JSON.parse(labels(JSON.stringify(oldModel(state,from,to)))),`details seed=${seed} role=${user?.role} ${from}`);
  assert.deepEqual(state,before,'financial projection mutated the input');
 }
});
test('年度汇总保留闰日、首尾日、全历史净收款与无账号拒绝范围',()=>{
 const state={user:{role:'admin'},bookings:[{id:'b',kind:'shoot',editable:true,photographerId:'p',start:'2024-02-29T23:59',status:'cancelled',pricing:{mode:'custom',totalCents:999},costs:[{amountCents:200,status:'paid'}]}],payments:[{id:'early',bookingId:'b',photographerId:'p',date:'2023-12-31',type:'receipt',amountCents:1000},{id:'late',bookingId:'b',photographerId:'p',date:'2025-01-01',type:'refund',amountCents:400}],dailyIncome:[{date:'2024-01-01',amountCents:0,wechatCents:0,alipayCents:0},{date:'2024-12-31',amountCents:500,wechatCents:500,alipayCents:0}]};
 assert.deepEqual(annualLedger(state,2024),oldAnnual(state,2024));
 const feb=annualLedger(state,'2024')[1];assert.equal(feb.project,0);assert.equal(feb.projectNet,600);assert.equal(feb.cost,200);assert.equal(feb.net,0);
 for(const user of [null,{}, {role:'assistant',memberId:'p'}])assert.ok(annualLedger({...state,user},'2024').every(m=>Object.entries(m).every(([k,v])=>k==='month'||v===0)));
 for(const year of ['1999','2200','26','2026-01','bad'])assert.throws(()=>annualLedger(state,year));
});
test('年度汇总输入集合各扫描一次，切换数据和身份不复用投影',()=>{
 const input=fixture(12),counts={};
 const state={user:{role:'admin'}};
 for(const key of ['bookings','payments','dailyIncome']){counts[key]=0;state[key]=new Proxy(input[key],{get(target,p,receiver){if(typeof p==='string'&&/^\d+$/.test(p))counts[key]++;return Reflect.get(target,p,receiver);}});}
 assert.deepEqual(annualLedger(state,'2026'),oldAnnual({...input,user:state.user},'2026'));
 for(const key of Object.keys(counts))assert.equal(counts[key],input[key].length,key);
 state.user={role:'assistant',memberId:'p'};assert.ok(annualLedger(state,'2026').every(m=>m.count===0&&m.net===0));
 state.user={role:'admin'};state.bookings=[];state.payments=[];state.dailyIncome=[];assert.ok(annualLedger(state,'2026').every(m=>m.count===0&&m.net===0));
});
test('年度和月度页面与原版本输出一致，年页不构建隐藏明细',()=>{
 const input=fixture(42),esc=x=>String(x??'').replaceAll('<','&lt;'),counts={};
 const state={...input,user:{role:'admin'},customers:[]};
 for(const key of ['bookings','payments','dailyIncome']){counts[key]=0;state[key]=new Proxy(input[key],{get(target,p,receiver){if(typeof p==='string'&&/^\d+$/.test(p))counts[key]++;return Reflect.get(target,p,receiver);}});}
 const props={state,from:'2026-01-01',to:'2026-12-31',mode:'year',selectedMonth:12,metric:'profit',esc,money:n=>`¥${n/100}`,name:id=>id,manager:true};
 const actual=ledgerHTML(props);
 for(const key of Object.keys(counts))assert.equal(counts[key],input[key].length,`year HTML ${key}`);
 assert.equal(withoutScopeBar(actual),withoutScopeBar(oldHTML({...props,state:{...input,user:state.user,customers:[]}})));
 for(const mode of ['year','month','custom'])for(const tab of ['projects','cash'])for(const user of [{role:'admin'},{role:'photographer',memberId:'p'},{role:'assistant',memberId:'p'}]){
  const values={...props,mode,tab,state:{...input,user,customers:[]}};
  assert.equal(withoutScopeBar(ledgerHTML(values)),withoutScopeBar(oldHTML(values)),`${mode}/${tab}/${user.role}`);
 }
 // Titles and cost captions are only needed by detail rows. Summary rendering
 // must not access them merely to throw the generated rows away.
 const booking={id:'quiet',kind:'shoot',editable:true,photographerId:'p',start:'2026-12-15T10:00',status:'confirmed',pricing:{mode:'custom',totalCents:1000},get title(){throw Error('unused project caption read');},costs:[{amountCents:100,status:'paid',get category(){throw Error('unused cost caption read');}}]};
 assert.doesNotThrow(()=>ledgerHTML({...props,state:{user:{role:'admin'},bookings:[booking],payments:[{id:'payment',bookingId:'quiet',photographerId:'p',date:'2026-12-15',type:'receipt',amountCents:100}],dailyIncome:[]}}));
});
