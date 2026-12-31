import test from 'node:test';
import assert from 'node:assert/strict';
import {ledgerModel,annualLedger,ledgerHTML,ledgerExplanationHTML} from '../package/app/www/ledger.js';
import {workspaceHTML} from '../package/app/www/workflow.js';
const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const money=n=>'¥'+(n/100).toFixed(2);
const base={user:{role:'admin',memberId:'admin'},customers:[],bookings:[
 {id:'b',title:'拍摄项目',kind:'shoot',editable:true,photographerId:'p',start:'2026-12-15T10:00',status:'confirmed',pricing:{mode:'custom',totalCents:10000},costs:[{amountCents:1000,status:'paid',category:'场地'}]},
 {id:'old',title:'跨年项目',kind:'shoot',editable:true,photographerId:'q',start:'2025-12-31T10:00',status:'cancelled',pricing:{mode:'custom',totalCents:5000},costs:[{amountCents:200,status:'unpaid'}]},
],payments:[
 {id:'early',bookingId:'b',photographerId:'p',date:'2025-12-31',type:'receipt',method:'wechat',amountCents:4000},
 {id:'late',bookingId:'b',photographerId:'p',date:'2027-01-01',type:'refund',method:'alipay',amountCents:1000},
 {id:'current',bookingId:'b',photographerId:'p',date:'2026-12-15',type:'receipt',method:'alipay',amountCents:2000},
 {id:'old-payment',bookingId:'old',photographerId:'q',date:'2026-12-16',type:'receipt',amountCents:1000},
],dailyIncome:[
 {id:'daily',ownerId:'p',date:'2026-12-15',location:'海边',amountCents:5000,wechatCents:3000,alipayCents:2000,events:[{id:'entry',action:'entry',wechatCents:1000},{id:'total',action:'total',wechatCents:3000,alipayCents:2000}]},
 {id:'zero',ownerId:'p',date:'2026-12-16',location:'归零地点',amountCents:0,wechatCents:0,alipayCents:0,events:[{action:'entry',wechatCents:1000},{action:'total',wechatCents:0,alipayCents:0}]},
 {id:'other',ownerId:'q',date:'2026-12-15',location:'另一地点',amountCents:2000,wechatCents:0,alipayCents:2000},
 {id:'future',ownerId:'p',date:'2027-01-01',location:'跨年地点',amountCents:500,wechatCents:500,alipayCents:0},
]};
const props={state:base,from:'2026-12-01',to:'2026-12-31',mode:'month',esc,money,name:id=>'人员 '+id,manager:true};
test('单月和自定义区间各财务总计全部=拍摄项目+摄影打野，跨期项目已收保持全历史',()=>{
 for(const user of [base.user,{role:'member',workRoles:['photographer'],memberId:'p'},{role:'coordinator'}])for(const [from,to] of [['2026-12-01','2026-12-31'],['2025-12-31','2026-12-15'],['2026-12-15','2026-12-15'],['2026-12-16','2027-01-01']]){
  const state={...base,user},all=ledgerModel(state,from,to),projects=ledgerModel(state,from,to,'projects'),daily=ledgerModel(state,from,to,'daily');
  for(const key of Object.keys(all.total))assert.equal(all.total[key],projects.total[key]+daily.total[key],`${from}/${user.role}/${key}`);
  assert.deepEqual(all.projects,projects.projects);assert.deepEqual(all.daily,daily.daily);assert.deepEqual(projects.daily,[]);assert.deepEqual(daily.projects,[]);assert.ok(daily.cash.every(r=>r.type==='daily'));
 }
 const t=ledgerModel(base,'2026-12-01','2026-12-31','projects').total;
 assert.equal(t.projectNet,5000);assert.equal(t.due,5000);assert.equal(t.receipts,3000);assert.equal(t.refunds,0);
 assert.equal(ledgerModel(base,'2026-12-01','2026-12-31','daily').total.daily,7000,'events must not be added to their final rows');
 assert.deepEqual(ledgerModel(base,props.from,props.to,'unknown'),ledgerModel(base,props.from,props.to));
});
test('年度每月全部=拍摄+打野，打野不占项目单数且首尾日期不重复',()=>{
 for(const year of ['2025','2026','2027']){
  const all=annualLedger(base,year),projects=annualLedger(base,year,'projects'),daily=annualLedger(base,year,'daily');
  for(let i=0;i<12;i++)for(const key of Object.keys(all[i]).filter(key=>key!=='month'))assert.equal(all[i][key],projects[i][key]+daily[i][key],`${year}/${i}/${key}`);
  assert.ok(daily.every(row=>row.count===0&&row.cost===0&&row.due===0));
 }
 assert.equal(annualLedger(base,'2026','daily')[11].daily,7000);
 assert.equal(annualLedger(base,'2027','daily')[0].daily,500);
});
test('打野筛选保留地点排行、归零记录和原编辑动作，隐藏混合团队财务',()=>{
 const teamRows=[{name:'混合团队汇总',netCents:99999,costCents:99999}];
 const all=ledgerHTML({...props,teamRows});assert.ok(all.includes('混合团队汇总'));
 const daily=ledgerHTML({...props,scope:'daily',teamRows});
 for(const text of ['地点收入排行','每日记录','归零地点','data-income-edit="zero"','data-income-location="zero"','data-income-new','¥70.00'])assert.ok(daily.includes(text),text);
 assert.ok(!daily.includes('混合团队汇总'));assert.ok(!daily.includes('data-booking='));assert.ok(!daily.includes('data-ledger-tab='));assert.ok(!daily.includes('跨年地点'));
 const projects=ledgerHTML({...props,scope:'projects',teamRows});assert.ok(!projects.includes('混合团队汇总'));assert.ok(!projects.includes('data-income-edit='));
 const year=ledgerHTML({...props,from:'2026-01-01',mode:'year',scope:'daily'});
 assert.equal((year.match(/data-ledger-select-month=/g)||[]).length,12);
 for(const key of ['daily','wechat','alipay'])assert.ok(year.includes(`data-ledger-metric="${key}"`));
 for(const key of ['profit','project','cost','count'])assert.ok(!year.includes(`data-ledger-metric="${key}"`));
 assert.ok(year.includes('data-ledger-open-month="2026-01"'));assert.ok(year.includes('归零地点'));
 const explanation=ledgerExplanationHTML({...props,scope:'daily',kind:'received'});assert.ok(explanation.includes('¥70.00'));assert.ok(explanation.includes('不重复叠加'));
});
test('各筛选保留财务权限：本人范围、化妆助理不可见，不能用scope扩大业务范围',()=>{
 const own=ledgerModel({...base,user:{role:'member',workRoles:['photographer'],memberId:'p'}},props.from,props.to,'daily');assert.equal(own.total.daily,5000);assert.ok(own.daily.every(row=>row.ownerId==='p'));
 for(const role of ['assistant','makeup','member'])for(const scope of ['all','projects','daily']){
  const state={...base,user:{role,workRoles:['assistant','makeup'].includes(role)?[role]:[],memberId:'p'}},model=ledgerModel(state,props.from,props.to,scope);
  assert.ok(Object.values(model.total).every(n=>n===0));assert.deepEqual(model.projects,[]);assert.deepEqual(model.daily,[]);
  assert.ok(!ledgerHTML({...props,state,scope}).includes('归零地点'));
 }
});
test('筛选后的说明只解释当前口径，拍摄项目无打野加项且子范围无空团队汇总标题',()=>{
 for(const kind of ['received','cash','profit']){
  const project=ledgerExplanationHTML({...props,scope:'projects',kind});
  assert.ok(!project.includes('打野'));assert.ok(!project.includes('含打野'));
  const all=ledgerExplanationHTML({...props,scope:'all',kind});assert.ok(all.includes('打野'));
 }
 assert.ok(ledgerExplanationHTML({...props,scope:'projects',kind:'profit'}).includes('预计利润＝项目金额－已录成本'));
 assert.ok(ledgerExplanationHTML({...props,scope:'projects',kind:'cash'}).includes('本期项目收款'));
 for(const scope of ['projects','daily']){
  const html=ledgerHTML({...props,scope}),help=html.match(/<details class="ledger-help">([^]*?)<\/details>/)?.[1];
  assert.ok(help?.includes('<summary>统计说明</summary>'));assert.ok(!help.includes('团队汇总'));
  if(scope==='projects'){assert.ok(!help.includes('打野'));assert.ok(!html.includes('<br>打野'));}
 }
});
test('工作台仅保留团队经营设置工具，套餐归经营，移除底部已有导航及独立打野',()=>{
 for(const role of ['admin','photographer']){
  const html=workspaceHTML({state:{...base,user:{role,workRoles:role==='photographer'?['photographer']:[],name:'测试'}},esc,canSchedule:true,icons:{}});
  for(const target of ['schedule','customers','media','dailyIncome'])assert.ok(!html.includes(`data-nav="${target}"`));
  for(const target of ['team','revenue','packages','contracts','settings'])assert.ok(html.includes(`data-nav="${target}"`));
  const business=html.match(/<section data-tool-group><h3 class="phone-workspace-label">经营<\/h3>([^]*?)<\/section>/)?.[1];assert.ok(business?.includes('data-nav="packages"'));assert.ok(business?.includes('data-nav="revenue"'));
 }
 const crew=workspaceHTML({state:{user:{role:'assistant',name:'助手'}},esc,canSchedule:false,icons:{}});assert.ok(crew.includes('data-nav="team"'));assert.ok(!crew.includes('data-nav="packages"'));assert.ok(!crew.includes('data-nav="revenue"'));
});
