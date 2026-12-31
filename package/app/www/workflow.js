import {canShoot,roleLabel} from './people.js';
import { paymentMethodCards } from './payment-methods.js';
import { deliveryNames, bookingMoney, bookingDeadlines } from './booking-view.js';

export function quickReceiptHTML(booking,payments,{esc,money,today,canRecord}){
 const finance=bookingMoney(booking,payments),net=finance.net,paid=finance.total>0 && net>=finance.total;
 const current=paid?'已收全款':net>0?'部分收款':'待收款';
 if(!canRecord)return `<div class="booking-receipt full"><strong>收款情况：${current}</strong><small>由管理员或统筹登记实际收款。</small></div>`;
 return `<div class="booking-receipt full" data-quick-receipt data-existing-net="${net}"><span class="booking-block-title">收款情况</span><p class="hint">${booking.id?`已有净收款 ${esc(money(net))}；` : ''}选好后随预约保存，不会自动发起支付。</p><input type="hidden" name="quickReceiptMode" value=""><div class="booking-choice-row" role="group" aria-label="收款情况"><button type="button" class="booking-choice ${net===0?'active':''}" data-receipt-choice="unpaid" aria-pressed="${net===0}">待收款</button><button type="button" class="booking-choice ${net>0&&!paid?'active':''}" data-receipt-choice="partial" aria-pressed="${net>0&&!paid}">部分收款</button><button type="button" class="booking-choice ${paid?'active':''}" data-receipt-choice="paid" aria-pressed="${paid}">已收全款</button></div><div class="booking-receipt-inputs" data-receipt-inputs hidden><label class="field" data-receipt-amount hidden>本次实际收到（元）<input name="quickReceiptAmount" type="number" min="0.01" max="1000000" step="0.01" placeholder="填写本次收到金额" disabled></label><label class="field">收款方式<select name="quickReceiptMethod" disabled><option value="unknown">未记录</option><option value="wechat">微信</option><option value="alipay">支付宝</option></select></label><label class="field">实际收款日期<input name="quickReceiptDate" type="date" value="${esc(today)}" max="${esc(today)}" disabled></label><small class="hint" data-receipt-hint></small></div><p class="hint" data-receipt-message></p></div>`;
}

export function readQuickReceipt(data){
 const mode=data.get('quickReceiptMode');if(!mode)return null;
 if(!['paid','partial'].includes(mode))throw Error('请选择有效收款状态');
 const value={mode,date:data.get('quickReceiptDate')};
 if(data.has('quickReceiptMethod'))value.method=data.get('quickReceiptMethod') || 'unknown';
 if(mode==='partial'){
  const text=String(data.get('quickReceiptAmount') || '').trim();
  if(!/^\d{1,7}(\.\d{1,2})?$/.test(text))throw Error('请填写本次实际收到的金额，最多两位小数');
  const [whole,fraction='']=text.split('.');value.amountCents=Number(whole)*100+Number(fraction.padEnd(2,'0'));
  if(value.amountCents<1 || value.amountCents>100000000)throw Error('收款金额须在0.01至100万元之间');
 }
 if(!value.date)throw Error('请选择实际收款日期');return value;
}

export function bookingLifecycle(status,delivery='untracked',isNew=false){
 const labels={pending:'待人员确认',confirmed:'待拍摄',completed:'已拍摄',cancelled:'已取消'};
 const next={untracked:['selecting','开始选片'],selecting:['retouching','进入后期制作'],retouching:['ready','制作完成，待交付'],ready:['delivered','确认已交付']};
 return {label:isNew?(status==='completed'?'补录历史拍摄':'新建预约'):labels[status] || '待确认',showDelivery:status!=='cancelled' && (status==='completed' || delivery!=='untracked'),next:status==='cancelled'?null:next[delivery] || null};
}

