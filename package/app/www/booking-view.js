import {shootCardHTML,shootCrew} from './shoot-card.js';
import { costDetailHTML } from './costs.js';
import { preparationHTML, detailInfoHTML } from './preparation.js';

export const deliveryNames = { untracked: '待设置', selecting: '待选片', retouching: '后期制作', ready: '待交付', delivered: '已交付' };
export function deadlineFieldsHTML(b,esc){
 const d=b.deadlines || {};
 return `<div class="full booking-deadline-fields"><div class="form-grid"><label class="field">交付截止日<input type="date" name="deliveryDate" value="${esc(d.deliveryDate || '')}" min="2000-01-01" max="2199-12-31"></label><label class="field">客户付款截止日<input type="date" name="paymentDate" value="${esc(d.paymentDate || '')}" min="2000-01-01" max="2199-12-31"></label><label class="field full">提前提醒<select name="advanceDays">${[['3','提前 3 天'],['1','提前 1 天'],['7','提前 7 天'],['off','关闭到期提醒']].map(([value,label])=>`<option value="${value}" ${(d.advanceDays || '3')===value?'selected':''}>${label}</option>`).join('')}</select></label></div><small class="hint">按北京时间。已交付、已结清或已取消后停止提醒；主动通知需在设置中启用通知渠道。</small></div>`;
}
export const readDeadlines=data=>({deliveryDate:data.get('deliveryDate') || '',paymentDate:data.get('paymentDate') || '',advanceDays:data.get('advanceDays') || '3'});

export function bookingDeadlines(b,payments,today=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date()),netAmount){
 if(b.kind!=='shoot' || b.status==='cancelled' || !b.editable)return [];
 const d=b.deadlines || {},days=Number(d.advanceDays ?? '3');if(![1,3,7].includes(days))return [];
 const finance=bookingMoney(b,netAmount===undefined?payments:[]);
 if(netAmount!==undefined && finance.total!==null)finance.due=Math.max(0,finance.total-netAmount);
 return [['delivery',d.deliveryDate,b.deliveryStatus!=='delivered','交付'],['payment',d.paymentDate,finance.due>0,'收款']].filter(([,date,active])=>date&&active).map(([kind,date,,label])=>{
  const difference=Math.round((Date.parse(date+'T00:00:00Z')-Date.parse(today+'T00:00:00Z'))/86400000);
  return {kind,date,label,urgent:difference<=days,overdue:difference<0,text:difference<0?`${label}已逾期 ${-difference} 天`:difference===0?`${label}今天到期`:`${label}还剩 ${difference} 天`};
 });
}

export function bookingDuration(b) {
  const minutes = value => Number(value.slice(11, 13)) * 60 + Number(value.slice(14, 16));
  return minutes(b.end) - minutes(b.start);
}

// Explicit allowlist: only checklist text is reusable; never carry client requirements, images or completed work.
export function reusableBooking(b, packages) {
  const p = b.pricing || { mode: 'none' };
  let pricing = { mode: 'none' };
  if (p.packageId) {
    const current = packages.find(row => row.id === p.packageId && row.published);
    if (current) {
      const quantity = p.quantity || 1;
      pricing = { mode: current.billing, packageId: current.id, packageName: current.name, unitPriceCents: current.priceCents, quantity, extraPhotos: 0, extraPhotoPriceCents: current.extraPhotoPriceCents, totalCents: current.priceCents * (current.billing === 'per_photo' ? quantity : 1) };
    }
  } else if (['custom', 'per_photo'].includes(p.mode)) {
    pricing = { mode: p.mode, unitPriceCents: p.unitPriceCents, quantity: p.quantity || 1, totalCents: p.unitPriceCents * (p.mode === 'per_photo' ? p.quantity || 1 : 1) };
  } else if (p.mode === 'mutual') pricing = { mode: 'mutual', totalCents: 0 };
  return { serviceTypes:structuredClone(b.serviceTypes || []),title: b.title, category: b.category, location: b.location, locationPoint: structuredClone(b.locationPoint || null), pricing, checklist: (b.checklist || []).map((row, i) => ({ id: 'task-' + i, text: row.text, done: false })) };
}

