import {feishuFieldHelp} from './feishu-help.js';
import {createFeishuSettings} from './feishu-settings.js';
import {installControlPickers} from './control-pickers.js';
import {field,input,select,textarea,empty,button,escapeHTML} from './ui.js';
import { createStaff } from './staff.js';
import {workRoles,worksAs,canManage,canRunBusiness,createPersonLabels,roleLabel,nameKey,workRoleNames,accessRoleNames,personBusy} from './people.js';
import { paymentMethodCards, installColorPresets } from './payment-methods.js';
import { ledgerHTML, ledgerExplanationHTML, ledgerScopes } from './ledger.js';
import { createBookingTags } from './booking-tags.js';
import { createContracts } from './contracts.js';
import { createCosts } from './costs.js';
import { notificationJobsHTML } from './notification-jobs.js';
import {settingsPageHTML} from './settings-page.js';
import { createWeather } from './weather.js';
import { lunarDate } from './lunar.js';
import { taskNames, taskListHTML, continuationOptions, setupQuickBooking, quickReceiptHTML, readQuickReceipt, setupBookingChoices } from './workflow.js';
import { createPreparation, parseChecklist, detailInfoHTML } from './preparation.js';
import { createMaps } from './maps.js';
import { createAuth } from './auth.js';
import { createTeam } from './team.js';
import { createGallery } from './gallery.js';
import { createFeatures } from './features.js';
import { createEditorSession } from './editor-session.js';
import { createApiClient,createBackupDownload } from './api-client.js';
import { dayIncomeSummary, incomeCalendarCounts, calendarCountLabel, revenuePeriodRange, revenuePeriodHTML, calendarMonthSummaryHTML, calendarStatusMatches, calendarStatusHTML, calendarTagsHTML, mobileCalendarHTML, mobileAgendaHTML, mobileWorkspaceHTML, mobileRevenueHTML } from './mobile.js';
import { deliveryNames, deadlineFieldsHTML, readDeadlines, bookingDuration, reusableBooking, scheduleFocusHTML, bookingDetailHTML, paymentTotals } from './booking-view.js';
import { incomeCalendarEntries, createDailyIncome, createOptions, dailyIncomeRowsHTML, paymentMethodName } from './daily-income.js';
const BASE = '/app/lumotionflow';
installColorPresets();
installControlPickers();
const $ = selector => document.querySelector(selector);
const esc = escapeHTML;
const today = () => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date());
const date = value => new Date(value + 'T00:00:00Z');
const dayKey = d => d.toISOString().slice(0, 10);
const shift = (d, n) => { const copy = date(d); copy.setUTCDate(copy.getUTCDate() + n); return dayKey(copy); };
const weekdays = ['日', '一', '二', '三', '四', '五', '六'];
const roleNames = { admin: '管理员', coordinator: '接待 / 统筹', member:'普通成员', photographer: '摄影师', makeup: '化妆师', assistant: '助理' };
const statusNames = { pending: '待确认', confirmed: '已确认', completed: '已完成', cancelled: '已取消' };
const viewNames = { contracts:'电子合同', workspace: '工作台', revenue: '营业统计', schedule: '档期日历', customers: '客户管理', media: '客片展示', team: '人员与排班', packages: '套餐与报价', settings: '设置与备份' };
const subtitles = { contracts:'从已有预约生成合同，模板复用与导出版本留存。', workspace: '待办集中处理，常用工具随手可达。', revenue: '统一查看预约项目、零散收入与实际收退款。', schedule: '把团队的时间排好，让创作从容发生。', customers: '记住每一份信任，认真对待每一次相遇。', media: '按文件夹整理作品，让拍摄的人与故事相连。', team: '管理工作室人员与角色，用日历安排每一个可约时段。', packages: '把拍摄的价值，清晰地传达给客户。', settings: '管理服务连接、团队协作与数据安全。' };
let ledgerTab='projects',ledgerMetric='profit',ledgerMonth=Number(today().slice(5,7)),revenueScope='all';
let revenueData, revenueMode='month', revenueFrom=today().slice(0,7)+'-01', revenueTo=revenuePeriodRange('month',today().slice(0,7)).to;
const compactScreen = window.matchMedia('(max-width: 760px), (max-width: 1024px) and (pointer: coarse)');
const navIcons = Object.fromEntries([...document.querySelectorAll('.sidebar [data-nav]')].map(button => [button.dataset.nav, button.querySelector('svg').outerHTML]));
navIcons.dailyIncome = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><rect x="3" y="5" width="18" height="15" rx="3"/><path d="M3 10h18M8 3v4m8-4v4m-7 8 3 3 3-3m-3-4v7"/></svg>';
navIcons.contracts = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6M8 13h8M8 17h4m2 1 2 2 4-4"/></svg>';
$('#mobile-nav').innerHTML = [['schedule', '档期'], ['customers', '客户'], ['create', '新建'], ['media', '客片'], ['workspace', '工作台']].map(([page, label]) => page === 'create' ? '<button type="button" id="mobile-create" aria-label="新建记录"><span class="phone-plus" aria-hidden="true">＋</span></button>' : `<button type="button" data-nav="${page}">${navIcons[page] || navIcons.settings}<span>${label}</span></button>`).join('');
let calendarDayDetails = false;
let state, page = 'schedule', anchor = today(), selectedDay = today(), calendarView = 'month', photographerFilter = '', statusFilter = '', query = '', mediaPurpose = 'all', timer, busy = false;
const lunarHTML = day => { const value = lunarDate(day); return value ? `<small class="lunar-date ${value.festival ? 'is-festival' : ''}" title="${esc(value.full)}">${esc(value.label)}</small>` : ''; };
let syncPromise = null, syncContext = '', calendarViewChosen = false, filtersOpen = false, searchTimer;
let sessionGeneration=0,polling=null;
function invalidateLoads(){sessionGeneration++;syncPromise=null;syncContext='';polling=null;revenueData=null;revenueScope='all';indexedState=null;dataIndex=null;}
let indexedState, dataIndex;
function indexes() {
  if (indexedState !== state) {
    const days = new Map();
    for (const b of state.bookings) { const day = b.start.slice(0, 10); if (!days.has(day)) days.set(day, []); days.get(day).push(b); }
    dataIndex = { bookings: new Map(state.bookings.map(b => [b.id,b])), members: new Map(state.members.map(p => [p.id, p])), customers: new Map(state.customers.map(c => [c.id, c])), labels:createPersonLabels(state.members), days };
    indexedState = state;
  }
  return dataIndex;
}
const editor = createEditorSession({dialog:$('#editor'),form:$('#editor-form'),getState:()=>state,reload:()=>load(),toast,getBusy:()=>busy,setBusy:value=>{busy=value;},prepare:()=>{$('#quick-customer-form').reset();paymentMethodCards($('#editor-form'));}});
const draftGuard = editor.guard;
const manager = () => canManage(state?.user);
const admin = () => state?.user.role === 'admin';
const businessPeople = () => state.members.filter(m => !m.mergedInto&&canRunBusiness(m));
const person = id => indexes().members.get(id);
const customer = id => indexes().customers.get(id);
const label = person => indexes().labels(person);
const name = id => label(person(id));
const canSchedule = () => state && canRunBusiness(state.user);
const ownMedia = m => manager() || (m.bookingId ? indexes().bookings.get(m.bookingId)?.editable : m.ownerId === state.user.memberId);
const color = id => /^#[0-9a-f]{6}$/i.test(person(id)?.color ?? '') ? person(id).color : '#177e75';
function toast(message) { const el=$('#toast');el.textContent=message;el.hidden=false;if(el.showPopover){el.setAttribute('popover','manual');if(el.matches(':popover-open'))el.hidePopover();el.showPopover();}else([...document.querySelectorAll('dialog[open]')].at(-1) || document.body).append(el);clearTimeout(timer);timer=setTimeout(()=>{if(el.hidePopover&&el.matches(':popover-open'))el.hidePopover();el.hidden=true;},3500); }
function showError(message) { $('#error').textContent = message; $('#error').hidden = false; }
const api = createApiClient({base:BASE,getState:()=>state,setState:value=>{state=value;},getSession:()=>sessionGeneration,editor,getBusy:()=>busy,notify:toast,onUnauthorized:()=>auth.show(),esc});
const downloadBackup=createBackupDownload({base:BASE,getSession:()=>sessionGeneration,onUnauthorized:()=>auth.show()});
async function load(silent = false) {
  const generation=sessionGeneration;
  const context = page === 'revenue' ? `revenue:${revenueFrom}:${revenueTo}` : 'state';
  if (syncPromise) {
    const matching = context === syncContext;
    const result = await syncPromise;
    if(generation!==sessionGeneration)return false;
    if (!matching && page === 'revenue') return load(silent);
    return result;
  }
  syncContext = context;
  const pending=loadState(silent,generation).finally(() => { if(syncPromise===pending)syncPromise = null; });
  syncPromise=pending;
  return syncPromise;
}
async function loadState(silent,generation) {
  try {
    const latest=await api('state');
    if(generation!==sessionGeneration)return false;
    state=latest;
    revenueData = null;
    if (page === 'revenue' && canSchedule()) {
      const from=revenueFrom,to=revenueTo;
      try {
        const result = await api(`revenue?from=${from}&to=${to}`);
        if(generation!==sessionGeneration)return false;
        if(page==='revenue' && revenueFrom===from && revenueTo===to)revenueData=result;
      }
      catch (error) { if (generation!==sessionGeneration||error.staleSession||error.status === 401) return false; toast('营业统计暂时无法读取，请稍后刷新'); }
    }
    $('#error').hidden = true;
    $('#profile').innerHTML = `<span class="avatar">${esc(state.user.name.slice(0, 1))}</span><div>${esc(state.user.name)}<small>${roleLabel(state.user)}</small></div><button type="button" class="icon-button" data-action="account-self" title="修改密码" aria-label="修改密码">⚿</button><button type="button" class="icon-button" data-action="logout" title="退出登录" aria-label="退出登录">↪</button>`;
    $('#account-avatar').textContent = state.user.name.slice(0, 1);
    $('#account-name').textContent = state.user.name;
    $('#account-role').textContent = roleLabel(state.user);
    $('#sync-status').textContent = `已同步 · ${new Date().toLocaleTimeString('zh-CN', { hour12: false })} · 修订 ${state.revision}`;
    render(); if(location.hash.startsWith('#booking=')){const id=decodeURIComponent(location.hash.slice(9));history.replaceState(null,'',location.pathname+location.search);const b=state.bookings.find(b=>b.id===id&&(b.editable||b.assigned));bookingDetail(b);}return true;
  } catch (error) {
    if(generation!==sessionGeneration||error.staleSession)return false;
    if(error.status===401)return false;
    if (!silent) showError(error.message);
    $('#sync-status').textContent = '未能同步，请重试';
    if (!state) $('#content').innerHTML = empty('工作室尚未就绪', esc(error.message));
    return false;
  }
}
function period() {
  const d = date(anchor);
  if (calendarView === 'month' || (compactScreen.matches && calendarView === 'list')) return [anchor.slice(0, 7) + '-01', dayKey(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1)))];
  if (calendarView === 'day') return [anchor, shift(anchor, 1)];
  const start = shift(anchor, -(d.getUTCDay() + 6) % 7);
  return [start, shift(start, 7)];
}
function filteredBookings(ignoreStatus = false) {
  const [start, end] = period();
  const totals = !ignoreStatus && ['due','paid'].includes(statusFilter) ? paymentTotals(state.payments) : new Map();
  return state.bookings.filter(b => b.start.slice(0, 10) >= start && b.start.slice(0, 10) < end && (!photographerFilter || b.photographerId === photographerFilter) && (ignoreStatus || calendarStatusMatches(b, statusFilter, totals)) && (!query || [b.title, b.category, b.location, name(b.photographerId), customer(b.customerId)?.name].join(' ').toLowerCase().includes(query.toLowerCase()))).sort((a, b) => a.start.localeCompare(b.start));
}
function focusHTML() {
  const now = today() + 'T' + new Intl.DateTimeFormat('sv-SE', {timeZone:'Asia/Shanghai',hour:'2-digit',minute:'2-digit',hourCycle:'h23'}).format(new Date());
  const rows = state.bookings.filter(b => (canRunBusiness(state.user) || b.assigned) && (!photographerFilter || b.photographerId === photographerFilter) && (!query || [b.title,b.category,b.location,name(b.photographerId),customer(b.customerId)?.name].join(' ').toLowerCase().includes(query.toLowerCase())));
  return scheduleFocusHTML(rows, {now,esc,name,customer,statusNames,compact:compactScreen.matches});
}
function render() {
  if (!state) return;

  const staff = !canRunBusiness(state.user);
  if (staff && ['revenue', 'customers', 'packages', 'contracts', 'dailyIncome'].includes(page)) page = 'schedule';
  document.querySelectorAll('[data-nav]').forEach(el => { el.classList.toggle('active', el.dataset.nav === (el.closest('#mobile-nav') && !['schedule', 'customers', 'media'].includes(page) ? 'workspace' : page)); el.setAttribute('aria-current', el.classList.contains('active') ? 'page' : 'false'); el.hidden = staff && ['revenue', 'customers', 'packages', 'contracts'].includes(el.dataset.nav); });
  $('#breadcrumb').textContent = viewNames[page];
  $('#page-title').textContent = viewNames[page];
  $('#page-subtitle').textContent = subtitles[page];
  const primary = $('#primary-action'); primary.hidden = false; primary.disabled = false;
  $('#calendar-income-action').hidden = page!=='schedule'||!canRunBusiness(state.user);
  const actions = { schedule: ['＋ 新建预约', () => bookingEditor()], customers: ['＋ 添加客户', () => customerEditor()], media: ['＋ 添加客片', () => mediaEditor()], team: ['＋ 添加人员', () => memberEditor()], packages: [manager() ? '＋ 添加套餐' : '导出套餐图片', () => manager() ? features.packageEditor() : features.exportAllPackages()] };
  if (actions[page]) {
    primary.textContent = actions[page][0]; primary.onclick = actions[page][1];
    primary.hidden = (page === 'team' && !admin()) || (page === 'media' && staff);
    primary.disabled = page === 'schedule' && (!canSchedule() || !businessPeople().some(p => p.active));
  } else primary.hidden = true;
  $('#mobile-title').textContent = ({schedule:'档期',customers:'客户',media:'客片'})[page] || viewNames[page];
  $('#mobile-subtitle').textContent = page === 'schedule' ? '拍摄档期 · 工作室日程' : '拍摄档期 · ' + roleLabel(state.user);
  $('#mobile-avatar').textContent = state.user.name.slice(0, 1);
  $('#mobile-back').hidden = ['schedule', 'customers', 'media', 'workspace'].includes(page);
  $('#mobile-create').hidden = staff || createOptions(page,{financial:canSchedule(),canBook:businessPeople().some(p=>p.active),primary:!primary.hidden&&!primary.disabled}).length===0;
  let galleryActions=$('#gallery-heading-actions');
  if(!galleryActions){galleryActions=document.createElement('div');galleryActions.id='gallery-heading-actions';primary.before(galleryActions);}
  galleryActions.hidden=page!=='media';galleryActions.innerHTML=page==='media'?gallery.headingActions():'';
  $('#content').innerHTML = ({ contracts: contracts.html, revenue: revenueHTML, schedule: scheduleHTML, customers: customersHTML, media: mediaHTML, team: teamHTML, settings: settingsHTML, workspace: () => mobileWorkspaceHTML({state,esc,roleNames,canSchedule:canSchedule(),icons:navIcons,money}), packages: features.packagesHTML })[page]();
  if (page === 'schedule') weather.refresh();
  if (page === 'settings') feishuSettings.refresh();
}
function scheduleHTML() {
  const rows = filteredBookings().filter(b => canRunBusiness(state.user) || b.assigned), shoots = rows.filter(b => b.kind === 'shoot');
  const [start, end] = period();
  const title = calendarView === 'month' ? `${date(anchor).getUTCFullYear()} 年 ${date(anchor).getUTCMonth() + 1} 月` : calendarView === 'day' ? anchor.replaceAll('-', ' / ') : `${start.slice(5).replace('-', '.')} — ${shift(end, -1).slice(5).replace('-', '.')} <span class="count-label">${start.slice(0, 4)}</span>`;
  const options = businessPeople().map(p => `<option value="${esc(p.id)}" ${p.id === photographerFilter ? 'selected' : ''}>${esc(label(p))}${p.active ? '' : '（停用）'}</option>`).join('');
  const pending = state.bookings.filter(b => b.canConfirm);
  const fieldIncome=(state.dailyIncome || []).filter(row=>row.date>=start&&row.date<end&&(!photographerFilter||row.ownerId===photographerFilter)).reduce((sum,row)=>sum+row.amountCents,0);
  const net = fieldIncome + state.payments.filter(p=>p.date>=start && p.date<end && (!photographerFilter || p.photographerId===photographerFilter)).reduce((sum,p)=>sum+(p.type==='receipt'?p.amountCents:-p.amountCents),0);
  const summary = `${pending.length ? compactScreen.matches ? `<button type="button" class="phone-pending" data-stat="pending"><span><strong>${pending.length} 项预约需要你确认</strong><small>查看时间与人员安排后接单</small></span><span aria-hidden="true">›</span></button>` : `<div class="banner info"><strong>你有 ${pending.length} 条预约待确认</strong><p>请核对时间、地点后确认接单。</p>${pending.map(b => `<button class="button small" data-booking="${esc(b.id)}">${esc(b.start.replace('T', ' '))} · ${esc(b.title)}</button>`).join(' ')}</div>` : ''}<div class="stats">${[['本期拍摄', shoots.filter(b => b.status !== 'cancelled').length, '场故事，正在发生', '▧'], ['待确认', shoots.filter(b => b.status === 'pending').length, pending.length ? `其中需你确认 ${pending.length} 项（全部日期）` : '当前账号暂无需确认项', '◷'], ['已确认', shoots.filter(b => b.status === 'confirmed').length, '场拍摄，准备就绪', '✓'], ['净收款', canSchedule() ? money(net) : '—', canSchedule() ? '本期收款 − 退款 · 按收付日期' : '当前角色无财务权限', '¥']].map(([label, value, hint, icon]) => `<button type="button" class="stat stat-shortcut ${label === '待确认' && pending.length ? 'needs-confirmation' : ''}" data-stat="${({'本期拍摄':'shoots','待确认':'pending','已确认':'confirmed','净收款':'revenue'})[label]}" title="查看${label}"><div>${label}${label === '待确认' && pending.length ? '<span class="notification-dot" aria-label="有待本人确认项"></span>' : ''}<span class="stat-icon">${icon}</span></div><strong>${label === '净收款' ? value : value.toString().padStart(2, '0')}</strong><small>${hint}</small></button>`).join('')}</div>`;
  if (compactScreen.matches) return focusHTML() + phoneScheduleHTML(rows);
  return summary + focusHTML() + `
    <section class="panel"><div class="toolbar"><h2>${title}</h2><button class="icon-button" data-action="previous" aria-label="上一期">‹</button><button class="icon-button" data-action="next" aria-label="下一期">›</button>${button('today', '今天', 'small')}<div class="grow"></div><div class="segmented">${[['day', '日'], ['week', '周'], ['month', '月'], ['list', '列表']].map(([v, label]) => `<button class="${calendarView === v ? 'active' : ''}" data-view="${v}">${label}</button>`).join('')}</div><button type="button" class="button small filter-toggle" data-action="toggle-filters" aria-controls="schedule-filters" aria-expanded="${filtersOpen}">筛选${photographerFilter || statusFilter || query ? ' · 已启用' : ''}</button>${canSchedule() ? button('block', '＋ 休息 / 不可约', 'small') : ''}</div>
    <div class="filters" id="schedule-filters" ${compactScreen.matches && !filtersOpen ? 'hidden' : ''}><input id="search" aria-label="搜索预约" placeholder="⌕  搜索预约、客户或地点" value="${esc(query)}"><select id="photographer-filter" aria-label="筛选主导人员"><option value="">全部主导人员</option>${options}</select><select id="status-filter" aria-label="筛选预约状态"><option value="">全部预约</option>${Object.entries({...statusNames,...(canSchedule() ? {due:'待收款',paid:'已全款'} : {})}).map(([k, v]) => `<option value="${k}" ${statusFilter === k ? 'selected' : ''}>${v}</option>`).join('')}</select><span class="hint"><span class="legend-dot"></span>团队日程 · 角色权限保护</span></div>
    ${!businessPeople().length && !calendarIncomeRows().length ? empty('先添加第一位主导人员', '添加主导人员并在人员排班中开放可约时段，即可开始安排拍摄。', admin() ? button('add-member', '＋ 添加主导人员', 'primary') : '请联系管理员添加主导人员。') : calendarView === 'month' ? monthHTML(filteredBookings(true).filter(b => canRunBusiness(state.user) || b.assigned)) : calendarView === 'list' ? bookingTable(rows) : boardHTML(rows, start, end)}
    ${calendarStatusHTML(filteredBookings(true).filter(b => canRunBusiness(state.user) || b.assigned), statusFilter, state.payments, esc, canSchedule(),periodIncomeRows())}${calendarFilteredIncomeHTML()}<div class="calendar-legend"><span style="--color:#39a775">绿色标签：可预约</span><span style="--color:#b28a46">已满：暂无空档</span><span style="--color:#a7b1ab">未开放：未安排接单</span><span>月历颜色对应拍摄标签</span><span style="--color:#d2dad3">时间均为北京时间</span></div></section>`;
}
function calendarIncomeRows(day) {
  if(!canSchedule())return [];
  return (state.dailyIncome || []).filter(row=>row.amountCents>0 && (!day || row.date===day) && (!photographerFilter || row.ownerId===photographerFilter) && (!query || ['零散',row.date,name(row.ownerId)].join(' ').toLowerCase().includes(query.toLowerCase())));
}
function periodIncomeRows() {
  const [from,to]=period();return calendarIncomeRows().filter(row=>row.date>=from&&row.date<to);
}
function calendarIncomeHTML(day) {
  const income=calendarIncomeRows(day);
  return income.length?`<section class="calendar-income-detail"><h3>零散收入</h3>${dailyIncomeRowsHTML(income,{esc,money,name})}</section>`:'';
}
function calendarFilteredIncomeHTML() {
  const income=periodIncomeRows().filter(row=>calendarStatusMatches({...row,kind:'income'},statusFilter));
  return income.length?`<section class="calendar-income-results"><h3>零散收入 · ${calendarCountLabel(incomeCalendarCounts(income))}</h3>${dailyIncomeRowsHTML(income,{esc,money,name})}</section>`:'';
}
function phoneScheduleHTML(rows) {
  if (selectedDay.slice(0, 7) !== anchor.slice(0, 7)) selectedDay = anchor;
  const members = businessPeople().filter(p => !photographerFilter || p.id === photographerFilter);
  const calendarRows = filteredBookings(true).filter(b => canRunBusiness(state.user) || b.assigned);
  const context = { esc, color, name, customer, statusNames, incomePlaces:state.settings.incomePlaces || {} };
  const income=periodIncomeRows(),incomeItems=incomeCalendarEntries(income).filter(row=>calendarStatusMatches(row,statusFilter));
  const results=[...rows,...incomeItems].sort((a,b)=>a.start.localeCompare(b.start));
  const filterLabel = calendarDayDetails && !statusFilter ? '' : ({...statusNames,completed:'已完成',due:'待收款',paid:'已全款'})[statusFilter] || (income.length?'全部记录':'全部预约');
  const resultLabel=incomeItems.length?`${rows.length?rows.length+'预约 · ':''}零散${calendarCountLabel(incomeCalendarCounts(income.filter(row=>calendarStatusMatches({...row,kind:'income'},statusFilter))))}`:'';
  const dayRows=results.filter(b=>b.start.startsWith(selectedDay));
  const dayMoney=dayIncomeSummary(selectedDay,state.payments,calendarIncomeRows(),photographerFilter);
  const agenda = filterLabel ? mobileAgendaHTML(results, {...context,groupDays:true,emptyText:`本月暂无${filterLabel}的记录`}) : weather.inline(selectedDay) + (canSchedule()?`<div class="calendar-day-total"><div><span>当天收入</span><small>约拍净收 ${money(dayMoney.project)} · 零散 ${money(dayMoney.field)}</small></div><strong>${money(dayMoney.total)}</strong></div>`:'') + mobileAgendaHTML(dayRows, context);
  const monthSummary = calendarMonthSummaryHTML(filteredBookings(true).filter(b => canRunBusiness(state.user) || b.assigned), esc, money, canSchedule(),periodIncomeRows());
  const toolbar = `<div class="phone-calendar-toolbar"><div class="phone-calendar-top">${button('today', '今天', 'small calendar-today')}<div class="phone-month-navigation"><button type="button" class="icon-button" data-action="previous" aria-label="上一月">‹</button><h2>${Number(anchor.slice(0,4))}年${Number(anchor.slice(5,7))}月</h2><button type="button" class="icon-button" data-action="next" aria-label="下一月">›</button></div>${monthSummary}</div><div class="phone-calendar-actions"><div class="segmented" aria-label="日程视图">${[['month','月历'],['list','列表']].map(([view,label])=>`<button type="button" data-view="${view}" aria-pressed="${calendarView === view}" class="${calendarView === view ? 'active' : ''}">${label}</button>`).join('')}</div><button type="button" class="button small" data-action="toggle-filters" aria-controls="schedule-filters" aria-expanded="${filtersOpen}">筛选${photographerFilter || statusFilter || query ? ' ·' : ''}</button>${canSchedule() ? button('block', '休息', 'small') : ''}</div></div>`;
  const filters = `<div class="filters" id="schedule-filters" ${filtersOpen ? '' : 'hidden'}><input id="search" type="search" aria-label="搜索预约" placeholder="搜索预约、客户或地点…" value="${esc(query)}"><select id="photographer-filter" aria-label="筛选主导人员"><option value="">全部主导人员</option>${businessPeople().map(p=>`<option value="${esc(p.id)}" ${p.id===photographerFilter?'selected':''}>${esc(label(p))}</option>`).join('')}</select><select id="status-filter" aria-label="筛选预约状态"><option value="">全部预约</option>${Object.entries({...statusNames,...(canSchedule() ? {due:'待收款',paid:'已全款'} : {})}).map(([key,label])=>`<option value="${key}" ${key===statusFilter?'selected':''}>${label}</option>`).join('')}</select></div>`;
  const content = !businessPeople().length && !calendarIncomeRows().length ? empty('先添加第一位主导人员', '在工作台添加主导人员并开放可约时间，即可安排拍摄。', admin() ? button('add-member','＋ 添加主导人员','primary') : '请联系管理员添加主导人员。') : calendarView === 'list' ? `<div class="phone-list-panel">${mobileAgendaHTML(results,{...context,groupDays:true,emptyText:'本月暂无匹配的安排'})}</div>` : mobileCalendarHTML({anchor,selected:selectedDay,today:today(),rows:calendarRows,resultCount:results.length,resultLabel,availability:day=>dayAvailability(day,members),agenda,esc,canCreate:canSchedule(),filterLabel,tagColors:state.settings.shootTags,incomeRows:calendarIncomeRows(),weatherIcon:day=>weather.icon(day)});
  const statusBar = calendarStatusHTML(filteredBookings(true).filter(b => canRunBusiness(state.user) || b.assigned), statusFilter, state.payments, esc, canSchedule(),periodIncomeRows());
  const calendar = content.includes('<section class="phone-day-panel">') ? content.replace('<section class="phone-day-panel">', statusBar + '<section class="phone-day-panel">') : statusBar + content;
  return `<section class="phone-schedule">${toolbar}${filters}${calendar}</section>`;
}
function confirmationHTML(b) {
 if (!b || b.kind !== 'shoot') return '';
 const ids = [...new Set([b.photographerId, b.makeupArtistId,...(b.assistantIds||[])].filter(Boolean))];
 const awaiting = b.awaitingIds || (b.status === 'pending' ? ids : []);
 return `<div class="banner info full"><div class="booking-title-label"><strong>人员确认</strong>${b.status === 'pending' ? detailInfoHTML('人员确认','主导人员与协作人员确认后，预约自动变为已确认。',esc) : ''}</div><p>${ids.map(id => `${esc(name(id))}：${awaiting.includes(id) ? '待确认' : b.status === 'cancelled' ? '已取消' : '已确认'}`).join(' · ')}</p>${b.canConfirm ? `<p><button type="button" class="button primary" data-accept-booking="${esc(b.id)}">确认接单</button></p>` : ''}</div>`;
}
function eventHTML(b) {
  return `<button class="event ${esc(b.status)} ${b.kind === 'block' ? 'block' : ''}" style="--person-color:${color(b.photographerId)}" data-booking="${esc(b.id)}"><time>${esc(b.start.slice(11))} — ${esc(b.end.slice(11))}</time><strong>${esc(b.title)}</strong>${b.kind === 'shoot' && customer(b.customerId) ? `<small>${esc(customer(b.customerId).name)} · ${esc(b.category)}</small>` : ''}<span class="event-status">${b.kind === 'block' ? '休息 / 不可约' : esc(statusNames[b.status] || b.status)}</span></button>`;
}
function boardHTML(rows, start, end) {
  const members = businessPeople().filter(p => (!photographerFilter || p.id === photographerFilter) && (p.active || rows.some(b => b.photographerId === p.id)));
  if (!members.length) return empty('没有匹配的主导人员', '调整筛选条件，或请管理员启用主导人员。');
  if (calendarView === 'day') return timeBoardHTML(rows, start, members);
  let html = `<div class="board-scroll"><div class="week-board" style="--cols:${members.length}"><div class="board-head">日期</div>${members.map(p => `<div class="board-head" style="--person-color:${color(p.id)}"><span class="avatar">${esc(p.name.slice(0, 1))}</span>${esc(label(p))}</div>`).join('')}`;
  for (let day = start; day < end; day = shift(day, 1)) {
    html += `<div class="day-label ${day === today() ? 'today' : ''}">周${weekdays[date(day).getUTCDay()]}<strong>${+day.slice(8)}</strong>${lunarHTML(day)}${weather.icon(day)}</div>`;
    for (const p of members) {
      const slots = features.slotsFor(p.availability, day);
      const canAdd = p.active && slots.length && (manager() || state.user.memberId === p.id);
      html += `<div class="day-slot ${day === today() ? 'today' : ''}">${slots.length ? `<div class="schedule-range-label">排班 ${slots.map(s => `${s.start}–${s.end}`).join(" / ")}</div>` : '<div class="schedule-range-label closed">未开放预约</div>'}${rows.filter(b => b.photographerId === p.id && b.start.startsWith(day)).map(eventHTML).join('')}${canAdd ? `<button class="slot-add" data-slot="${day}" data-person="${esc(p.id)}" aria-label="为${esc(label(p))}在${day}添加预约">＋</button>` : ''}</div>`;
    }
  }
  return html + '</div></div>';
}
function timeBoardHTML(rows, day, members) {
  const minutes = v => Number(v.slice(0, 2)) * 60 + Number(v.slice(3, 5));
  const ranges = members.flatMap(p => features.slotsFor(p.availability, day));
  const bounds = [...ranges.flatMap(r => [minutes(r.start), minutes(r.end)]), ...rows.flatMap(b => [minutes(b.start.slice(11)), minutes(b.end.slice(11))])];
  const from = Math.min(8 * 60, ...bounds), to = Math.max(20 * 60, ...bounds), height = (to - from) * 1.3;
  const labels = []; for (let m = Math.floor(from / 60) * 60; m <= to; m += 60) if (m >= from) labels.push(`<span style="top:${(m - from) * 1.3}px">${String(Math.floor(m / 60)).padStart(2,'0')}:00</span>`);
  return weather.inline(day) + `<div class="board-scroll"><div class="time-board" style="--cols:${members.length}"><div class="board-head">${day.slice(5)}${lunarHTML(day)}${weather.icon(day)}</div>${members.map(p => `<div class="board-head">${esc(label(p))}</div>`).join('')}<div class="time-labels" style="height:${height}px">${labels.join('')}</div>${members.map(p => {
    const slots = features.slotsFor(p.availability, day), editable = p.active && (manager() || state.user.memberId === p.id);
    const adds = [];
    if (editable) for (const r of slots) for (let m = minutes(r.start); m < minutes(r.end); m += 30) { const time = String(Math.floor(m / 60)).padStart(2,'0')+':'+String(m%60).padStart(2,'0'); adds.push(`<button class="time-add" style="top:${(m-from)*1.3}px;height:${Math.min(30,minutes(r.end)-m)*1.3}px" data-slot="${day}" data-person="${p.id}" data-time="${time}" aria-label="${esc(label(p))} ${day} ${time} 添加预约">＋</button>`); }
    return `<div class="time-column" style="height:${height}px">${slots.map(r => `<div class="time-available" style="top:${(minutes(r.start)-from)*1.3}px;height:${(minutes(r.end)-minutes(r.start))*1.3}px"></div>`).join('')}${adds.join('')}${rows.filter(b => b.photographerId === p.id).map(b => `<div class="time-event" style="top:${(minutes(b.start.slice(11))-from)*1.3}px;height:${Math.max(24,(minutes(b.end.slice(11))-minutes(b.start.slice(11)))*1.3)}px">${eventHTML(b)}</div>`).join('')}</div>`;
  }).join('')}</div></div><p class="hint time-hint">浅绿色为可约时段；点击时段创建预约，表单内可精确到分钟。</p>`;
}
function dayAvailability(day, members) {
  const now=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai',hour:'2-digit',minute:'2-digit',hour12:false}).format(new Date());
  const toMinute=t=>Number(t.slice(0,2))*60+Number(t.slice(3,5));
  const fmt=n=>`${String(Math.floor(n/60)).padStart(2,'0')}:${String(n%60).padStart(2,'0')}`;
  let scheduled=false; const free=[];
  for (const p of members.filter(p=>p.active)) {
    const slots=features.slotsFor(p.availability,day); if(slots.length) scheduled=true;
    const occupied=(indexes().days.get(day) || []).filter(b=>personBusy(b,p.id) && b.status!=='cancelled');
    for(const slot of slots) {
      let ranges=[[toMinute(slot.start),toMinute(slot.end)]];
      if(day<today()) ranges=[];
      else if(day===today()) ranges=ranges.map(([a,b])=>[Math.max(a,toMinute(now)),b]).filter(([a,b])=>a<b);
      for(const booking of occupied) {
        const start=toMinute(booking.start.slice(11)),end=toMinute(booking.end.slice(11));
        ranges=ranges.flatMap(([a,b])=>start>=b || end<=a ? [[a,b]] : [[a,Math.min(b,start)],[Math.max(a,end),b]].filter(([a,b])=>a<b));
      }
      for(const [start,end] of ranges) free.push({id:p.id,name:label(p),start:fmt(start),end:fmt(end)});
    }
  }
  return {free,kind:day<today()?'past':free.length?'available':scheduled?'full':'closed',label:day<today()?'已过期':free.length?'可预约':scheduled?'暂无空档':'未开放'};
}
function monthHTML(rows) {
  const incomeByDay=new Map();for(const row of calendarIncomeRows()){if(!incomeByDay.has(row.date))incomeByDay.set(row.date,[]);incomeByDay.get(row.date).push(row);}
  const first = anchor.slice(0, 7) + '-01', start = shift(first, -(date(first).getUTCDay() + 6) % 7);
  const members = businessPeople().filter(p => !photographerFilter || p.id === photographerFilter), byDay = new Map();
  for (const b of rows) { const day = b.start.slice(0, 10); if (!byDay.has(day)) byDay.set(day, []); byDay.get(day).push(b); }
  let html = '<div class="board-scroll"><div class="month-board">' + ['一', '二', '三', '四', '五', '六', '日'].map(d => `<div class="board-head">周${d}</div>`).join('');
  for (let i = 0; i < 42; i++) {
    const day = shift(start, i);
    const availability=dayAvailability(day,members);
    const dayRows = byDay.get(day) || [], count = dayRows.filter(b => b.kind === 'shoot').length,income=incomeCalendarCounts(incomeByDay.get(day)),dayCount=count+income.orders?(count+income.orders)+'单':income.settlements?'日结':'';
    const detail=availability.free.map(f=>`${f.name} ${f.start}–${f.end}`).join('；');
    html += `<div data-month-day="${day}" data-availability="${availability.kind}" title="${esc(detail || availability.label)}" class="month-day availability-${availability.kind} ${day === today() ? 'today' : ''} ${day.slice(0, 7) !== anchor.slice(0, 7) ? 'other-month' : ''}"><div class="month-date-row"><div class="month-date-main"><button type="button" data-month-date="${day}" aria-label="${day} ${availability.label}，查看当天安排">${+day.slice(8)}</button>${lunarHTML(day)}</div><div class="month-date-meta"><span class="month-weather-slot">${weather.icon(day)}</span>${dayCount ? `<small class="month-booking-count">${dayCount}</small>` : ''}</div></div><span class="availability-label">${availability.kind==='available'?'可预约':availability.kind==='full'?'已约满':availability.kind==='closed'?'未开放':''}</span>${calendarTagsHTML(dayRows, esc, state.settings.shootTags, income.amount?income:false)}</div>`;
  }
  return html + '</div></div>';
}
function openDay(day) {
  const rows = state.bookings.filter(b => b.start.startsWith(day) && (!photographerFilter || b.photographerId === photographerFilter) && (canRunBusiness(state.user) || b.assigned)).sort((a, b) => a.start.localeCompare(b.start));
  const members = businessPeople().filter(p => !photographerFilter || p.id === photographerFilter);
  const free = dayAvailability(day, members).free.filter(f => manager() || f.id === state.user.memberId);
  openEditor(`${day} · 当天安排`, `${weather.inline(day)}${calendarIncomeHTML(day)}${canSchedule() ? `<section class="day-free"><h3>可约时段</h3>${free.length ? free.map(f => `<button type="button" class="button" data-slot="${day}" data-person="${esc(f.id)}" data-time="${f.start}">${esc(f.name)} · ${f.start}–${f.end}<span aria-hidden="true">＋</span></button>`).join('') : '<p class="hint">当天暂无可用空档，可调整排班或选择其他日期。</p>'}</section>` : ''}<h3>拍摄与事项 · ${rows.length} 项</h3><div class="day-bookings">${rows.map(eventHTML).join('') || '<p class="hint">当天暂无安排。</p>'}</div>`, null, '', true);
  weather.refresh();
}
function bookingTable(rows) {
  if (!rows.length) return empty('这段时间，留给新的故事', '还没有匹配的预约。创建拍摄预约，或切换日期查看团队档期。');
  if (compactScreen.matches) return `<div class="booking-list">${rows.map(b => `<button type="button" class="booking-list-item" data-booking="${esc(b.id)}" style="--person-color:${color(b.photographerId)}"><div class="booking-list-top"><time>${esc(b.start.slice(5, 10).replace('-', '/'))} · ${esc(b.start.slice(11))}–${esc(b.end.slice(11))}</time><span class="pill ${esc(b.status)}">${b.kind === 'block' ? '不可约' : esc(statusNames[b.status])}</span></div><strong>${esc(b.title)}</strong><span>${esc(name(b.photographerId))}${customer(b.customerId) ? ' · ' + esc(customer(b.customerId).name) : ''}</span>${b.location ? `<small>${esc(b.location)}</small>` : ''}</button>`).join('')}</div>`;
  return `<div class="table-wrap"><table><thead><tr><th>拍摄 / 事项</th><th>日期与时间</th><th>主导人员</th><th>客户</th><th>状态</th><th></th></tr></thead><tbody>${rows.map(b => `<tr><td><strong>${esc(b.title)}</strong><small>${esc(b.location)}</small></td><td>${esc(b.start.slice(0, 10))}<small>${esc(b.start.slice(11))} — ${esc(b.end.slice(11))}</small></td><td><span class="member-dot" style="--person-color:${color(b.photographerId)}"></span>${esc(name(b.photographerId))}</td><td>${esc(customer(b.customerId)?.name || '—')}</td><td><span class="pill ${esc(b.status)}">${b.kind === 'block' ? '不可约' : statusNames[b.status]}</span></td><td><button class="link-button" data-booking="${esc(b.id)}">查看详情</button></td></tr>`).join('')}</tbody></table></div>`;
}
function customersHTML() { return features.customersHTML(); }
function mediaHTML() { return gallery.html(); }
function teamHTML() { return team.html(); }
function settingsHTML() { return settingsPageHTML(state,{collaboration:feishuSettings.html(),maps:maps.settingsHTML(),weather:weather.settingsHTML(),gallery:gallery.settingsHTML()}); }