export function setupBookingLifecycle(root,{booking=null}={}){
 const status=root.querySelector('[name=status]'),delivery=root.querySelector('[name=deliveryStatus]');if(!status)return;
 const isNew=!booking?.id,statusHost=document.createElement('div');statusHost.className='booking-lifecycle';status.after(statusHost);status.hidden=true;
 const field=status.closest('.field');field.querySelector('span')?.replaceChildren(document.createTextNode(isNew?'预约方式':'当前状态'));
 const hint=field.querySelector('.hint');if(hint)hint.textContent='';
 let deliveryHost;
 if(delivery){delivery.hidden=true;deliveryHost=document.createElement('div');deliveryHost.className='booking-delivery-flow';delivery.after(deliveryHost);}
 const change=(select,value)=>{
  if(![...select.options].some(option=>option.value===value)){const option=document.createElement('option');option.value=value;option.textContent=value;select.append(option);}
  select.value=value;select.dispatchEvent(new Event('change',{bubbles:true}));root.dispatchEvent(new Event('draft-change',{bubbles:true}));
 };
 const action=(text,callback,primary=false)=>{const button=document.createElement('button');button.type='button';button.className=primary?'button small primary':'button small';button.textContent=text;button.onclick=callback;return button;};
 function paint(){
  const flow=bookingLifecycle(status.value,delivery?.value || 'untracked',isNew);statusHost.replaceChildren();
  if(isNew){
   const choices=document.createElement('div');choices.className='booking-choice-row';choices.setAttribute('role','group');choices.setAttribute('aria-label','预约方式');
   for(const [value,label]of [['pending','正常预约'],['completed','补录已拍摄']]){const button=action(label,()=>change(status,value));button.className='booking-choice';const selected=status.value===value;button.classList.toggle('active',selected);button.setAttribute('aria-pressed',String(selected));choices.append(button);}statusHost.append(choices);
  }else{
   const badge=document.createElement('strong');badge.className='booking-current-state';badge.textContent=flow.label;statusHost.append(badge);
   if(status.value==='confirmed')statusHost.append(action('拍摄完成，安排交付',()=>change(status,'completed'),true));
   const advanced=document.createElement('details');advanced.className='booking-status-correction';
   const summary=document.createElement('summary');summary.textContent=status.value==='cancelled'?'恢复预约':'取消 / 状态更正';advanced.append(summary);
   const choices=document.createElement('div');choices.className='booking-choice-row';
   for(const [value,label]of [['pending','恢复正常预约'],['completed','改为已拍摄'],['cancelled','取消预约']]){if(value!==status.value)choices.append(action(label,()=>change(status,value)));}advanced.append(choices);statusHost.append(advanced);
  }
  const note=document.createElement('small');note.className='hint';note.textContent=isNew && status.value!=='completed'?'本人创建通常自动确认；涉及其他人员时等待本人接单。拍完后再安排交付。':status.value==='pending'?'等待相关人员本人确认后进入待拍摄；不能代替他人确认。':status.value==='cancelled'?'取消不会自动退款，已有费用和收款记录保留。':'状态按实际情况调整，保存后生效。';statusHost.append(note);
  if(!delivery)return;
  delivery.closest('.field').hidden=!flow.showDelivery;
  deliveryHost.replaceChildren();
  if(!flow.showDelivery)return;
  const track=document.createElement('div');track.className='booking-delivery-track';track.setAttribute('aria-label','交付流程');
  for(const [key,label]of Object.entries(deliveryNames)){const button=action(label,()=>change(delivery,key));button.className='booking-delivery-step';const active=delivery.value===key;button.classList.toggle('active',active);button.setAttribute('aria-pressed',String(active));track.append(button);}deliveryHost.append(track);
  if(flow.next)deliveryHost.append(action(flow.next[1],()=>change(delivery,flow.next[0]),true));
  const help=document.createElement('small');help.className='hint';help.textContent='通常：选片 → 后期制作 → 待交付 → 已交付；无需选片可直接点后期制作。切换阶段不会登记收款。';deliveryHost.append(help);
 }
 status.addEventListener('change',paint);delivery?.addEventListener('change',paint);paint();
}

