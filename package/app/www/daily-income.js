import {canShoot} from './people.js';
import { colorVariables, readableColor } from './payment-methods.js';
export const paymentMethodName = method => ({wechat:'微信',alipay:'支付宝',unknown:'未记录'})[method] || '未记录';
export function incomeCents(value, allowEmpty=false) {
 const text=String(value ?? '').trim();if(!text && allowEmpty)return 0;
 if(!/^\d{1,7}(\.\d{1,2})?$/.test(text))throw Error('金额最多保留两位小数');
 const [whole,fraction='']=text.split('.'),amount=Number(whole)*100+Number(fraction.padEnd(2,'0'));
 if(amount>100000000)throw Error('金额不能超过100万元');return amount;
}
export const incomeRecordKey=(date,location='')=>JSON.stringify([date,String(location).trim()]);
export function incomeLocationStats(rows) {
 const places=new Map();
 for(const row of rows){
  if(!(row.amountCents>0))continue;
  const location=String(row.location || '').trim();
  if(!places.has(location))places.set(location,{location,amountCents:0,wechatCents:0,alipayCents:0,orders:0,settlements:0,dates:new Set()});
  const group=places.get(location);group.amountCents+=row.amountCents;group.wechatCents+=row.wechatCents || 0;group.alipayCents+=row.alipayCents || 0;group.dates.add(row.date);
  let orders=0,settlement=!row.events?.length;
  for(const event of row.events || []){if(event.moved)continue;if(event.action==='total'){orders=0;settlement=(event.wechatCents || 0)+(event.alipayCents || 0)>0;}else if(event.action==='entry')orders++;}
  group.orders+=orders;group.settlements+=settlement?1:0;
 }
 return [...places.values()].map(({dates,...group})=>({...group,days:dates.size,averageCents:Math.round(group.amountCents/dates.size)})).sort((a,b)=>b.amountCents-a.amountCents || a.location.localeCompare(b.location,'zh-CN'));
}
export function incomeLocationStatsHTML(rows,{esc,money}) {
 const places=incomeLocationStats(rows),max=places[0]?.amountCents || 1;
 return `<section class="panel income-place-analysis"><div class="income-history-heading"><h2>地点收入排行</h2><small>${places.length} 个地点</small></div><p class="income-overview-note">按收入从高到低排序；平均为有收入日期的日均收入。</p>${places.map((place,index)=>`<article class="income-place-row"><div class="income-place-heading"><span><i>${index+1}</i><strong>${esc(place.location || '未填地点')}</strong></span><b>${esc(money(place.amountCents))}</b></div><div class="income-place-track"><i style="width:${place.amountCents/max*100}%"></i></div><p>${place.days} 天 · ${place.orders} 单${place.settlements?'＋'+place.settlements+'日结':''}<span>日均 ${esc(money(place.averageCents))}</span></p></article>`).join('') || '<p class="phone-empty">记录地点和收入后，这里会显示对比。</p>'}<p class="income-overview-note">日结不推测单数；未填写的地点单独归类，不自动猜测。</p></section>`;
}
export function createOptions(page,{financial=true,canBook=true,primary=false}={}) {
 if(!financial)return [];
 const catalog={booking:['拍摄预约','安排拍摄时间与客户','schedule'],income:['摄影打野','逐单记收入，或填写当天总额','dailyIncome'],block:['休息 / 不可约','为自己或团队预留时间','team'],customer:['客户档案','记录联系方式与拍摄需求','customers'],media:['添加客片','关联作品、相册或文件夹','media'],primary:['新增记录','完成当前页面的新增操作',page],photo:['摄影合同','从摄影模板填写合同','contracts'],video:['摄像合同','从摄像模板填写合同','contracts']};
 const keys=({schedule:['booking','income','block'],workspace:['booking','income','customer','media'],customers:['customer'],media:['media'],revenue:['income'],dailyIncome:['income'],contracts:['photo','video'],team:primary?['primary']:[],packages:primary?['primary']:[],settings:[]})[page] || [];
 return keys.filter(key=>canBook || !['booking','block'].includes(key)).map(key=>[key,...catalog[key]]);
}
export function dailyIncomeRowsHTML(rows,{esc,money,name}) {
 if(!rows.length)return '<p class="phone-empty">本期还没有打野收入</p>';
 return [...rows].sort((a,b)=>b.date.localeCompare(a.date) || String(a.ownerId).localeCompare(String(b.ownerId))).map(row=>`<article class="income-day-card"><div><strong>${esc(row.date)}</strong><small>${esc(name(row.ownerId))}</small><small class="income-record-location">⌖ ${esc(row.location || '未填地点')}</small></div><div class="income-day-amount"><b>${esc(money(row.amountCents))}</b><small><span class="income-wechat">微信 ${esc(money(row.wechatCents || 0))}</span> · <span class="income-alipay">支付宝 ${esc(money(row.alipayCents || 0))}</span></small></div><div class="income-record-actions"><button type="button" class="link-button" data-income-location="${esc(row.id)}">${row.location?'改地点':'补地点'}</button><button type="button" class="link-button" data-income-edit="${esc(row.id)}">记录 / 更正</button></div></article>`).join('');
}
export function incomeEventDescription(event,money){
 const notes=String(event.notes || ''),amount=money((event.wechatCents || 0)+(event.alipayCents || 0));
 const incoming=notes.match(/^地点核对（(sum|duplicate)），来源记录 [^，]+，原金额 (\d+) 分$/);
 if(incoming)return {label:incoming[1]==='sum'?'合并收入':'重复记录核对',note:incoming[1]==='sum'?`转入 ${money(Number(incoming[2]))}，合并后 ${amount}。`:`已将重复填写的 ${money(Number(incoming[2]))} 归零，保留此处 ${amount}。`};
 const outgoing=notes.match(/^地点核对（(sum|duplicate)），归入记录 [^，]+，地点：([\s\S]*)$/);
 if(outgoing)return {label:outgoing[1]==='sum'?'收入转出':'重复记录归零',note:`${outgoing[1]==='sum'?'收入已合并至':'重复收入已归入'}「${outgoing[2] || '未填地点'}」，此处余额已归零；原登记历史保留。`};
 return {label:event.action==='total'?'日总额':'逐单记',note:notes.startsWith('地点核对（')?'地点收入已核对，原登记历史保留。':notes};
}
export function incomeHistoryChanges(events=[]){
 let wx=0,ali=0;
 return events.map(event=>{
  if(event.moved)return {event,wechatCents:0,alipayCents:0};
  const nextWx=(event.wechatCents || 0)+(event.action==='entry'?wx:0),nextAli=(event.alipayCents || 0)+(event.action==='entry'?ali:0);
  const change={event,wechatCents:nextWx-wx,alipayCents:nextAli-ali};wx=nextWx;ali=nextAli;return change;
 });
}
export function incomeCalendarEntries(rows){
 return rows.flatMap(row=>incomeHistoryChanges(row.events).map(({event,wechatCents:dx,alipayCents:da})=>{
  const transfer=String(event.notes || '').startsWith('地点核对（'),wx=transfer?dx:event.wechatCents || 0,ali=transfer?da:event.alipayCents || 0;
  return {...row,eventId:event.id,kind:'income',wechatCents:wx,alipayCents:ali,amountCents:wx+ali,start:row.date+'T00:00',entryType:event.action==='entry'?'单笔':'日结'};
 }).filter(entry=>entry.amountCents>0&&!row.events.find(event=>event.id===entry.eventId)?.moved));
}
export function incomeHistoryHTML(events,{esc,money}){
 return incomeHistoryChanges(events).filter(({event})=>!event.moved).reverse().map(({event,wechatCents:changeWx,alipayCents:changeAli})=>{
  const transfer=String(event.notes || '').startsWith('地点核对（');
  const wx=transfer?changeWx:event.wechatCents || 0,ali=transfer?changeAli:event.alipayCents || 0;
  const date=new Date(event.createdAt),stamp=Number.isNaN(date.getTime())?'时间未记录':new Intl.DateTimeFormat('zh-CN',{timeZone:'Asia/Shanghai',year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit'}).format(date);
  const amount=n=>esc((n<0?'−':'')+money(Math.abs(n)));
  const channels=[wx?`<span class="income-wechat">微信 <b>${amount(wx)}</b></span>`:'',ali?`<span class="income-alipay">支付宝 <b>${amount(ali)}</b></span>`:''].filter(Boolean).join('');
  return `<article class="income-history-event"><time>${esc(stamp)}</time><div class="income-history-channels">${channels || `<span>微信 <b>${amount(0)}</b></span><span>支付宝 <b>${amount(0)}</b></span>`}</div></article>`;
 }).join('') || '<p class="hint">暂无收入流水</p>';
}export function incomeDetailHTML(row,{esc,money,name}) {
 const pair=(label,value)=>`<div><dt>${label}</dt><dd>${esc(value)}</dd></div>`;
 return `<section class="income-record-detail"><div class="income-detail-location"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M20 10c0 6-8 11-8 11S4 16 4 10a8 8 0 1 1 16 0Z"/><circle cx="12" cy="10" r="3"/></svg><div><small>打野地点</small><h3>${esc(row.location || '未填地点')}</h3></div></div><div class="income-total-card"><span>${esc(row.date)}</span><strong>${esc(money(row.amountCents))}</strong><small>已记录 · 已完成 · 已全款</small></div><dl class="ledger-explanation">${pair('记账成员',name(row.ownerId))}${pair('微信',money(row.wechatCents || 0))}${pair('支付宝',money(row.alipayCents || 0))}</dl><div class="card-actions"><button type="button" class="button primary" data-income-add="${esc(row.id)}">继续记收入</button><button type="button" class="button" data-income-adjust="${esc(row.id)}">更正总额</button><button type="button" class="button" data-income-location="${esc(row.id)}">${row.location?'改地点':'补地点'}</button></div><h3>收入流水</h3><div class="income-event-history">${incomeHistoryHTML(row.events,{esc,money})}</div></section>`;
}
export function createDailyIncome({openEditor,api,getState,today,esc,money,name,render,reload,toast}) {
 let month=today().slice(0,7),lastMode='entry',analysisMode='month',lastLocation=null;
 const rows=()=>getState()?.dailyIncome || [];
 async function confirmEntry(record,wx,ali){
  const popup=document.createElement('dialog');popup.className='income-subdialog';
  popup.innerHTML=`<div class="dialog-heading"><h2>已有日总额，如何处理本单？</h2></div><div class="income-subdialog-body"><div class="income-setting-note"><span>当前总收入 ${esc(money(record.amountCents))}</span><strong>本单 ${esc(money(wx+ali))}</strong><p>合并后 ${esc(money(record.amountCents+wx+ali))}。若本单已包含在之前的总额里，请丢弃本次录入。</p></div><button type="button" class="button primary" data-merge>合并计入总额</button><button type="button" class="button" data-discard>丢弃本次，不计入</button><p class="hint">丢弃仅放弃本次未保存的输入，已有金额和历史保持不变。</p></div>`;
  document.body.append(popup);
  return new Promise(resolve=>{let choice='cancel';popup.querySelector('[data-merge]').onclick=()=>{choice='merge';popup.close();};popup.querySelector('[data-discard]').onclick=()=>{choice='discard';popup.close();};popup.addEventListener('close',()=>{popup.remove();resolve(choice);},{once:true});popup.showModal();});
 }
 const catalog=()=>{const out={...(getState()?.settings?.incomePlaces || {})};for(const row of rows())if(row.location&&!Object.hasOwn(out,row.location))out[row.location]={color:'#9a7949'};return out;};
 const color=name=>/^#[0-9a-f]{6}$/i.test(catalog()[name]?.color || '')?catalog()[name].color:'#9a7949';
 const canManage=()=>['admin','coordinator'].includes(getState()?.user?.role);
 function picker(selected=''){
  return `<section class="income-place-picker"><div class="income-picker-heading"><strong>打野地点 <small>选填</small></strong><button type="button" class="link-button" data-place-manage>${canManage()?'管理':'查看地点'}</button></div><input type="hidden" name="location" value="${esc(selected)}"><div data-place-choices></div><button type="button" class="button small" data-place-create>＋ 添加地点</button></section>`;
 }
 function bindPicker(form,onChange=()=>{}){
  const input=form.elements.namedItem('location');if(!input)return;
  const draw=()=>{form.querySelector('[data-place-choices]').innerHTML=`<button type="button" class="place-chip ${!input.value?'active':''}" data-place="">未填地点</button>`+Object.entries(catalog()).filter(([name,row])=>!row.archived||name===input.value).map(([name])=>`<button type="button" class="place-chip ${input.value===name?'active':''}" style="${colorVariables(color(name),'--place-color')}" data-place="${esc(name)}" aria-pressed="${input.value===name}">${esc(name)}</button>`).join('');form.querySelectorAll('[data-place]').forEach(button=>button.onclick=()=>{input.value=button.dataset.place;draw();onChange();form.dispatchEvent(new Event('draft-change',{bubbles:true}));});};
  form.querySelector('[data-place-create]').onclick=()=>termDialog('create','',next=>{input.value=next;draw();onChange();});
  form.querySelector('[data-place-manage]').onclick=()=>manageTerms(()=>{draw();onChange();});draw();
 }
 function termDialog(action,name='',after=()=>{}){
  const popup=document.createElement('dialog');popup.className='income-subdialog';
  const titles={create:'添加打野地点',update:'修改地点',hide:'隐藏地点',restore:'恢复地点'};
  popup.innerHTML=`<form><div class="dialog-heading"><h2>${titles[action]}</h2><button type="button" data-cancel>×</button></div><div class="income-subdialog-body">${['hide','restore'].includes(action)?`<div class="income-setting-note"><strong>${esc(name)}</strong><p>仅${action==='hide'?'隐藏':'恢复'}点选入口，历史收入、地点排行和金额保持不变。</p></div>`:`<label class="field">地点名称<input name="target" value="${esc(name)}" maxlength="120" required></label><label class="field">地点颜色<input type="color" name="color" value="${color(name)}"></label><p class="hint">改名同步历史地点，金额不变；不会自动合并同日收入。</p>`}<p data-place-error class="banner error" hidden></p></div><div class="dialog-actions"><button type="button" class="button" data-cancel>取消</button><button type="submit" class="button primary">保存</button></div></form>`;
  document.body.append(popup);popup.addEventListener('close',()=>popup.remove(),{once:true});popup.querySelectorAll('[data-cancel]').forEach(b=>b.onclick=()=>popup.close());
  popup.querySelector('form').onsubmit=async event=>{event.preventDefault();const data=new FormData(event.target),target=String(data.get('target') || name).trim(),save=popup.querySelector('[type=submit]');save.disabled=true;try{await api('income-places','POST',{action,name:action==='create'?target:name,target,color:data.get('color') || color(name)});await reload();popup.close();after(target);}catch(error){const box=popup.querySelector('[data-place-error]');box.hidden=false;box.textContent=error.message;save.disabled=false;}};popup.showModal();
 }
 function manageTerms(after){
  const popup=document.createElement('dialog');popup.className='income-subdialog';document.body.append(popup);
  function draw(){popup.innerHTML=`<div class="dialog-heading"><h2>打野地点管理</h2><button type="button" data-cancel>×</button></div><div class="income-subdialog-body"><p class="hint">地点颜色统一用于点选；隐藏后保留所有历史记录。</p>${Object.entries(catalog()).map(([name,row])=>`<div class="place-manager-row"><strong style="color:${readableColor(color(name))}">${esc(name)}${row.archived?'（已隐藏）':''}</strong>${canManage()?`<span><button type="button" class="link-button" data-term="update" data-name="${esc(name)}">修改</button><button type="button" class="link-button" data-term="${row.archived?'restore':'hide'}" data-name="${esc(name)}">${row.archived?'恢复':'隐藏'}</button></span>`:''}</div>`).join('') || '<p class="hint">暂无地点，点击添加开始。</p>'}</div>`;popup.querySelector('[data-cancel]').onclick=()=>popup.close();popup.querySelectorAll('[data-term]').forEach(button=>button.onclick=()=>termDialog(button.dataset.term,button.dataset.name,()=>{draw();after();}));}
  popup.addEventListener('close',()=>popup.remove(),{once:true});draw();popup.showModal();
 }
 function html(){
  const current=rows().filter(row=>row.date.startsWith(analysisMode==='year'?month.slice(0,4):month)),total=key=>current.reduce((sum,row)=>sum+(row[key] || 0),0);
  const scope=['admin','coordinator'].includes(getState().user.role)?'工作室收入':'本人收入';
  return `<div class="income-page"><section class="panel income-overview"><div class="income-overview-heading"><div><span class="income-eyebrow">${scope}</span><h2>收入总览</h2></div><button type="button" class="button primary" data-income-new>＋ 记收入</button></div><div class="segmented income-analysis-period" aria-label="地点统计周期"><button type="button" data-income-period="month" class="${analysisMode==='month'?'active':''}" aria-pressed="${analysisMode==='month'}">按月</button><button type="button" data-income-period="year" class="${analysisMode==='year'?'active':''}" aria-pressed="${analysisMode==='year'}">按年</button></div><div class="income-month-control"><span>${analysisMode==='year'?'查看年份':'查看月份'}</span>${analysisMode==='year'?`<input type="number" id="income-year" aria-label="查看收入年份" value="${esc(month.slice(0,4))}" min="2000" max="2199" step="1">`:`<input type="month" id="income-month" aria-label="查看收入月份" value="${esc(month)}" min="2000-01" max="2199-12">`}</div><div class="income-total-card"><span>${analysisMode==='year'?esc(month.slice(0,4))+'年':esc(month.replace('-','年'))+'月'} · 总收入</span><strong>${esc(money(total('amountCents')))}</strong><small>不用建预约，直接记录收入</small></div><div class="income-channel-grid"><div class="income-channel-card income-wechat"><span><i aria-hidden="true"></i>微信收入</span><strong>${esc(money(total('wechatCents')))}</strong></div><div class="income-channel-card income-alipay"><span><i aria-hidden="true"></i>支付宝收入</span><strong>${esc(money(total('alipayCents')))}</strong></div></div><p class="income-overview-note">已计入营业统计，预约里已记过的收入无需重复填写。</p></section>${incomeLocationStatsHTML(current,{esc,money})}<section class="panel income-history"><div class="income-history-heading"><h2>每日记录</h2><small>${new Set(current.map(row=>row.date)).size} 天 · ${current.length} 份记录</small></div>${dailyIncomeRowsHTML(current,{esc,money,name})}</section></div>`;
 }
 function edit(existing=null,initialMode=null){
  if(!canShoot(getState()?.user))return;
  const owner=existing?.ownerId || getState().user.memberId || 'administration';
  let mode=initialMode || lastMode,requestId=crypto.randomUUID();
  const places=[...new Set(rows().map(row=>row.location).filter(Boolean))].sort((a,b)=>a.localeCompare(b,'zh-CN'));
  const recent=[...rows()].filter(row=>row.ownerId===owner).sort((a,b)=>String(b.updatedAt).localeCompare(String(a.updatedAt)))[0];
  const initialLocation=existing?existing.location || '':lastLocation ?? recent?.location ?? '';
  const known=new Map(rows().filter(row=>row.ownerId===owner).map(row=>[incomeRecordKey(row.date,row.location),structuredClone(row)]));
  const moneyInput=(key,placeholder,required=false)=>`<input name="${key}" type="text" inputmode="decimal" placeholder="${placeholder}" ${required?'required':''}>`;
  openEditor('摄影打野 · 记收入',`<div class="income-editor"><div class="income-editor-lead"><span>${esc(name(owner))}</span><p>只记收入，轻装出发。</p></div><label class="field">收入日期<input name="date" type="date" value="${esc(existing?.date || today())}" min="2000-01-01" max="${esc(today())}" required></label>${picker(initialLocation)}<div class="segmented income-mode" role="group" aria-label="填写方式"><button type="button" data-income-mode="entry">逐单记</button><button type="button" data-income-mode="total">记日总额</button></div><section data-income-entry><label class="field">收款方式<select name="entryMethod"><option value="wechat">微信</option><option value="alipay">支付宝</option></select></label><label class="field income-amount">本单收入（元）${moneyInput('entryAmount','0.00',true)}</label></section><section data-income-total hidden><label class="field income-wechat">微信总收入（元）${moneyInput('wechatAmount','没有可留空')}</label><label class="field income-alipay">支付宝总收入（元）${moneyInput('alipayAmount','没有可留空')}</label><div class="income-total-preview">当天合计 <strong data-income-sum>¥0.00</strong></div></section><p class="hint" data-income-rule></p><details class="income-event-history"><summary>查看当天登记记录</summary><div data-income-events></div></details></div>`,async data=>{
   const day=String(data.get('date')),location=String(data.get('location') || '').trim(),record=known.get(incomeRecordKey(day,location));
   let wx=0,ali=0;
   if(mode==='entry'){
    const amount=incomeCents(data.get('entryAmount'));if(amount<=0)throw Error('请填写大于0的本单收入');
    if(data.get('entryMethod')==='alipay')ali=amount;else wx=amount;
   }else{wx=incomeCents(data.get('wechatAmount'),true);ali=incomeCents(data.get('alipayAmount'),true);if(wx+ali>100000000)throw Error('当日总收入不能超过100万元');}
   let totalEntryChoice;
   if(mode==='entry' && record?.events?.some(event=>event.action==='total')){
    const choice=await confirmEntry(record,wx,ali);
    if(choice==='discard'){const error=new Error('已丢弃本次输入，已有收入未改变');error.discardIncome=true;throw error;}
    if(choice!=='merge')throw Error('尚未保存，请选择是否合并本单');
    totalEntryChoice='merge';
   }
   await api('daily-income','POST',{totalEntryChoice,date:day,location,ownerId:owner,action:mode,wechatCents:wx,alipayCents:ali,expectedUpdatedAt:record?.updatedAt || '',requestId});lastLocation=location;
  });
  const form=document.querySelector('#editor-form'),control=key=>form.elements.namedItem(key);
  let totalsEdited=false;
  const totalFields=['wechatAmount','alipayAmount'];
  function sum(){try{form.querySelector('[data-income-sum]').textContent=money(incomeCents(control('wechatAmount').value,true)+incomeCents(control('alipayAmount').value,true));}catch{form.querySelector('[data-income-sum]').textContent='请核对金额';}}
  function paint(){
   for(const button of form.querySelectorAll('[data-income-mode]')){const active=button.dataset.incomeMode===mode;button.classList.toggle('active',active);button.setAttribute('aria-pressed',String(active));}
   form.querySelector('[data-income-entry]').hidden=mode!=='entry';form.querySelector('[data-income-total]').hidden=mode!=='total';
   for(const key of ['entryMethod','entryAmount'])control(key).disabled=mode!=='entry';
   for(const key of ['wechatAmount','alipayAmount'])control(key).disabled=mode!=='total';
   const record=known.get(incomeRecordKey(control('date').value,control('location').value)),amount=money(record?.amountCents || 0);
   form.querySelector('[data-income-rule]').textContent=mode==='entry'?`${control('location').value.trim() || '未填地点'} · 当天已记 ${amount}；保存后增加本单收入。`:`仅更新「${control('location').value.trim() || '未填地点'}」当天总额，替换此地点原合计 ${amount}，其他地点保持不变。`;
   form.querySelector('[data-income-events]').innerHTML=incomeHistoryHTML(record?.events,{esc,money});
   document.querySelector('#save').textContent=mode==='entry'?'保存本单收入':'保存当天总额';sum();
  }
  function prefill(){
   const record=known.get(incomeRecordKey(control('date').value,control('location').value));
   // Treat the two channels as one draft, so changing scope never mixes a
   // manually entered amount with a different location's historical channel.
   if(!totalsEdited){control('wechatAmount').value=record?(record.wechatCents/100).toFixed(2):'';control('alipayAmount').value=record?(record.alipayCents/100).toFixed(2):'';}
   paint();
  }
  form.querySelectorAll('[data-income-mode]').forEach(button=>button.onclick=()=>{mode=button.dataset.incomeMode;lastMode=mode;paint();form.dispatchEvent(new Event('draft-change',{bubbles:true}));});
  control('date').addEventListener('change',prefill);control('location').addEventListener('change',prefill);
  form.querySelectorAll('[data-income-place]').forEach(button=>button.onclick=()=>{control('location').value=button.dataset.incomePlace;prefill();form.dispatchEvent(new Event('draft-change',{bubbles:true}));});
  for(const type of ['input','change'])form.addEventListener(type,event=>{if(totalFields.includes(event.target.name))totalsEdited=true;sum();});
  bindPicker(form,prefill);prefill();
 }
 document.addEventListener('click',event=>{
  const target=event.target.closest('[data-income-new],[data-income-edit],[data-income-view],[data-income-add],[data-income-adjust],[data-income-location],[data-income-period],[data-income-event]');if(!target)return;
  if(target.dataset.incomePeriod){if(['month','year'].includes(target.dataset.incomePeriod)){analysisMode=target.dataset.incomePeriod;render();}return;}
  const id=target.dataset.incomeEdit || target.dataset.incomeView || target.dataset.incomeAdd || target.dataset.incomeAdjust || target.dataset.incomeLocation || target.dataset.incomeRow,row=id?rows().find(row=>row.id===id):null;if(id&&!row)return;
  if(target.dataset.incomeEvent){
   const entry=incomeCalendarEntries([row]).find(entry=>entry.eventId===target.dataset.incomeEvent);if(!entry)return;
   openEditor('修改这笔收入',`<div class="income-setting-note"><span>${esc(row.date)}</span><strong>${esc(money(entry.amountCents))}</strong><p>仅修改所选流水，其他流水不变；当天合计随金额差额更新。</p></div>${picker(row.location || '')}<div class="form-grid"><label class="field income-wechat">微信（元）<input name="wechat" inputmode="decimal" value="${(entry.wechatCents/100).toFixed(2)}" required></label><label class="field income-alipay">支付宝（元）<input name="alipay" inputmode="decimal" value="${(entry.alipayCents/100).toFixed(2)}" required></label></div>`,async data=>{await api('daily-income/'+row.id,'POST',{action:'edit-event',location:String(data.get('location') || '').trim(),targetUpdatedAt:rows().find(other=>other.ownerId===row.ownerId&&other.date===row.date&&(other.location || '')===String(data.get('location') || '').trim())?.updatedAt || '',eventId:entry.eventId,expectedUpdatedAt:row.updatedAt,wechatCents:incomeCents(data.get('wechat')),alipayCents:incomeCents(data.get('alipay'))});});bindPicker(document.querySelector('#editor-form'));return;
  }
  if(target.dataset.incomeView){openEditor('摄影打野 · 收入详情',incomeDetailHTML(row,{esc,money,name}),null,'',true);return;}
  if(target.dataset.incomeAdd || target.dataset.incomeAdjust){edit(row,target.dataset.incomeAdjust?'total':'entry');return;}
  if(target.dataset.incomeLocation){
   if(!canShoot(getState()?.user))return;
   const places=[...new Set(rows().map(row=>row.location).filter(Boolean))];
   const candidates=structuredClone(rows());
   const conflict=location=>candidates.find(other=>other.id!==row.id && other.ownerId===row.ownerId && other.date===row.date && (other.location || '')===location);
   openEditor('设置打野地点',`<div class="income-location-settings"><div class="income-setting-note"><span>${esc(row.date)} · ${esc(name(row.ownerId))}</span><strong>${esc(money(row.amountCents))}</strong><p>仅改到空地点时，收入金额保持不变。</p></div>${picker(row.location || '')}<div data-location-conflict></div></div>`,async data=>{
    const location=String(data.get('location') || '').trim(),target=conflict(location),payload={action:'set-location',location,expectedUpdatedAt:row.updatedAt};
    if(target){const resolution=data.get('resolution');if(!['sum','duplicate'].includes(resolution))throw Error('请先选择两笔相加，或重复记录仅保留一份');if(!data.has('confirmed'))throw Error('请勾选确认核对结果');Object.assign(payload,{resolution,confirmed:true,targetId:target.id,targetUpdatedAt:target.updatedAt});}
    await api('daily-income/'+row.id,'POST',payload);
   });
   const placeForm=document.querySelector('#editor-form');
   const drawConflict=()=>{
    const target=conflict(placeForm.elements.namedItem('location').value.trim()),box=placeForm.querySelector('[data-location-conflict]');
    box.innerHTML=target?`<section class="income-collision"><h3>此地点当天已有记录</h3><p>当前记录 ${esc(money(row.amountCents))}，目标记录 ${esc(money(target.amountCents))}。请选择实际情况：</p><label><input type="radio" name="resolution" value="sum" required><span><strong>两笔不同收入，相加归入此地点</strong><small>最终 ${esc(money(row.amountCents+target.amountCents))}，微信 ${esc(money((row.wechatCents||0)+(target.wechatCents||0)))} / 支付宝 ${esc(money((row.alipayCents||0)+(target.alipayCents||0)))}</small></span></label><label><input type="radio" name="resolution" value="duplicate" required><span><strong>同一笔收入重复填写，只保留目标记录</strong><small>最终 ${esc(money(target.amountCents))}，微信 ${esc(money(target.wechatCents||0))} / 支付宝 ${esc(money(target.alipayCents||0))}</small></span></label><p>两笔登记历史都会保留，原位置余额归零；目标按日总额记录，不推测单数。</p><label><input type="checkbox" name="confirmed" required><span>已核对两笔收入，确认按所选方式处理</span></label></section>`:'<p class="hint">此地点没有同日重复记录，保存后只变更地点。</p>';
   };
   bindPicker(placeForm,drawConflict);drawConflict();return;
  }
  edit(row);
 });
 document.addEventListener('change',event=>{
  if(event.target.id==='income-month' && /^(20\d{2}|21\d{2})-(0[1-9]|1[0-2])$/.test(event.target.value)){month=event.target.value;render();}
  if(event.target.id==='income-year' && /^(20\d{2}|21\d{2})$/.test(event.target.value)){month=event.target.value+month.slice(4);render();}
 });
 return {html,edit};
}