const money = cents => '¥' + ((cents ?? 0) / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
function staffFields(b) {
  const choices = role => state.members.filter(m => (role==='assistant'||worksAs(m,role)) && (m.active || m.id === b.makeupArtistId || (b.assistantIds ?? []).includes(m.id)));
  return field('化妆师', select('makeupArtistId', b.makeupArtistId ?? '', [['', '暂不分配'], ...choices('makeup').map(m => [m.id, label(m)])])) + `<div class="field"><span>协作人员（可多选）</span><div>${choices('assistant').map(m => `<label class="staff-choice"><input type="checkbox" name="assistantIds" value="${esc(m.id)}" ${(b.assistantIds ?? []).includes(m.id) ? 'checked' : ''}>${esc(label(m))}</label>`).join('') || '<span class="hint">暂无协作人员，可在「人员与排班」添加并启用成员。</span>'}</div></div>`;
}
function revenueHTML() {
  if (!canSchedule()) return empty('暂无统计权限','请联系管理员。');
  return ledgerHTML({state,from:revenueFrom,to:revenueTo,mode:revenueMode,scope:revenueScope,tab:ledgerTab,metric:ledgerMetric,selectedMonth:ledgerMonth,esc,money,name,manager:canSchedule(),teamRows:revenueData?.rows || []});
}
function ledgerPick(kind) {
  if(!canSchedule())return;
  const rows=state.bookings.filter(b=>b.editable&&b.kind==='shoot').sort((a,b)=>b.start.localeCompare(a.start));
  openEditor(kind==='cost'?'选择项目 · 记成本':'选择项目 · 记收款',`<label class="field">搜索项目<input type="search" id="ledger-pick-search" placeholder="项目、客户、日期"></label><div class="ledger-pick-list">${rows.map(b=>`<button type="button" class="ledger-pick-row" data-ledger-target="${esc(b.id)}" data-ledger-kind="${kind}" data-ledger-search="${esc([b.title,b.start,customer(b.customerId)?.name].join(' ').toLowerCase())}"><strong>${esc(b.title)}</strong><small>${esc(b.start.slice(0,10))} · ${esc(customer(b.customerId)?.name || '未关联客户')}</small><span>›</span></button>`).join('') || '<p class="hint">暂无可登记的预约项目，请先新建预约。</p>'}</div>`,null,'',true);
}
function paymentEditor(b) {
  if (!canSchedule() || !b?.editable || b.kind !== 'shoot') return;
  const rows = state.payments.filter(p => p.bookingId === b.id);
  const net = rows.reduce((n,p) => n + (p.type === 'receipt' ? p.amountCents : -p.amountCents),0);
  openEditor('登记收退款 · ' + b.title, `<div class="banner info">主导人员：${esc(name(b.photographerId))} · 累计净收款 ${money(net)}。已有收退款记录后，预约不能删除或改派主导人员。记录为手工登记，请核对实际到账。</div><div class="form-grid">${field('类型', select('type','receipt',[['receipt','收款（定金 / 尾款等）'],['refund','退款']]))}${field('收款方式', select('method','unknown',[['unknown','未记录'],['wechat','微信'],['alipay','支付宝']]))}${field('发生日期', input('date',today(),'date','required min="2000-01-01" max="2199-12-31"'))}${field('金额（元）',input('amount','','number','required min="0.01" max="1000000" step="0.01"'))}${field('备注',textarea('notes','',500),true)}</div>`, async data => {
    const raw = String(data.get('amount'));
    if (!/^\d+(\.\d{1,2})?$/.test(raw)) throw new Error('金额最多保留两位小数');
    await api('payments','POST',{ bookingId:b.id, type:data.get('type'), method:data.get('method'), date:data.get('date'), amountCents:Math.round(Number(raw)*100), notes:data.get('notes') });
  });
}
function openEditor(...args) { return editor.open(...args); }
function openQuickCustomer() {
  $('#quick-customer-error').hidden = true;
  $('#quick-customer').showModal();
}
const quickCustomerDirty = () => [...$('#quick-customer-form').querySelectorAll('input')].some(el => el.value !== '');
function closeQuickCustomer() { draftGuard.request(() => { $('#quick-customer-form').reset(); $('#quick-customer').close(); }, quickCustomerDirty()); }
$('#quick-customer-close').addEventListener('click', closeQuickCustomer);
$('#quick-customer').addEventListener('cancel', event => { event.preventDefault(); closeQuickCustomer(); });
window.addEventListener('beforeunload', event => {
  if ($('#quick-customer').open && quickCustomerDirty()) { event.preventDefault(); event.returnValue = ''; }
});
$('#quick-customer-form').addEventListener('submit', async event => {
  event.preventDefault(); if (busy) return;
  const form = event.target, data = Object.fromEntries(new FormData(form)), errorBox = $('#quick-customer-error'), session=editor.token();
  errorBox.hidden = true;
  if (!data.wechat.trim() && !data.phone.trim()) { errorBox.textContent = '微信或手机号至少填写一项'; errorBox.hidden = false; return; }
  busy = true; form.querySelector('button[type=submit]').disabled = true;
  try {
    const created = await api('customers', 'POST', { ...data, notes: '' });
    const record = { ...data, id: created.id, name: data.name.trim(), wechat: data.wechat.trim(), phone: data.phone.trim(), notes: '', avatar: null, referenceImages: [] };
    // Advance past our own isolated insert only. Earlier remote changes must
    // still be compared against the original appointment draft when it saves.
    if (!editor.isCurrent(session)) return;
    editor.updateBaseline(before => created.revision === before.revision + 1 ? { ...before, revision: created.revision, customers: [...before.customers, record] } : before);
    state = { ...state, customers: [...state.customers, record], revision: created.revision === state.revision + 1 ? created.revision : state.revision };
    const chooser = $('#editor-form').elements.customerId;
    chooser.add(new Option(record.name + (record.phone ? ' · ' + record.phone : ''), record.id));
    chooser.value = record.id;
    form.reset(); $('#quick-customer').close(); toast('客户已添加并关联，继续填写预约即可');
  } catch (error) { errorBox.textContent = error.message; errorBox.hidden = false; }
  finally { busy = false; form.querySelector('button[type=submit]').disabled = false; }
});
function deleteControl(group, record, label = '删除记录') { return `<button type="button" class="button danger small" data-delete-group="${group}" data-delete-id="${esc(record.id)}">${label}</button>`; }
function bookingDetail(b) {
  if (!b) { toast('预约已移除或当前账号无权查看'); return; }
  const actions = b.editable ? `<div class="booking-detail-actions"><button type="button" class="button primary" data-edit-booking="${esc(b.id)}">编辑${b.kind === 'block' ? '时段' : '预约'}</button>${b.kind === 'shoot' && canSchedule() ? `<button type="button" class="button" data-reuse-booking="${esc(b.id)}">复用此预约</button>` : ''}</div>` : '';
  openEditor(b.kind === 'block' ? '不可约时段' : '预约详情', confirmationHTML(b) + bookingDetailHTML(b, {costTypes:state.settings.costTypes,esc,name,customer,statusNames,payments:state.payments,media:state.media,money,canPay:canSchedule()&&b.editable,navigation:maps.navigation}), null, actions, true);
}
function deadlineEditor(b){
 if(!b?.editable || b.kind!=='shoot')return;
 openEditor('交付与收款提醒',`<p>${esc(b.title)}</p>${deadlineFieldsHTML(b,esc)}`,async data=>{await api('bookings/'+b.id,'PATCH',{...b,deadlines:readDeadlines(data)});},`<button type="button" class="button small" data-booking="${esc(b.id)}">返回详情</button>`);
}
function deliveryEditor(b) {
  if (!b?.editable || b.kind !== 'shoot') return;
  openEditor('更新交付阶段', `<p>${esc(b.title)}</p>${field('交付阶段', select('deliveryStatus', b.deliveryStatus || 'untracked', Object.entries(deliveryNames)), true)}${deadlineFieldsHTML(b,esc)}`, async data => {
    await api('bookings/' + b.id, 'PATCH', {...b, deliveryStatus:data.get('deliveryStatus'),deadlines:readDeadlines(data)});
  }, `<button type="button" class="button small" data-booking="${esc(b.id)}">返回详情</button>`);
}
function templateList(search = '') {
  const rows = state.bookings.filter(b => b.editable && b.kind === 'shoot' && (!search || [b.title,b.category,b.location].join(' ').toLowerCase().includes(search.toLowerCase()))).sort((a,b)=>b.start.localeCompare(a.start));
  return `<p class="hint">${rows.length} 项可复用${rows.length > 50 ? ' · 显示最近 50 项，可搜索更多' : ''}</p><div class="template-list">${rows.slice(0,50).map(b=>`<button type="button" data-reuse-booking="${esc(b.id)}"><strong>${esc(b.title)}</strong><small>${esc(b.category)} · ${bookingDuration(b)} 分钟${b.location ? ' · ' + esc(b.location) : ''}</small><span>复用 ›</span></button>`).join('') || '<p class="hint">暂无匹配预约，可以直接新建。</p>'}</div>`;
}
function templatePicker() {
  if (!canSchedule()) return;
  openEditor('从已有预约复用', `<p class="hint">保留主题、时长、地点与计费设置。复制执行清单文字并清空勾选；客户、工作人员、需求、参考图、备注、收付款及确认与交付状态重新填写；套餐按当前上架内容重新计价。</p><input type="search" id="template-search" aria-label="搜索可复用预约" placeholder="搜索主题、类型或地点"><div id="template-results">${templateList()}</div>`, null, '', true);
}
function reuseBooking(b) {
  if (!b?.editable || b.kind !== 'shoot' || !canSchedule()) return;
  const preferred = businessPeople().find(p => p.id === b.photographerId && p.active && (manager() || p.id === state.user.memberId));
  bookingEditor(null, {template:b,person:preferred?.id});
}
function nextBookingSlot(duration = 60, preferred = '', from = anchor) {
  const members = businessPeople().filter(p => p.active && (manager() || p.id === state.user.memberId) && (!preferred || p.id === preferred));
  if (!members.length) return null;
  const first = from < today() ? today() : from;
  for (let offset = 0; offset < 60; offset++) {
    const day = shift(first, offset);
    const free = dayAvailability(day, members).free.sort((a, b) => a.start.localeCompare(b.start));
    for (const slot of free) {
      const minute = time => Number(time.slice(0, 2)) * 60 + Number(time.slice(3));
      const start = day === today() ? Math.ceil((minute(slot.start) + 1) / 5) * 5 : minute(slot.start);
      const end = start + duration;
      if (end > minute(slot.end)) continue;
      const time = n => String(Math.floor(n / 60)).padStart(2, '0') + ':' + String(n % 60).padStart(2, '0');
      return { person: slot.id, day, start: time(start), end: time(end) };
    }
  }
  return null;
}
function bookingEditor(record, opts = {}) {
  if (!record && !canSchedule()) { toast('当前身份没有可用的主导人员档期，请联系管理员'); return; }
  if (!record && !businessPeople().some(p => p.active)) { toast('请先添加并启用主导人员'); return; }
  const isBlock = record?.kind === 'block' || opts.kind === 'block', editable = record ? record.editable : true;
  const duration = opts.template ? bookingDuration(opts.template) : 60;
  const suggested = !record && !isBlock && !opts.day && !opts.time ? nextBookingSlot(duration, opts.person) : null;
  const target = opts.person || suggested?.person || (!manager() ? state.user.memberId : businessPeople().find(p => p.active)?.id);
  const day = opts.day || suggested?.day || anchor;
  const slots = features.slotsFor(person(target)?.availability, day);
  const hours = slots.find(s => opts.time && s.start <= opts.time && s.end > opts.time) || slots[0] || { start: '09:00', end: '18:00' };
  let startTime = opts.time || suggested?.start || hours.start;
  if (opts.template && Number(startTime.slice(0,2)) * 60 + Number(startTime.slice(3)) + duration > 1439) startTime = '00:00';
  const freeEnd = !record && !isBlock ? dayAvailability(day, [person(target)]).free.find(f => f.start <= startTime && f.end > startTime)?.end : null;
  const until = suggested?.end || freeEnd || hours.end;
  const desiredEnd = +startTime.slice(0,2)*60 + +startTime.slice(3) + duration;
  const mins = opts.template ? desiredEnd : Math.min(+until.slice(0,2)*60 + +until.slice(3), desiredEnd);
  const endTime = String(Math.floor(mins/60)).padStart(2,'0') + ':' + String(mins%60).padStart(2,'0');
  const b = record || { title: isBlock ? '休息 / 不可约' : '', category: '', location: '', ...(opts.template ? reusableBooking(opts.template, state.packages) : {}), photographerId: target, customerId: '', start: day + 'T' + startTime, end: day + 'T' + endTime, status: 'pending', deliveryStatus: 'untracked', makeupArtistId: '', assistantIds: [], notes: '', crewNotes: '' };
  const members = businessPeople().filter(p => p.active || p.id === b.photographerId).filter(p => manager() || p.id === state.user.memberId || !editable);
  const linked = record ? state.media.filter(m => m.bookingId === record.id) : [];
  const templateChecklist = !record && opts.template && b.checklist.length ? '<details class="checklist-text-editor booking-reuse-checklist"><summary>已带入 ' + b.checklist.length + ' 项执行清单 · 点击核对文字</summary>' + field('复用执行清单 · 每行一项', textarea('templateChecklist', b.checklist.map(row => row.text).join('\n'), 8400), true, '勾选已全部清空。请检查并移除仅适用于原客户的文字；清空此处则不复制清单。') + '</details>' : '';
  const categoryField = bookingTags.fields(b.category)+bookingServices.fields(b.serviceTypes || []);
  const html = `${!record && !isBlock ? `<div class="booking-reuse-note">${opts.template ? `<p>已复用「${esc(opts.template.title)}」· ${duration} 分钟。请核对日期、客户和报价。${opts.template.pricing?.packageId && b.pricing.mode === 'none' ? '原套餐已下架，请重新选择计费方式。' : ''}${!suggested ? '未来 60 天内未找到完整空档，请手动调整时间。' : ''}</p>` : '<span class="hint">已有相似的拍摄安排？</span>'}<button type="button" class="link-button" data-template-picker>从已有预约复用 ›</button></div>` : ''}${templateChecklist}${confirmationHTML(record)}<fieldset style="border:0;padding:0;margin:0" ${editable ? '' : 'disabled'}><div class="form-grid">${field(isBlock ? '事项名称 *' : '工作主题 *', input('title', b.title, 'text', 'required maxlength="100"'), true)}${field('主导人员 *', select('photographerId', b.photographerId, members.map(p => [p.id, label(p)]), 'required'))}${!isBlock ? field('预约状态', select('status', b.status, record ? Object.entries(statusNames).filter(([k]) => !['pending','confirmed'].includes(k) || k === b.status) : [['pending','待确认 / 自动确认'],['completed','已完成'],['cancelled','已取消']]), false, record ? '' : '接单状态按人员确认自动更新，不能代替他人确认。') : ''}${!isBlock && editable ? field('交付阶段', select('deliveryStatus', b.deliveryStatus || 'untracked', Object.entries(deliveryNames))) : ''}${!isBlock && editable?deadlineFieldsHTML(b,esc):''}${field('开始时间 *', input('start', b.start, 'datetime-local', 'required'))}${field('结束时间 *', input('end', b.end, 'datetime-local', 'required'))}${!isBlock && editable ? '<div id="booking-schedule-hint" class="banner info full"></div>' : ''}${!isBlock ? `<div class="field"><span>关联客户</span><div class="customer-choice">${select('customerId', b.customerId, [['', '暂不关联'], ...state.customers.map(c => [c.id, c.name + (c.phone ? ' · ' + c.phone : '')])], 'aria-label="关联客户"')}${editable ? '<button type="button" class="button small" data-quick-customer>＋ 新增</button>' : ''}</div></div>` + categoryField + maps.fields(b,editable) : ''}${!isBlock ? staffFields(b) : ''}${!isBlock && editable && (state.settings.staffCollaborationEnabled||b.staffManaged) ? field('协作负责人',select('responsibleId',b.responsibleId || state.user.memberId,[['','请选择负责人'],...state.members.filter(m=>m.active&&(['admin','coordinator'].includes(m.role)||m.id===state.user.memberId)).map(m=>[m.id,m.name])]),true,'新建预约会启用人员确认；普通拒单自动改派，无替补或客户指定人员拒单时取消，不自动退款。') : ''}${!isBlock && editable ? features.pricingFields(b) + costs.fields(b.costs) : ''}${field(b.assigned ? '协作工作备注' : '内部备注', textarea('notes', b.notes, 4000), true)}${!isBlock && editable ? field('协作工作备注', textarea('crewNotes', b.crewNotes, 4000), true, '化妆师和助理可见；内部备注与客户档案仅主导人员及管理人员可见。') : ''}</div></fieldset>${linked.length ? `<div class="booking-links">关联作品${linked.map(m => `<div>▧ ${esc(m.title)}${m.url ? ` · <a href="${esc(m.url)}" target="_blank" rel="noopener noreferrer">打开相册 ↗</a>` : ''}${m.path ? `<code>${esc(m.path)}</code>` : ''}</div>`).join('')}</div>` : ''}${!editable ? `<div class="banner info">${b.assigned ? '这是分配给你的协作任务。如需调整，请联系主导人员或统筹。' : '团队占用时段仅供排期参考，客户信息和拍摄详情已隐藏。'}</div>` : ''}`;
  openEditor(record ? (editable ? isBlock ? '调整不可约时段' : '预约详情与改期' : b.assigned ? '我的协作任务' : '团队占用时段') : isBlock ? '添加休息 / 不可约' : '新建工作预约', html, async data => {
    const payload = { ...Object.fromEntries(data), kind: isBlock ? 'block' : 'shoot', assistantIds: data.getAll('assistantIds'), serviceTypes:isBlock?[]:data.getAll('serviceTypes'),costs: isBlock ? [] : costs.read(data), locationPoint:maps.read(data), pricing: isBlock ? {mode:'none'} : features.readPricing(data, record?.pricing), ...(!record && opts.template ? {checklist:parseChecklist(data.get('templateChecklist') || '', b.checklist)} : {}) };
    if(!isBlock){payload.deadlines=readDeadlines(data);for(const key of ['deliveryDate','paymentDate','advanceDays'])delete payload[key];}
    const receipt=!isBlock?readQuickReceipt(data):null;if(receipt)payload.quickReceipt=receipt;
    for(const key of ['quickReceiptMode','quickReceiptAmount','quickReceiptDate','quickReceiptMethod'])delete payload[key];
    await api('bookings' + (record ? '/' + record.id : ''), record ? 'PATCH' : 'POST', payload);
  }, record && editable ? `<button type="button" class="button small" data-booking="${esc(record.id)}">返回详情</button> ${deleteControl('bookings', record, '删除预约')}` : !record ? '<span class="hint">新预约尚未保存</span>' : '', !editable);
  maps.bind();
  if(!isBlock){bookingTags.bind();bookingServices.bind();}
  features.refreshBookingSchedule();
  if (!isBlock) {
    const grid=$('#dialog-body fieldset .form-grid');
    const tabs=document.createElement('div'); tabs.className='booking-tabs'; tabs.setAttribute('role','tablist');
    const panes={};
    for (const [key,label] of [['basic','预约安排'],['crew','后勤'],...editable ? [['price','费用与套餐']] : [],...(manager() && record) ? [['payments','收退款']] : []]) {
      const btn=document.createElement('button'); btn.type='button'; btn.dataset.bookingTab=key; btn.textContent=label; btn.setAttribute('role','tab'); btn.setAttribute('aria-selected',String(key==='basic')); tabs.append(btn);
      const pane=document.createElement('div'); pane.className='form-grid booking-pane'; pane.dataset.bookingPane=key; pane.hidden=key!=='basic'; panes[key]=pane;
    }
    for (const child of [...grid.children]) {
      const names=[...child.querySelectorAll('[name]')].map(e=>e.name);
      const key=child.matches('[data-price-section],[data-cost-fields]') || child.querySelector('#price-choice,#price-preview') ? 'price' : names.some(n=>['makeupArtistId','assistantIds','notes','crewNotes'].includes(n)) || child.textContent.includes('协作人员（可多选）') ? 'crew' : 'basic';
      (panes[key] || panes.basic).append(child);
    }
    grid.replaceWith(...Object.values(panes).filter(p=>p!==panes.payments));
    $('#dialog-body').prepend(tabs);
    if (panes.payments) {
      const rows=record ? state.payments.filter(p=>p.bookingId===record.id) : [];
      panes.payments.innerHTML=record ? `<div class="full"><strong>累计净收款 ${money(rows.reduce((n,p)=>n+(p.type==='receipt'?p.amountCents:-p.amountCents),0))}</strong><div class="payment-history">${rows.map(p=>`<p>${esc(p.date)} · ${p.type==='receipt'?'收款':'退款'} ${money(p.amountCents)} · ${esc(p.notes)}</p>`).join('') || '<p class="hint">尚无收退款记录</p>'}</div><button type="button" class="button primary" data-payment-booking="${esc(record.id)}">登记收退款</button><p class="hint">请先保存预约修改，再登记收退款。</p></div>` : '<div class="full banner info">请先保存新预约。保存后从日历打开该预约，即可登记收款、退款和查看记录。</div>';
      $('#dialog-body').append(panes.payments);
    }
    if(editable){const receipt=document.createElement('div');receipt.className='full';receipt.innerHTML=quickReceiptHTML(b,state.payments,{esc,money,today:today(),canRecord:canSchedule()});panes.price?.append(receipt);}
    features.updatePricePreview();
    if(editable){setupQuickBooking($('#editor'),compactScreen.matches);setupBookingChoices($('#editor'),{booking:record});}
    if (!record && editable) {
      $('#editor').classList.add('booking-create');

      $('#save').textContent = '保存完成'; $('#save-continue').hidden = false;
      editor.continuation(data => {
        const retained = continuationOptions(data);
        const free = nextBookingSlot(60, retained.person, retained.day);
        bookingEditor(null, {person:retained.person, ...(free ? {day:free.day,time:free.start} : {day:retained.day})});
        toast(free ? '上一单已保存，新单仅沿用主导人员并建议下一个空档' : '上一单已保存，未找到完整空档，请调整日期时间');
      });
    }
  }
}
function customerEditor(c) { return features.customerEditor(c); }
function hoursFields(a) { return features.hoursFields(a); }
const getHours = () => features.getHours();
function memberEditor(m) {
 if(!admin())return;
 const roles=m?workRoles(m):[];
 openEditor(m?'编辑人员':'添加人员',`<div class="form-grid">${field('唯一姓名 / 昵称 *',input('name',m?.name,'text','required maxlength="40"'),false,'姓名用于选择人员，不能与其他人员相同。')}${field('管理权限',select('role',['admin','coordinator'].includes(m?.role)?m.role:'member',Object.entries(accessRoleNames)))}<fieldset class="field full person-work-roles"><legend>工作身份（可多选）</legend>${Object.entries(workRoleNames).map(([key,label])=>`<label class="staff-choice"><input type="checkbox" name="workRoles" value="${key}" ${roles.includes(key)?'checked':''}>${label}</label>`).join('')}<small class="hint">身份共享同一份排班，跨身份的重叠预约也会检查冲突；工作身份不会授予管理权限。</small></fieldset><label class="field full"><span>独立业务权限</span><span class="staff-choice"><input type="checkbox" name="businessAccess" ${m&&canRunBusiness(m)?'checked':''}>允许主导本人业务、管理自己的客户及收支</span><small class="hint">与工作身份无关；未开启时仅参与分配的工作。管理员和统筹按管理权限访问团队业务。</small></label>${field('人员状态',select('active',String(m?.active ?? true),[['true','启用'],['false','停用']]))}${field('日程颜色',input('color',m?.color ?? '#177e75','color')+`<output class="color-value">${esc(m?.color ?? '#177e75')}</output>`)}<p class="hint full">可先建档和排班。系统登录需单独开通账号；也可由管理员在协作中心邀请并批准飞书独立绑定，员工无需系统登录。</p></div>`,async data=>{const payload={...m,...Object.fromEntries(data),workRoles:data.getAll('workRoles'),businessAccess:data.has('businessAccess'),active:data.get('active')==='true'};if(!m||nameKey(m.name)!==nameKey(payload.name)){if(state.members.some(p=>p.id!==m?.id&&nameKey(p.name)===nameKey(payload.name)))throw Error('人员姓名已存在，请使用唯一姓名或可区分的昵称');}if(!m)payload.availability={mode:'dates',weekly:{},overrides:[]};await api('members'+(m?'/'+m.id:''),m?'PATCH':'POST',payload);});
}
function accountEditor(m,self=false){
 if(!m)return;
 const exists=!!m.hasAccount;
 openEditor(self?'修改密码':exists?'账号设置':'开通登录账号',`<p>${esc(label(m))} · ${esc(roleLabel(m))}</p><div class="form-grid">${!self?field('登录账号',input('username',m.account?.username || '','text','required minlength="3" maxlength="64" pattern="[a-zA-Z0-9][a-zA-Z0-9_.@-]{2,63}" autocomplete="off"')):''}${!self&&exists?field('账号状态',select('enabled',String(m.account?.enabled ?? true),[['true','允许登录'],['false','禁止登录']])):''}${self?field('当前密码',input('currentPassword','','password','required autocomplete="current-password"')):''}${field(self?'新密码':exists?'新密码（留空则保留）':'初始密码',input('password','','password',`${!exists||self?'required ':''}minlength="8" maxlength="256" autocomplete="new-password"`))}${field('再次输入新密码',input('confirmPassword','','password',`${!exists||self?'required ':''}minlength="8" maxlength="256" autocomplete="new-password"`))}<p class="hint full">密码至少 8 个字符。保存账号设置后，该账号的已有登录会话将失效。</p></div>`,async data=>{if(data.get('password')!==data.get('confirmPassword'))throw Error('两次密码不一致');const payload=Object.fromEntries(data);delete payload.confirmPassword;if(!self)payload.enabled=data.get('enabled')!=='false';await api('accounts/'+m.id,'POST',payload);});
}
function hoursEditor(m) {
  openEditor(`${m.name} · 可约时间`, `<div class="form-grid">${hoursFields(m.availability)}</div>`, async data => {
    await api('members/' + m.id, 'PATCH', { availability: getHours(data) });
  });
}
function mediaEditor(m) { return gallery.editor(m); }
function confirmEditor(title, description, action) {
  openEditor(title, `<div class="banner error">${esc(description)}</div>`, async data => {

    await action();
  });
}

document.addEventListener('click', async event => {
  const el = event.target.closest('button, [data-nav], [data-month-day]'); if (!el || busy) return;
  try {
    if(el.hasAttribute('data-backup-download')){
      if(!admin())return;const generation=sessionGeneration;el.disabled=true;
      try{const {blob,filename}=await downloadBackup();if(generation!==sessionGeneration)return;const url=URL.createObjectURL(blob),link=document.createElement('a');link.href=url;link.download=filename;link.click();setTimeout(()=>URL.revokeObjectURL(url),60000);toast('备份下载已开始');}
      catch(error){if(generation===sessionGeneration&&!error.staleSession)showError(error.message);}
      finally{if(el.isConnected)el.disabled=false;}
      return;
    }
    if(el.dataset.ledgerExplain){
      const kind=el.dataset.ledgerExplain;if(!canSchedule()||!['cash','profit','received'].includes(kind))return;
      openEditor(revenueScope==='daily'?'零散收入怎么算':({cash:'收支结余怎么算',profit:'预计利润怎么算',received:'已收金额怎么算'})[kind],ledgerExplanationHTML({state,from:revenueFrom,to:revenueTo,kind,scope:revenueScope,esc,money}),null,'',true);return;
    }
    if(el.dataset.ledgerScope){if(!canSchedule()||!Object.hasOwn(ledgerScopes,el.dataset.ledgerScope))return;revenueScope=el.dataset.ledgerScope;render();return;}
    if(el.dataset.ledgerTab){ledgerTab=el.dataset.ledgerTab;render();return;}
    if(el.dataset.ledgerMetric){ledgerMetric=el.dataset.ledgerMetric;render();return;}
    if(el.dataset.ledgerSelectMonth){ledgerMonth=Number(el.dataset.ledgerSelectMonth);render();return;}
    if(el.dataset.ledgerOpenMonth){const range=revenuePeriodRange('month',el.dataset.ledgerOpenMonth);revenueMode='month';revenueFrom=range.from;revenueTo=range.to;await load();return;}
    if(el.dataset.ledgerShift){
      const d=date(revenueFrom);if(revenueMode==='year')d.setUTCFullYear(d.getUTCFullYear()+Number(el.dataset.ledgerShift));else d.setUTCMonth(d.getUTCMonth()+Number(el.dataset.ledgerShift));
      const range=revenuePeriodRange(revenueMode,dayKey(d).slice(0,revenueMode==='year'?4:7));revenueFrom=range.from;revenueTo=range.to;await load();return;
    }
    if(el.dataset.ledgerPick){ledgerPick(el.dataset.ledgerPick);return;}
    if(el.dataset.ledgerTarget){
      const b=state.bookings.find(b=>b.id===el.dataset.ledgerTarget);if(!b?.editable||!manager())return;
      $('#editor').close();draftGuard.reset();
      if(el.dataset.ledgerKind==='cost'){bookingEditor(b);const costs=$('#dialog-body .cost-fields'),card=costs?.closest('details.booking-form-card');if(card)card.open=true;if(costs)costs.open=true;costs?.scrollIntoView({block:'start'});}else paymentEditor(b);
      return;
    }
    if (el.dataset.acceptBooking) {
      busy = true; el.disabled = true;
      try { await api('bookings/' + el.dataset.acceptBooking, 'PATCH', {action:'confirm',staffVersion:state.bookings.find(b=>b.id===el.dataset.acceptBooking)?.staffVersion}); $('#editor').close(); await load(); toast('已确认接单'); }
      catch (error) { showError(error.message); toast(error.message); }
      finally { busy = false; el.disabled = false; }
      return;
    }
    if (el.hasAttribute('data-close')) { $('#editor').close(); return; }
    if (el.dataset.workTask) { openWorkTask(el.dataset.workTask); return; }
    if (el.dataset.bookingTab) { const key=el.dataset.bookingTab; document.querySelectorAll('[data-booking-pane]').forEach(p=>p.hidden=p.dataset.bookingPane!==key); document.querySelectorAll('[data-booking-tab]').forEach(b=>b.setAttribute('aria-selected',String(b.dataset.bookingTab===key))); return; }
    if (el.dataset.nav) { const target=el.dataset.nav;if(target==='dailyIncome')revenueScope='daily';page=target==='dailyIncome'?'revenue':target; window.scrollTo({top:0,behavior:'instant'}); $('#account-menu').open = false; if (page === 'revenue') await load(); else { render(); if (page === 'media') await gallery.refresh(); } return; }
    if (el.dataset.memberMerge && admin()) {
      const ids=el.dataset.memberMerge.split(',').map(id=>state.members.find(m=>m.id===id&&!m.mergedInto)).filter(Boolean).sort((a,b)=>Number(!!b.hasAccount)-Number(!!a.hasAccount)||Number(b.active)-Number(a.active));
      if(ids.length<2){toast('这组人员已处理，请刷新列表');return;}
      const references=m=>({bookings:state.bookings.filter(b=>b.photographerId===m.id||b.makeupArtistId===m.id||(b.assistantIds||[]).includes(m.id)).length,customers:state.customers.filter(c=>c.ownerId===m.id).length,income:state.dailyIncome?.filter(r=>r.ownerId===m.id).length||0,account:m.hasAccount});
      const rows=ids.map(m=>{const r=references(m);return `<div class="banner info"><strong>${esc(label(m))}</strong><p>账号：${r.account?esc(m.account?.username || '已开通'):'未开通'} · ${m.active?'启用':'停用'} · 预约/任务：${r.bookings} · 客户：${r.customers} · 零散收入：${r.income}</p></div>`}).join('');
      openEditor('核对并合并同名人员',`${rows}<p>请选择要保留的档案。保留档案的姓名、账号和 ID 继续使用；另一份档案的预约、客户、收入、合同和客片关联会转移到保留档案。两份都有登录账号，或排班不同、合并后出现冲突时，系统会拒绝合并。</p>${field('保留人员',select('targetId',ids[0]?.id,ids.map(m=>[m.id,label(m)])),true)}${field('并入上述人员的档案',select('sourceId',ids[1]?.id,ids.map(m=>[m.id,label(m)])),true)}<p class="hint">合并不可自动撤销，请先导出备份。被合并档案会保留为历史记录并停用。</p>`,async data=>{const target=data.get('targetId'),source=data.get('sourceId');if(!source||source===target)throw new Error('请选择两份不同的档案，核对保留与并入方向');await api('members/merge','POST',{action:'merge',sourceId:source,targetId:target});return ()=>toast('人员已合并，原档案已归入历史记录');});
      return;
    }

    if (el.hasAttribute('data-notification-jobs') || el.hasAttribute('data-notification-retry')) {
      if (!admin()) return;
      const owner=editor.token(),generation=sessionGeneration,current=()=>generation===sessionGeneration&&editor.token()===owner&&(!owner||editor.isCurrent(owner));
      el.disabled = true;
      try {
        if (el.hasAttribute('data-notification-retry')) { await api('notifications/retry', 'POST', {id: el.dataset.notificationRetry}); await load(true); toast('已安排重试'); }
        if(!current())return;
        const offset = Math.max(0, Number(el.dataset.notificationOffset) || 0), status = el.dataset.notificationStatus || '';
        const result = await api(`notifications/jobs?offset=${offset}&status=${encodeURIComponent(status)}`); if(current())openEditor('通知记录', notificationJobsHTML(result.jobs, esc, result), null, '', true);
      } finally { el.disabled = false; }
      return;
    }
    if (el.hasAttribute('data-notification-cancel') && admin()) {
      const ids = [...document.querySelectorAll('[data-notification-select]:checked')].map(input => input.value);
      if (!ids.length) { toast('请先选择等待发送或失败的通知'); return; }
      openEditor('取消所选通知', `<p>将取消选中的 ${ids.length} 条通知。业务数据保留，已发送或正在发送的消息无法撤回。</p>`, async form => {
        await api('notifications/cancel','POST',{ids,confirm:'取消所选通知'});
      }); return;
    }
    if (el.hasAttribute('data-gallery-recovery-retry') && admin()) {
      el.disabled = true;
      try { const result = await api('gallery-recovery/retry','POST',{}); await load(true); toast(result.blocked ? '尚未恢复，请检查挂载、权限及应用日志；恢复日志已保留' : '客片操作已恢复'); }
      finally { el.disabled = false; }
      return;
    }
    if (el.hasAttribute('data-notification-test')) { busy = true; el.disabled = true; try { await api('notifications/test', 'POST', {}); toast('测试通知已发送'); } finally { busy = false; el.disabled = false; } return; }
    if (el.hasAttribute('data-notification-settings')) {
      const current = state.notification || {};
      openEditor('通知机器人配置', `<div class="banner info">Webhook 地址必须使用 HTTPS。飞书支持签名密钥，钉钉签名密钥可选，企业微信只需填写 Webhook。</div><p class="hint">飞书在群设置中添加自定义机器人后获取 Webhook，无需填写应用 App ID。<a href="https://open.feishu.cn/document/ukTMukTMukTM/ucTM5YjL3ETO24yNxkjN" target="_blank" rel="noopener noreferrer">查看官方创建步骤 ↗</a></p><div class="form-grid">${field('服务商',select('notificationProvider',current.provider || 'feishu',[['feishu','飞书'],['dingtalk','钉钉'],['wecom','企业微信']]),true)}${field('Webhook 地址',input('notificationWebhook','','url','maxlength="2000" placeholder="粘贴机器人 Webhook 地址" autocomplete="off"'),true,feishuFieldHelp('notificationWebhook'))}${field('签名密钥（可选）',input('notificationSecret','','password','maxlength="256" autocomplete="new-password"'),true,feishuFieldHelp('notificationSecret'))}<label class="staff-choice full"><input type="checkbox" name="notificationEnabled" ${current.enabled ? 'checked' : ''}>启用通知</label><label class="staff-choice full"><input type="checkbox" name="clearNotification">清除当前服务商的 Webhook 和密钥</label><p class="hint full">通知包含预约标题、时间、主导人员和收退款金额，不包含客户电话、地点备注等隐私字段。</p></div>`, async data => { await api('settings','PATCH',{notificationProvider:data.get('notificationProvider'),notificationWebhook:data.get('notificationWebhook'),notificationSecret:data.get('notificationSecret'),notificationEnabled:data.get('notificationEnabled')==='on',clearNotification:data.get('clearNotification')==='on'}); });
      return;
    }
    if (el.dataset.view) { calendarView = el.dataset.view; calendarViewChosen = true; render(); return; }
    if (el.dataset.purpose) { mediaPurpose = el.dataset.purpose; render(); return; }
    if (el.dataset.paymentBooking) { paymentEditor(state.bookings.find(b => b.id === el.dataset.paymentBooking)); return; }
    if (el.hasAttribute('data-plan-image')) { preparation.imagePreview(state.bookings.find(b => b.id === el.dataset.planBooking), Number(el.dataset.planImage), el.hasAttribute('data-plan-version')); return; }
    if (el.dataset.planBooking) { preparation.planEditor(state.bookings.find(b => b.id === el.dataset.planBooking)); return; }
    if (el.dataset.checklistBooking) { preparation.checklistEditor(state.bookings.find(b => b.id === el.dataset.checklistBooking)); return; }
    if (el.dataset.editChecklist) { preparation.checklistEditor(state.bookings.find(b => b.id === el.dataset.editChecklist), true); return; }
    if (el.dataset.clientConfirmation) { preparation.confirmationEditor(state.bookings.find(b => b.id === el.dataset.clientConfirmation)); return; }
    if (el.dataset.confirmationVersion) { preparation.confirmationVersion(state.bookings.find(b => b.id === el.dataset.confirmationVersion)); return; }
    if (el.dataset.booking) { bookingDetail(state.bookings.find(b => b.id === el.dataset.booking)); return; }
    if (el.dataset.editBooking) { const b = state.bookings.find(b => b.id === el.dataset.editBooking); if (b?.editable) bookingEditor(b); return; }
    if(el.dataset.deadlineBooking){deadlineEditor(state.bookings.find(b=>b.id===el.dataset.deadlineBooking));return;}
    if (el.dataset.deliveryBooking) { deliveryEditor(state.bookings.find(b => b.id === el.dataset.deliveryBooking)); return; }
    if (el.dataset.reuseBooking) { reuseBooking(state.bookings.find(b => b.id === el.dataset.reuseBooking)); return; }
    if (el.hasAttribute('data-template-picker')) { templatePicker(); return; }
    if (el.dataset.slot) { bookingEditor(null, { day: el.dataset.slot, person: el.dataset.person, time: el.dataset.time }); return; }
    if(el.dataset.revenuePeriod){
      revenueMode=el.dataset.revenuePeriod;
      if(revenueMode!=='custom'){const range=revenuePeriodRange(revenueMode,revenueMode==='year'?revenueFrom.slice(0,4):revenueFrom.slice(0,7));revenueFrom=range.from;revenueTo=range.to;}
      await load();return;
    }
    if (el.hasAttribute('data-calendar-revenue') && canSchedule()) {
      revenueScope='all';
      revenueMode='month';revenueFrom = anchor.slice(0,7) + '-01';
      const month = date(revenueFrom);
      revenueTo = dayKey(new Date(Date.UTC(month.getUTCFullYear(), month.getUTCMonth()+1, 0)));
      page = 'revenue'; window.scrollTo({top:0,behavior:'instant'}); await load(); return;
    }
    if (el.hasAttribute('data-calendar-status')) { calendarDayDetails = false; statusFilter = el.dataset.calendarStatus; render(); return; }
    if (el.dataset.mobileDay) { calendarDayDetails = true; statusFilter = ''; selectedDay = el.dataset.mobileDay; anchor = selectedDay; render(); return; }
    if(el.dataset.staffCalendar){
      if(team.openCalendar(el.dataset.staffCalendar,el.dataset.calendarDay)){if($('#editor').open){$('#editor').close();draftGuard.reset();}page='team';render();document.querySelector('.staff-calendar')?.scrollIntoView({block:'start'});}return;
    }
    if (el.dataset.mobileAvailability) {
      const day=el.dataset.mobileAvailability,choices=businessPeople(),id=photographerFilter || (choices.some(p=>p.id===state.user.memberId)?state.user.memberId:choices.length===1?choices[0].id:'');
      if(id&&team.openCalendar(id,day)){page='team';render();document.querySelector('.staff-calendar')?.scrollIntoView({block:'start'});}
      else openEditor('选择主导人员 · 查看档期',`<p class="hint">查看 ${esc(day)} 所在月份的开放时段和已有安排。</p><div class="ledger-pick-list">${choices.map(p=>`<button type="button" class="ledger-pick-row" data-staff-calendar="${esc(p.id)}" data-calendar-day="${esc(day)}"><strong>${esc(label(p))}</strong><span>›</span></button>`).join('') || '<p class="hint">暂无主导人员，请先添加人员。</p>'}</div>`,null,'',true);
      return;
    }
    if (el.dataset.monthDate || el.dataset.monthDay) { openDay(el.dataset.monthDate || el.dataset.monthDay); return; }
    if (el.hasAttribute('data-quick-customer')) { openQuickCustomer(); return; }
    if (el.dataset.stat) { await openStat(el.dataset.stat); return; }
    if (el.dataset.customer) { customerEditor(customer(el.dataset.customer)); return; }
    if(el.dataset.account){accountEditor(person(el.dataset.account),el.dataset.account===state.user.memberId);return;}
    if (el.dataset.member) { memberEditor(person(el.dataset.member)); return; }
    if (el.dataset.hours) { hoursEditor(person(el.dataset.hours)); return; }
    if (el.dataset.media) { mediaEditor(state.media.find(m => m.id === el.dataset.media)); return; }
    if (el.dataset.copy) {
      const path = state.media.find(m => m.id === el.dataset.copy).path;
      try { await navigator.clipboard.writeText(path); toast('文件夹路径已复制'); }
      catch { openEditor('文件夹路径', field('当前浏览器无法自动复制，请选择文本后手动复制', input('path', path, 'text', 'readonly'), true), null, '', true); }
      return;
    }
    if (el.dataset.deleteGroup) {
      const group = el.dataset.deleteGroup, rid = el.dataset.deleteId;
      confirmEditor(group === 'media' ? '移除作品关联' : '删除记录', group === 'media' ? '只移除此处的关联信息，飞牛相册和文件夹中的照片会保留。' : '这将删除记录。已发生的拍摄建议保留记录或取消预约。', () => api(group + '/' + rid, 'DELETE', {})); return;
    }
    const action = el.dataset.action;
    if(action==='logout'){$('#account-menu').open=false;await auth.logout();return;}
    if(action==='account-self'){$('#account-menu').open=false;accountEditor(person(state.user.memberId),true);return;}
    if (action === 'add-member') memberEditor();
    if (action === 'add-customer') customerEditor();
    if (action === 'add-media') mediaEditor();
    if (action === 'block') bookingEditor(null, { kind: 'block' });
    if (action === 'toggle-filters') { filtersOpen = !filtersOpen; render(); return; }
    if (action === 'today') { calendarDayDetails = true; statusFilter = ''; anchor = today(); selectedDay = anchor; render(); }
    if (['previous', 'next'].includes(action)) {
      const direction = action === 'previous' ? -1 : 1;
      if (calendarView === 'month' || (compactScreen.matches && calendarView === 'list')) { const d = date(anchor); d.setUTCDate(1); d.setUTCMonth(d.getUTCMonth() + direction); anchor = dayKey(d); }
      else anchor = shift(anchor, (calendarView === 'day' ? 1 : 7) * direction);
      render();
    }
  } catch (error) { showError(error.message); }
});
document.addEventListener('change', async event => {
  const el = event.target;
  if (el.id === 'notification-status' && admin()) {
    const owner=editor.token(),generation=sessionGeneration,current=()=>generation===sessionGeneration&&editor.token()===owner&&(!owner||editor.isCurrent(owner));
    el.disabled = true;
    try { const result = await api('notifications/jobs?status=' + encodeURIComponent(el.value)); if(current())openEditor('通知记录',notificationJobsHTML(result.jobs,esc,result),null,'',true); }
    catch(error) { toast(error.message); }
    finally { el.disabled = false; }
    return;
  }
  if(['revenue-month','revenue-year'].includes(el.id)){
    try{const mode=el.id==='revenue-month'?'month':'year',range=revenuePeriodRange(mode,el.value);revenueMode=mode;revenueFrom=range.from;revenueTo=range.to;await load();}catch(error){toast(error.message);}return;
  }
  if (['revenue-from', 'revenue-to'].includes(el.id)) {
    const from = $('#revenue-from').value, to = $('#revenue-to').value;
    if (!from || !to || from > to) { toast('请选择有效的起止日期'); return; }
    revenueMode='custom';revenueFrom = from; revenueTo = to; await load(); return;
  }
  if (el.id === 'photographer-filter') { photographerFilter = el.value; render(); }
  if (el.id === 'status-filter') { calendarDayDetails = false; statusFilter = el.value; render(); }
  if (el.id === 'restore-file' && el.files[0]) {
    const generation=sessionGeneration;
    try {
      const file = el.files[0]; if (file.size > 100 * 1024 * 1024) throw new Error('备份文件超过 100 MB 限制');
      const backup = JSON.parse(await file.text());
      if(generation!==sessionGeneration)return;
      confirmEditor('恢复工作室备份', `恢复将覆盖当前团队、客户、预约和作品关联。当前 ${state.bookings.length} 条预约将被替换。请先导出当前数据；原始照片不受影响。`, () => api('restore', 'POST', { backup, confirm: '恢复备份' }));
    } catch (error) { if(generation===sessionGeneration)showError('无法读取备份：' + error.message); }
    el.value = '';
  }
});
document.addEventListener('input',event=>{
  if(event.target.id!=='ledger-pick-search')return;
  const term=event.target.value.trim().toLowerCase();
  document.querySelectorAll('[data-ledger-search]').forEach(row=>row.hidden=!row.dataset.ledgerSearch.includes(term));
});
document.addEventListener('input', event => {
  if (event.target.id === 'work-tool-search') {
    const term = event.target.value.trim().toLocaleLowerCase(); let found = 0;
    document.querySelectorAll('[data-tool-group]').forEach(group => {
      let count = 0; group.querySelectorAll('[data-tool-card]').forEach(card => { card.hidden = !card.textContent.toLocaleLowerCase().includes(term); if (!card.hidden) count++; });
      group.hidden = !count; found += count;
    });
    $('#work-tool-empty').hidden = found > 0; return;
  }
  if (event.target.id === 'work-task-search') { $('#work-task-results').innerHTML = taskListHTML(state, event.target.dataset.task, event.target.value, taskContext()); return; }
  if (event.target.id === 'template-search') { $('#template-results').innerHTML = templateList(event.target.value); return; }
  if (event.target.matches('input[type="color"]')) { event.target.closest('.field').querySelector('.color-value').textContent = event.target.value; return; }
  if (event.target.id !== 'search') return;
  if (event.isComposing) return;
  query = event.target.value; clearTimeout(searchTimer);
  const search = event.target;
  searchTimer = setTimeout(() => {
    if (page !== 'schedule') return;
    const focused = document.activeElement === search, cursor = search.selectionStart;
    render();
    if (focused) { $('#search').focus(); $('#search').setSelectionRange(cursor, cursor); }
  }, 180);
});
$('#refresh').addEventListener('click', () => load());
$('#mobile-refresh').addEventListener('click', () => load());
// Native keyboards can shrink the visual viewport without resizing the layout.
function updatePhoneViewport() {
  const viewport = window.visualViewport;
  if (compactScreen.matches && viewport && Math.abs(viewport.scale - 1) < 0.01) document.documentElement.style.setProperty('--phone-viewport-height', viewport.height + 'px');
  else document.documentElement.style.removeProperty('--phone-viewport-height');
}
window.visualViewport?.addEventListener('resize', updatePhoneViewport);
window.addEventListener('resize', updatePhoneViewport);
updatePhoneViewport();
$('#mobile-create').addEventListener('click', () => {
  if (!state || busy) return;
  const primary = $('#primary-action');
  const options = createOptions(page,{financial:canSchedule(),canBook:businessPeople().some(p=>p.active),primary:!primary.hidden&&!primary.disabled});
  $('#mobile-create-title').textContent = (viewNames[page] || '') + ' · 新建';
  if(!options.length){toast('当前页面没有可新增项目');return;}
  $('#mobile-create-options').innerHTML = options.map(([action,label,hint,icon])=>`<button type="button" data-mobile-create="${action}"><span class="phone-menu-icon">${navIcons[icon] || navIcons.workspace}</span><strong>${esc(label)}</strong><small>${hint}</small></button>`).join('');
  $('#mobile-create-sheet').showModal();
});
$('#mobile-create-close').addEventListener('click', () => $('#mobile-create-sheet').close());
$('#mobile-create-options').addEventListener('click', event => {
  const action = event.target.closest('[data-mobile-create]')?.dataset.mobileCreate;
  if (!action || busy) return;
  $('#mobile-create-sheet').close();
  if (action === 'primary') $('#primary-action').click();
  if (action === 'booking') bookingEditor();
  if (action === 'block') bookingEditor(null,{kind:'block'});
  if (action === 'income') dailyIncome.edit();
  if (action === 'photo' || action === 'video') contracts.newContract(action);
  if (action === 'customer') customerEditor();
  if (action === 'media') mediaEditor();
});
function openWorkspace() { if (!state || busy) return; page = 'workspace'; render(); window.scrollTo({top:0,behavior:'instant'}); }
$('#mobile-back').addEventListener('click', openWorkspace);
$('#mobile-account').addEventListener('click', openWorkspace);
compactScreen.addEventListener('change', () => {
  if (!calendarViewChosen || (compactScreen.matches && !['month', 'list'].includes(calendarView))) calendarView = 'month';
  render();
});
document.addEventListener('click', event => { if (!event.target.closest('#account-menu')) $('#account-menu').open = false; });
document.addEventListener('keydown', event => { if (event.key === 'Escape') $('#account-menu').open = false; });
const bookingServices=createBookingTags({getState:()=>state,api,reload:load,esc,manager,toast,multiple:true});
const bookingTags=createBookingTags({getState:()=>state,api,reload:load,esc,manager,toast});
const dailyIncome = createDailyIncome({openEditor,api,getState:()=>state,today,esc,money,name,render,reload:load,toast});
const contracts = createContracts({api,getState:()=>state,openEditor,esc,toast,reload:load,money,render,getBusy:()=>busy,editor});
const costs = createCosts({api, getState:()=>state, openEditor, esc, money, getBusy:()=>busy, toast,manager,reload:load});
const features = createFeatures({ getState: () => state, api, openEditor, field, input, select, textarea, esc, toast, reload: load, manager, admin, editor });
const weather = createWeather({ api, getState:()=>state, esc, today, openEditor, field, input, textarea, admin, canRecord:canSchedule, getBusy:()=>busy, toast });
const preparation = createPreparation({api,openEditor,field,input,select,textarea,esc,imageControls:features.imageControls,name,customer,money});
const maps=createMaps({getState:()=>state,api,openEditor,field,input,esc,admin,toast,editor});
const gallery = createGallery({getState:()=>state,api,openEditor,field,input,select,textarea,esc,toast,reload:load,manager,admin,render,ownMedia,maps,editor});
const team=createTeam({getState:()=>state,api,openEditor,field,input,esc,render,manager,admin,person,today,shift,dayKey,toast,reload:load,editor,weatherIcon:day=>weather.icon(day)});
const staffCenter=createStaff({api,getState:()=>state,openEditor,field,input,select,textarea,esc,reload:load,toast,manager,admin,editor});
const feishuSettings=createFeishuSettings({api,getState:()=>state,active:()=>page==='settings',openEditor,field,input,esc,reload:load,toast,openCenter:staffCenter.center,configureSync:staffCenter.configureSync});
const auth=createAuth({onLogin:()=>{invalidateLoads();return load();},onLogout:()=>{invalidateLoads();gallery.resetSession();state=null;editor.reset();$('#quick-customer').close();$('#mobile-create-sheet').close();$('#account-menu').open=false;$('#content').innerHTML='';$('#profile').textContent='尚未登录';}});
await auth.start();
setInterval(async () => {
  if (polling || !state || document.hidden || $('#editor').open || busy) return;
  const generation=sessionGeneration;
  const owner={generation};polling=owner;
  try { const latest = await api('revision'); if(generation!==sessionGeneration||!state)return; if (latest.revision !== state.revision && !$('#editor').open && !busy) await load(true); else if(page==='settings'&&!$('#editor').open&&!busy)await feishuSettings.refresh(true); }
  catch { if(generation===sessionGeneration)$('#sync-status').textContent = '未能同步，请重试'; }
  finally { if(polling===owner)polling=null; }
}, 30000);

$('#editor-form').addEventListener('invalid',event=>{
 let details=event.target.closest('details'); while(details) { details.open=true; details=details.parentElement.closest('details'); }
 const pane=event.target.closest('[data-booking-pane]');
 if (pane?.hidden) document.querySelector(`[data-booking-tab="${pane.dataset.bookingPane}"]`)?.click();
},true);

function taskContext() { return {esc,name,customer,money,manager:canSchedule()}; }
function openWorkTask(key) {
 if (!Object.hasOwn(taskNames,key)) return;
 if (!canSchedule() && key !== 'confirm') return;
 openEditor(taskNames[key], `<p class="hint">${key === 'due' ? '按约定金额减累计净收款计算；含未来预约，不代表逾期。' : key === 'untracked' ? '仅列出已完成但尚未记录交付阶段的预约。' : '不受日历月份与筛选影响。'}</p><label class="field">搜索预约<input type="search" id="work-task-search" data-task="${key}" placeholder="主题、客户、主导人员或日期"></label><div id="work-task-results">${taskListHTML(state,key,'',taskContext())}</div>`, null, '', true);
}

async function openStat(key) {
 if(busy) return;
 if(key==='revenue') {
  if(!canSchedule()) {toast('当前角色无财务权限');return;}
  const [start,end]=period(); revenueScope='all';revenueMode=calendarView==='month'?'month':'custom';revenueFrom=start; revenueTo=shift(end,-1);
  page='revenue'; await load();
  return;
 }
 const rows=filteredBookings().filter(b=>b.kind==='shoot' && (key==='shoots' ? b.status!=='cancelled' : b.status===key) && (canRunBusiness(state.user)||b.assigned));
 const own=key==='pending' ? state.bookings.filter(b=>b.canConfirm) : [];
 const list=items=>items.length ? `<div class="shortcut-bookings">${items.map(b=>`<button type="button" class="shortcut-booking" data-booking="${esc(b.id)}"><strong>${esc(b.title)}</strong><span>${esc(b.start.replace('T',' '))}–${esc(b.end.slice(11))} · ${esc(name(b.photographerId))}</span><small>${esc(statusNames[b.status])}${b.canConfirm?' · 需要你确认':''}</small></button>`).join('')}</div>` : '<p class="hint">暂无对应预约。</p>';
 openEditor(({shoots:'本期拍摄',pending:'待确认预约',confirmed:'已确认预约'})[key],`${own.length ? `<h3>需要你确认 · ${own.length} 项（全部日期）</h3>${list(own)}` : key==='pending'?'<div class="banner info">当前账号暂无需要本人确认的预约。</div>':''}<h3>当前日历范围 · ${rows.length} 项</h3>${list(rows)}`,null,'',true);
}