export function setupBookingChoices(root,options={}){
 setupBookingLifecycle(root,options);paymentMethodCards(root);
 const receipt=root.querySelector('[data-quick-receipt]');if(!receipt)return;
 const updateExistingSelection=()=>{
  if(receipt.querySelector('[name=quickReceiptMode]').value)return;
  const net=Number(receipt.dataset.existingNet),text=root.querySelector('#price-preview')?.textContent || '';
  const total=text.startsWith('¥')?Math.round(Number(text.replace(/[^\d.]/g,''))*100):0;
  const selected=net<=0?'unpaid':total>0 && net>=total?'paid':'partial';
  for(const item of receipt.querySelectorAll('[data-receipt-choice]')){const active=item.dataset.receiptChoice===selected;item.classList.toggle('active',active);item.setAttribute('aria-pressed',String(active));}
 };
 for(const type of ['input','change'])root.addEventListener(type,event=>{if(!event.target.closest('[data-quick-receipt]'))queueMicrotask(updateExistingSelection);});
 updateExistingSelection();
 receipt.addEventListener('click',event=>{
  const button=event.target.closest('[data-receipt-choice]');if(!button)return;
  const choice=button.dataset.receiptChoice,net=Number(receipt.dataset.existingNet),message=receipt.querySelector('[data-receipt-message]');
  if(choice==='unpaid' && net>0){message.textContent='已有收款不会直接清空，请展开记录并登记退款或冲正。';return;}
  message.textContent='';receipt.querySelector('[name=quickReceiptMode]').value=choice==='unpaid'?'':choice;
  for(const item of receipt.querySelectorAll('[data-receipt-choice]')){item.classList.toggle('active',item===button);item.setAttribute('aria-pressed',String(item===button));}
  receipt.querySelector('[data-receipt-inputs]').hidden=choice==='unpaid';receipt.querySelector('[data-receipt-amount]').hidden=choice!=='partial';
  const amount=receipt.querySelector('[name=quickReceiptAmount]'),date=receipt.querySelector('[name=quickReceiptDate]');amount.disabled=choice!=='partial';amount.required=choice==='partial';date.disabled=choice==='unpaid';date.required=choice!=='unpaid';
  const method=receipt.querySelector('[name=quickReceiptMethod]');if(method)method.disabled=choice==='unpaid';
  receipt.querySelector('[data-receipt-hint]').textContent=choice==='paid'?'保存时按最终报价减已有净收款，登记剩余款项；已收齐不会重复记账。':'仅登记本次实际收到的金额，系统自动计算剩余未收。';
  receipt.dispatchEvent(new Event('draft-change',{bubbles:true}));
 });
}

export const taskNames = { due: '待收款', delivery: '待交付', untracked: '待补交付记录', confirm: '待我确认', deadlines:'到期提醒' };

export function workspaceTasks(state) {
  const tasks = { due: [], delivery: [], untracked: [], confirm: [], deadlines: [], dueCents: 0 };
  const today=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
  const financial = canShoot(state.user);
  const net = new Map();
  for (const p of state.payments || []) net.set(p.bookingId, (net.get(p.bookingId) || 0) + (p.type === 'receipt' ? p.amountCents : -p.amountCents));
  for (const b of state.bookings || []) {
    if (b.kind !== 'shoot' || b.status === 'cancelled') continue;
    if (b.canConfirm) tasks.confirm.push(b);
    if (!financial || !b.editable) continue;
    const reminders=bookingDeadlines(b,[],today,net.get(b.id) || 0);if(reminders.some(item=>item.urgent))tasks.deadlines.push({...b,deadlineReminders:reminders.filter(item=>item.urgent)});
    if (b.pricing && !['none', 'mutual'].includes(b.pricing.mode) && Number.isSafeInteger(b.pricing.totalCents)) {
      const due = Math.max(0, b.pricing.totalCents - (net.get(b.id) || 0));
      if (due > 0) { tasks.due.push({ ...b, dueCents: due }); tasks.dueCents += due; }
    }
    if (['selecting', 'retouching', 'ready'].includes(b.deliveryStatus)) tasks.delivery.push(b);
    else if ((!b.deliveryStatus || b.deliveryStatus === 'untracked') && b.status === 'completed') tasks.untracked.push(b);
  }
  for (const key of Object.keys(taskNames)) tasks[key].sort((a,b)=>key==='deadlines'?a.deadlineReminders[0].date.localeCompare(b.deadlineReminders[0].date)||a.start.localeCompare(b.start):a.start.localeCompare(b.start)||a.id.localeCompare(b.id));
  return tasks;
}

