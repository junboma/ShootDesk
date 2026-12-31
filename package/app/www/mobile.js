import {shootCardHTML} from './shoot-card.js';
import { colorVariables } from './payment-methods.js';
import { shootTagColor } from './booking-tags.js';
import { lunarDate } from './lunar.js';
import { workspaceHTML } from './workflow.js';
const paymentMethodName = method => ({wechat:'微信',alipay:'支付宝',unknown:'未记录'})[method] || '未记录';
import { bookingMoney, bookingCrewText, paymentTotals } from './booking-view.js';

// A total event replaces the earlier entries, so their order count is unknown.
// Entries after that event are known extra orders; preserve both units.
export function incomeCalendarCounts(rows=[]) {
  let orders=0,settlements=0,amount=0;
  for(const row of rows){
    if(!(row.amountCents>0))continue;
    let count=0,total=false;
    for(const event of row.events || []){
      if(event.moved)continue;
      if(event.action==='total'){count=0;total=(event.wechatCents || 0)+(event.alipayCents || 0)>0;}
      else if(event.action==='entry')count++;
    }
    orders+=count;settlements+=total || !row.events?.length?1:0;amount+=row.amountCents;
  }
  return {orders,settlements,amount};
}
export function calendarCountLabel(counts,base=0) {
  const orders=base+counts.orders;
  return `${orders?orders+'单':counts.settlements?'':'0单'}${counts.settlements?(orders?'＋':'')+counts.settlements+'日结':''}`;
}
export function dayIncomeSummary(day,payments,incomeRows,photographer=''){
 const project=payments.filter(p=>p.date===day&&(!photographer||p.photographerId===photographer)).reduce((sum,p)=>sum+(p.type==='refund'?-p.amountCents:p.amountCents),0);
 const field=incomeRows.filter(row=>row.date===day&&(!photographer||row.ownerId===photographer)).reduce((sum,row)=>sum+row.amountCents,0);
 return {project,field,total:project+field};
}

export function calendarStatusMatches(b, status, payments = []) {
  if(b.kind==='income')return b.amountCents>0 && ['', 'completed','paid'].includes(status);
  if (!status) return true;
  if (!['due', 'paid'].includes(status)) return b.kind === 'shoot' && b.status === status;
  if (!b.editable || b.kind !== 'shoot' || b.status === 'cancelled' || !b.pricing || ['none', 'mutual'].includes(b.pricing.mode) || b.pricing.totalCents <= 0) return false;
  const money = bookingMoney(b, payments);
  return status === 'due' ? money.due > 0 : money.net >= money.total;
}

export function calendarStatusHTML(rows, selected, payments, esc, financial = true, incomeRows=[]) {
  const totals = financial ? paymentTotals(payments) : new Map();
  const income=incomeCalendarCounts(financial?incomeRows:[]),hasIncome=income.amount>0;
  const options = [['',hasIncome?'全部记录':'全部预约'],['pending','待确认'],['confirmed','已确认'],['completed','已完成'],...(financial ? [['due','待收款'],['paid','已全款']] : [])];
  const countFor=key=>{
    const base=rows.filter(b=>calendarStatusMatches(b,key,totals)).length;
    return hasIncome&&['completed','paid'].includes(key)?calendarCountLabel(income,base):base;
  };
  return `<div class="calendar-status-bar" aria-label="日历状态筛选">${options.map(([key,label]) => `<button type="button" class="calendar-status ${key || 'all'} ${selected === key ? 'active' : ''}" data-calendar-status="${key}" aria-pressed="${selected === key}">${label}${key ? `<span>${countFor(key) || ''}</span>` : ''}</button>`).join('')}</div>`;
}

export function calendarMonthSummaryHTML(rows, esc, money, financial = true, incomeRows=[]) {
  const income=incomeCalendarCounts(financial?incomeRows:[]);
  const shoots = rows.filter(b => b.kind === 'shoot' && b.status !== 'cancelled');
  const priced = shoots.filter(b => b.editable && b.pricing && b.pricing.mode !== 'none');
  const unpriced = shoots.filter(b => b.editable && (!b.pricing || b.pricing.mode === 'none')).length;
  const tag = financial ? 'button' : 'div';
  return `<${tag} ${financial ? 'type="button" data-calendar-revenue aria-label="查看本月营业额统计"' : ''} class="calendar-month-summary" title="本月预约与打野，排除已取消；日结不推测单数；合计金额为预约报价＋打野实收，并非全部实收${unpriced ? `；另有 ${unpriced} 单未报价` : ''}"><span>本月 <b>${income.amount?calendarCountLabel(income,shoots.length):shoots.length+' 单'}</b></span>${financial ? `<span>${income.amount?'合计':'约定'} <b>${esc(money(priced.reduce((sum,b) => sum + (b.pricing.totalCents || 0),0)+income.amount))}</b></span>` : ''}</${tag}>`;
}

