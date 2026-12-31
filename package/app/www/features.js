import {dialogSession} from './dialog-session.js';
import { colorVariables, readableColor } from './payment-methods.js';
import { renderPackagePosters } from './poster.js';
export function feishuDocumentURL(raw) {
  try {
    const u = new URL(raw);
    return u.protocol === 'https:' && !u.username && !u.password && !u.port &&
      (u.hostname === 'feishu.cn' || u.hostname.endsWith('.feishu.cn')) &&
      /^\/(docx|docs|wiki|sheets|base|mindnotes)\/[^/]+/.test(u.pathname) ? u.href : '';
  } catch { return ''; }
}
export function bookingTimeHint(start,end,slots){
 const day=start.slice(0,10),label=slots.map(slot=>`${slot.start}–${slot.end}`).join('、');
 if(!slots.length)return {invalid:true,text:`${day || '当前日期'} 未开放拍摄预约，请选择其他日期或先设置排班。`};
 if(!start || !end)return {invalid:false,text:`${day} 开放：${label}。请填写完整起止时间。`};
 const fits=start.slice(0,10)===end.slice(0,10)&&end>start&&slots.some(slot=>start.slice(11)>=slot.start&&end.slice(11)<=slot.end);
 return {invalid:!fits,text:`${day} 开放：${label}。${fits?'所选时间在开放时段内；保存时仍会检查已有预约和休息冲突。':'所选预约必须完整落在一个开放时段内，不能超出结束时间或跨越休息间隔。'}`};
}
const sourceColors = {'小红书':'#c92a4b','抖音':'#252932','快手':'#c55b19','微信好友':'#268544','朋友圈':'#268544','美团 / 大众点评':'#a66b08'};
const tagColors = {'重点客户':'#b6424d','高客单':'#a47725','熟客':'#307d62','付费积极':'#307d62','高频约拍':'#307d62','已转介绍':'#3f739e','待维护':'#b56c27','沉默客户':'#8a647f','一次性客户':'#727e87'};
export function customerColorStyle(value, kind = 'tag', colors = {}) {
  const palette = ['#526fa3','#8463a2','#a56542','#3f827f','#8a7640','#9a5d76'];
  const hash = Array.from(value).reduce((sum,c) => (sum * 31 + c.codePointAt(0)) >>> 0, 0);
  return colorVariables((/^#[0-9a-f]{6}$/i.test(colors[kind]?.[value] || '') ? colors[kind][value] : '') || (kind === 'source' ? sourceColors[value] : tagColors[value]) || palette[hash % palette.length],'--customer-color');
}
const serviceValues = c => c.serviceTags || [];
export function customerShootProfileHTML(c = {}, esc, stylePicker = '', servicePicker = '') {
 const area=(name,label,placeholder,max=2000)=>`<label class="field full">${label}<textarea name="${name}" maxlength="${max}" placeholder="${placeholder}">${esc(c[name] || '')}</textarea></label>`;
 const styles=stylePicker || `<div class="field full"><span>视觉风格标签</span><div class="customer-tag-picker">${(c.visualStyles || []).map(value=>`<span class="customer-tag">${esc(value)}</span>`).join('')}</div></div>`;
 return `${area('shootingPreferences','拍摄偏好 / 合作习惯','例如：喜欢提前确认流程、偏好自然抓拍')}${styles}${area('shootingRestrictions','拍摄要求与禁忌','必须拍到的内容、不接受的角度或表达')}${servicePicker || `<div class="field full"><span>常用服务</span><div class="customer-tag-picker">${serviceValues(c).map(value=>`<span class="customer-tag">${esc(value)}</span>`).join('')}</div></div>`}${area('deliveryRequirements','交付要求','交付周期、格式、精修数量')}`;
}
export function avatarCropRect(width,height,zoom=1,x=0,y=0) {
  const side=Math.min(width,height)/Math.max(1,zoom);
  return {x:Math.max(0,Math.min(width-side,(width-side)/2+x)),y:Math.max(0,Math.min(height-side,(height-side)/2+y)),side};
}
async function cropCustomerAvatar(source) {
  if(source instanceof Blob && (!['image/jpeg','image/png','image/webp'].includes(source.type) || source.size>20*1024*1024)) throw Error('请选择 20 MB 内的 JPEG、PNG 或 WebP 图片');
  const active=dialogSession();
  const blob=source instanceof Blob?source:await (await fetch(source)).blob();
  if(!active())return null;
  const bitmap=await createImageBitmap(blob);
  if(!active()){bitmap.close();return null;}
  const popup=document.createElement('dialog');popup.className='avatar-crop-dialog';
  popup.innerHTML='<form><div class="dialog-heading"><h2>调整头像</h2><button type="button" data-crop-cancel aria-label="关闭裁剪">×</button></div><canvas width="512" height="512" aria-label="拖动照片调整头像位置" tabindex="0"></canvas><p class="hint">拖动照片，让人物居中；也可用方向键微调。</p><label class="field">缩放<input type="range" min="1" max="4" step="0.01" value="1" aria-label="头像缩放"></label><div class="dialog-actions"><button type="button" class="button" data-crop-cancel>取消</button><button type="submit" class="button primary">使用头像</button></div></form>';
  document.body.append(popup);
  const canvas=popup.querySelector('canvas'),slider=popup.querySelector('input'),g=canvas.getContext('2d');let x=0,y=0,zoom=1,drag=null,result=null;
  function draw(){const r=avatarCropRect(bitmap.width,bitmap.height,zoom,x,y);x=r.x-(bitmap.width-r.side)/2;y=r.y-(bitmap.height-r.side)/2;g.fillStyle='#fff';g.fillRect(0,0,512,512);g.drawImage(bitmap,r.x,r.y,r.side,r.side,0,0,512,512);}
  canvas.addEventListener('pointerdown',event=>{canvas.setPointerCapture(event.pointerId);drag={x:event.clientX,y:event.clientY};});
  canvas.addEventListener('pointermove',event=>{if(!drag)return;const scale=Math.min(bitmap.width,bitmap.height)/zoom/canvas.getBoundingClientRect().width;x-=(event.clientX-drag.x)*scale;y-=(event.clientY-drag.y)*scale;drag={x:event.clientX,y:event.clientY};draw();});
  for(const name of ['pointerup','pointercancel','lostpointercapture'])canvas.addEventListener(name,()=>{drag=null;});
  canvas.addEventListener('keydown',event=>{const delta={ArrowLeft:[1,0],ArrowRight:[-1,0],ArrowUp:[0,1],ArrowDown:[0,-1]}[event.key];if(!delta)return;event.preventDefault();const step=Math.min(bitmap.width,bitmap.height)/zoom/40;x+=delta[0]*step;y+=delta[1]*step;draw();});
  slider.oninput=()=>{zoom=Number(slider.value);draw();};
  popup.querySelectorAll('[data-crop-cancel]').forEach(button=>button.onclick=()=>popup.close());
  popup.querySelector('form').onsubmit=event=>{event.preventDefault();result=canvas.toDataURL('image/jpeg',.9);popup.close();};
  try {return await new Promise(resolve=>{popup.addEventListener('close',()=>resolve(active()?result:null),{once:true});popup.showModal();draw();canvas.focus();});}
  finally{bitmap.close();popup.remove();}
}
export function createFeatures(ctx) {
  const { getState, api, openEditor, field, input, select, textarea, esc, toast, reload, manager, admin, editor } = ctx;
  const $ = s => document.querySelector(s), base = '/app/lumotionflow';
  const money = cents => (cents / 100).toFixed(2);
  const imageURL = (c, ref) => `${base}/api/customer-images/${c.id}/${ref.id}`;
  const coverURL = p => `${base}/api/package-images/${p.id}`;
  const ranges = slots => slots?.length ? slots.map(s => `${s.start}–${s.end}`).join('、') : '休息';
  const days = [1, 2, 3, 4, 5, 6, 0];
  const names = ['日', '一', '二', '三', '四', '五', '六'];
  let editingPrice;
  const defaults = () => ({ mode: 'weekly', weekly: Object.fromEntries(days.map(d => [d, [{ start: '09:00', end: '18:00' }]])), overrides: [] });
  function slotsFor(a, day) { return a?.overrides?.find(o => o.date === day)?.slots ?? (a?.mode === 'dates' ? [] : a?.weekly?.[new Date(day + 'T00:00:00Z').getUTCDay()] ?? []); }
  let customerQuery = '';
  let customerFilter = '';
  let customerOffset = 0, customerSearchTimer;
  const customerPageSize = 50;
  const customerTags = ['重点客户', '熟客', '高客单', '付费积极', '一次性客户', '待维护', '已转介绍', '沉默客户', '高频约拍'];
  const customerSources = ['小红书', '抖音', '快手', '微信好友', '朋友圈', '朋友介绍', '老客复购', '线下到店', '美团 / 大众点评', '其他'];
  const customerServices = ['摄影','摄像','快剪','精修','婚礼跟拍','婚礼摄像','活动跟拍','短视频'];
  const customerStyles = ['自然','明亮','纪实','清新','复古','电影感','情绪','极简'];
  const knownTerms = kind => [...new Set([
    ...Object.keys(getState().settings?.customerTaxonomy?.[kind] || Object.fromEntries((kind==='source'?customerSources:kind==='style'?customerStyles:kind==='service'?customerServices:customerTags).map(v=>[v,'']))),
    ...getState().customers.flatMap(c=>kind==='source'?(c.source?[c.source]:[]):(kind==='style'?c.visualStyles:kind==='service'?serviceValues(c):c.tags) || [])
  ])];
  const labelStyle = (value, kind = 'tag', colors = {}) => {
    colors ||= {};
    const catalogColor = getState().settings?.customerTaxonomy?.[kind]?.[value];
    return customerColorStyle(value,kind,catalogColor ? {[kind]:{[value]:catalogColor}} : colors);
  };
  function manageCustomerTerms(kind, onChange = () => {}) {
    if (!manager()) return;
    const label = kind==='source'?'来源':kind==='style'?'风格标签':kind==='service'?'常用服务':'客户标签', popup=document.createElement('dialog');
    const active=dialogSession(popup);
    popup.className='customer-terms-dialog'; document.body.append(popup);
    let editing=null;
    const count=name=>getState().customers.filter(c=>kind==='source'?c.source===name:(kind==='style'?c.visualStyles:kind==='service'?serviceValues(c):c.tags)?.includes(name)).length;
    function paint(){
      const terms=knownTerms(kind);
      popup.innerHTML=`<div class="customer-terms-body"><div class="dialog-heading"><h2>${label}管理</h2><button type="button" data-terms-close aria-label="关闭管理">×</button></div><p class="hint">修改会同步关联客户；删除仅移除${label}，保留客户资料。</p>${editing ? `<form data-terms-form><p>${esc(editing.name)} · 关联 ${count(editing.name)} 位客户</p>${editing.action==='delete'?'<p>确认移除此选项及客户上的对应标记？</p>':editing.action==='merge'?`<label class="field">合并到<select name="target" required>${terms.filter(t=>t!==editing.name).map(t=>`<option value="${esc(t)}">${esc(t)}</option>`).join('')}</select></label>`:`<label class="field">名称<input name="target" value="${esc(editing.name)}" required maxlength="${kind==='source'?60:kind==='service'?1000:40}"></label><label class="field">颜色<input name="color" type="color" value="${labelStyle(editing.name,kind).split(';')[0].split(':')[1]}"></label>`}<p data-terms-error class="hint"></p><div class="dialog-actions"><button type="button" class="button" data-terms-back>取消</button><button type="submit" class="button primary">${editing.action==='delete'?'确认删除':'保存'}</button></div></form>` : `<div class="taxonomy-list">${terms.map(name=>`<div class="taxonomy-row"><div><strong>${esc(name)}</strong><small>${count(name)} 位客户</small></div><div class="card-actions"><button type="button" class="link-button" data-term-action="update" data-term-name="${esc(name)}">修改</button><button type="button" class="link-button" data-term-action="merge" data-term-name="${esc(name)}" ${terms.length<2?'disabled':''}>合并</button><button type="button" class="link-button danger" data-term-action="delete" data-term-name="${esc(name)}">删除</button></div></div>`).join('')}</div>`}</div>`;
      popup.querySelector('[data-terms-close]').onclick=()=>popup.close();
      popup.querySelector('[data-terms-back]')?.addEventListener('click',()=>{editing=null;paint();});
      popup.querySelectorAll('[data-term-action]').forEach(button=>button.onclick=()=>{editing={name:button.dataset.termName,action:button.dataset.termAction};paint();});
      popup.querySelector('form')?.addEventListener('submit',async event=>{
        event.preventDefault();if(!active())return; const data=new FormData(event.target), change={kind,...editing,target:data.get('target') || '',color:data.get('color') || ''};
        const save=event.target.querySelector('[type=submit]'); save.disabled=true;
        try { await api('customer-taxonomy','POST',change);if(!active())return; await reload();if(!active())return; onChange(change); editing=null; paint(); }
        catch(error){if(!active())return;popup.querySelector('[data-terms-error]').textContent=error.message;save.disabled=false;}
      });
    }
    popup.addEventListener('close',()=>popup.remove(),{once:true}); paint();popup.showModal();
  }
  const matchingCustomers = () => getState().customers.filter(c => (!customerFilter || (customerFilter === 'untagged' ? !c.tags?.length : c.tags?.includes(customerFilter))) && (!customerQuery || [c.name, c.wechat, c.phone, c.source, ...(c.tags || []), ...(c.visualStyles || []), c.shootingPreferences, c.shootingRestrictions, ...(c.serviceTags || []), c.deliveryRequirements].join(' ').toLowerCase().includes(customerQuery.toLowerCase().trim())));
  function customerRows(rows) {
    customerOffset=Math.min(customerOffset,Math.max(0,Math.floor((rows.length-1)/customerPageSize)*customerPageSize));
    return rows.slice(customerOffset,customerOffset+customerPageSize).map(c => `<tr><td class="customer-mobile-cell" colspan="7"><button type="button" class="customer-compact-card" data-customer="${esc(c.id)}" aria-label="查看或编辑客户 ${esc(c.name)}"><span class="customer-compact-avatar">${c.avatar ? `<img class="portrait" loading="lazy" width="56" height="56" src="${imageURL(c,c.avatar)}" alt="">` : `<span class="avatar">${esc(c.name.slice(0,1))}</span>`}</span><span class="customer-compact-content"><span class="customer-compact-heading"><strong>${esc(c.name)}</strong>${c.source?`<span style="${labelStyle(c.source,'source',c.labelColors)}" class="customer-source-badge customer-colored">来源：${esc(c.source)}</span>`:''}</span><span class="customer-compact-contact">${[c.phone,c.wechat?'微信 '+c.wechat:''].filter(Boolean).map(esc).join(' · ')}</span>${c.notes?`<span class="customer-compact-note">${esc(c.notes.slice(0,80))}</span>`:''}${c.referenceImages?.length?`<span class="customer-compact-note">${c.referenceImages.length} 张备注图</span>`:''}</span>${c.tags?.length?`<span class="customer-tags">${c.tags.map(tag=>`<span style="${labelStyle(tag,'tag',c.labelColors)}" class="customer-colored customer-tag${tag==='重点客户'?' priority':''}">${esc(tag)}</span>`).join('')}</span>`:''}<span class="customer-compact-arrow" aria-hidden="true">›</span></button></td><td><div class="customer-name">${c.avatar ? `<img class="portrait" loading="lazy" width="46" height="46" src="${imageURL(c, c.avatar)}" alt="客户头像">` : '<span class="avatar" aria-hidden="true">♧</span>'}<strong>${esc(c.name)}</strong></div></td><td data-label="微信">${esc(c.wechat || '—')}</td><td data-label="手机号">${esc(c.phone || '—')}</td><td data-label="来源">${esc(c.source || '未填写')}</td><td data-label="客户标签"><div class="customer-tags">${(c.tags || []).map(tag => `<span style="${labelStyle(tag,'tag',c.labelColors)}" class="customer-colored customer-tag${tag === '重点客户' ? ' priority' : ''}">${esc(tag)}</span>`).join('') || '<span class="muted">未添加</span>'}</div></td><td data-label="备注">${esc((c.notes || '').slice(0, 80)) || '—'}${c.referenceImages?.length ? `<small>${c.referenceImages.length} 张备注图</small>` : ''}</td><td><button class="link-button" data-customer="${esc(c.id)}">查看 / 编辑</button></td></tr>`).join('') || '<tr><td colspan="7"><div class="empty compact"><h3>暂无匹配客户</h3><p>可搜索姓名、来源或标签，也可添加新客户。</p></div></td></tr>';
  }
  function customerPagination(total){
    const pages=Math.ceil(total/customerPageSize),page=Math.floor(customerOffset/customerPageSize)+1;
    if(pages<2)return `<nav class="customer-pagination" aria-label="客户分页"><p class="hint" aria-live="polite">${total?`共 ${total} 位客户`:'暂无匹配客户'}</p></nav>`;
    return `<nav class="customer-pagination" aria-label="客户分页"><p class="hint" aria-live="polite">显示第 ${customerOffset+1}–${Math.min(customerOffset+customerPageSize,total)} 位 · 共 ${total} 位客户</p><div class="customer-pagination-controls"><button type="button" class="button small" data-customer-page="previous" ${customerOffset===0?'disabled':''}>上一页</button><span class="customer-page-state" aria-live="polite">第 ${page} / ${pages} 页</span><button type="button" class="button small" data-customer-page="next" ${customerOffset+customerPageSize>=total?'disabled':''}>下一页</button></div></nav>`;
  }
  function customersHTML() {
    const matching=matchingCustomers();
    const filters = [['', '全部'], ...knownTerms('tag').map(tag=>[tag,esc(tag)]), ['untagged', '未添加标签']];
    return `<section class="panel"><div class="toolbar"><h3>客户档案</h3><span class="count-label" id="customer-count">${matching.length} / ${getState().customers.length} 位客户</span><input class="customer-search" id="customer-search" type="search" aria-label="搜索客户" placeholder="搜索姓名、来源、标签、微信或手机号…" value="${esc(customerQuery)}"></div><div class="customer-filter" aria-label="客户标签筛选">${filters.map(([value, label]) => `<button type="button" class="tag-choice${value&&value!=='untagged'?' customer-filter-colored':''}${customerFilter === value ? ' active' : ''}" ${value&&value!=='untagged'?`style="${labelStyle(value,'tag',getState().customers.find(c=>c.labelColors?.tag?.[value])?.labelColors)}"`:''} data-customer-filter="${esc(value)}" aria-pressed="${customerFilter === value}">${label}</button>`).join('')}</div><div class="table-wrap"><table class="customer-table"><thead><tr><th>客户</th><th>微信</th><th>手机号</th><th>来源</th><th>标签</th><th>备注</th><th>操作</th></tr></thead><tbody id="customer-rows">${customerRows(matching)}</tbody></table></div><div id="customer-pagination">${customerPagination(matching.length)}</div></section>`;
  }
  function refreshCustomerRows() {
    if(!$('#customer-rows'))return;
    const matching=matchingCustomers();
    $('#customer-rows').innerHTML = customerRows(matching);
    $('#customer-count').textContent = `${matching.length} / ${getState().customers.length} 位客户`;
    $('#customer-pagination').innerHTML = customerPagination(matching.length);
  }
  document.addEventListener('input', event => {
    if (event.target.id !== 'customer-search') return;
    customerQuery = event.target.value;customerOffset=0;
    clearTimeout(customerSearchTimer);
    const target=event.target;
    customerSearchTimer=setTimeout(()=>{if($('#customer-search')===target)refreshCustomerRows();},120);
  });
  document.addEventListener('click', event => {
    const page=event.target.closest('[data-customer-page]');
    if(page && $('#customer-rows')){
      clearTimeout(customerSearchTimer);
      customerOffset=Math.max(0,customerOffset+(page.dataset.customerPage==='next'?customerPageSize:-customerPageSize));
      refreshCustomerRows();return;
    }
    const button = event.target.closest('[data-customer-filter]');
    if (!button || !$('#customer-rows')) return;
    clearTimeout(customerSearchTimer);customerOffset=0;
    customerFilter = button.dataset.customerFilter;
    document.querySelectorAll('[data-customer-filter]').forEach(item => { const active = item.dataset.customerFilter === customerFilter; item.classList.toggle('active', active); item.setAttribute('aria-pressed', String(active)); });
    refreshCustomerRows();
  });
  async function compress(file, maxSide) {
    if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || file.size > 20 * 1024 * 1024) throw new Error('请选择 20 MB 内的 JPEG、PNG 或 WebP 图片');
    const bitmap = await createImageBitmap(file);
    try {
      const scale = Math.min(1, maxSide / Math.max(bitmap.width, bitmap.height));
      const canvas = document.createElement('canvas'); canvas.width = Math.max(1, Math.round(bitmap.width * scale)); canvas.height = Math.max(1, Math.round(bitmap.height * scale));
      const g = canvas.getContext('2d'); g.fillStyle = '#fff'; g.fillRect(0, 0, canvas.width, canvas.height); g.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      const result = canvas.toDataURL('image/jpeg', .82);
      if (result.length > 2796200) throw new Error('压缩后图片仍超过 2 MB，请选择较小图片');
      return result;
    } finally { bitmap.close(); }
  }
  // Upload controls keep their draft in memory until the entire editor is saved.
  function imageControls({ avatar = null, refs = [], customer, cover = false, pkg, booking } = {}) {
    let current = avatar, pictures = structuredClone(refs), pending = 0, failure = '';
    const holder = $('#image-controls'), imageLabel = booking ? '参考图' : '备注图片';
    const src = ref => typeof ref === 'string' ? ref : ref?.dataUrl ?? (ref ? (booking ? `${base}/api/booking-images/${booking.id}/${ref.id}` : cover ? coverURL(pkg) : imageURL(customer, ref)) : '');
    function paint() {
      holder.innerHTML = `<div class="attachment-editor">${booking ? '' : `<div>${current ? `<img class="${cover ? 'package-cover' : 'portrait large'}" src="${esc(src(current))}" alt="${cover ? '套餐封面' : '客户头像'}">${!cover?'<button type="button" class="button small" data-avatar-adjust>调整头像</button>':''}` : ''}<label class="button small">${cover ? '选择封面' : '选择头像'}<input type="file" data-image="avatar" accept="image/jpeg,image/png,image/webp" hidden></label> <button type="button" class="button small" data-image-remove="avatar">移除</button></div>`}${cover ? '' : `<div class="reference-grid">${pictures.map((p, i) => `<div><img src="${esc(src(p))}" alt="${imageLabel} ${i + 1}"><input data-caption="${i}" maxlength="200" value="${esc(p.caption)}" placeholder="${booking ? '参考图说明' : '图片备注'}" aria-label="${imageLabel} ${i + 1} 说明"><button type="button" class="link-button" data-image-remove="${i}">移除图片</button></div>`).join('')}</div><label class="button small">＋ 添加${imageLabel}（最多 6 张）<input type="file" data-image="note" accept="image/jpeg,image/png,image/webp" multiple hidden></label>`}<p class="hint">${pending ? '正在处理图片，请稍候…' : esc(failure || 'JPEG / PNG / WebP，单张原图不超过 20 MB，压缩后保存。')}</p></div>`;
    }
    paint();
    holder.addEventListener('click', async event => {
      if(!event.target.closest('[data-avatar-adjust]') || pending || !current)return;
      pending++;failure='';
      try { const result=await cropCustomerAvatar(src(current));if(result){current=result;holder.dispatchEvent(new Event('draft-change',{bubbles:true}));} }
      catch(error){failure=error.message;}
      finally{pending--;paint();}
    });
    holder.addEventListener('input', e => { if (e.target.dataset.caption !== undefined) pictures[+e.target.dataset.caption].caption = e.target.value; });
    holder.addEventListener('click', e => { const b = e.target.closest('[data-image-remove]'); if (!b || pending) return; if (b.dataset.imageRemove === 'avatar') { if (!current) return; current = null; } else pictures.splice(+b.dataset.imageRemove, 1); holder.dispatchEvent(new Event('draft-change', { bubbles: true })); failure = ''; paint(); });
    holder.addEventListener('change', async e => {
      const kind = e.target.dataset.image; if (!kind || pending) return;
      const files = [...e.target.files]; if (kind === 'note' && files.length + pictures.length > 6) { failure = `最多添加 6 张${imageLabel}`; paint(); return; }
      if (files.length) holder.dispatchEvent(new Event('draft-change', { bubbles: true }));
      pending++; failure = ''; paint();
      try { for (const f of files) { const dataUrl = kind === 'avatar' && !cover ? await cropCustomerAvatar(f) : await compress(f, kind === 'avatar' ? 1600 : 1400); if (kind === 'avatar') { if(dataUrl)current = dataUrl; } else pictures.push({ dataUrl, caption: '' }); } }
      catch (e) { failure = e.message; }
      finally { pending--; paint(); }
    });
    return () => { if (pending) throw new Error('图片正在处理中，请稍候保存'); if (failure) throw new Error(failure); return { avatar: current, referenceImages: pictures }; };
  }
  function customerEditor(c) {
    let getImages;
    const labelColors=structuredClone(c?.labelColors || {});
    for(const kind of ['source','tag','style','service'])labelColors[kind] ||= {};
    const picks={source:new Set(c?.source?[c.source]:[]),tag:new Set(c?.tags || []),style:new Set(c?.visualStyles || []),service:new Set(c?serviceValues(c):[])};
    const config={source:{label:'客户来源',short:'来源',field:'source',limit:60},tag:{label:'客户标签',short:'标签',field:'tags',limit:40},service:{label:'常用服务',short:'服务',field:'serviceTags',limit:40},style:{label:'视觉风格标签',short:'风格标签',field:'visualStyles',limit:40}};
    const shell=kind=>`<div class="field ${kind==='source'?'':'full'}" data-customer-picker="${kind}"></div>`;
    openEditor(c?'客户档案':'添加客户',`<div class="form-grid">${field('客户姓名 *',input('name',c?.name,'text','required maxlength="80"'))}${shell('source')}${field('微信',input('wechat',c?.wechat,'text','maxlength="80"'))}${field('手机号',input('phone',c?.phone,'text','maxlength="80"'),false,'微信、手机号至少填写一项。')}${shell('tag')}${customerShootProfileHTML(c,esc,shell('style'),shell('service'))}${field('客户备注',textarea('notes',c?.notes,4000),true)}<div class="field full"><span>头像与备注图片</span><div id="image-controls"></div></div></div>`,async data=>{
      if(!data.get('phone').trim() && !data.get('wechat').trim())throw Error('微信或手机号至少填写一项');
      await api('customers'+(c?'/'+c.id:''),c?'PATCH':'POST',{...Object.fromEntries(data),source:[...picks.source][0] || '',tags:[...picks.tag],visualStyles:[...picks.style],serviceTags:[...picks.service],labelColors,...getImages()});
    },c?`<button type="button" class="button danger small" data-delete-group="customers" data-delete-id="${esc(c.id)}">删除客户</button>`:'');
    const roots=Object.fromEntries(Object.keys(config).map(kind=>[kind,$(`[data-customer-picker="${kind}"]`)]));
    function paintPicker(kind){
      const cfg=config[kind],values=[...new Set([...knownTerms(kind),...picks[kind]])];
      roots[kind].innerHTML=`<span class="customer-field-heading">${cfg.label}${manager()?`<button type="button" class="link-button" data-manage-customer-terms="${kind}">管理</button>`:''}</span><div class="customer-tag-picker customer-colored-picker" id="customer-${kind}-picker" role="group" aria-label="${cfg.label}">${values.map(value=>`<button type="button" class="tag-choice ${picks[kind].has(value)?'active':''}" style="${labelStyle(value,kind,labelColors)}" data-term-pick="${esc(value)}" aria-pressed="${picks[kind].has(value)}">${esc(value)}</button>`).join('')}</div><div><button type="button" class="button small" data-term-add>＋ 添加${cfg.short}</button></div>${kind==='source'?'<small class="hint">单选来源，再次点击可取消。</small>':`<small class="hint">${kind==='style'?'可多选，与客户关系标签分开记录。':kind==='service'?'可多选，记录客户常用的合作服务。':'按客户关系与维护优先级分类。'}最多 20 个。</small>`}${[...picks[kind]].map(value=>`<input type="hidden" name="${cfg.field}" value="${esc(value)}">`).join('')}${kind==='source' && !picks.source.size?'<input type="hidden" name="source" value="">':''}`;
    }
    function changed(kind){paintPicker(kind);roots[kind].dispatchEvent(new Event('draft-change',{bubbles:true}));}
    function addLabel(kind){
      const cfg=config[kind],popup=document.createElement('dialog');popup.className='customer-label-dialog';
      popup.innerHTML=`<form><div class="dialog-heading"><h2>添加${cfg.short}</h2><button type="button" data-label-cancel aria-label="关闭">×</button></div><label class="field">名称<input name="labelName" required maxlength="${cfg.limit}" placeholder="输入${cfg.short}名称"></label><label class="field">颜色<input name="labelColor" type="color" value="#527d71"></label><p class="hint" data-label-error></p><div class="dialog-actions"><button type="button" class="button" data-label-cancel>取消</button><button type="submit" class="button primary">添加</button></div></form>`;
      document.body.append(popup);popup.addEventListener('close',()=>popup.remove(),{once:true});
      popup.querySelectorAll('[data-label-cancel]').forEach(button=>button.onclick=()=>popup.close());
      popup.querySelector('form').onsubmit=event=>{
        event.preventDefault();const name=popup.querySelector('[name=labelName]').value.trim();if(!name)return;
        if(kind!=='source' && !picks[kind].has(name) && picks[kind].size>=20){popup.querySelector('[data-label-error]').textContent='最多选择 20 个';return;}
        labelColors[kind][name]=popup.querySelector('[name=labelColor]').value;
        if(kind==='source')picks.source.clear();picks[kind].add(name);changed(kind);popup.close();
      };
      popup.showModal();popup.querySelector('[name=labelName]').focus();
    }
    for(const kind of Object.keys(config)){
      paintPicker(kind);
      roots[kind].addEventListener('click',event=>{
        const button=event.target.closest('button');if(!button)return;
        if(button.hasAttribute('data-term-pick')){
          const value=button.dataset.termPick;
          if(picks[kind].has(value))picks[kind].delete(value);
          else {if(kind==='source')picks.source.clear();else if(picks[kind].size>=20){toast('最多选择 20 个');return;}picks[kind].add(value);}
          changed(kind);
        }
        if(button.hasAttribute('data-term-add'))addLabel(kind);
        if(button.hasAttribute('data-manage-customer-terms'))manageCustomerTerms(kind,change=>{
          const next=change.action==='delete'?'':change.target;
          delete labelColors[kind][change.name];
          if(picks[kind].has(change.name)){picks[kind].delete(change.name);if(next)picks[kind].add(next);}
          changed(kind);
        });
      });
    }
    getImages=imageControls({avatar:c?.avatar,refs:c?.referenceImages,customer:c});
  }
  const slotFields = (slots, disabled = false) => slots.map(s => `<div class="time-range"><input aria-label="可约开始" type="time" step="60" data-time-start value="${esc(s.start)}" required ${disabled ? 'disabled' : ''}><span>至</span><input aria-label="可约结束" type="text" placeholder="24:00" pattern="([01][0-9]|2[0-3]):[0-5][0-9]|24:00" maxlength="5" data-time-end value="${esc(s.end)}" required ${disabled ? 'disabled' : ''}><button type="button" class="link-button" data-remove-range>移除</button></div>`).join('');
  const weeklyRow = (d, slots) => `<div class="hours-row" data-weekday="${d}"><label class="day-toggle"><input type="checkbox" data-open-day ${slots.length ? 'checked' : ''}>周${names[d]}</label><div data-ranges>${slotFields(slots, !slots.length)}</div><button type="button" class="button small" data-add-range>＋ 时段</button><small data-day-label>${slots.length ? '按以上时段接单' : '休息'}</small></div>`;
  function dateRow(date = '', slots = [{ start: '09:00', end: '18:00' }]) {
    return `<div class="hours-row" data-override><input aria-label="排班日期" type="date" data-override-date value="${esc(date)}" required><button type="button" class="link-button" data-remove-date>移除此日</button><div data-ranges>${slotFields(slots)}</div><button type="button" class="button small" data-add-range>＋ 时段</button><small>移除全部时段表示当日休息</small></div>`;
  }
  function hoursFields(a = defaults()) {
    const datesOnly = a.mode === 'dates';
    return `<div class="field full schedule-editor"><label for="availability-mode">排班方式</label>${select('availabilityMode', a.mode ?? 'weekly', [['weekly', '固定排班 · 每周重复'], ['dates', '自由排班 · 只开放指定日期']], 'id="availability-mode"')}<p class="banner info" id="schedule-mode-help">${datesOnly ? '适合不定期接单：只开放下方列出的具体日期，未添加的日期均不可约；原固定排班暂不生效。' : '适合全职或固定兼职：勾选每周接单的星期并设置时段，再在下方按日期临时加班、调时或休息。'}</p><fieldset id="weekly-schedule" ${datesOnly ? 'hidden disabled' : ''}><legend>每周固定时间</legend><div class="schedule-presets"><button type="button" class="button small" data-week-preset="weekdays">周一至周五</button><button type="button" class="button small" data-week-preset="weekend">仅周末</button><button type="button" class="button small" data-week-preset="daily">每天</button><button type="button" class="button small" data-week-preset="closed">全部休息</button><span class="hint">快捷选项设为 09:00–18:00，可继续调整。</span></div><div id="weekly-rows">${days.map(d => weeklyRow(d, a.weekly[d] ?? [])).join('')}</div></fieldset><h4 id="date-schedule-title">${datesOnly ? '指定接单日期' : '临时日期安排（优先于每周固定时间）'}</h4><div id="date-overrides">${a.overrides.map(o => dateRow(o.date, o.slots)).join('')}</div><button type="button" class="button small" data-add-date>＋ 添加日期排班</button><span class="hint">可为同一天设置多段时间，例如 09:30–11:30、14:00–17:15。没有排班的日期不能新建拍摄预约；已有预约不会因排班变化自动取消。</span></div>`;
  }
  function getHours() {
    const read = row => [...row.querySelectorAll('.time-range')].map(r => ({ start: r.querySelector('[data-time-start]').value, end: r.querySelector('[data-time-end]').value }));
    return { mode: $('#availability-mode').value, weekly: Object.fromEntries([...document.querySelectorAll('[data-weekday]')].map(r => [r.dataset.weekday, r.querySelector('[data-open-day]').checked ? read(r) : []])), overrides: [...document.querySelectorAll('[data-override]')].map(r => ({ date: r.querySelector('[data-override-date]').value, slots: read(r) })) };
  }
  function refreshDay(row) {
    if (!row?.hasAttribute('data-weekday')) return;
    const enabled = row.querySelector('[data-open-day]').checked;
    row.querySelectorAll('[data-time-start],[data-time-end]').forEach(i => { i.disabled = !enabled; });
    row.querySelector('[data-day-label]').textContent = enabled && row.querySelector('.time-range') ? '按以上时段接单' : '休息';
  }
  document.addEventListener('change', event => {
    const el = event.target;
    if (el.id === 'availability-mode') {
      const datesOnly = el.value === 'dates';
      $('#weekly-schedule').hidden = datesOnly; $('#weekly-schedule').disabled = datesOnly;
      $('#schedule-mode-help').textContent = datesOnly ? '适合不定期接单：只开放下方列出的具体日期，未添加的日期均不可约；原固定排班暂不生效。' : '适合全职或固定兼职：勾选每周接单的星期并设置时段，再在下方按日期临时加班、调时或休息。';
      $('#date-schedule-title').textContent = datesOnly ? '指定接单日期' : '临时日期安排（优先于每周固定时间）';
    }
    if (el.hasAttribute('data-open-day')) {
      const row = el.closest('[data-weekday]');
      if (el.checked && !row.querySelector('.time-range')) row.querySelector('[data-ranges]').innerHTML = slotFields([{ start: '09:00', end: '18:00' }]);
      refreshDay(row);
    }
  });
  function refreshBookingSchedule() {
    const hint = $('#booking-schedule-hint'); if (!hint) return;
    const form = $('#editor-form'), id = form.elements.photographerId.value, day = form.elements.start.value.slice(0, 10);
    const slots = slotsFor(getState().members.find(m => m.id === id)?.availability, day);
    const result=bookingTimeHint(form.elements.start.value,form.elements.end.value,slots);
    hint.textContent=result.text;hint.classList.toggle('error',result.invalid);hint.classList.toggle('info',!result.invalid);
  }
  document.addEventListener('change', event => { if (['photographerId', 'start','end'].includes(event.target.name)) refreshBookingSchedule(); });
  function pricingFields(b) {
    const p = b.pricing ?? {mode:'none'}; editingPrice = p;
    const mode = p.packageId ? 'package' : p.mode;
    return `<div class="field full"><label for="price-choice">计费方式</label>${select('priceChoice', mode, [['none','暂不计费'],['package','套餐'],['per_photo','单张'],['custom','自定义费用'],['mutual','互勉']], 'id="price-choice"')}</div>
    <div class="field full" data-price-section="package"><label>套餐选项</label>${select('packageId',p.packageId || '',[['','请选择套餐'],...(p.packageId ? [[p.packageId,p.packageName+'（原报价）']] : []),...getState().packages.filter(x=>x.published && x.id!==p.packageId).map(x=>[x.id,x.name])])}</div>
    <div class="field" data-price-section="per_photo">${field('单张价格（元）',input('manualPrice',money(p.mode==='per_photo' && !p.packageId ? p.unitPriceCents : 2000),'number','min="0" max="1000000" step="0.01"'))}</div>
    <div class="field" data-price-section="quantity">${field('计费张数',input('quantity',p.quantity || 1,'number','min="1" max="100000" step="1"'))}</div>
    <div class="field" data-price-section="package">${field('加片张数',input('extraPhotos',p.extraPhotos || 0,'number','min="0" max="100000" step="1"'))}</div>
    <div class="field" data-price-section="package">${field('本单加片单价（元）',input('extraPrice',money(p.extraPhotoPriceCents ?? 2000),'number','min="0" max="1000000" step="0.01"'))}</div>
    <div class="field full" data-price-section="custom">${field('费用金额（元）',input('customAmount',money(p.mode==='custom' ? p.totalCents : 0),'number','min="0" max="1000000" step="0.01"'))}</div>
    <div class="field full"><span>本次费用</span><strong id="price-preview"></strong><small>原套餐报价保留；本单加片单价可单独调整。</small></div>`;
  }
  function updatePricePreview(event) {
    const current=getState(),form=$('#editor-form');
    if (!current || !form || !$('#editor')?.open || !$('#price-preview') || (event && !form.contains(event.target))) return;
    if (event?.target.name === 'packageId') {
      const p = current.packages.find(p=>p.id===event.target.value);
      if (p) { $('#editor-form').elements.extraPrice.value=money(p.extraPhotoPriceCents); }
    }
    const data=new FormData(form), mode=data.get('priceChoice');
    const packageId=data.get('packageId'), selected=current.packages.find(p=>p.id===packageId);
    const perPackage=mode==='package' && (editingPrice?.packageId===packageId ? editingPrice.mode : selected?.billing)==='per_photo';
    document.querySelectorAll('[data-price-section]').forEach(el=>{ const section=el.dataset.priceSection; el.hidden=section==='quantity' ? !(mode==='per_photo'||perPackage) : section!==mode || (perPackage && !!el.querySelector('[name=extraPhotos],[name=extraPrice]')); });
    const p=readPricing(data,editingPrice); let total=p.totalCents;
    if (p.mode==='package' && total==null) {
      const pkg=current.packages.find(x=>x.id===p.packageId);
      const original=editingPrice?.packageId===p.packageId ? editingPrice : null;
      if (!pkg && !original) { $('#price-preview').textContent='请选择套餐'; return; }
      total=(original?.unitPriceCents ?? pkg.priceCents)+p.extraPhotos*p.extraPhotoPriceCents;
      if ((original?.mode ?? pkg?.billing)==='per_photo') total=(original?.unitPriceCents ?? pkg.priceCents)*p.quantity;
    }
    if (p.mode==='per_photo') total=p.unitPriceCents*p.quantity;
    if (p.mode==='custom') total=p.unitPriceCents;
    $('#price-preview').textContent=p.mode==='none' ? '暂不计费' : p.mode==='mutual' ? '互勉 · 无费用' : Number.isSafeInteger(total) && total>=0 ? `¥${money(total)}` : '请填写有效金额';
  }
  document.addEventListener('input',updatePricePreview);
  document.addEventListener('change',updatePricePreview);
  function readPricing(data, previous) {
    const mode=data.get('priceChoice');
    if (mode==='none' || mode==='mutual') return {mode};
    if (mode==='custom') return {mode,unitPriceCents:Math.round(Number(data.get('customAmount'))*100)};
    const quantity=Number(data.get('quantity')), extraPhotos=Number(data.get('extraPhotos'));
    if (mode==='per_photo') return {mode,quantity,unitPriceCents:Math.round(Number(data.get('manualPrice'))*100)};
    const packageId=data.get('packageId'), extraPhotoPriceCents=Math.round(Number(data.get('extraPrice'))*100);
    if (previous?.packageId===packageId && quantity===previous.quantity && extraPhotos===previous.extraPhotos && extraPhotoPriceCents===previous.extraPhotoPriceCents) return previous;
    return {mode:'package',packageId,quantity,extraPhotos,extraPhotoPriceCents};
  }
  function packagesHTML() {
    const s = getState();
    return `<div class="package-page-intro"><div><span class="package-eyebrow">PRICING COLLECTION</span><p>把每一次拍摄，变成值得珍藏的体验。</p></div><button class="button" data-feature="export-all">↓ 导出全部上架套餐</button></div><div class="package-showcase">${s.packages.map((p,i) => `<article class="package-offer"><div class="package-offer-top"><span>拍摄套餐 · ${String(i+1).padStart(2,'0')}</span><span class="pill">${p.published?'已上架':'草稿'}</span></div>${p.cover?`<img class="package-offer-cover" src="${coverURL(p)}" alt="${esc(p.name)}" loading="lazy">`:''}<div class="package-offer-body"><h3>${esc(p.name)}</h3><div class="package-offer-price"><span>¥</span><strong>${money(p.priceCents)}</strong><small>/ ${p.billing==='per_photo'?'张':'套'}</small></div><div class="package-offer-metrics"><div><strong>${p.durationMinutes}<small> 分钟</small></strong><span>拍摄时长</span></div>${p.billing==='package'?`<div><strong>${p.includedPhotos}<small> 张</small></strong><span>精修照片</span></div>`:''}${p.originalPhotos!=null?`<div><strong>${p.originalPhotos}<small> 张</small></strong><span>交付底片</span></div>`:''}</div>${p.description?`<p class="preserve package-offer-description">${esc(p.description)}</p>`:''}<p class="package-offer-extra">${p.billing==='package'?`加修 ¥${money(p.extraPhotoPriceCents)} / 张`:'按实际计费张数结算'}</p>${p.serviceNotes?`<p class="preserve">${esc(p.serviceNotes)}</p>`:''}${p.notices?`<details class="package-notices"><summary>注意事项</summary><p class="preserve">${esc(p.notices)}</p></details>`:''}</div><footer class="package-offer-actions"><button class="button primary" data-export-package="${esc(p.id)}">预览成图 / 保存图片</button>${manager()?`<button class="button" data-package="${esc(p.id)}">编辑套餐</button>`:''}${feishuDocumentURL(p.feishuUrl)?`<button class="link-button" data-copy-feishu="${esc(p.id)}">复制飞书链接</button><a class="link-button" href="${esc(feishuDocumentURL(p.feishuUrl))}" target="_blank" rel="noopener noreferrer">打开飞书文档 ↗</a>`:''}</footer></article>`).join('')}</div>${!s.packages.length?'<div class="empty"><h3>创建你的第一份拍摄套餐</h3><p>填写价格、时长和交付内容，即可生成客户可保存的价目图片。</p></div>':''}<p class="hint package-page-note">预览与导出使用同一份套餐资料，长说明自动续页。可直接保存 PNG 发送给客户。</p>`;
  }
  function packageEditor(p) {
    let getImages;
    openEditor(p ? '编辑拍摄套餐' : '新增拍摄套餐', `<div class="form-grid">${field('套餐名称 *', input('name', p?.name, 'text', 'required maxlength="100"'), true)}${field('计费方式', select('billing', p?.billing ?? 'package', [['package', '固定套餐 + 加片'], ['per_photo', '按单张计费']]))}${field('套餐价 / 单张价（元）', input('price', money(p?.priceCents ?? 0), 'number', 'required min="0" max="1000000" step="0.01"'))}${field('精修张数', input('includedPhotos', p?.includedPhotos ?? 0, 'number', 'min="0" max="100000" step="1"'))}${field('底片张数', input('originalPhotos', p?.originalPhotos ?? '', 'number', 'min="0" max="100000" step="1" placeholder="未填写则不展示"'), false, '按实际交付底片数量填写；0 表示不提供底片。')}${field('加片单价（元）', input('extraPrice', money(p?.extraPhotoPriceCents ?? 2000), 'number', 'min="0" max="1000000" step="0.01"'))}${field('建议拍摄时长（分钟）', input('durationMinutes', p?.durationMinutes ?? 60, 'number', 'required min="5" max="1440" step="1"'))}${field('展示状态', select('published', String(p?.published ?? false), [['false', '草稿'], ['true', '上架展示']]))}${field('套餐介绍 / 交付说明', textarea('description', p?.description, 5000), true)}${field('补充说明（加时 / 定金 / 服装等）', textarea('serviceNotes', p?.serviceNotes, 2000), true, '可逐行填写，留空则不展示。定金等规则请按你的实际约定填写。')}${field('注意事项', textarea('notices', p?.notices, 4000), true, '例如改期沟通、到场准备、选片与交付要求；逐行填写。')}${field('飞书文档链接（可选）', input('feishuUrl', p?.feishuUrl, 'url', 'maxlength="2000" placeholder="https://你的企业.feishu.cn/docx/…"'), true, '粘贴已有飞书文档的分享链接；访问权限由飞书控制。程序不会自动创建或发布文档。')}<div class="field full"><span>套餐封面</span><div id="image-controls"></div></div></div>`, async data => {
      const b = Object.fromEntries(data);
      await api('packages' + (p ? '/' + p.id : ''), p ? 'PATCH' : 'POST', { ...b, priceCents: Math.round(Number(b.price) * 100), extraPhotoPriceCents: Math.round(Number(b.extraPrice) * 100), includedPhotos: Number(b.includedPhotos), originalPhotos: b.originalPhotos === '' ? null : Number(b.originalPhotos), durationMinutes: Number(b.durationMinutes), published: b.published === 'true', cover: getImages().avatar });
    }, p ? `<button type="button" class="button small danger" data-delete-group="packages" data-delete-id="${p.id}">删除套餐</button>` : '');
    getImages = imageControls({ cover: true, avatar: p?.cover, pkg: p });
  }
  // Render a clean customer-facing poster from the same authoritative package data.
  // Canvas uses only app-owned images, so no third-party service receives the data.
  async function exportPackages(packages) {
    if (!packages.length) { toast('没有可导出的上架套餐'); return; }
    const identity=dialogSession(),owner=editor?.token(),active=()=>identity()&&(!editor||editor.token()===owner&&(!owner||editor.isCurrent(owner)));
    const urls = [];
    try {
      for (const p of packages) {
        const pages = await renderPackagePosters(p, { loadCover: async pkg => {
          if(!active())throw Error('套餐导出已取消');
          const response = await fetch(coverURL(pkg), { credentials: 'same-origin' });
          if (!response.ok) throw new Error('封面图片读取失败，请刷新后重试');
          return createImageBitmap(await response.blob());
        } });
        if(!active()){urls.forEach(u=>URL.revokeObjectURL(u.url));return;}
        const filename = p.name.replace(/[\\/:*?"<>|\x00-\x1f]/g, '').slice(0, 70) || '拍摄套餐';
        pages.forEach((blob, i) => urls.push({ url: URL.createObjectURL(blob), filename: `拍摄档期-${filename}${pages.length > 1 ? '-' + (i + 1) : ''}.png` }));
      }
    } catch (error) { urls.forEach(u => URL.revokeObjectURL(u.url)); if(active())throw error;return; }
    openEditor('套餐图片已生成', `<p>每个套餐独立排版，长说明自动续页。点击保存 PNG，或在手机上长按图片保存。共 ${urls.length} 张。</p>${urls.map(u => `<a class="button primary" href="${u.url}" download="${u.filename}">↓ 保存 ${esc(u.filename)}</a><img class="export-preview" src="${u.url}" alt="套餐报价长图">`).join('')}`, null, '', true);
    // Let the browser retain the blobs while this preview is open.
    $('#editor').addEventListener('close', () => urls.forEach(u => URL.revokeObjectURL(u.url)), { once: true });
  }
  document.addEventListener('click', async e => {
    const b = e.target.closest('button'); if (!b) return;
    try {
      if (b.hasAttribute('data-add-range')) {
        const row = b.closest('.hours-row'), holder = row.querySelector('[data-ranges]');
        if (holder.children.length >= 16) throw new Error('每天最多 16 个时段');
        holder.insertAdjacentHTML('beforeend', slotFields([{ start: '09:00', end: '12:00' }]));
        const toggle = row.querySelector('[data-open-day]'); if (toggle) toggle.checked = true; refreshDay(row);
      }
      if (b.hasAttribute('data-remove-range')) {
        const row = b.closest('.hours-row'); b.closest('.time-range').remove();
        if (row.hasAttribute('data-weekday') && !row.querySelector('.time-range')) row.querySelector('[data-open-day]').checked = false;
        refreshDay(row);
      }
      if (b.hasAttribute('data-remove-date')) b.closest('[data-override]').remove();
      if (b.hasAttribute('data-add-date')) {
        if ($('#date-overrides').children.length >= 500) throw new Error('最多设置 500 个日期');
        $('#date-overrides').insertAdjacentHTML('beforeend', dateRow());
      }
      if (b.dataset.weekPreset) {
        const selected = { weekdays: [1, 2, 3, 4, 5], weekend: [6, 0], daily: days, closed: [] }[b.dataset.weekPreset];
        $('#weekly-rows').innerHTML = days.map(d => weeklyRow(d, selected.includes(d) ? [{ start: '09:00', end: '18:00' }] : [])).join('');
      }
      if (b.dataset.package) packageEditor(getState().packages.find(p => p.id === b.dataset.package));
      if (b.dataset.exportPackage) { b.disabled = true; await exportPackages(getState().packages.filter(p => p.id === b.dataset.exportPackage)); }
      if (b.dataset.copyFeishu) {
        const link = feishuDocumentURL(getState().packages.find(p => p.id === b.dataset.copyFeishu)?.feishuUrl);
        if (!link) throw new Error('请先填写有效的飞书文档链接');
        try { await navigator.clipboard.writeText(link); toast('飞书链接已复制'); }
        catch { openEditor('复制飞书链接', field('飞书文档链接', input('feishuLink', link, 'url', 'readonly'), true, '选中并复制链接发送给客户；访问权限由飞书控制。'), null, '', true); }
      }
      if (b.dataset.feature === 'export-all') { b.disabled = true; await exportPackages(getState().packages.filter(p => p.published)); }
    } catch (err) { toast(err.message); }
    finally { b.disabled = false; }
  });
  return { imageControls, customersHTML, customerEditor, hoursFields, getHours, slotsFor, refreshBookingSchedule, pricingFields, readPricing, updatePricePreview, packagesHTML, packageEditor, exportAllPackages: () => exportPackages(getState().packages.filter(p => p.published)) };
}