export function continuationOptions(data) {
  return { person: data.get('photographerId'), day: String(data.get('start') || '').slice(0, 10) };
}

export function workspaceHTML({ state, esc, roleNames, canSchedule, icons, money = n => '¥' + (n / 100).toFixed(2) }) {
  const staff = !canShoot(state.user), tasks = workspaceTasks(state);
  const card = (key, hint) => `<button type="button" class="work-task" data-work-task="${key}"><span>${taskNames[key]}<span aria-hidden="true">›</span></span><strong>${tasks[key].length}<small>项</small></strong><small>${hint}</small></button>`;
  const groups = [
    ['拍摄与客户', [['schedule', '档期日历', '查看安排与可约时间'], ...(!staff ? [['customers', '客户管理', '联系方式与拍摄往来'], ['media', '客片展示', '整理与查看关联照片'], ['packages', '套餐与报价', '套餐价目与分享']] : [['media', '客片展示', '查看有权限的作品']])]],
    ['团队与经营', [['team', '人员与排班', '团队成员与可约时间'], ...(canSchedule ? [['dailyIncome','摄影打野','逐单记收入，或填写当天总额'],['revenue', '营业统计', '拍摄金额与实际收退款'],['contracts','电子合同','选择档期填合同，模板与导出版本']] : [])]],
    ['设置', [['settings', '设置与备份', '工作室配置与数据备份']]]
  ];
  const accountHTML=`<section class="work-account"><h3 class="phone-workspace-label">我的账号</h3><div class="phone-workspace-menu"><button type="button" data-action="account-self"><span><strong>修改密码</strong><small>管理当前账号的登录密码</small></span><span aria-hidden="true">›</span></button><button type="button" class="phone-logout" data-action="logout"><span><strong>退出登录</strong></span><span aria-hidden="true">›</span></button></div></section>`;
  return `<div class="workbench"><section class="phone-identity"><span class="avatar">${esc(state.user.name.slice(0, 1))}</span><div><h2>${esc(state.user.name)}</h2><p>${esc(roleLabel(state.user))} · 摄影档期</p></div></section><section aria-label="工作待办"><div class="work-section-title"><h2>工作待办</h2><small>全部日期 · 按当前权限</small></div><div class="work-task-grid">${canSchedule ? card('due', '剩余 ' + money(tasks.dueCents) + ' · 含未来预约') + card('delivery', '待选片 / 待精修 / 待交付') + card('deadlines','即将到期 / 已逾期') : ''}${card('confirm', '需要本人确认的拍摄安排')}</div>${canSchedule && tasks.untracked.length ? `<button type="button" class="work-untracked" data-work-task="untracked">已拍摄但未记录交付阶段 <strong>${tasks.untracked.length} 项 ›</strong></button>` : ''}${canSchedule ? '<p class="hint">待收款按约定金额减累计净收款计算，不代表逾期；已取消、未报价与互勉预约不计入。</p>' : ''}</section><div class="work-section-title"><h2>常用工具</h2></div><label class="work-tool-search"><span>搜索工具</span><input type="search" id="work-tool-search" placeholder="档期、客户、报价…" autocomplete="off"></label><div class="work-tools">${groups.map(([label, entries]) => `<section data-tool-group><h3 class="phone-workspace-label">${label}</h3><div class="phone-workspace-menu">${entries.map(([page, title, hint]) => `<button type="button" data-tool-card data-nav="${page}"><span class="phone-menu-icon">${icons[page] || ''}</span><span><strong>${title}</strong><small>${hint}</small></span><span aria-hidden="true">›</span></button>`).join('')}</div>${label==='设置'?accountHTML:''}</section>`).join('')}</div><p id="work-tool-empty" class="hint" role="status" hidden>没有匹配的工具，试试其他关键词。</p></div>`;
}