export function calendarTagsHTML(rows, esc, colors={}, hasIncome=false) {
  const limit=hasIncome?1:2;
  const incomeLabel=typeof hasIncome==='object'?'打野'+(hasIncome.settlements?'':hasIncome.orders+'单'):'打野';

  return `<span class="calendar-shoot-tags">${rows.slice(0,limit).map(b => {
    const label = b.kind === 'block' ? '休息' : b.category || (b.editable || b.assigned ? '拍摄' : '团队拍摄');
    return `<span class="calendar-shoot-tag ${b.status === 'cancelled' ? 'is-cancelled' : ''}" style="${colorVariables(b.kind === 'block' ? '#7d8983' : shootTagColor(label,colors),'--tag-color')}" title="${esc(label)}">${esc(label)}</span>`;
  }).join('')}${hasIncome?`<span class="calendar-shoot-tag calendar-income-tag" style="--tag-color:#b17a35" title="${typeof hasIncome==='object'?'打野：'+calendarCountLabel(hasIncome):'当天已记录摄影打野收入'}">${incomeLabel}</span>`:''}${rows.length > limit ? `<small class="calendar-tag-more">＋${rows.length-limit}项</small>` : ''}</span>`;
}
// Phone presentation is separate from the desktop calendar and tables.
const utcDate = day => new Date(day + 'T00:00:00Z');
const key = date => date.toISOString().slice(0, 10);
const shift = (day, n) => { const date = utcDate(day); date.setUTCDate(date.getUTCDate() + n); return key(date); };

export function monthCells(anchor) {
  const first = anchor.slice(0, 7) + '-01', date = utcDate(first);
  const last = key(new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth() + 1, 0)));
  const offset = (date.getUTCDay() + 6) % 7;
  const count = Math.ceil((offset + Number(last.slice(8))) / 7) * 7;
  return Array.from({ length: count }, (_, i) => shift(first, i - offset));
}

export function calendarGridHTML(anchor, renderDay) {
  return `<div class="phone-calendar"><div class="phone-weekdays">${['一','二','三','四','五','六','日'].map(day=>`<span>${day}</span>`).join('')}</div><div class="phone-month-grid">${monthCells(anchor).map(renderDay).join('')}</div></div>`;
}

export function mobileAgendaHTML(rows, { esc, color, name, customer, statusNames, incomePlaces={}, emptyText = '当天暂无安排', groupDays = false }) {
  if (!rows.length) return `<div class="phone-empty"><span aria-hidden="true">✓</span><strong>${esc(emptyText)}</strong><p>切换日期或筛选条件，查看其他安排。</p></div>`;
  let previous = '';
  return `<div class="phone-agenda">${rows.map(b => {
    const day = b.start.slice(0, 10), heading = groupDays && day !== previous ? `<h3 class="phone-agenda-date">${Number(day.slice(5, 7))} 月 ${Number(day.slice(8))} 日 · 周${'日一二三四五六'[utcDate(day).getUTCDay()]}${lunarDate(day) ? ' · ' + esc(lunarDate(day).full) : ''}</h3>` : '';
    previous = day;
    if(b.kind==='income'){
      const counts=incomeCalendarCounts([b]),money=n=>'¥'+(n/100).toFixed(2);
      const savedColor=incomePlaces[b.location]?.color,placeColor=/^#[0-9a-f]{6}$/i.test(savedColor || '')?savedColor:b.location?'#9a7949':'#8b9690';
      return `${heading}<button type="button" class="phone-appointment calendar-income-appointment" ${b.eventId?`data-income-event="${esc(b.eventId)}" data-income-row="${esc(b.id)}"`:`data-income-view="${esc(b.id)}"`}><span class="phone-appointment-time"><strong>打野</strong><small>${esc(b.entryType || calendarCountLabel(counts))}</small></span><span class="phone-appointment-detail"><strong>摄影打野 · ${money(b.amountCents)}</strong><span class="calendar-income-meta"><span>${esc(name(b.ownerId))}</span><span class="calendar-income-place" style="${colorVariables(placeColor,'--place-color')}">⌖ ${esc(b.location || '未填地点')}</span></span><small>微信 ${money(b.wechatCents || 0)} · 支付宝 ${money(b.alipayCents || 0)}</small></span><span class="pill completed">已完成<br>已全款</span></button>`;
    }
    return `${heading}<button type="button" class="phone-appointment shoot-card" data-booking="${esc(b.id)}" style="--person-color:${color(b.photographerId)}">${shootCardHTML(b,{esc,name,customer,statusNames},{showDate:groupDays})}</button>`;
  }).join('')}</div>`;
}

