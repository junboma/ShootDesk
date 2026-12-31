import {escapeHTML as esc} from './ui.js';
import {dialogSession} from './dialog-session.js';

export function pickerDisplay(type,value){
 if(!value)return '请选择';
 if(type==='time')return value.slice(0,5);
 if(type==='month')return value.replace('-','年')+'月';
 const [day,time]=value.split('T'),[year,month,date]=day.split('-');
 return `${year}年${Number(month)}月${Number(date)}日${time?' '+time.slice(0,5):''}`;
}
export function calendarDays(year,month){
 const first=new Date(Date.UTC(year,month-1,1)),offset=(first.getUTCDay()+6)%7;
 return Array.from({length:42},(_,i)=>new Date(Date.UTC(year,month-1,1-offset+i)).toISOString().slice(0,10));
}

// Native controls keep names, values and validation; visible triggers and this
// one dialog own the interaction. Source controls never open the OS picker.
export function installControlPickers(){
 const selector='select,input[type=date],input[type=time],input[type=datetime-local],input[type=month]';
 const controls=new Map();let current=null,scheduled=false,validationScheduled=false;
 const popup=document.createElement('dialog');popup.className='ui-control-picker';popup.id='ui-control-picker';popup.setAttribute('aria-labelledby','ui-control-picker-title');document.body.append(popup);
 const today=()=>new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
 const labelFor=source=>source.getAttribute('aria-label')||source.labels?.[0]?.querySelector(':scope > span:not(.hint)')?.textContent?.trim()||[...(source.labels?.[0]?.childNodes||[])].filter(n=>n.nodeType===3).map(n=>n.textContent.trim()).join('')||'选择内容';
 function sync(source,entry){
  const value=source.tagName==='SELECT'?[...source.selectedOptions].map(option=>option.label).join('、')||'请选择':pickerDisplay(source.type,source.value);
  if(entry.text.textContent!==value)entry.text.textContent=value;
  const disabled=source.matches(':disabled')||!!source.readOnly;
  if(entry.button.disabled!==disabled)entry.button.disabled=disabled;
  if(entry.button.hidden!==source.hidden)entry.button.hidden=source.hidden;
  entry.button.classList.toggle('is-placeholder',!source.value);
 }
 function release(source,entry){
  if(current?.source===source)popup.close();
  entry.button.remove();controls.delete(source);source.classList.remove('ui-picker-source');
  if(entry.tabIndex===null)source.removeAttribute('tabindex');else source.setAttribute('tabindex',entry.tabIndex);
  if(entry.ariaHidden===null)source.removeAttribute('aria-hidden');else source.setAttribute('aria-hidden',entry.ariaHidden);
 }
 function scan(){
  scheduled=false;
  for(const source of document.querySelectorAll(selector)){
   if(popup.contains(source)||source.dataset.nativePicker==='true')continue;
   let entry=controls.get(source);
   if(!entry){
    const button=document.createElement('button'),text=document.createElement('span'),icon=document.createElement('span');button.type='button';button.className='ui-picker-trigger';
    button.setAttribute('aria-haspopup','dialog');button.setAttribute('aria-controls',popup.id);button.setAttribute('aria-expanded','false');button.setAttribute('aria-label',labelFor(source));
    icon.textContent=source.tagName==='SELECT'?'⌄':'▦';icon.setAttribute('aria-hidden','true');button.append(text,icon);
    entry={button,text,label:labelFor(source),tabIndex:source.getAttribute('tabindex'),ariaHidden:source.getAttribute('aria-hidden')};controls.set(source,entry);
    source.classList.add('ui-picker-source');source.setAttribute('tabindex','-1');source.setAttribute('aria-hidden','true');source.after(button);
    button.addEventListener('click',()=>open(source));
   }
   sync(source,entry);
  }
  for(const [source,entry] of controls)if(!source.isConnected||!source.matches(selector)||source.dataset.nativePicker==='true')release(source,entry);
  if(current){const owner=current.source.closest('dialog');if(current.source.matches(':disabled')||current.source.readOnly||current.source.closest('[hidden]')||owner&&!owner.open)popup.close();}
 }
 function schedule(){if(!scheduled){scheduled=true;queueMicrotask(scan);}}
 function open(source){
  const entry=controls.get(source);if(!entry||entry.button.disabled)return;
  if(!source.isConnected||source.closest('dialog')&&!source.closest('dialog').open)return;
  if(popup.open){current?.entry.button.setAttribute('aria-expanded','false');popup.close();}
  const value=source.value||today(),day=value.split('T')[0],clock=source.type==='time'?source.value:source.value.split('T')[1];
  const [year,month,date]=day.split('-').map(Number),[hour,minute]=clock?clock.split(':'):['09','00'];
  current={source,entry,year:year||Number(today().slice(0,4)),month:month||Number(today().slice(5,7)),day:source.type==='time'?today():day,hour:Number(hour),minute:Number(minute),seconds:clock?.slice(5)||'',view:source.tagName==='SELECT'?'select':source.type==='time'?'time':source.type==='month'?'months':'date',picked:new Set([...source.selectedOptions||[]].map(option=>option.value))};
  entry.button.setAttribute('aria-expanded','true');render();popup.showModal();
  popup.querySelector('[aria-selected=true],.is-selected,button')?.focus({preventScroll:true});
  centerTime();
 }
 function currentDay(){return `${current.year}-${String(current.month).padStart(2,'0')}`;}
 function value(){
  if(current.source.type==='month')return currentDay();
  const time=`${String(current.hour).padStart(2,'0')}:${String(current.minute).padStart(2,'0')}${current.seconds}`;
  return current.source.type==='time'?time:current.source.type==='datetime-local'?`${current.day}T${time}`:current.day;
 }
 function calendar(){
  const {source,year,month,day}=current;
  return `<div class="ui-calendar-nav"><button type="button" data-month-step="-1" aria-label="上个月">‹</button><button type="button" data-picker-view="years">${year}年 ${month}月 ⌄</button><button type="button" data-month-step="1" aria-label="下个月">›</button></div><div class="ui-calendar-grid">${['一','二','三','四','五','六','日'].map(w=>`<small>${w}</small>`).join('')}${calendarDays(year,month).map(date=>`<button type="button" data-date="${date}" class="${date===day?'is-selected':''} ${Number(date.slice(5,7))!==month?'is-outside':''}" ${source.min&&date<source.min.slice(0,10)||source.max&&date>source.max.slice(0,10)?'disabled':''} aria-label="${date}">${Number(date.slice(8))}</button>`).join('')}</div>`;
 }
 function timePanel(){return `<div class="ui-time-columns">${[['hour','时',24,current.hour],['minute','分',60,current.minute]].map(([key,label,count,selected])=>`<div><strong>${label}</strong><div class="ui-time-scroll" data-time-list="${key}">${Array.from({length:count},(_,i)=>`<button type="button" data-${key}="${i}" class="${i===selected?'is-selected':''}">${String(i).padStart(2,'0')}</button>`).join('')}</div></div>`).join('')}</div>`;}
 function render(){
  if(!current)return;
  const {source,entry,view}=current;
  const canClear=!source.required&&(source.tagName!=='SELECT'||source.multiple||[...source.options].some(option=>option.value===''));
  let content='';
  if(view==='select')content=`<input type="search" data-picker-search placeholder="搜索选项…" aria-label="搜索选项"><div class="ui-picker-options" role="listbox" ${source.multiple?'aria-multiselectable="true"':''}>${[...source.options].map((option,index)=>`<button type="button" role="option" aria-selected="${current.picked.has(option.value)}" data-option="${index}" ${option.disabled||option.parentElement.disabled?'disabled':''}><span>${esc(option.label||'未选择')}</span><b aria-hidden="true">${current.picked.has(option.value)?'✓':''}</b></button>`).join('')}</div><p class="hint ui-picker-no-results" hidden>没有匹配选项。</p>`;
  else if(view==='date')content=calendar();
  else if(view==='time')content=timePanel();
  else if(view==='years'){
   const min=Number(source.min?.slice(0,4))||1900,max=Number(source.max?.slice(0,4))||2199;
   content=`<div class="ui-year-grid">${Array.from({length:max-min+1},(_,i)=>min+i).map(year=>`<button type="button" data-year="${year}" class="${year===current.year?'is-selected':''}">${year}</button>`).join('')}</div>`;
  }else content=`<div class="ui-calendar-nav"><button type="button" data-year-step="-1" aria-label="上一年">‹</button><button type="button" data-picker-view="years">${current.year}年 ⌄</button><button type="button" data-year-step="1" aria-label="下一年">›</button></div><div class="ui-month-grid">${Array.from({length:12},(_,i)=>`<button type="button" data-month="${i+1}" class="${i+1===current.month?'is-selected':''}">${i+1}月</button>`).join('')}</div>`;
  popup.innerHTML=`<header><div><small>请选择</small><h2 id="ui-control-picker-title">${esc(entry.label)}</h2></div><button type="button" class="icon-button" data-picker-close aria-label="关闭选择">×</button></header>${source.type==='datetime-local'?`<div class="ui-picker-tabs"><button type="button" data-picker-view="date" class="${view==='date'?'active':''}">日期 ${esc(current.day.slice(5))}</button><button type="button" data-picker-view="time" class="${view==='time'?'active':''}">时间 ${String(current.hour).padStart(2,'0')}:${String(current.minute).padStart(2,'0')}</button></div>`:''}<div class="ui-picker-content">${content}</div><p class="ui-picker-error" role="alert" hidden></p><footer>${canClear?'<button type="button" class="button" data-picker-clear>清空</button>':''}<span>${view==='select'?(source.multiple?'可选择多项':'点击选项即可选择'):esc(pickerDisplay(source.type,value()))}</span>${view!=='select'||source.multiple?'<button type="button" class="button primary" data-picker-confirm>确定</button>':''}</footer>`;
 }
 function centerTime(){requestAnimationFrame(()=>{if(current?.view==='time'||current?.view==='years')popup.querySelectorAll('.is-selected').forEach(button=>button.scrollIntoView({block:'center'}));});}
 function commit(clear=false){
  if(!current)return;const {source,entry}=current;
  if(!source.isConnected||source.matches(':disabled')||source.readOnly){popup.close();return;}
  const previous=source.value;
  if(source.tagName==='SELECT'){
   for(const option of source.options)option.selected=!clear&&current.picked.has(option.value);
   if(clear)source.selectedIndex=-1;
  }else{
   source.value=clear?'':value();
   if(!clear&&!source.validity.valid){source.value=previous;const error=popup.querySelector('.ui-picker-error');error.textContent='所选时间不符合此字段的范围或步长，请重新选择。';error.hidden=false;return;}
  }
  source.dispatchEvent(new Event('input',{bubbles:true}));source.dispatchEvent(new Event('change',{bubbles:true}));entry.button.removeAttribute('aria-invalid');sync(source,entry);popup.close();
 }
 popup.addEventListener('click',event=>{
  const button=event.target.closest('button');if(!button||button.disabled||!current)return;
  if(button.hasAttribute('data-picker-close')){popup.close();return;}
  if(button.hasAttribute('data-picker-clear')){commit(true);return;}
  if(button.hasAttribute('data-picker-confirm')){commit();return;}
  if(button.dataset.pickerView){current.view=button.dataset.pickerView;render();centerTime();return;}
  if(button.dataset.option!==undefined){const option=current.source.options[Number(button.dataset.option)];if(current.source.multiple){current.picked.has(option.value)?current.picked.delete(option.value):current.picked.add(option.value);render();}else{current.picked=new Set([option.value]);commit();}return;}
  if(button.dataset.date){current.day=button.dataset.date;current.year=Number(current.day.slice(0,4));current.month=Number(current.day.slice(5,7));if(current.source.type==='datetime-local')current.view='time';render();centerTime();return;}
  if(button.dataset.monthStep){const next=new Date(Date.UTC(current.year,current.month-1+Number(button.dataset.monthStep),1));current.year=next.getUTCFullYear();current.month=next.getUTCMonth()+1;}
  if(button.dataset.yearStep)current.year+=Number(button.dataset.yearStep);
  if(button.dataset.year){current.year=Number(button.dataset.year);current.view='months';}
  if(button.dataset.month){current.month=Number(button.dataset.month);if(current.source.type!=='month')current.view='date';}
  if(button.dataset.hour!==undefined||button.dataset.minute!==undefined){
   const key=button.dataset.hour!==undefined?'hour':'minute';current[key]=Number(button.dataset[key]);
   const positions=[...popup.querySelectorAll('.ui-time-scroll')].map(list=>list.scrollTop);render();popup.querySelectorAll('.ui-time-scroll').forEach((list,i)=>{list.scrollTop=positions[i];});return;
  }
  render();
 });
 popup.addEventListener('input',event=>{if(!event.target.matches('[data-picker-search]'))return;const query=event.target.value.trim().toLocaleLowerCase();let count=0;popup.querySelectorAll('[data-option]').forEach(option=>{option.hidden=!option.textContent.toLocaleLowerCase().includes(query);if(!option.hidden)count++;});popup.querySelector('.ui-picker-no-results').hidden=count>0;});
 popup.addEventListener('keydown',event=>{if(!['ArrowDown','ArrowUp'].includes(event.key)||event.target.matches('input'))return;const options=[...popup.querySelectorAll('[data-option]:not([hidden]):not(:disabled)')];if(!options.length)return;event.preventDefault();const index=options.indexOf(document.activeElement);options[(index+(event.key==='ArrowDown'?1:-1)+options.length)%options.length].focus();});
 popup.addEventListener('close',()=>{if(popup.open)return;const entry=current?.entry;current=null;if(entry){entry.button.setAttribute('aria-expanded','false');if(entry.button.isConnected&&entry.button.getClientRects().length)entry.button.focus({preventScroll:true});}});
 document.addEventListener('click',event=>{const entry=controls.get(event.target);if(!entry)return;event.preventDefault();open(event.target);},true);
 document.addEventListener('invalid',event=>{const entry=controls.get(event.target);if(!entry)return;event.preventDefault();entry.button.setAttribute('aria-invalid','true');if(!popup.open&&!validationScheduled){validationScheduled=true;const active=dialogSession();queueMicrotask(()=>{validationScheduled=false;if(!active())return;entry.button.focus();open(event.target);});}},true);
 document.addEventListener('change',event=>{const entry=controls.get(event.target);if(entry)sync(event.target,entry);});
 document.addEventListener('input',event=>{const entry=controls.get(event.target);if(entry)sync(event.target,entry);});
 const containsSource=node=>node.nodeType===1&&(node.matches(selector)||!!node.querySelector(selector));
 function relevant(record){
  if(popup.contains(record.target))return false;
  const target=record.target.nodeType===1?record.target:record.target.parentElement;
  if(!target)return false;
  const select=target.closest('select');
  if(select){
   // Index-based option buttons must not survive a changed list or option
   // disabled state. Reopening reads the latest choices from the source.
   if(current?.source===select)popup.close();
   return true;
  }
  if(record.type==='attributes'){
   if(current?.source===target&&record.attributeName==='type')popup.close();
   return controls.has(target)||containsSource(target);
  }
  if(record.type==='childList')return [...record.addedNodes,...record.removedNodes].some(containsSource);
  return false;
 }
 const observer=new MutationObserver(records=>{let changed=false;for(const record of records)if(relevant(record))changed=true;if(changed)schedule();});
 observer.observe(document.documentElement,{childList:true,characterData:true,subtree:true,attributes:true,attributeFilter:['disabled','readonly','required','hidden','value','selected','min','max','type','multiple','open','data-native-picker']});scan();
 return {refresh:scan,close:()=>{if(popup.open)popup.close();},isOpen:()=>popup.open};
}
