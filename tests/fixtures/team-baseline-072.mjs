// Frozen 0.2.72 personnel interface; regression and benchmark only.
import {workRoles,personLabel,roleLabel,duplicatePeople} from './people-baseline-072.mjs';
import { calendarGridHTML } from '../../package/app/www/mobile.js';
import { lunarDate } from '../../package/app/www/lunar.js';
export const workPeriods = {
 midnight:{label:'凌晨',start:'00:00',end:'06:00'},
 early:{label:'早晨',start:'06:00',end:'09:00'},
 morning:{label:'上午',start:'09:00',end:'12:00'},
 noon:{label:'中午',start:'12:00',end:'14:00'},
 afternoon:{label:'下午',start:'14:00',end:'18:00'},
 evening:{label:'晚上',start:'18:00',end:'24:00'},
 all:{label:'全天',start:'00:00',end:'24:00'}
};
export function applyWorkPeriod(rows,key) {
 const period=workPeriods[key];if(!period)return rows;
 for(const row of rows)if(!/^([01]\d|2[0-3]):[0-5]\d$/.test(row.start) || !/^(([01]\d|2[0-3]):[0-5]\d|24:00)$/.test(row.end) || row.start>=row.end)throw Error('请先补全有效的上班时段');
 const ordered=rows.map(row=>({...row})).sort((a,b)=>a.start.localeCompare(b.start)),merged=[];
 for(const row of ordered){const last=merged.at(-1);if(last && row.start<=last.end)last.end=last.end>row.end?last.end:row.end;else merged.push(row);}
 const covered=merged.some(row=>row.start<=period.start && row.end>=period.end);
 if(covered)return merged.flatMap(row=>row.end<=period.start || row.start>=period.end?[row]:[...(row.start<period.start?[{start:row.start,end:period.start}]:[]),...(row.end>period.end?[{start:period.end,end:row.end}]:[])]);
 if(key==='all')return [{start:period.start,end:period.end}];
 return [...merged,{start:period.start,end:period.end}].sort((a,b)=>a.start.localeCompare(b.start)).reduce((out,row)=>{const last=out.at(-1);if(last && row.start<=last.end)last.end=last.end>row.end?last.end:row.end;else out.push({...row});return out;},[]);
}
export function createTeam({getState,api,openEditor,field,input,esc,render,manager,admin,person,today,shift,dayKey,reload,toast,weatherIcon=()=>''}) {
 const roles={admin:'管理员',coordinator:'接待 / 统筹',photographer:'摄影师',makeup:'化妆师',assistant:'助理'},weekdays=[1,2,3,4,5,6,0],labels=['日','一','二','三','四','五','六'];
 let tab='schedule',selected='',month=today().slice(0,7)+'-01',query='';
 const state=()=>getState(),crew=()=>state().members.filter(m=>workRoles(m).length>0);
 const editable=m=>m?.active&&(manager()||state().user.memberId===m.id);
 const slots=(m,day)=>m.availability?.overrides?.find(o=>o.date===day)?.slots ?? (m.availability?.mode==='dates'?[]:m.availability?.weekly?.[new Date(day+'T00:00:00Z').getUTCDay()] ?? []);
 const bookings=(m,day)=>state().bookings.filter(b=>b.status!=='cancelled'&&b.start.slice(0,10)===day&&(b.photographerId===m.id||b.makeupArtistId===m.id||(b.assistantIds||[]).includes(m.id)));
 // Keep this projection local to one calendar paint; never retain another
 // user's state or stale personnel assignments between renders.
 function bookingDays(m){
  const days=new Map();
  for(const b of state().bookings){
   if(b.status==='cancelled'||!(b.photographerId===m.id||b.makeupArtistId===m.id||(b.assistantIds||[]).includes(m.id)))continue;
   const day=b.start.slice(0,10);
   if(!days.has(day))days.set(day,[]);
   days.get(day).push(b);
  }
  return days;
 }
 const ranges=values=>values.map((v,i)=>`<div class="team-time-range"><input type="time" data-team-start value="${esc(v.start)}" required aria-label="开始时间"><span>至</span><input type="text" placeholder="24:00" pattern="([01][0-9]|2[0-3]):[0-5][0-9]|24:00" maxlength="5" data-team-end value="${esc(v.end)}" required aria-label="结束时间"><button type="button" class="link-button danger" data-team-remove aria-label="移除此时段">移除</button></div>`).join('');
 const periodButtons=values=>`<div class="work-period-shortcuts" role="group" aria-label="快捷上班时段">${Object.entries(workPeriods).map(([key,p])=>{const active=values.some(row=>row.start<=p.start && row.end>=p.end);return `<button type="button" class="work-period ${active?'active':''}" data-work-period="${key}" aria-pressed="${active}" title="${p.start}–${p.end}">${p.label}<small>${p.start}–${p.end}</small></button>`;}).join('')}</div>`;
 function paintPeriodButtons(scope){const holder=scope.querySelector('[data-free-ranges],[data-team-ranges]'),bar=scope.querySelector('.work-period-shortcuts');if(holder && bar)bar.outerHTML=periodButtons(readRanges(holder));}
 function html(){
  return `<section class="team-workspace"><div class="team-workspace-header"><div class="team-view-switch" role="group" aria-label="人员页面视图"><button type="button" data-team-tab="schedule" aria-pressed="${tab==='schedule'}" class="${tab==='schedule'?'active':''}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4m10-4v4M3 11h18M7 15h3m4 0h3"/></svg><span>人员排班</span></button><button type="button" data-team-tab="people" aria-pressed="${tab==='people'}" class="${tab==='people'?'active':''}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><circle cx="9" cy="8" r="3"/><path d="M3 21v-3a6 6 0 0 1 12 0v3m0-16a3 3 0 0 1 0 6m3 3a5 5 0 0 1 3 4v3"/></svg><span>人员与权限</span></button></div><p class="team-view-hint">${tab==='people'?'一人一份档案，可兼任多个工作身份':'查看人员档期，点击日期设置上班时段'}</p></div>${tab==='people'?peopleHTML():calendarHTML()}</section>`;
 }
 function peopleHTML(){
  const list=state().members.filter(m=>!m.mergedInto&&(!query||[m.name,roleLabel(m),m.account?.username].join(' ').toLowerCase().includes(query.toLowerCase())));
  const history=state().members.filter(m=>m.mergedInto);
  const historyHTML=admin()&&history.length?`<details class="panel"><summary>已合并历史档案 · ${history.length} 份</summary><p class="hint">仅保留历史，不参与人员选择或重复姓名检查。</p>${history.map(m=>`<p>${esc(m.name)} → ${esc(personLabel(person(m.mergedInto),state().members))} <span class="pill">已合并</span></p>`).join('')}</details>`:'';
  const duplicates=duplicatePeople(state().members);
  const mergeButtons=admin()?duplicates.map((group,i)=>`<button type="button" class="button small" data-member-merge="${esc(group.map(m=>m.id).join(','))}">核对并合并第 ${i+1} 组</button>`).join(' '):'';
  return `${duplicates.length?`<div class="banner error" role="alert"><strong>发现 ${duplicates.length} 组历史同名人员</strong><p>已保留原账号、预约和排班，请管理员核对后修改为唯一姓名。系统不会仅凭姓名合并；需要合并时应先确认历史归属。</p><p>${duplicates.map(group=>esc(group[0].name)+'：'+group.map(m=>esc(personLabel(m,state().members))+' · '+esc(roleLabel(m))).join('；')).join('<br>')}</p>${mergeButtons}</div>`:''}<section class="panel"><div class="toolbar"><h3>人员、权限与工作身份</h3><div class="grow"></div><input type="search" id="people-search" placeholder="搜索姓名、角色或账号" aria-label="搜索人员" value="${esc(query)}"></div><div class="table-wrap"><table><thead><tr><th>人员</th><th>管理权限 / 工作身份</th><th>人员状态</th><th>登录账号</th><th>操作</th></tr></thead><tbody>${list.map(m=>`<tr><td><strong>${esc(personLabel(m,state().members))}</strong></td><td>${esc(roleLabel(m))}</td><td><span class="pill">${m.active?'启用':'停用'}</span></td><td>${m.hasAccount?`${esc(m.account?.username || '已开通')} ${m.account?.enabled===false?'（禁止登录）':''}`:'未开通'}</td><td><div class="card-actions">${admin()?`<button type="button" class="link-button" data-member="${esc(m.id)}">编辑人员</button><button type="button" class="link-button" data-account="${esc(m.id)}">${m.hasAccount?'账号设置':'开通账号'}</button>`:''}${workRoles(m).length>0?`<button type="button" class="link-button" data-team-person="${esc(m.id)}">查看排班</button>`:''}</div></td></tr>`).join('') || '<tr><td colspan="5">暂无匹配人员</td></tr>'}</tbody></table></div><p class="hint">姓名在工作室内唯一，历史同名记录需核对处理。人员可兼任多个工作身份，共享一份排班。停用保留历史；系统登录需启用账号；飞书独立绑定可不开户，由管理员邀请并核准身份，不能仅按姓名关联。</p></section>${historyHTML}`;
 }
 function calendarHTML(){
  const list=crew();if(!list.length)return '<section class="panel empty"><h3>先添加工作室人员</h3><p>摄影师、化妆师和助理都可以设置可约时间。</p></section>';
  if(!list.some(m=>m.id===selected))selected=list.find(m=>m.id===state().user.memberId)?.id || list[0].id;
  const m=person(selected),occupied=bookingDays(m);
  const grid=calendarGridHTML(month,day=>{
    const available=m.active?slots(m,day):[],tasks=occupied.get(day)||[],lunar=lunarDate(day);
    return `<button type="button" class="phone-day ${day.slice(0,7)!==month.slice(0,7)?'is-other':''} ${day===today()?'is-today is-selected':''}" data-team-day="${day}" aria-label="${day} ${available.length?'可约':'未开放'}，${tasks.length} 项占用"><span class="phone-day-heading"><span class="phone-date-number">${+day.slice(8)}</span>${lunar?`<small class="lunar-date ${lunar.festival?'is-festival':''}">${esc(lunar.label)}</small>`:''}<span class="phone-weather-slot">${weatherIcon(day)}</span>${tasks.length?`<small class="phone-order-count">${tasks.length}项</small>`:''}</span><small class="team-day-availability ${available.length?'is-open':''}">${available.length?'可约':m.active?'未开放':'已停用'}</small></button>`;
  });
  return `<section class="panel staff-calendar"><div class="phone-calendar-toolbar"><div class="phone-calendar-top"><button class="button small calendar-today" data-team-today>今天</button><div class="phone-month-navigation"><h2>${month.slice(0,4)}年${+month.slice(5,7)}月</h2><button class="icon-button" data-team-month="-1" aria-label="排班上个月">‹</button><button class="icon-button" data-team-month="1" aria-label="排班下个月">›</button></div></div><div class="team-calendar-person"><select id="staff-calendar-person" aria-label="选择排班人员">${list.map(p=>`<option value="${esc(p.id)}" ${selected===p.id?'selected':''}>${esc(personLabel(p,state().members))} · ${roleLabel(p)}${p.active?'':'（停用）'}</option>`).join('')}</select>${editable(m)?'<button class="button primary small" data-team-rules>固定 / 自由排班</button>':''}</div></div><p class="staff-calendar-help"><strong>${esc(personLabel(m,state().members))}</strong> · ${m.availability?.mode==='dates'?'自由排班，只开放指定日期':'固定排班，每周重复'}<span>${editable(m)?'点击日期设置可约时段，可安排一天多段时间。':'点击日期查看时段和已占用安排。'}</span></p>${grid}<p class="hint">绿色为开放时段，灰色为未开放；已占用安排会另行标记。修改排班不会取消已有预约。</p></section>`;
 }
 async function saveAvailability(m,availability){await api('members/'+m.id,'PATCH',{availability});}
 function dateEditor(day){
  const m=person(selected),can=editable(m),values=slots(m,day),tasks=bookings(m,day);
  openEditor(`${m.name} · ${day}`,`<p class="hint">设置当天可约时段；没有时段表示休息。当天设置优先于每周固定规则。</p><div data-time-scope>${can?periodButtons(values):''}<div class="team-date-ranges" data-team-ranges>${ranges(values)}</div></div>${can?'<button type="button" class="button small" data-team-add>＋ 添加时段</button>':''}<h4>当天已有安排</h4>${tasks.map(b=>`<p>${esc(b.start.slice(11))}–${esc(b.end.slice(11))} · ${esc(b.title)}</p>`).join('') || '<p class="hint">暂无占用</p>'}`,can?async()=>{
   const availability=structuredClone(person(m.id).availability);availability.overrides=availability.overrides.filter(o=>o.date!==day);availability.overrides.push({date:day,slots:readRanges(document.querySelector('.team-date-ranges'))});availability.overrides.sort((a,b)=>a.date.localeCompare(b.date));await saveAvailability(m,availability);
  }:null,can&&m.availability.overrides.some(o=>o.date===day)?'<button type="button" class="button small" data-team-default>恢复默认规则</button>':'',!can);
  if(!can)document.querySelectorAll('.team-date-ranges input,.team-date-ranges button').forEach(el=>el.disabled=true);
  document.querySelector('[data-team-default]')?.addEventListener('click',async()=>{try{const availability=structuredClone(person(m.id).availability);availability.overrides=availability.overrides.filter(o=>o.date!==day);await saveAvailability(m,availability);document.querySelector('#editor').close();await reload();}catch(e){toast(e.message);}});
 }
 const readRanges=holder=>[...holder.querySelectorAll('.team-time-range')].map(row=>({start:row.querySelector('[data-team-start]').value,end:row.querySelector('[data-team-end]').value}));
 function rulesEditor(){
  const m=person(selected);if(!editable(m))return;
  const a=structuredClone(m.availability);
  const draft=new Map(a.overrides.map(row=>[row.date,structuredClone(row.slots)]));
  let freeMonth=month,freeDay=today().startsWith(month.slice(0,7))?today():month;
  openEditor(`${m.name} · 排班规则`,`<div class="field"><label for="team-rule-mode">排班方式</label><select id="team-rule-mode"><option value="weekly" ${a.mode==='weekly'?'selected':''}>固定排班 · 每周重复</option><option value="dates" ${a.mode==='dates'?'selected':''}>自由排班 · 仅指定日期</option></select></div><p class="hint">固定排班可只开放周末或每周某几天；自由排班可在下方日历点选日期设置时段，最后统一保存。已有的指定日期安排会保留并优先生效。</p><fieldset id="team-weekly" ${a.mode==='dates'?'hidden disabled':''}><legend>每周固定时段</legend><div class="toolbar"><button type="button" class="button small" data-team-preset="weekdays">周一至周五</button><button type="button" class="button small" data-team-preset="weekend">仅周末</button><button type="button" class="button small" data-team-preset="daily">每天</button><button type="button" class="button small" data-team-preset="closed">全部休息</button></div><div id="team-weekly-rows">${weeklyRows(a.weekly)}</div></fieldset><fieldset id="team-free-dates" ${a.mode==='dates'?'':'hidden disabled'}><legend>选择上班日期与时段</legend><div data-free-calendar></div><div data-free-editor data-time-scope></div></fieldset>`,async()=>{const weekly=Object.fromEntries([...document.querySelectorAll('[data-team-weekday]')].map(row=>[row.dataset.teamWeekday,readRanges(row)]));captureDay();
    const overrides=[...draft].map(([date,slots])=>({date,slots})).sort((a,b)=>a.date.localeCompare(b.date));
    for(const row of overrides)for(const slot of row.slots)if(!slot.start || !slot.end || slot.start>=slot.end)throw Error(`${row.date}：请填写有效的开始和结束时间`);
    await saveAvailability(m,{...a,mode:document.querySelector('#team-rule-mode').value,weekly,overrides});});
  const freeRoot=document.querySelector('#team-free-dates');
  function captureDay(){const holder=freeRoot.querySelector('[data-free-ranges]');if(holder && holder.dataset.touched==='true')draft.set(freeDay,readRanges(holder));}
  function paintFreeCalendar(){
   const occupied=bookingDays(m);
    freeRoot.querySelector('[data-free-calendar]').innerHTML=`<div class="phone-calendar-toolbar"><div class="phone-calendar-top"><button type="button" class="button small calendar-today" data-free-today>今天</button><div class="phone-month-navigation"><button type="button" class="icon-button" data-free-month="-1" aria-label="自由排班上一月">‹</button><h2>${freeMonth.slice(0,4)}年${+freeMonth.slice(5,7)}月</h2><button type="button" class="icon-button" data-free-month="1" aria-label="自由排班下一月">›</button></div></div></div>${calendarGridHTML(freeMonth,day=>{
      const values=draft.get(day),lunar=lunarDate(day),tasks=occupied.get(day)||[];
      return `<button type="button" class="phone-day ${day.startsWith(freeMonth.slice(0,7))?'':'is-other'} ${day===freeDay?'is-selected':''}" data-free-day="${day}" aria-pressed="${day===freeDay}" aria-label="${day} ${values?.length?'可约':values?'休息':'未设置'}"><span class="phone-day-heading"><span class="phone-date-number">${+day.slice(8)}</span>${lunar?`<small class="lunar-date ${lunar.festival?'is-festival':''}">${esc(lunar.label)}</small>`:''}${tasks.length?`<small class="phone-order-count">${tasks.length}项</small>`:''}</span><small class="team-day-availability ${values?.length?'is-open':''}">${values?.length?'可约':values?'休息':'未设置'}</small></button>`;
    })}`;
  }
  function paintFreeDay(){
    const values=draft.get(freeDay) || [];
    freeRoot.querySelector('[data-free-editor]').innerHTML=`<div class="free-date-heading"><strong>${freeDay} 上班时段</strong><button type="button" class="link-button" data-free-rest>设为休息</button></div>${periodButtons(values)}<div data-free-ranges>${ranges(values).replaceAll('data-team-remove','data-free-remove')}</div><button type="button" class="button small" data-free-add>＋ 添加上班时段</button><p class="hint">可设置多段时间；未设置日期不开放。当前已设置 ${draft.size} 天，点击底部保存后统一生效。</p>${bookings(m,freeDay).map(b=>`<p class="hint">已占用 ${esc(b.start.slice(11))}–${esc(b.end.slice(11))} · ${esc(b.title)}</p>`).join('')}`;
  }
  freeRoot.addEventListener('input',event=>{if(event.target.closest('[data-free-ranges]')){event.target.closest('[data-free-ranges]').dataset.touched='true';captureDay();paintFreeCalendar();}});
  freeRoot.addEventListener('click',event=>{
    const button=event.target.closest('button');if(!button)return;
    if(button.dataset.freeDay){captureDay();freeDay=button.dataset.freeDay;freeMonth=freeDay.slice(0,7)+'-01';paintFreeCalendar();paintFreeDay();}
    if(button.dataset.freeMonth || button.hasAttribute('data-free-today')){
      captureDay();const d=new Date(freeMonth+'T00:00:00Z');d.setUTCMonth(d.getUTCMonth()+Number(button.dataset.freeMonth || 0));
      freeMonth=button.hasAttribute('data-free-today')?today().slice(0,7)+'-01':dayKey(d);freeDay=button.hasAttribute('data-free-today')?today():freeMonth;paintFreeCalendar();paintFreeDay();
    }
    if(button.hasAttribute('data-free-add')){
      const holder=freeRoot.querySelector('[data-free-ranges]');if(holder.children.length>=16){toast('每天最多 16 个时段');return;}
      holder.insertAdjacentHTML('beforeend',ranges([{start:'09:00',end:'18:00'}]).replaceAll('data-team-remove','data-free-remove'));holder.dataset.touched='true';captureDay();freeRoot.dispatchEvent(new Event('draft-change',{bubbles:true}));paintFreeCalendar();paintPeriodButtons(freeRoot.querySelector('[data-free-editor]'));
    }
    if(button.hasAttribute('data-free-remove') || button.hasAttribute('data-free-rest')){
      const holder=freeRoot.querySelector('[data-free-ranges]');if(button.hasAttribute('data-free-rest'))holder.innerHTML='';else button.closest('.team-time-range').remove();holder.dataset.touched='true';captureDay();freeRoot.dispatchEvent(new Event('draft-change',{bubbles:true}));paintFreeCalendar();paintPeriodButtons(freeRoot.querySelector('[data-free-editor]'));
    }
  });
  paintFreeCalendar();paintFreeDay();
 }
 const weeklyRows=weekly=>weekdays.map(d=>`<div class="team-week-row" data-time-scope data-team-weekday="${d}"><strong>周${labels[d]}</strong>${periodButtons(weekly[d] || [])}<div data-team-ranges>${ranges(weekly[d] || [])}</div><button type="button" class="button small" data-team-add>＋ 时段</button></div>`).join('');
 document.addEventListener('click',event=>{const b=event.target.closest('button');if(!b||!state())return;
  if(b.dataset.workPeriod){
   const scope=b.closest('[data-time-scope]'),holder=scope?.querySelector('[data-free-ranges],[data-team-ranges]');if(!holder)return;
   try{const next=applyWorkPeriod(readRanges(holder),b.dataset.workPeriod);if(next.length>16){toast('每天最多 16 个时段');return;}holder.innerHTML=ranges(next).replaceAll('data-team-remove',holder.hasAttribute('data-free-ranges')?'data-free-remove':'data-team-remove');holder.dataset.touched='true';holder.dispatchEvent(new Event('input',{bubbles:true}));holder.dispatchEvent(new Event('draft-change',{bubbles:true}));paintPeriodButtons(scope);}catch(error){toast(error.message);}return;
  }
  if(b.dataset.teamTab){tab=b.dataset.teamTab;render();}
  if(b.dataset.teamPerson){selected=b.dataset.teamPerson;tab='schedule';render();}
  if(b.dataset.teamMonth){const d=new Date(month+'T00:00:00Z');d.setUTCMonth(d.getUTCMonth()+Number(b.dataset.teamMonth));month=dayKey(d);render();}
  if(b.hasAttribute('data-team-today')){month=today().slice(0,7)+'-01';render();}
  if(b.dataset.teamDay)dateEditor(b.dataset.teamDay);
  if(b.hasAttribute('data-team-rules'))rulesEditor();
  if(b.hasAttribute('data-team-add')){const holder=b.closest('.team-week-row')?.querySelector('[data-team-ranges]') || document.querySelector('.team-date-ranges');if(holder.children.length>=16){toast('每天最多 16 个时段');return;}holder.insertAdjacentHTML('beforeend',ranges([{start:'09:00',end:'18:00'}]));const scope=holder.closest('[data-time-scope]');if(scope)paintPeriodButtons(scope);}
  if(b.hasAttribute('data-team-remove')){const scope=b.closest('[data-time-scope]');b.closest('.team-time-range').remove();if(scope)paintPeriodButtons(scope);}
  if(b.dataset.teamPreset){const allowed={weekdays:[1,2,3,4,5],weekend:[6,0],daily:weekdays,closed:[]}[b.dataset.teamPreset];document.querySelector('#team-weekly-rows').innerHTML=weeklyRows(Object.fromEntries(weekdays.map(d=>[d,allowed.includes(d)?[{start:'09:00',end:'18:00'}]:[]])));}
 });
 document.addEventListener('change',event=>{if(event.target.id==='staff-calendar-person'){selected=event.target.value;render();}if(event.target.id==='team-rule-mode'){const fieldset=document.querySelector('#team-weekly');fieldset.hidden=fieldset.disabled=event.target.value==='dates';const dates=document.querySelector('#team-free-dates');dates.hidden=dates.disabled=event.target.value!=='dates';}});
 document.addEventListener('input',event=>{const scope=event.target.closest('[data-time-scope]');if(scope)paintPeriodButtons(scope);if(event.target.id!=='people-search')return;query=event.target.value;const cursor=event.target.selectionStart;render();const el=document.querySelector('#people-search');el.focus();el.setSelectionRange(cursor,cursor);});
 return {html,openCalendar(id,day){if(!crew().some(m=>m.id===id)||!/^\d{4}-\d{2}-\d{2}$/.test(day))return false;selected=id;month=day.slice(0,7)+'-01';tab='schedule';query='';return true;}};
}