export function mobileCalendarHTML({ anchor, selected, today, rows, availability, agenda, esc, canCreate, resultCount = rows.length, resultLabel='', filterLabel = '', tagColors={}, incomeRows=[],incomeDays=new Set(), weatherIcon = () => '' }) {
  const incomeByDay=new Map();
  for(const row of incomeRows){if(row.amountCents<=0)continue;if(!incomeByDay.has(row.date))incomeByDay.set(row.date,[]);incomeByDay.get(row.date).push(row);incomeDays.add(row.date);}
  const counts = new Map(), orderCounts = new Map(), byDay = new Map();
  for (const b of rows) { const day = b.start.slice(0, 10); counts.set(day, (counts.get(day) || 0) + 1); if (b.kind !== 'block') orderCounts.set(day, (orderCounts.get(day) || 0) + 1); if (!byDay.has(day)) byDay.set(day, []); byDay.get(day).push(b); }
  return `${calendarGridHTML(anchor, day => {
    const count = counts.get(day) || 0, orders = orderCounts.get(day) || 0, available = availability(day), lunar = lunarDate(day);
    const income=incomeCalendarCounts(incomeByDay.get(day)),dayCount=orders+income.orders?(orders+income.orders)+'单':income.settlements?'日结':'';
    return `<button type="button" class="phone-day ${day.slice(0, 7) !== anchor.slice(0, 7) ? 'is-other' : ''} ${day === today ? 'is-today' : ''} ${day === selected ? 'is-selected' : ''}" data-mobile-day="${day}" aria-pressed="${day === selected}" aria-label="${day}${day === today ? '，今天' : ''}，${count} 项安排，${esc(available.label)}${incomeDays.has(day) ? '，有打野收入'+(income.amount?'，'+calendarCountLabel(income):'') : ''}${lunar ? '，农历' + esc(lunar.full) : ''}"><span class="phone-day-heading"><span class="phone-date-number">${Number(day.slice(8))}</span>${lunar ? `<small class="lunar-date ${lunar.festival ? 'is-festival' : ''}" title="${esc(lunar.full)}">${esc(lunar.label)}</small>` : ''}<span class="phone-weather-slot">${weatherIcon(day)}</span>${dayCount ? `<small class="phone-order-count has-booking">${dayCount}</small>` : ''}</span>${calendarTagsHTML(byDay.get(day) || [], esc, tagColors, income.amount?income:incomeDays.has(day))}${!count && available.kind === 'available' ? '<small class="is-available">可约</small>' : ''}</button>`;
  })}<section class="phone-day-panel"><div class="phone-section-heading"><h2>${filterLabel ? `${esc(filterLabel)} · ${resultLabel?esc(resultLabel):resultCount+' 项'}</h2><small>本月筛选结果</small>` : `${Number(selected.slice(5, 7))} 月 ${Number(selected.slice(8))} 日 <small>周${'日一二三四五六'[utcDate(selected).getUTCDay()]}${selected === today ? ' · 今天' : ''}${lunarDate(selected) ? ' · 农历' + esc(lunarDate(selected).full) : ''}</small></h2>`}${canCreate && !filterLabel ? `<button type="button" class="link-button" data-mobile-availability="${selected}">查看空档 ›</button>` : ''}</div>${agenda}</section>`;
}

export const mobileWorkspaceHTML = workspaceHTML;

export function revenuePeriodRange(mode,value) {
  const text=String(value);
  const pattern=mode==='month'?/^\d{4}-(0[1-9]|1[0-2])$/:/^\d{4}$/;
  if(!['month','year'].includes(mode) || !pattern.test(text))throw Error('请选择有效的月份或年份');
  const year=Number(text.slice(0,4));
  if(year<2000 || year>2199)throw Error('年份应在2000至2199之间');
  if(mode==='year')return {from:`${text}-01-01`,to:`${text}-12-31`};
  const last=new Date(Date.UTC(year,Number(text.slice(5)),0)).toISOString().slice(0,10);
  return {from:text+'-01',to:last};
}