export function paymentTotals(payments) {
  if (payments instanceof Map) return payments;
  const totals = new Map();
  for (const p of payments) {
    if (p.type !== 'receipt' && p.type !== 'refund') continue;
    let row = totals.get(p.bookingId);
    if (!row) { row = {receipts:0,refunds:0}; totals.set(p.bookingId,row); }
    row[p.type === 'receipt' ? 'receipts' : 'refunds'] += p.amountCents;
  }
  return totals;
}

export function bookingMoney(b, payments) {
  let receipts=0,refunds=0;
  if (payments instanceof Map) {
    ({receipts,refunds}=payments.get(b.id) || {receipts:0,refunds:0});
  } else {
    for (const p of payments) {
      if (p.bookingId !== b.id) continue;
      if (p.type === 'receipt') receipts += p.amountCents;
      if (p.type === 'refund') refunds += p.amountCents;
    }
  }
  const net = receipts - refunds;
  const priced = !!b.pricing && b.pricing.mode !== 'none';
  const total = priced ? b.pricing.totalCents : null;
  return { receipts, refunds, net, total, due: priced && b.status !== 'cancelled' ? Math.max(0, total - net) : null, excess: priced ? Math.max(0, net - total) : 0 };
}

export function scheduleFocus(rows, now) {
  const ordered = rows.filter(b => b.kind === 'shoot' && b.status !== 'cancelled').sort((a, b) => a.start.localeCompare(b.start) || a.end.localeCompare(b.end));
  return { next: ordered.find(b => b.status !== 'completed' && b.end > now), today: ordered.filter(b => b.start.slice(0, 10) === now.slice(0, 10)) };
}

export function bookingCrewText(booking,name){return shootCrew(booking,name).map(row=>row.join(' ')).join(' · ');}

export function scheduleFocusHTML(rows,{now,esc,name,customer,statusNames,compact=false}){
 const focus=scheduleFocus(rows,now),b=focus.next,ctx={esc,name,customer,statusNames};
 return `<section class="schedule-focus ${compact||!focus.today.length?'is-single':''}" aria-label="近期拍摄与今日安排"><div class="next-shoot">${b?`<div class="next-shoot-label"><span><i aria-hidden="true"></i>${b.start<=now?'正在进行':'下一场拍摄'}</span><span>北京时间</span></div><button type="button" class="next-shoot-link shoot-card" data-booking="${esc(b.id)}">${shootCardHTML(b,ctx)}</button>`:'<strong>近期暂无待拍摄预约</strong><p class="hint">可切换筛选条件，或新建工作预约。</p>'}</div>${compact||!focus.today.length?'':`<details class="today-timeline" open><summary>今天的安排 <span>${focus.today.length} 场</span></summary><ol>${focus.today.map(item=>`<li><button type="button" class="shoot-card" data-booking="${esc(item.id)}">${shootCardHTML(item,ctx,{showDate:false})}</button></li>`).join('')}</ol></details>`}</section>`;
}