export function taskListHTML(state, key, query, { esc, name, customer, money, manager }) {
  if (!Object.hasOwn(taskNames, key)) return '';
  const tasks = workspaceTasks(state), term = query.trim().toLocaleLowerCase();
  const rows = tasks[key].filter(b => [b.title, b.start, name(b.photographerId), customer(b.customerId)?.name].join(' ').toLocaleLowerCase().includes(term));
  return `<p class="hint" role="status">${query ? '匹配 ' + rows.length + ' / ' : '共 '}${tasks[key].length} 项 · 全部日期${key === 'due' ? ' · 未收合计 ' + esc(money(rows.reduce((sum, b) => sum + b.dueCents, 0))) : ''}</p><div class="work-task-list">${rows.map(b => `<article><button type="button" class="work-task-detail" data-booking="${esc(b.id)}"><strong>${esc(b.title)}</strong><span>${esc(b.start.replace('T', ' '))}–${esc(b.end.slice(11))}</span><small>${esc([name(b.photographerId), customer(b.customerId)?.name].filter(Boolean).join(' · '))}</small><b>${key === 'due' ? '剩余未收 ' + esc(money(b.dueCents)) : key === 'deadlines' ? esc(b.deadlineReminders.map(item=>item.text+'（'+item.date+'）').join(' · ')) : key === 'confirm' ? '等待本人确认' : esc(deliveryNames[b.deliveryStatus] || '未记录交付阶段')}</b></button><div class="work-task-actions">${key === 'deadlines'?`<button type="button" class="button small" data-deadline-booking="${esc(b.id)}">调整提醒</button>`:''}${key === 'due' && manager ? `<button type="button" class="button small" data-payment-booking="${esc(b.id)}">登记收款</button>` : ['delivery', 'untracked'].includes(key) ? `<button type="button" class="button small" data-delivery-booking="${esc(b.id)}">更新交付阶段</button>` : ''}<button type="button" class="link-button" data-booking="${esc(b.id)}">查看预约 ›</button></div></article>`).join('') || '<p class="work-task-empty">' + (query ? '没有匹配的预约，请调整搜索条件。' : '当前没有这类待办。') + '</p>'}</div>`;
}

