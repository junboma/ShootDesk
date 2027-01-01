import test from 'node:test';
import assert from 'node:assert/strict';
import { ledgerModel, annualLedger, ledgerHTML, ledgerExplanationHTML } from '../package/app/www/ledger.js';

const b=(id,start,total,extra={})=>({id,kind:'shoot',editable:true,title:id,photographerId:'p',start:start+'T09:00',status:'confirmed',pricing:{mode:'custom',totalCents:total},...extra});
const state={user:{role:'admin',memberId:'admin'},customers:[],bookings:[
 b('dec','2026-12-23',46000,{costs:[{category:'场地',amountCents:5000,status:'paid'},{category:'租赁',amountCents:2000,status:'unpaid'}]}),
 b('old','2026-11-01',10000),b('cancel','2026-12-24',99900,{status:'cancelled',costs:[{category:'已发生',amountCents:1000,status:'paid'}]}),
 b('unknown','2026-12-25',0,{pricing:{mode:'none',totalCents:0}}),b('other','2026-12-26',10000,{photographerId:'q'}),
],payments:[
 {id:'early',bookingId:'dec',photographerId:'p',date:'2026-11-30',type:'receipt',amountCents:10000,method:'wechat'},
 {id:'current',bookingId:'dec',photographerId:'p',date:'2026-12-23',type:'receipt',amountCents:28600,method:'alipay'},
 {id:'late',bookingId:'old',photographerId:'p',date:'2026-12-24',type:'receipt',amountCents:10000},
 {id:'refund',bookingId:'dec',photographerId:'p',date:'2026-12-24',type:'refund',amountCents:1000,method:'alipay'},
],dailyIncome:[{id:'wild',date:'2026-12-23',ownerId:'p',amountCents:20000,wechatCents:15000,alipayCents:5000,events:[{action:'entry',wechatCents:1000},{action:'total',wechatCents:15000,alipayCents:5000}]}]};

test('项目账本含跨期已收，流水按收款日期，零散只计最终总额',()=>{
 const model=ledgerModel(state,'2026-12-01','2026-12-31'),t=model.total;
 assert.equal(t.project,56000);assert.equal(t.count,3);assert.equal(t.unpriced,1);
 assert.equal(t.projectNet,37600);assert.equal(t.due,18400);
 assert.equal(t.cost,8000);assert.equal(t.profit,68000);
 assert.equal(t.receipts,58600);assert.equal(t.refunds,1000);assert.equal(t.net,57600);
 assert.equal(t.wechat,15000);assert.equal(t.alipay,32600);assert.equal(t.unknown,10000);
 assert.equal(t.balance,51600);assert.equal(t.paidCost,6000);assert.equal(t.unpaidCost,2000);
 assert.equal(model.cash.filter(row=>row.type==='daily').length,1);
 assert.ok(!model.cash.some(row=>row.id==='early'));
 assert.ok(model.cash.some(row=>row.id==='late'));
 assert.equal(model.projects.find(row=>row.id==='cancel').due,0);
});

test('摄影师仅统计本人，协作人员即使收到额外字段也不显示财务',()=>{
 const photographer={...state,user:{role:'member',workRoles:['photographer'],memberId:'p'}};
 const model=ledgerModel(photographer,'2026-12-01','2026-12-31');
 assert.equal(model.total.project,46000);assert.equal(model.total.count,2);
 assert.ok(!model.projects.some(row=>row.id==='other'));
 const crew=ledgerModel({...state,user:{role:'assistant',memberId:'p'}},'2026-12-01','2026-12-31');
 assert.equal(crew.total.net,0);assert.equal(crew.projects.length,0);assert.equal(crew.daily.length,0);
});

test('年度12个月可逐月核对，负利润保留，不把零散当预约单量',()=>{
 const months=annualLedger(state,'2026');assert.equal(months.length,12);
 assert.equal(months[11].profit,68000);assert.equal(months[11].daily,20000);assert.equal(months[11].count,3);
 assert.equal(months[10].project,10000);assert.equal(months[0].net,0);
 const loss=ledgerModel({...state,bookings:[b('loss','2026-12-01',0,{costs:[{amountCents:100,status:'unpaid'}]})],payments:[],dailyIncome:[]},'2026-12-01','2026-12-31');
 assert.equal(loss.total.profit,-100);assert.equal(loss.total.balance,0);
});

const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const props={state,from:'2026-12-01',to:'2026-12-31',mode:'month',esc,money:n=>'¥'+(n/100).toFixed(2),name:()=>'<人员>',manager:true};
test('已收卡片包含零散且列明来源，计算说明提供实际公式金额',()=>{
 const input={...state,bookings:[],payments:[],dailyIncome:[{id:'d',ownerId:'admin',date:'2026-12-28',amountCents:12000,wechatCents:12000,alipayCents:0}]};
 const html=ledgerHTML({...props,state:input});
 assert.ok(html.includes('本月已收</span><strong>¥120.00'));
 assert.ok(html.includes('项目 ¥0.00<br>零散 ¥120.00'));
 assert.ok(html.includes('data-ledger-explain="profit"'));assert.ok(html.includes('data-ledger-explain="received"'));
 const cash=ledgerHTML({...props,state:input,tab:'cash'});assert.ok(cash.includes('data-ledger-explain="cash"'));
 for(const kind of ['cash','profit','received']){
  const text=ledgerExplanationHTML({...props,state:input,kind});assert.ok(text.includes('¥120.00'));assert.ok(text.includes('零散'));
 }
 const text=ledgerExplanationHTML({...props,kind:'cash'});assert.ok(text.includes('¥516.00'));assert.ok(text.includes('¥60.00'));assert.ok(text.includes('¥10.00'));
});
test('简洁账本只展示当前页签，项目与收支可操作且转义用户内容',()=>{
 const input={...state,bookings:[b('x','2026-12-01',100,{title:'<script>危险</script>'})],payments:[],dailyIncome:[]};
 const html=ledgerHTML({...props,state:input});
 assert.ok(html.includes('data-ledger-tab="projects"'));assert.ok(html.includes('预计利润'));
 assert.ok(html.includes('&lt;script&gt;'));assert.ok(!html.includes('<script>危险'));
 assert.ok(html.includes('data-payment-booking="x"'));assert.ok(html.includes('data-edit-booking="x"'));
 assert.ok(!html.includes('<table'));
 const readonly=ledgerHTML({...props,manager:false});assert.ok(!readonly.includes('data-payment-booking'));assert.ok(!readonly.includes('data-ledger-pick'));
 const cash=ledgerHTML({...props,tab:'cash'});assert.ok(cash.includes('收支结余'));assert.ok(cash.includes('data-income-edit="wild"'));assert.ok(cash.includes('&lt;人员&gt;'));assert.ok(!cash.includes('ledger-project-link'));
 const year=ledgerHTML({...props,mode:'year',from:'2026-01-01',selectedMonth:12});
 assert.equal((year.match(/data-ledger-select-month=/g)||[]).length,12);assert.ok(year.includes('data-ledger-open-month="2026-12"'));assert.ok(year.includes('2026 年经营总览'));
});