export function bookingDetailHTML(b, { esc, name, customer, statusNames, payments, media, money, canPay, navigation, costTypes={} }) {
  const block = b.kind === 'block', financial = !block && b.editable;
  const finance = bookingMoney(b, payments), client = customer(b.customerId);
  const row = (label, value) => `<div><dt>${label}</dt><dd>${esc(value || '未填写')}</dd></div>`;
  const linked = media.filter(m => m.bookingId === b.id);
  return `<div class="booking-detail">${bookingDeadlines(b,payments).filter(item=>item.urgent).map(item=>`<div class="booking-deadline-alert ${item.overdue?'is-overdue':''}">${esc(item.text)} · ${esc(item.date)}</div>`).join('')}<section class="booking-detail-hero"><span class="pill ${esc(b.status)}">${block ? '休息 / 不可约' : esc(statusNames[b.status])}</span><h3>${esc(b.title)}</h3><p>${esc(b.start.slice(0, 10))} · ${esc(b.start.slice(11))}–${esc(b.end.slice(11))}</p><small>${esc(name(b.photographerId))}${b.category && !block ? ' · ' + esc(b.category) : ''}</small></section><section class="booking-detail-section"><h3>安排信息</h3><dl>${row('主导人员', name(b.photographerId))}${b.serviceTypes?.length?row('服务类型',b.serviceTypes.join('、')):''}${!block && (b.editable || b.assigned) ? row('地点', b.location) : ''}${client && b.editable ? row('客户', client.name) + row('联系方式', [client.wechat ? '微信 ' + client.wechat : '', client.phone ? '电话 ' + client.phone : ''].filter(Boolean).join(' / ')) : ''}${b.makeupArtistId ? row('化妆师', name(b.makeupArtistId)) : ''}${b.assistantIds?.length ? row('协作人员', b.assistantIds.map(name).join('、')) : ''}</dl>${b.locationPoint ? `<a class="button small" href="${esc(navigation(b.locationPoint))}" target="_blank" rel="noopener noreferrer">查看地图 / 导航 ↗</a>` : ''}</section>${preparationHTML(b, esc)}${costDetailHTML(b, {esc,money,types:costTypes})}${financial ? `<section class="booking-detail-section"><div class="booking-section-title"><div class="booking-title-label"><h3>收款情况</h3>${detailInfoHTML('收款情况','收退款为手工登记，以实际到账为准；取消预约不会自动退款。',esc)}</div>${canPay ? `<button type="button" class="link-button" data-payment-booking="${esc(b.id)}">登记收退款 ›</button>` : ''}</div><p class="deadline-summary">收款截止：${esc(b.deadlines?.paymentDate || '未设置')} <button type="button" class="link-button" data-deadline-booking="${esc(b.id)}">设置提醒 ›</button></p><dl class="booking-money">${row('约定金额', finance.total == null ? '未报价 / 暂不计费' : b.pricing.mode === 'mutual' ? '互勉 · 无费用' : money(finance.total))}${row('累计净收款', money(finance.net))}${row(b.status === 'cancelled' ? '结算提示' : '剩余未收', b.status === 'cancelled' ? '预约已取消，请核对结算' : finance.due == null ? '金额未确定' : money(finance.due))}${finance.refunds ? row('累计退款', money(finance.refunds)) : ''}${finance.excess ? row('超出约定金额', money(finance.excess)) : ''}</dl></section><section class="booking-detail-section"><div class="booking-section-title"><div class="booking-title-label"><h3>作品交付</h3>${detailInfoHTML('作品交付','与预约状态、收款情况分别记录。',esc)}</div><button type="button" class="link-button" data-delivery-booking="${esc(b.id)}">更新阶段 ›</button></div><p class="deadline-summary">交付截止：${esc(b.deadlines?.deliveryDate || '未设置')}</p><ol class="delivery-progress">${Object.entries(deliveryNames).map(([key, label]) => `<li class="${(b.deliveryStatus || 'untracked') === key ? 'current' : ''}" ${(b.deliveryStatus || 'untracked') === key ? 'aria-current="step"' : ''}>${label}</li>`).join('')}</ol></section>` : ''}${b.notes || b.crewNotes ? `<section class="booking-detail-section"><h3>${b.assigned ? '协作工作备注' : '拍摄备注'}</h3>${b.notes ? `<p class="preserve">${esc(b.notes)}</p>` : ''}${b.crewNotes ? `<h4>协作工作备注</h4><p class="preserve">${esc(b.crewNotes)}</p>` : ''}</section>` : ''}${linked.length ? `<section class="booking-detail-section"><h3>关联客片</h3>${linked.map(m => `<button type="button" class="button small" data-media="${esc(m.id)}">${esc(m.title)} ›</button>`).join(' ')}</section>` : ''}${!b.editable ? `<p class="hint">${b.assigned ? '这是分配给你的协作任务，调整安排请联系主导人员或统筹。' : '团队占用仅供排期参考，拍摄详情已隐藏。'}</p>` : ''}</div>`;
}
