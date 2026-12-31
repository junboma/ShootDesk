import {canManage,canShoot} from './people.js';
import { revenuePeriodRange, revenuePeriodHTML } from './mobile.js';
import { paymentMethodName, incomeLocationStatsHTML, dailyIncomeRowsHTML } from './daily-income.js';

const value=(row,key)=>Number(row?.[key] || 0);
const inPeriod=(day,from,to)=>day>=from && day<=to;
export const ledgerScopes={all:'全部业务',projects:'拍摄项目',daily:'摄影打野'};
const validScope=scope=>Object.hasOwn(ledgerScopes,scope)?scope:'all';
// Permission filtering and lifetime project receipts belong to this module;
// monthly details and annual totals use the same financial rules.
function ledgerSource(state,scope='all'){
 scope=validScope(scope);
 const allowed=canShoot(state?.user);
 const manage=['admin','coordinator'].includes(state?.user?.role);
 const owns=row=>allowed && (manage || row.photographerId===state.user.memberId);
 const bookings=scope==='daily'?[]:(state.bookings || []).filter(b=>b.kind==='shoot' && b.editable && owns(b));
 const ids=new Set(bookings.map(b=>b.id));
 const payments=scope==='daily'?[]:(state.payments || []).filter(p=>owns(p) && ids.has(p.bookingId));
 const daily=scope==='projects'?[]:(state.dailyIncome || []).filter(row=>allowed && (manage || row.ownerId===state.user.memberId));
 const nets=new Map();
 for(const p of payments)nets.set(p.bookingId,(nets.get(p.bookingId)||0)+(p.type==='refund'?-1:1)*p.amountCents);
 return {bookings,payments,daily,nets};
}
function projectAmounts(b,nets){
 const cancelled=b.status==='cancelled',priced=!!b.pricing && !['none'].includes(b.pricing.mode),quoted=cancelled?0:value(b.pricing,'totalCents');
 const cost=(b.costs || []).reduce((sum,row)=>sum+row.amountCents,0),net=nets.get(b.id)||0;
 return {quoted,priced,net,cost,profit:quoted-cost,due:cancelled||!priced?0:Math.max(0,quoted-net)};
}
function ledgerTotal(){
 return {project:0,cost:0,projectNet:0,due:0,daily:0,receipts:0,refunds:0,paidCost:0,unpaidCost:0,unpriced:0,count:0,wechat:0,alipay:0,unknown:0};
}
function addProject(total,b,amounts){
 total.project+=amounts.quoted;total.cost+=amounts.cost;total.projectNet+=amounts.net;total.due+=amounts.due;
 if(b.status!=='cancelled'){total.count++;if(!amounts.priced)total.unpriced++;}
 for(const row of b.costs || [])total[row.status==='paid'?'paidCost':'unpaidCost']+=row.amountCents;
}
function addPayment(total,p){
 total[p.type==='refund'?'refunds':'receipts']+=p.amountCents;
 total[['wechat','alipay'].includes(p.method)?p.method:'unknown']+=(p.type==='refund'?-1:1)*p.amountCents;
}
function addDaily(total,row){
 total.daily+=row.amountCents;total.receipts+=row.amountCents;total.wechat+=row.wechatCents;total.alipay+=row.alipayCents;
}
function finishTotal(total){
 total.profit=total.project+total.daily-total.cost;
 total.net=total.receipts-total.refunds;
 total.balance=total.net-total.paidCost;
 return total;
}
export function ledgerModel(state,from,to,scope='all'){
 return periodLedger(ledgerSource(state,scope),from,to,true);
}
function periodLedger({bookings,payments,daily:allDaily,nets},from,to,details){
 const projects=[],daily=[],cash=[];
 const total=ledgerTotal();
 for(const b of bookings){
  if(!inPeriod(b.start.slice(0,10),from,to))continue;
  const amounts=projectAmounts(b,nets);
  addProject(total,b,amounts);
  if(!details)continue;
  projects.push({...b,...amounts});
  for(const [i,row]of (b.costs || []).entries()){
   cash.push({id:`cost-${b.id}-${i}`,date:b.start.slice(0,10),title:row.category+' · '+b.title,detail:`${row.status==='paid'?'已付成本':'待付成本'} · 按拍摄日期归属${row.payee?' · '+row.payee:''}`,amount:-row.amountCents,type:row.status==='paid'?'cost':'unpaid',bookingId:b.id,ownerId:b.photographerId});
  }
 }
 const byId=details?new Map(bookings.map(b=>[b.id,b])):null;
 for(const p of payments){
  if(!inPeriod(p.date,from,to))continue;
  addPayment(total,p);
  if(!details)continue;
  const sign=p.type==='refund'?-1:1,amount=sign*p.amountCents;
  cash.push({id:p.id,date:p.date,title:(p.type==='refund'?'退款':'收款')+' · '+byId.get(p.bookingId).title,detail:paymentMethodName(p.method)+(p.notes?' · '+p.notes:''),amount,type:p.type,bookingId:p.bookingId,ownerId:p.photographerId});
 }
 for(const row of allDaily){
  if(!inPeriod(row.date,from,to))continue;
  addDaily(total,row);
  if(!details)continue;
  daily.push(row);
  if(row.amountCents>0)cash.push({id:row.id,date:row.date,title:'摄影打野',detail:(row.location || '未填地点')+' · 当天最终合计 · 微信＋支付宝',amount:row.amountCents,type:'daily',incomeId:row.id,ownerId:row.ownerId});
 }
 finishTotal(total);
 projects.sort((a,b)=>b.start.localeCompare(a.start));
 cash.sort((a,b)=>b.date.localeCompare(a.date)||a.id.localeCompare(b.id));
 return {projects,daily,total,cash};
}
export function annualLedger(state,year,scope='all'){
 return annualPeriods(ledgerSource(state,scope),year);
}
function annualPeriods({bookings,payments,daily,nets},year){
 const periods=Array.from({length:12},(_,i)=>{
  const month=`${year}-${String(i+1).padStart(2,'0')}`,range=revenuePeriodRange('month',month);
  return {month,range,total:ledgerTotal()};
 });
 const byMonth=new Map(periods.map(p=>[p.month,p]));
 const totalFor=day=>{
  const p=byMonth.get(day?.slice(0,7));
  return p&&inPeriod(day,p.range.from,p.range.to)?p.total:null;
 };
 for(const b of bookings){const t=totalFor(b.start.slice(0,10));if(t)addProject(t,b,projectAmounts(b,nets));}
 for(const p of payments){const t=totalFor(p.date);if(t)addPayment(t,p);}
 for(const row of daily){const t=totalFor(row.date);if(t)addDaily(t,row);}
 return periods.map(p=>({month:p.month,...finishTotal(p.total)}));
}
export function ledgerExplanationHTML({state,from,to,kind,scope='all',esc,money}){
 scope=validScope(scope);
 const t=ledgerModel(state,from,to,scope).total;
 const amount=n=>esc(money(n));
 const row=(label,n)=>`<div><dt>${label}</dt><dd>${amount(n)}</dd></div>`;
 const range=`<p class="hint">统计区间：${esc(from)} 至 ${esc(to)}</p>`;
 if(scope==='daily')return `${range}<p>摄影打野收入＝所选日期内各人员、各地点的最终合计。</p><dl class="ledger-explanation">${row('微信',t.wechat)}${row('支付宝',t.alipay)}${row('打野收入',t.daily)}</dl><p class="hint">不重复叠加早先逐单或日结登记流水；不包含拍摄项目收退款。同一天不同地点分别记录，归零历史仍可核对。</p>`;
 if(scope==='projects'){
  if(kind==='received')return `${range}<p>已收＝所选拍摄日期内项目的累计净收款。</p><dl class="ledger-explanation">${row('项目累计净收款',t.projectNet)}${row('合计已收',t.projectNet)}</dl><p class="hint">包含这些项目跨日期的收款减退款；本期实际发生的收退款请查看「收支明细」。</p>`;
  if(kind==='cash')return `${range}<p>收支结余＝本期项目收款－本期项目退款－已付成本。</p><dl class="ledger-explanation">${row('本期项目收款',t.receipts)}${row('减：本期项目退款',t.refunds)}${row('减：已付成本',t.paidCost)}${row('收支结余',t.balance)}</dl><p class="hint">项目收退款按实际发生日期筛选，成本按拍摄日期归属。待付成本 ${amount(t.unpaidCost)} 尚未扣除；此结余不代表银行余额。</p>`;
  return `${range}<p>预计利润＝项目金额－已录成本。</p><dl class="ledger-explanation">${row('项目金额',t.project)}${row('减：已录成本',t.cost)}${row('预计利润',t.profit)}</dl><p class="hint">项目金额排除已取消项目；成本包含已付、待付及取消项目已录成本。未录成本尚未扣除，预计利润不代表已收款。</p>`;
 }
 if(kind==='received')return `${range}<p>已收＝所选拍摄日期内项目的累计净收款＋本期打野收入。</p><dl class="ledger-explanation">${row('项目累计净收款',t.projectNet)}${row('打野收入',t.daily)}${row('合计已收',t.projectNet+t.daily)}</dl><p class="hint">项目收款含这些项目跨日期的收款减退款；打野只计算当天最终合计。若要查看本期实际发生的收款，请切换「收支明细」。</p>`;
 if(kind==='cash')return `${range}<p>收支结余＝本期收款－本期退款－已付成本。</p><dl class="ledger-explanation">${row('本期收款（含打野）',t.receipts)}${row('减：本期退款',t.refunds)}${row('减：已付成本',t.paidCost)}${row('收支结余',t.balance)}</dl><p class="hint">收退款按实际发生日期筛选；成本按拍摄日期归属，只有标为已付的成本才扣除。待付成本 ${amount(t.unpaidCost)} 尚未扣除。此结余不代表微信、支付宝账户余额。</p>`;
 return `${range}<p>预计利润＝项目金额＋打野收入－已录成本。</p><dl class="ledger-explanation">${row('项目金额',t.project)}${row('加：打野收入',t.daily)}${row('减：已录成本',t.cost)}${row('预计利润',t.profit)}</dl><p class="hint">项目金额按拍摄日期统计，排除已取消项目；成本包含已付、待付及取消项目已录成本。未录成本尚未扣除，预计利润不代表已收款。</p>`;
}
export function ledgerHTML({state,from,to,mode,tab='projects',metric='profit',scope='all',selectedMonth=1,esc,money,name,manager,teamRows=[]}){
 scope=validScope(scope);
 const isYear=mode==='year',source=ledgerSource(state,scope),model=periodLedger(source,from,to,!isYear),t=model.total,year=from.slice(0,4),period=isYear?'本年':mode==='month'?'本月':'本期';
 const periodDaily=scope==='daily'?(isYear?source.daily.filter(row=>inPeriod(row.date,from,to)):model.daily):[];
 const dailySummary=()=>`<section class="ledger-hero"><div class="ledger-hero-main"><div class="ledger-caption">摄影打野收入<button type="button" class="ledger-info-button" data-ledger-explain="received" aria-label="查看摄影打野收入计算说明">ⓘ</button></div><strong class="ledger-main-number">${esc(money(t.daily))}</strong><p>按人员、日期和地点的最终合计</p><p>${new Set(periodDaily.map(row=>row.date)).size} 天 · ${periodDaily.length} 份记录</p></div><div class="ledger-hero-side"><div class="income-wechat"><span>微信收入</span><strong>${esc(money(t.wechat))}</strong></div><div class="income-alipay"><span>支付宝收入</span><strong>${esc(money(t.alipay))}</strong></div></div></section>`;
 const dailyView=()=>`<div class="income-page">${incomeLocationStatsHTML(periodDaily,{esc,money})}<section class="panel income-history"><div class="income-history-heading"><h2>每日记录</h2><small>${new Set(periodDaily.map(row=>row.date)).size} 天 · ${periodDaily.length} 份记录</small></div>${dailyIncomeRowsHTML(periodDaily,{esc,money,name})}</section></div>`;
 const selected=Math.max(1,Math.min(12,Number(selectedMonth)||1));
 const scopeBar=`<div class="ledger-scope segmented" role="group" aria-label="营业统计业务范围">${Object.entries(ledgerScopes).map(([value,label])=>`<button type="button" data-ledger-scope="${value}" aria-pressed="${scope===value}" class="${scope===value?'active':''}">${label}</button>`).join('')}</div>`;
 const summary=(cash=false)=>scope==='daily'?dailySummary():`<section class="ledger-hero"><div class="ledger-hero-main"><div class="ledger-caption">${cash?'收支结余':'预计利润'}<button type="button" class="ledger-info-button" data-ledger-explain="${cash?'cash':'profit'}" aria-label="查看${cash?'收支结余':'预计利润'}计算说明">ⓘ</button></div><strong class="ledger-main-number">${esc(money(cash?t.balance:t.profit))}</strong><p>${cash?'本期净收款':'项目金额'} <b>${esc(money(cash?t.net:t.project))}</b></p>${t.daily&&!cash?`<p>打野收入 <b>${esc(money(t.daily))}</b></p>`:''}<p>${cash?'已付成本':'已录成本'} <b>${esc(money(cash?t.paidCost:t.cost))}</b></p></div><div class="ledger-hero-side"><div><span>${cash?'本期收款':period+'已收'}</span><strong>${esc(money(cash?t.receipts:t.projectNet+t.daily))}</strong>${!cash?`<small class="ledger-received-breakdown">项目 ${esc(money(t.projectNet))}${scope==='all'?`<br>打野 ${esc(money(t.daily))}`:''}</small><button type="button" class="ledger-received-help" data-ledger-explain="received" aria-label="查看已收计算说明">查看口径 ›</button>`:''}</div><div><span>${cash?'本期退款':'项目待收'}</span><strong class="${!cash&&t.due?'ledger-warm':''}">${esc(money(cash?t.refunds:t.due))}</strong></div></div></section>`;
 const projectCard=b=>`<article class="ledger-project"><button type="button" class="ledger-project-link" data-booking="${esc(b.id)}"><div><strong>${esc(b.title)}</strong><p>${esc(state.customers?.find(c=>c.id===b.customerId)?.name || '未关联客户')} · ${esc(b.start.slice(0,10))}</p><small>${b.status==='cancelled'?'已取消 · 请核对结算':!b.priced?'未报价':b.pricing?.mode==='mutual'?'互勉':b.due?'待收款 '+esc(money(b.due)):'已收全款'}<span> · ${b.cost?`成本 ${esc(money(b.cost))}`:'成本未记'}</span></small></div><div class="ledger-project-profit"><span>预计利润</span><b>${esc(money(b.profit))}</b><span aria-hidden="true">›</span></div></button>${manager?`<div class="ledger-project-actions"><button type="button" data-payment-booking="${esc(b.id)}">记收款</button><button type="button" data-edit-booking="${esc(b.id)}">记成本</button></div>`:''}</article>`;
 const dailyCards=model.daily.filter(row=>row.amountCents>0).map(row=>`<button type="button" class="ledger-flow ledger-daily" data-income-edit="${esc(row.id)}"><span class="ledger-flow-icon">野</span><span><strong>摄影打野 · ${esc(row.location || '未填地点')}</strong><small>${esc(row.date)} · 微信 ${esc(money(row.wechatCents))} / 支付宝 ${esc(money(row.alipayCents))}</small></span><b>+${esc(money(row.amountCents))}</b><span>›</span></button>`).join('');
 let lastDay='';
 const flows=model.cash.map(row=>{
  const header=lastDay===row.date?'':`<h3 class="ledger-day-label">${esc(row.date)}</h3>`;lastDay=row.date;
  return `${header}<button type="button" class="ledger-flow" ${row.incomeId?`data-income-edit="${esc(row.incomeId)}"`:`data-booking="${esc(row.bookingId)}"`}><span class="ledger-flow-icon ${row.amount<0?'ledger-expense':''}">${row.type==='daily'?'野':row.type==='unpaid'?'待':row.amount<0?'出':'收'}</span><span><strong>${esc(row.title)}</strong><small>${esc(name(row.ownerId))} · ${esc(row.detail)}</small></span><b>${row.amount<0?'−':'+'}${esc(money(Math.abs(row.amount)))}</b></button>`;
 }).join('');
 const monthly=()=>scope==='daily'?`${summary()}${dailyView()}`:`${summary(tab==='cash')}${t.unpriced?`<p class="ledger-note">${t.unpriced} 单未报价，暂未计入项目金额。</p>`:''}${tab==='projects'?`<div class="ledger-section-heading"><h2>${period}项目 <span>· ${t.count}</span></h2><small>按拍摄日期</small></div><div class="ledger-projects">${model.projects.map(projectCard).join('') || '<p class="ledger-empty">本期没有拍摄项目</p>'}</div>${dailyCards?`<div class="ledger-section-heading"><h2>摄影打野</h2><small>已计入收入 ${esc(money(t.daily))}</small></div>${dailyCards}`:''}`:`<div class="ledger-channels"><span class="income-wechat">微信 <b>${esc(money(t.wechat))}</b></span><span class="income-alipay">支付宝 <b>${esc(money(t.alipay))}</b></span>${t.unknown?`<span>未记录 <b>${esc(money(t.unknown))}</b></span>`:''}</div><div class="ledger-section-heading"><h2>收支记录 <span>· ${model.cash.length}</span></h2><small>收款按发生日期</small></div>${flows || '<p class="ledger-empty">本期暂无收支记录</p>'}${t.unpaidCost?`<p class="ledger-note">待付成本 ${esc(money(t.unpaidCost))}，尚未扣入收支结余。</p>`:''}`}`;
 const annual=()=>{
  const months=annualPeriods(source,year),metrics=scope==='daily'?[['daily','打野收入'],['wechat','微信收入'],['alipay','支付宝收入']]:[['profit','预计利润'],['project','项目金额'],['cost','项目成本'],['count','单量']],key=metrics.some(([key])=>key===metric)?metric:metrics[0][0],max=Math.max(1,...months.map(row=>Math.abs(row[key]))),active=months[selected-1],label=metrics.find(([id])=>id===key)[1];
  return `${summary()}<section class="ledger-year-chart"><div class="ledger-chart-tabs" role="group" aria-label="年度对比指标">${metrics.map(([id,text])=>`<button type="button" data-ledger-metric="${id}" class="${key===id?'active':''}" aria-pressed="${key===id}">${text}</button>`).join('')}</div><div class="ledger-chart-heading"><span>${selected}月${label}</span><b>${key==='count'?active[key]+' 单':esc(money(active[key]))}</b></div>${months.map((row,i)=>`<button type="button" class="ledger-month-bar ${selected===i+1?'active':''}" data-ledger-select-month="${i+1}" aria-pressed="${selected===i+1}"><span>${i+1}月</span><span class="ledger-bar-track"><i class="${row[key]<0?'negative':''}" style="width:${Math.abs(row[key])/max*100}%"></i></span><span>${row.count===0&&row.daily===0&&row.cost===0&&row.net===0?'无记录':key==='count'?row[key]+' 单':esc(money(row[key]))}</span></button>`).join('')}</section><button type="button" class="button primary ledger-month-open" data-ledger-open-month="${esc(active.month)}">查看 ${selected} 月${scope==='daily'?'打野收入':'项目与收支'} ›</button>${scope==='daily'?dailyView():''}`;
 };
 return `<div class="ledger"><div class="ledger-title"><div><span class="ledger-eyebrow">STUDIO LEDGER</span><h2>${isYear?year+' 年经营总览':'经营 · 账本'}</h2></div><small>${!canManage(state.user)?'本人业务':'工作室业务'}</small></div><div class="ledger-controls"><div class="ledger-period">${mode!=='custom'?'<button type="button" class="ledger-period-arrow" data-ledger-shift="-1" aria-label="上一统计期">‹</button>':''}${revenuePeriodHTML({mode,from,to,esc})}${mode!=='custom'?'<button type="button" class="ledger-period-arrow" data-ledger-shift="1" aria-label="下一统计期">›</button>':''}</div>${!isYear?`<div class="ledger-quick-actions">${manager&&scope!=='daily'?'<button type="button" data-ledger-pick="receipt"><span>↙</span>记收款</button><button type="button" data-ledger-pick="cost"><span>▤</span>记成本</button>':''}<button type="button" data-income-new><span>＋</span>打野收入</button></div>`:''}</div>${scopeBar}${!isYear&&scope!=='daily'?`<div class="ledger-tabs" role="tablist" aria-label="账本视图"><button type="button" role="tab" data-ledger-tab="projects" aria-selected="${tab==='projects'}" class="${tab==='projects'?'active':''}">项目账本</button><button type="button" role="tab" data-ledger-tab="cash" aria-selected="${tab==='cash'}" class="${tab==='cash'?'active':''}">收支明细</button></div>`:''}${isYear?annual():monthly()}<details class="ledger-help"><summary>${scope==='all'?'统计说明与团队汇总':'统计说明'}</summary>${scope==='all'&&teamRows.length?`<div class="ledger-team">${teamRows.map(row=>`<p><b>${esc(row.name)}</b>净收款 ${esc(money(row.netCents))} · 已录成本 ${esc(money(row.costCents))}</p>`).join('')}</div>`:''}${scope==='daily'?'<p>打野按所选日期的最终收入统计，不重复叠加逐单与日结历史；同一天不同地点分别保留。请勿重复登记已在拍摄预约中记过的收入。</p>':scope==='projects'?'<p>仅统计拍摄项目。项目金额和成本按拍摄日期归属，项目已收含跨日期累计净收款；预计利润＝项目金额－已录成本，未录成本未扣除。</p><p>收支明细中的收退款按实际登记日期统计；已付成本才扣入收支结余，待付仅列示。取消预约不会自动退款。</p>':`<p>项目按拍摄日期归属；项目已收含该项目跨日期的累计收退款。打野为当天最终合计，不再叠加早先逐单记录。预计利润＝项目金额＋打野收入－已录成本，未录成本未扣除。</p><p>收支明细按实际收退款日期统计；成本目前按拍摄日期归属，已付才扣入收支结余，待付仅列示。收支结余不代表银行余额；取消预约不会自动退款。</p>`}<p>微信 ${esc(money(t.wechat))} · 支付宝 ${esc(money(t.alipay))}${t.unknown?' · 未记录 '+esc(money(t.unknown)):''}，为本期渠道净收款。</p></details></div>`;
}