export function revenuePeriodHTML({mode='month',from,to,esc}) {
  const picker=mode==='month'?`<label class="field">统计月份<input id="revenue-month" type="month" min="2000-01" max="2199-12" value="${esc(from.slice(0,7))}"></label>`:mode==='year'?`<label class="field">统计年份<input id="revenue-year" type="number" inputmode="numeric" min="2000" max="2199" step="1" value="${esc(from.slice(0,4))}"></label>`:`<div class="form-grid"><label class="field">开始日期<input id="revenue-from" type="date" value="${esc(from)}" min="2000-01-01" max="2199-12-31"></label><label class="field">结束日期<input id="revenue-to" type="date" value="${esc(to)}" min="2000-01-01" max="2199-12-31"></label></div>`;
  return `<div class="revenue-period-controls"><div class="segmented" aria-label="统计周期">${[['month','按月'],['year','按年'],['custom','自定义']].map(([key,label])=>`<button type="button" data-revenue-period="${key}" class="${mode===key?'active':''}" aria-pressed="${mode===key}">${label}</button>`).join('')}</div><div class="revenue-period-picker">${picker}</div><small class="revenue-period-range">${esc(from)} 至 ${esc(to)} · 含首尾日</small></div>`;
}

export function mobileRevenueHTML({ data, cards, bookings, payments, allPayments, allBookings, from, to, periodMode='custom', esc, money, name, statusNames, manager }) {
  const netByBooking = new Map(), titles = new Map(allBookings.map(b => [b.id, b.title]));
  for (const p of allPayments) netByBooking.set(p.bookingId, (netByBooking.get(p.bookingId) || 0) + (p.type === 'receipt' ? p.amountCents : -p.amountCents));
  const metrics = [['bookedCents','预约金额'],['completedCents','已完成'],['receiptsCents','收款'],['refundsCents','退款'],['netCents','净收款'],['costCents','已录成本'],['unpaidCostCents','待付成本'],['estimatedProfitCents','预计利润']];
  return `<section class="phone-revenue-period">${revenuePeriodHTML({mode:periodMode,from,to,esc})}<p>${data.scope === 'self' ? '仅统计本人业务' : '全工作室业务'} · 含起止日</p></section><div class="stats revenue-stats">${cards.map(([label,value,hint])=>`<article class="stat"><div>${label}</div><strong>${money(value)}</strong><small>${hint}</small></article>`).join('')}</div><details class="phone-revenue-notice"><summary>统计口径与登记说明</summary><p>预约与已完成金额按拍摄日期统计，收退款按实际登记日期统计。净收款不代表利润，取消预约不会自动退款。成本按拍摄日期统计，含取消预约；预计利润为预约金额加打野收入减已录成本，未录费用未扣除。未报价按 0 计入，单独提示。收退款记录保留；登记错误请用相反类型记录冲正，并注明原因。</p></details><section class="phone-finance-section"><h2>按摄影师汇总 <small>${data.total.count} 场 · ${data.total.unpricedCount} 场未报价</small></h2>${data.rows.map(row=>`<article class="phone-finance-card"><div class="phone-finance-heading"><strong>${esc(row.name)}</strong><small>${row.count} 场 · ${row.unpricedCount} 场未报价</small></div><dl>${metrics.map(([key,label])=>`<div><dt>${label}</dt><dd>${money(row[key])}</dd></div>`).join('')}</dl></article>`).join('') || '<p class="phone-empty">本期暂无拍摄记录</p>'}</section><section class="phone-finance-section"><h2>收退款明细</h2>${payments.map(p=>`<article class="phone-finance-card"><div class="phone-finance-heading"><strong>${esc(titles.get(p.bookingId) || '拍摄预约')}</strong><b>${p.type === 'receipt' ? '+' : '−'}${money(p.amountCents)}</b></div><p>${esc(p.date)} · ${esc(name(p.photographerId))} · ${p.type === 'receipt' ? '收款' : '退款'} · ${paymentMethodName(p.method)}</p>${p.notes ? `<p>${esc(p.notes)}</p>` : ''}</article>`).join('') || '<p class="phone-empty">本期尚未登记收退款</p>'}</section>${manager ? `<section class="phone-finance-section"><h2>按预约登记收退款</h2><p class="hint">含历史及已取消预约，可分别登记定金、尾款与退款。</p>${bookings.map(b=>`<article class="phone-finance-card"><div class="phone-finance-heading"><strong>${esc(b.title)}</strong><span class="pill ${esc(b.status)}">${esc(statusNames[b.status])}</span></div><p>${esc(b.start.slice(0,10))} · ${esc(name(b.photographerId))}</p><dl><div><dt>约定金额</dt><dd>${b.pricing && b.pricing.mode !== 'none' ? money(b.pricing.totalCents) : '未报价'}</dd></div><div><dt>累计净收款</dt><dd>${money(netByBooking.get(b.id) || 0)}</dd></div></dl><button type="button" class="button" data-payment-booking="${esc(b.id)}">登记收退款</button></article>`).join('') || '<p class="phone-empty">创建拍摄预约后即可登记</p>'}</section>` : ''}`;
}