// Move existing controls; never replace their values when changing layout.
export function setupQuickBooking(dialog, compact) {
 const body=dialog.querySelector('#dialog-body'),panes=[...body.querySelectorAll('[data-booking-pane]')];
 if(!panes.length)return;
 const nodes=panes.filter(p=>p.dataset.bookingPane!=='payments').flatMap(p=>[...p.children]);
 const payment=panes.find(p=>p.dataset.bookingPane==='payments');
 const container=document.createElement('div');container.className='booking-card-sections';
 const definitions=[['delivery','预约进度','按流程操作 · 保存后生效',false],['arrange','拍摄安排','主题、时间、摄影师与地点',false],['customer','客户与报价','关联客户 · 金额为报价，不代表收款',false],['tags','拍摄标签','单选分类 · 统一颜色',false],['crew','协作人员','化妆师与助理，按需选择',true],['cost','其他成本','本单支出，与客户报价分开',true],['deadlines','日期与提醒','交付与收款截止日期',true],['notes','备注与沟通','内部备注、协作说明',true]];
 const grids={};
 for(const [key,title,hint,optional]of definitions){
  const section=document.createElement(optional?'details':'section');section.className='booking-form-card';section.dataset.bookingBlock=key;
  section.innerHTML=optional?`<summary><strong>${title}</strong><small>${hint}</small></summary><div class="form-grid"></div>`:`<div class="booking-card-heading"><h3>${title}</h3><small>${hint}</small></div><div class="form-grid"></div>`;
  grids[key]=section.lastElementChild;container.append(section);
 }
 const keyFor=node=>{
   const names=[...node.querySelectorAll('[name]')].map(el=>el.name);
   if(node.matches('.booking-deadline-fields'))return 'deadlines';
   if(node.matches('.booking-tags-field,.booking-services-field') || names.includes('category') || names.includes('serviceTypes'))return 'tags';
   if(node.matches('[data-cost-fields]'))return 'cost';
   if(names.some(name=>['makeupArtistId','assistantIds'].includes(name)) || node.textContent.includes('暂无助理成员') || node.textContent.includes('暂无助理'))return 'crew';
   if(names.some(name=>['notes','crewNotes'].includes(name)))return 'notes';
   if(names.some(name=>['status','deliveryStatus'].includes(name)) || node.textContent.includes('提交后等待') || node.textContent.includes('本人创建'))return 'delivery';
   if(node.querySelector('[data-quick-receipt]') || node.matches('[data-quick-receipt]') || names.includes('customerId') || node.matches('[data-price-section]') || node.querySelector('#price-choice,#price-preview'))return 'customer';
   return 'arrange';
 };
 for(const node of nodes)grids[keyFor(node)].append(node);
 for(const key of ['arrange','customer']){
  const order=key==='arrange'?['title','start','end','photographerId','location']:['customerId','priceChoice'];
  const children=[...grids[key].children];children.sort((a,b)=>{const rank=node=>{const i=order.findIndex(name=>node.querySelector(`[name="${name}"]`));return i<0?99:i;};return rank(a)-rank(b);});
  grids[key].append(...children);
 }
 const basic=panes.find(p=>p.dataset.bookingPane==='basic');basic.before(container);
 for(const pane of panes)if(pane!==payment)pane.remove();
 body.querySelector('.booking-tabs')?.remove();
 if(payment){
  const section=document.createElement('details');section.className='booking-payment-history full';section.innerHTML='<summary>历史收退款 / 退款更正</summary>';
  payment.hidden=false;section.append(payment);grids.customer.append(section);
 }
 const mode=document.createElement('div');mode.className='booking-mode';mode.innerHTML='<p>先填拍摄安排，关联客户与报价；其他按需补充。</p><button type="button" class="link-button" data-booking-mode>展开选填</button>';container.before(mode);
 const reuse=body.querySelector('.booking-reuse-note');
 if(reuse && !reuse.querySelector('p')){
  const link=reuse.querySelector('[data-template-picker]');
  if(link){link.textContent='从已有预约复用 ›';mode.querySelector('p').replaceWith(link);reuse.remove();mode.classList.add('booking-compact-tools');}
 }
 let expanded=!compact;
 function paint(){dialog.classList.add('booking-grouped');dialog.classList.remove('booking-simple');mode.querySelector('[data-booking-mode]').textContent=expanded?'收起选填':'展开选填';for(const section of container.querySelectorAll('details.booking-form-card'))section.open=expanded;}
 mode.querySelector('[data-booking-mode]').onclick=()=>{expanded=!expanded;paint();};paint();
 for(const [key,names]of [['crew',['makeupArtistId','assistantIds']],['notes',['notes','crewNotes']]]){
  const section=grids[key].parentElement;if([...grids[key].querySelectorAll('input,select,textarea')].some(el=>names.includes(el.name) && (el.type==='checkbox'?el.checked:!!el.value.trim())))section.open=true;
 }
 const costFields=grids.cost.querySelector('[data-cost-fields]');if(costFields)costFields.open=true;
 if(grids.cost.querySelector('[data-cost-row]'))grids.cost.parentElement.open=true;
}
