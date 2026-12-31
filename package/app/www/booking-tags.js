import {dialogSession} from './dialog-session.js';
import { colorVariables, readableColor } from './payment-methods.js';
export const defaultShootTags=['约拍','陪拍','婚礼','领证','商拍','人像写真','情侣约拍','家庭亲子','婚礼跟拍','婚纱照','旅拍','商业拍摄','产品拍摄','活动跟拍','会议活动','证件照','毕业照','孕妇照','宠物写真','视频拍摄'];
export function shootTagColor(label,colors={}){
 const palette=['#c44569','#b84e3b','#8060a8','#267f91','#a67513','#377f5b'];
 const saved=colors[label];if(/^#[0-9a-f]{6}$/i.test(saved || ''))return saved;
 return palette[Array.from(label).reduce((sum,c)=>sum+c.codePointAt(0),0)%palette.length];
}
export function createBookingTags({getState,api,reload,esc,manager,toast,multiple=false}){
 const setting=multiple?'bookingServices':'shootTags',field=multiple?'serviceTypes':'category',rootClass=multiple?'booking-services-field':'booking-tags-field',title=multiple?'服务类型':'拍摄标签',label=multiple?'服务类型':'标签',endpoint=multiple?'booking-services':'shoot-tags';
 const defaults=multiple?['主摄','副摄','视频','航拍','胶片','双机位']:defaultShootTags;
 const valuesFor=b=>multiple?(b.serviceTypes || []):(b.category?[b.category]:[]);
 // A render-local projection: count each booking once per value, and reuse
 // its colors/names while drawing all choices. Rebuild after any state change.
 function project(){
  const state=getState(),saved=state.settings[setting],colors=Object.assign(Object.create(null),saved??Object.fromEntries(defaults.map(name=>[name,'']))),counts=new Map();
  for(const booking of state.bookings){
   if(booking.kind!=='shoot')continue;
   for(const name of new Set(valuesFor(booking))){colors[name]=saved?.[name] || '';counts.set(name,(counts.get(name)||0)+1);}
  }
  return {colors,names:Object.keys(colors),counts};
 }
 const hidden=values=>[...values].map(value=>`<input name="${field}" type="hidden" value="${esc(value)}">`).join('')+(!multiple&&!values.size?'<input name="category" type="hidden" value="">':'');
 const choices=values=>{const {colors,names}=project();return [...new Set([...names,...values])].map(name=>`<button type="button" class="shoot-tag-choice ${values.has(name)?'active':''}" data-shoot-tag="${esc(name)}" style="${colorVariables(shootTagColor(name,colors),'--shoot-tag-color')}" aria-pressed="${values.has(name)}">${esc(name)}</button>`).join('');};
 function fields(value=multiple?[]:''){
  const values=new Set(multiple?value:value?[value]:[]);
  return `<div class="field full ${rootClass}"><span class="booking-block-title">${title}${manager()?'<button type="button" class="link-button" data-shoot-tag-manage>管理</button>':''}</span><div class="shoot-tag-picker" data-shoot-tag-picker>${choices(values)}</div><div data-shoot-tag-values>${hidden(values)}</div><button type="button" class="button small" data-shoot-tag-add>＋ 添加${label}</button><small class="hint">${multiple?'多选，可组合主摄、副摄、视频等服务；最多20项。':'单选，可不分类；再次点击取消。颜色同步到月历。'}</small></div>`;
 }
 function bind(){
   const root=document.querySelector('.'+rootClass);if(!root)return;
   const selected=new Set([...root.querySelectorAll('[name="'+field+'"]')].map(el=>el.value).filter(Boolean));
   function changed(){root.querySelector('[data-shoot-tag-picker]').innerHTML=choices(selected);root.querySelector('[data-shoot-tag-values]').innerHTML=hidden(selected);root.dispatchEvent(new Event('draft-change',{bubbles:true}));}
   function popup(action,name='',parent=null){
     const dialog=document.createElement('dialog'),active=dialogSession(dialog);dialog.className='shoot-tag-dialog';const labels={create:'添加'+label,update:'修改'+label,merge:'合并'+label,delete:'删除'+label};
     const {colors,names,counts}=project(),count=counts.get(name)||0;
     dialog.innerHTML=`<form><div class="dialog-heading"><h2>${labels[action]}</h2><button type="button" data-cancel aria-label="关闭">×</button></div>${action!=='create'?`<p>${esc(name)} · 关联 ${count} 单拍摄</p>`:''}${action==='delete'?'<p class="hint">删除后移除这些预约的标签，预约、费用和合同快照保留。</p>':action==='merge'?`<label class="field">合并到<select name="target" required>${names.filter(value=>value!==name).map(value=>`<option value="${esc(value)}">${esc(value)}</option>`).join('')}</select></label>`:`<label class="field">${label}名称<input name="target" maxlength="40" required value="${esc(name)}"></label><label class="field">${label}颜色<input name="color" type="color" value="${shootTagColor(name || '自定义',colors)}"></label>`}<p class="hint" data-error></p><div class="dialog-actions"><button type="button" class="button" data-cancel>取消</button><button type="submit" class="button primary">${action==='delete'?'确认删除':'保存'}</button></div></form>`;
     document.body.append(dialog);dialog.addEventListener('close',()=>dialog.remove(),{once:true});dialog.querySelectorAll('[data-cancel]').forEach(button=>button.onclick=()=>dialog.close());
     dialog.querySelector('form').onsubmit=async event=>{
       event.preventDefault();if(!active())return;const data=new FormData(event.target),target=String(data.get('target') || '').trim(),color=data.get('color'),button=dialog.querySelector('[type=submit]');button.disabled=true;
       try{
         await api(endpoint,'POST',{action,name:action==='create'?target:name,target,color:color || ''});if(!active())return;await reload();if(!active())return;
         if(action==='create'){if(!multiple)selected.clear();selected.add(target);}
         else if(selected.has(name)){selected.delete(name);if(action!=='delete')selected.add(target);}
         changed();dialog.close();parent?.();
       }catch(error){if(!active())return;dialog.querySelector('[data-error]').textContent=error.message;button.disabled=false;}
     };dialog.showModal();
   }
   function manage(){
     const dialog=document.createElement('dialog');dialog.className='shoot-tag-dialog';document.body.append(dialog);
     function draw(){const {colors,names,counts}=project();dialog.innerHTML=`<div class="shoot-tag-manager"><div class="dialog-heading"><h2>${title}管理</h2><button type="button" data-close-manager>×</button></div><p class="hint">改名、换色、合并会同步所有关联预约和日历。已生成的合同及导出版本保留原内容。</p><div class="taxonomy-list">${names.map(name=>`<div class="taxonomy-row"><div><strong style="color:${readableColor(shootTagColor(name,colors))}">${esc(name)}</strong><small>${counts.get(name)||0} 单拍摄</small></div><div class="card-actions">${[['update','修改'],['merge','合并'],['delete','删除']].map(([action,label])=>`<button type="button" class="link-button" data-action="${action}" data-name="${esc(name)}" ${action==='merge'&&names.length<2?'disabled':''}>${label}</button>`).join('')}</div></div>`).join('')}</div></div>`;dialog.querySelector('[data-close-manager]').onclick=()=>dialog.close();dialog.querySelectorAll('[data-action]').forEach(button=>button.onclick=()=>popup(button.dataset.action,button.dataset.name,draw));}
     dialog.addEventListener('close',()=>dialog.remove(),{once:true});draw();dialog.showModal();
   }
   root.addEventListener('click',event=>{
     const button=event.target.closest('button');if(!button)return;
     if(button.hasAttribute('data-shoot-tag')){const value=button.dataset.shootTag;if(selected.has(value))selected.delete(value);else {if(multiple && selected.size>=20){toast('最多20个服务类型');return;}if(!multiple)selected.clear();selected.add(value);}changed();}
     if(button.hasAttribute('data-shoot-tag-add'))popup('create');
     if(button.hasAttribute('data-shoot-tag-manage') && manager())manage();
   });
 }
 return {fields,bind};
}
