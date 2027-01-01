import {worksAs,createPersonLabels} from './people.js';
import { authorizationKey, readAuthorization, validAuthorizationResult, authorizationMessage, isHostConnectionTimeout, sharedAuthorizationURL, createAuthorizationState } from './fnos-authorization.js';
export async function waitGalleryMedia(url,{fetcher=globalThis.fetch,delay=ms=>new Promise(resolve=>setTimeout(resolve,ms)),active=()=>true,attempts=300}={}) {
 for(let attempt=0;attempt<attempts && active();attempt++){
  const response=await fetcher(url,{method:'HEAD',credentials:'same-origin',cache:'no-cache'});
  if(response.status===200 || response.status===304)return url;
  if(response.status!==202 && response.status!==503)throw Error('媒体不可用，请查看原文件或稍后重试');
  const retry=Number(response.headers.get('Retry-After') || 2);
  await delay(Number.isFinite(retry)?Math.min(10000,Math.max(1000,retry*1000)):2000);
 }
 throw Error('媒体仍在后台处理中，请稍后重试');
}

export function galleryAccessHelpHTML(message,canAuthorize,esc){
 const authorization=/授权/.test(message);
 return `<div class="banner error gallery-access-help" role="alert"><div><strong>${esc(message)}</strong>${authorization?`<p>${canAuthorize?'NAS 文件夹路径不等于访问授权。请确认该目录已授权给拍摄档期，再核对当前飞牛账号的目录权限。':'请联系飞牛管理员为拍摄档期授权此目录，并核对当前飞牛账号的目录权限。'}</p>`:''}</div><div class="card-actions">${authorization&&canAuthorize?'<button type="button" class="button small primary" data-gallery="reauthorize">授权当前目录</button><button type="button" class="button small" data-gallery="settings">更换目录</button>':''}<button type="button" class="button small" data-gallery="retry-folders">重试</button></div></div>`;
}
export function authorizedRootSelection(paths,current='',preferred=''){
 const normalized=value=>String(value).replaceAll('\\','/').replace(/\/+$/,'');
 const inside=(root,path)=>normalized(path)===normalized(root)||normalized(path).startsWith(normalized(root)+'/');
 const choices=[...new Set(paths.filter(path=>typeof path==='string'&&path.startsWith('/')&&normalized(path)!==''))];
 const candidate=preferred||current;
 if(candidate&&choices.some(root=>inside(root,candidate))&&!choices.includes(candidate))choices.push(candidate);
 return {paths:choices,selected:choices.includes(candidate)?candidate:''};
}
export function createGallery({getState,api,openEditor,field,input,select,textarea,esc,toast,reload,manager,admin,render,ownMedia,maps,folderSDK,editor:editorSession}) {
 const $=s=>document.querySelector(s), base='/app/lumotionflow';
 function preference(key,fallback){try{const value=localStorage.getItem('lumotionflow-gallery-'+key);return (key==='view'?['albums','photos']:['date-desc','name','manual']).includes(value)?value:fallback;}catch{return fallback;}}
 function remember(key,value){try{localStorage.setItem('lumotionflow-gallery-'+key,value);}catch{}}
 const mediaTags=m=>[...new Set([...(m.tags || [])])];
 let search='',category='',tag='',folderFilter='',album=null,folder='',entries=[],nextOffset=0,loading=false,error='',requestId=0;
 let collectionFolder='',galleryView=preference('view','albums'),wallLimit=120,sortMode=preference('sort','date-desc'),summaryData=new Map(),summaryQueue=[],summaryActive=0,summaryEpoch=0,summaryRenderTimer=null,presentationBusy=false;
 let folderAlbums=[],albumRoot=null,albumOffset=0,albumsLoading=false,albumsError='',albumSequence=0;
 const normalizedPath=p=>String(p || '').replaceAll('\\','/').replace(/\/+$/,'');
 const allMedia=()=>[...state().media,...(manager()?folderAlbums:[]).filter(m=>m.container || !state().media.some(saved=>{const p=normalizedPath(saved.path),q=normalizedPath(m.path);return saved.kind==='folder' && p && !(Array.isArray(saved.files)&&p===normalizedPath(state().settings.galleryRoot)) && (p===q || p.startsWith(q+'/') || q.startsWith(p+'/'));}))];
 const findAlbum=id=>allMedia().find(m=>m.id===id);
 const canEdit=m=>!m.automatic && ownMedia(m);
 const recordQuery=m=>m?.automatic?{directory:m.directory}:{media:m?.id || ''};
 const albumQuery=id=>recordQuery(findAlbum(id) || {id});
 async function loadFolderAlbums(append=false){
  const root=state().settings.galleryRoot || '',seq=++albumSequence;albumRoot=root;albumsLoading=true;albumsError='';if(!append){folderAlbums=[];albumOffset=0;}render();
  try{if(root && manager()){const data=await api(`gallery-albums?${new URLSearchParams({parent:collectionFolder,offset:String(append?albumOffset:0)})}`);if(seq!==albumSequence || root!==(state().settings.galleryRoot || ''))return;folderAlbums=append?[...folderAlbums,...data.albums]:data.albums;albumOffset=data.nextOffset;}}
  catch(e){if(seq===albumSequence)albumsError=e.message;}
  finally{if(seq===albumSequence){albumsLoading=false;render();}}
 }
 let refreshing=false;
 async function refreshFolders(){
  if(refreshing || albumsLoading || loading || presentationBusy || viewer?.open || !manager() || !state()?.settings.galleryRoot)return;
  refreshing=true;
  const root=state().settings.galleryRoot,parent=collectionFolder,seq=albumSequence,currentAlbum=album,currentFolder=folder;
  try{
   if(currentAlbum){await browse(currentFolder);return;}
   let offset=0,found=[],next=0;
   do {const data=await api(`gallery-albums?${new URLSearchParams({parent,offset:String(offset)})}`);found.push(...data.albums);next=data.nextOffset;offset=next;} while(next && found.length<Math.max(folderAlbums.length,1));
   if(seq!==albumSequence || root!==state().settings.galleryRoot || parent!==collectionFolder || album)return;
   folderAlbums=found;albumOffset=next;albumsError='';resetSummaries();render();
  }catch(e){if(seq===albumSequence){albumsError=e.message;render();}}
  finally{refreshing=false;}
 }
 const selectedAlbums=new Set(),selectedPhotos=new Map();
 let viewer=null,slides=[],slideIndex=0,slideTimer=null,authState='',authRoot='',sessionGeneration=0,authorizationEditorToken=null;
 const state=()=>getState(),member=id=>state().members.find(m=>m.id===id)?.name || '',customer=id=>state().customers.find(c=>c.id===id)?.name || '';
 const meta=(m={})=>{const b=state().bookings.find(b=>b.id===m.bookingId);return {...m,photographerId:m.photographerId || b?.photographerId,customerId:m.customerId || b?.customerId,makeupArtistId:m.makeupArtistId || b?.makeupArtistId,location:m.location || b?.location,locationPoint:m.locationPoint || ((!m.location || m.location===b?.location)?b?.locationPoint:null),shotAt:m.shotAt || b?.start};};
 const info=(m={})=>{const x=meta(m);return [member(x.photographerId),customer(x.customerId),member(x.makeupArtistId),...(m.assistantIds || []).map(member),x.location,x.shotAt?.replace('T',' ')].filter(Boolean).join(' · ');};
 function rows(media=allMedia()){return media.filter(m=>(!folderFilter || (m.kind==='folder'&&folderLabel(m)===folderFilter)) && (!category || m.category===category) && (!tag || mediaTags(m).includes(tag)) && (!search || [m.title,m.category,...m.tags || [],m.notes,info(m),m.path].join(' ').toLowerCase().includes(search.toLowerCase()))).sort(compareAlbums);}
 // Rendering already owns the record. Only ID-based actions need a lookup;
 // both paths share the exact directory/media query and URL serialization.
 const recordURI=(m,relative,name,view='preview',version='')=>`${base}/api/gallery?${new URLSearchParams({...recordQuery(m),folder:relative,file:name,view,...(version?{v:version}:{})})}`;
 const uri=(id,...args)=>recordURI(findAlbum(id) || {id},...args);
 const summaryKey=m=>`${m.id}:${m.updatedAt || ''}`;
 const presentation=m=>state().settings.galleryPresentation?.[m.displayKey || summaryData.get(summaryKey(m))?.displayKey] || {};
 const albumDate=m=>m.shotAt || m.directory || m.title || m.createdAt || '';
 function compareAlbums(a,b){const x=presentation(a),y=presentation(b),p=Number(!!y.pinned)-Number(!!x.pinned);if(p)return p;if(sortMode==='manual'){const order=(x.rank || 0)-(y.rank || 0);if(order)return order;}if(sortMode==='name')return a.title.localeCompare(b.title,'zh-CN',{numeric:true});return String(albumDate(b)).localeCompare(String(albumDate(a)),'zh-CN',{numeric:true}) || a.title.localeCompare(b.title,'zh-CN',{numeric:true});}
 function resetSummaries(){summaryEpoch++;summaryData=new Map();summaryQueue=[];clearTimeout(summaryRenderTimer);summaryRenderTimer=null;}
 function renderSummaries(){
  if(summaryRenderTimer!==null)return;
  const epoch=summaryEpoch;
  summaryRenderTimer=setTimeout(()=>{summaryRenderTimer=null;if(epoch===summaryEpoch&&!album&&$('[data-gallery-view]'))render();},16);
 }
 function requestSummary(m){
  if(m.kind!=='folder'||m.container)return null;
  const key=summaryKey(m);if(summaryData.has(key))return summaryData.get(key);
  summaryData.set(key,{loading:true});summaryQueue.push({m,key,query:recordQuery(m),epoch:summaryEpoch});queueMicrotask(drainSummaries);return summaryData.get(key);
 }
 async function drainSummaries(){
  if(summaryActive>=3 || !summaryQueue.length)return;
  const task=summaryQueue.shift();summaryActive++;
  try{if(task.epoch===summaryEpoch){const data=await api(`gallery?${new URLSearchParams({...task.query,summary:'1'})}`);if(task.epoch===summaryEpoch)summaryData.set(task.key,data);}}
  catch(e){if(task.epoch===summaryEpoch)summaryData.set(task.key,{error:e.message,photos:[]});}
  finally{summaryActive--;if(task.epoch===summaryEpoch)renderSummaries();drainSummaries();}
 }
 const photoURL=(m,p,view='thumb')=>recordURI(m,p.relative.split('/').slice(0,-1).join('/'),p.name,view,p.version || '');
 function collage(m){
  if(m.container)return `<span class="gallery-directory-cover"><span aria-hidden="true">▱</span><strong>${esc(m.title)}</strong><small>按年月浏览 ›</small></span>`;
  if(m.kind!=='folder')return `<span class="gallery-directory-cover"><strong>${esc(m.title)}</strong><small>外部相册 ↗</small></span>`;
  const data=requestSummary(m),photos=data?.photos || [],preferred=presentation(m).covers || [],chosen=[...preferred.map(name=>photos.find(p=>p.relative===name)).filter(Boolean),...photos.filter(p=>!preferred.includes(p.relative))].slice(0,preferred.length || 4);
  if(!chosen.length)return `<span class="gallery-directory-cover"><strong>${data?.loading?'读取图集…':data?.error?'暂时无法预览':'暂无可读照片'}</strong><small>${esc(data?.error || '点击进入图集')}</small></span>`;
  return `<span class="gallery-collage collage-${chosen.length}">${chosen.map(p=>`<img loading="lazy" decoding="async" width="480" height="320" src="${esc(photoURL(m,p))}" alt="${esc(p.name)}">`).join('')}</span><span class="gallery-photo-count">${data.complete?'共':'已读取 '}${data.count} 张${data.complete?'':'＋'}</span>`;
 }
 function folderLabel(m){
  if(m.kind!=='folder')return '';
  const root=normalizedPath(state().settings.galleryRoot),path=normalizedPath(m.path);
  let relative=m.directory || (root&&path.startsWith(root+'/')?path.slice(root.length+1):'');
  if(!relative&&Array.isArray(m.files)){const parents=[...new Set(m.files.map(p=>p.split('/').slice(0,-1).join('/') || '根目录'))];relative=parents.length===1?parents[0]:'多个文件夹';}
  return relative || '根目录';
 }
 const folderIcon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/></svg>';
 function folderTile(name,relative,m=null,attribute='data-gallery-folder'){
  const query=m?{...recordQuery(m),folder:relative,cover:'1'}:{directory:relative,cover:'1'};
  const coverURL=`${base}/api/gallery?${new URLSearchParams(query)}`;
  return `<button type="button" class="folder-tile" ${attribute}="${esc(name)}" aria-label="打开文件夹 ${esc(name)}"><span class="folder-tile-cover">${folderIcon}<img loading="lazy" decoding="async" width="480" height="320" src="${esc(coverURL)}" alt="${esc(name)}的文件夹封面"></span><span class="folder-tile-caption">${folderIcon}<strong>${esc(name)}</strong><span aria-hidden="true">›</span></span></button>`;
 }
 function albumCard(m){
  requestSummary(m);const pref=presentation(m),details=info(m);
  return `<article class="card gallery-album ${pref.pinned?'is-pinned':''}">${batchMode&&!m.container?`<label class="gallery-check"><input type="checkbox" data-gallery-album="${esc(m.id)}" ${selectedAlbums.has(m.id)?'checked':''}>选择展示</label>`:''}<button class="gallery-cover gallery-mosaic-cover" data-gallery-open="${esc(m.id)}" aria-label="${esc(m.container?'打开目录 '+m.title:'查看图集 '+m.title)}">${collage(m)}</button><div class="gallery-album-body"><div class="card-top"><h3>${pref.pinned?'<span class="gallery-pin-label">置顶</span>':''}${esc(m.title)}</h3>${m.container?'<span class="pill">年月目录</span>':''}</div>${m.kind==='folder'?`<div class="gallery-album-location" title="${esc(folderLabel(m))}">${folderIcon}<span>文件夹：${esc(folderLabel(m))}</span></div>`:''}${mediaTags(m).length?`<div class="gallery-tags">${mediaTags(m).map(t=>`<span class="pill">${esc(t)}</span>`).join('')}</div>`:''}${details?`<p class="hint gallery-album-info">${esc(details)}</p>`:''}</div><div class="card-actions gallery-album-actions"><button class="button primary" data-gallery-open="${esc(m.id)}">${m.container?'打开目录':m.kind==='folder'?'查看图集':'打开原相册'}</button>${m.automatic&&!m.container?`<button class="button" data-gallery-register="${esc(m.id)}">登记信息</button>`:''}${canEdit(m)?`<button class="button" data-gallery-edit="${esc(m.id)}">编辑</button>`:''}${manager()&&m.kind==='folder'&&!m.container?`<button class="button" data-gallery-pin="${esc(m.id)}" ${presentationBusy?'disabled':''}>${pref.pinned?'取消置顶':'置顶'}</button><button class="button" data-gallery-arrange="${esc(m.id)}">封面与排序</button>`:''}</div></article>`;
 }
 function photoWall(visible){
  const groups=visible.filter(m=>m.kind==='folder'&&!m.container),cards=[];let waiting=false,total=0;
  for(const m of groups){
   const data=requestSummary(m),photos=data?.photos || [];if(data?.loading)waiting=true;total+=photos.length;
   for(const p of photos.slice(0,Math.max(0,wallLimit-cards.length))){
    cards.push(`<article class="gallery-wall-item"><button type="button" data-wall-album="${esc(m.id)}" data-wall-photo="${esc(p.relative)}" aria-label="查看 ${esc(p.name)}"><img loading="lazy" decoding="async" src="${esc(photoURL(m,p))}" alt="${esc(p.name)}"></button><div><strong>${esc(m.title)}</strong><button class="link-button" data-gallery-open="${esc(m.id)}">所属图集 ›</button></div></article>`);
   }
  }
  return `<div class="gallery-photo-wall">${cards.join('')}</div>${total>wallLimit?'<button class="button gallery-more" data-gallery="more-wall">加载更多照片</button>':''}${waiting?'<p class="gallery-message">正在读取照片…</p>':''}${!cards.length&&!waiting?'<p class="gallery-message">暂无照片。请进入年月目录，或切换到图集视图查看。</p>':''}${groups.some(m=>summaryData.get(summaryKey(m))?.complete===false)?'<p class="hint">大图集仅展示本次读取到的照片，进入图集可分页浏览全部内容。</p>':''}`;
 }
 async function savePresentation(m,patch){if(presentationBusy)return;presentationBusy=true;render();try{await api('gallery-presentation','POST',{...albumQuery(m.id),...patch});await reload();}finally{presentationBusy=false;render();}}
 function arrange(m){const data=requestSummary(m),pref=presentation(m);if(!data || data.loading){toast('正在读取图集，请稍后再试');return;}const photos=data.photos || [],chosen=[...(pref.covers || photos.slice(0,4).map(p=>p.relative))].filter(name=>photos.some(p=>p.relative===name));openEditor('封面与排序',`<p class="hint">选择最多 4 张组成拼图，按下方选择顺序排列。不选择则自动使用图集中的照片。</p><div class="gallery-cover-choices">${photos.map(p=>`<label><input type="checkbox" name="covers" value="${esc(p.relative)}" ${chosen.includes(p.relative)?'checked':''}><img loading="lazy" src="${esc(photoURL(m,p))}" alt="${esc(p.name)}"><span>${esc(p.name)}</span></label>`).join('')}</div><p class="hint" data-cover-order></p><div class="form-grid">${field('手动排序位置',input('rank',pref.rank || 0,'number','min="-1000000000" max="1000000000" step="1"'),false,'数值越小越靠前；选择“手动排序”后生效。置顶图集始终优先。')}</div>`,async form=>{if(chosen.length>4)throw Error('最多选择 4 张封面照片');await savePresentation(m,{covers:[...chosen],rank:Number(form.get('rank'))});});const sync=()=>{const hint=$('[data-cover-order]');if(hint)hint.textContent='拼图顺序：'+(chosen.map((name,i)=>`${i+1}. ${name.split('/').pop()}`).join(' → ') || '自动选择');};document.querySelectorAll('[name=covers]').forEach(el=>el.addEventListener('change',()=>{const at=chosen.indexOf(el.value);if(el.checked){if(chosen.length>=4){el.checked=false;toast('最多选择 4 张');return;}chosen.push(el.value);}else if(at>=0)chosen.splice(at,1);sync();}));sync();}
 const imageVariant=(url,view)=>{const parsed=new URL(url,location.origin);if(view)parsed.searchParams.set('view',view);else parsed.searchParams.delete('view');return parsed.pathname+parsed.search;};
 const terms=kind=>[...new Set([...(state().settings[kind==='category'?'galleryCategories':'galleryTags'] || []),...state().media.flatMap(m=>kind==='category'?(m.category?[m.category]:[]):mediaTags(m))])].sort((a,b)=>a.localeCompare(b,'zh-CN'));
 let taxonomyKind='tag',batchMode=false;
 function batchTools(){
  if(album)return '';
  const media=allMedia(),visible=rows(media),containers=visible.filter(m=>m.container).length;
  const ids=batchMode?new Set(media.map(m=>m.id)):null,count=batchMode?[...selectedAlbums].filter(id=>ids.has(id)).length:0;
  return `<div class="gallery-batch-actions"><span class="gallery-heading-count">${visible.length-containers} 组图集${containers?' · '+containers+' 个目录':''}</span>${batchMode?`<span class="hint">已选 ${count} 组</span><button type="button" class="link-button" data-gallery="select-albums">全选</button>${count?'<button type="button" class="link-button" data-gallery="clear-albums">清空</button>':''}<button type="button" class="button small primary" data-gallery="show-albums" ${count?'':'disabled'}>展示</button><button type="button" class="link-button" data-gallery="batch-done">完成</button>`:'<button type="button" class="button small" data-gallery="batch-start">批量展示</button>'}</div>`;
 }
 function taxonomyManager(){
  const kind=taxonomyKind,label=kind==='category'?'分类':'标签',list=terms(kind);
  const count=name=>state().media.filter(m=>kind==='category'?m.category===name:mediaTags(m).includes(name)).length;
  openEditor('标签管理',`<div class="toolbar"><div class="grow"></div><button type="button" class="button primary small" data-taxonomy-action="create">＋ 新增${label}</button></div><p class="hint">修改会同步到所有关联客片；删除仅移除${label}，保留客片和原始照片。</p><div class="taxonomy-list">${list.map(name=>`<div class="taxonomy-row"><div><strong>${esc(name)}</strong><small class="hint">${count(name)} 组客片</small></div><div class="card-actions">${['rename','merge','delete'].map((action,i)=>`<button type="button" class="link-button ${action==='delete'?'danger':''}" data-taxonomy-action="${action}" data-taxonomy-name="${esc(name)}" ${action==='merge'&&list.length<2?'disabled':''}>${['重命名','合并','删除'][i]}</button>`).join('')}</div></div>`).join('') || `<p class="gallery-message">暂无${label}，可先新增，再在客片编辑中使用。</p>`}</div>`,null,'',true);
 }
 function taxonomyEditor(action,name=''){
  const kind=taxonomyKind,label=kind==='category'?'分类':'标签',titles={create:'新增',rename:'重命名',merge:'合并',delete:'删除'};
  const target=action==='merge'?field('合并到',select('target','',[['','请选择目标'],...terms(kind).filter(t=>t!==name).map(t=>[t,t])]),true):action==='delete'?'':field(action==='create'?`${label}名称`:'新名称',input(action==='create'?'name':'target',action==='rename'?name:'','text',`required maxlength="${kind==='category'?60:64}"`),true);
  openEditor(titles[action]+label,`${name?`<p>当前${label}：<strong>${esc(name)}</strong></p>`:''}${action==='delete'?`<div class="banner info">删除后，关联客片${kind==='category'?'变为未分类':'移除此标签'}。客片记录及原始照片会保留。</div>`:''}${action==='merge'?'<p class="hint">原名称将移除，所有关联客片统一使用目标名称，重复标签自动去重。</p>':''}${target}`,async data=>{await api('gallery-taxonomy','POST',{kind,action,name:action==='create'?data.get('name'):name,target:data.get('target') || ''});if(kind==='category'&&category===name)category=action==='delete'?'':data.get('target') || category;if(kind==='tag'&&tag===name)tag=action==='delete'?'':data.get('target') || tag;toast(titles[action]+label+'成功');});
 }
 const filterRow=(kind,label,current,media)=>`<div class="gallery-filter-row"><strong>${label}</strong><div class="gallery-filter-options" role="group" aria-label="${label}筛选">${['',...(kind==='folder'?[...new Set(media.filter(m=>m.kind==='folder').map(folderLabel))].sort((a,b)=>a.localeCompare(b,'zh-CN')):terms(kind))].map(value=>`<button type="button" class="gallery-filter-chip ${current===value?'active':''}" data-gallery-filter="${kind}" data-filter-value="${esc(value)}" aria-pressed="${current===value}">${esc(value || '全部')}</button>`).join('')}</div></div>`;
 const toolbar=media=>`<div class="gallery-filter-panel"><div class="gallery-toolbar"><input id="gallery-search" type="search" aria-label="搜索客片" placeholder="搜索名称、标签、人员、地点" value="${esc(search)}">${admin()?'<button class="button" data-nav="settings">存储设置</button>':''}${manager()?'<button class="button" data-gallery="taxonomy">标签管理</button>':''}</div>${filterRow('folder','文件夹',folderFilter,media)}${filterRow('tag','标签',tag,media)}</div>`;
 function html(){
  if(albumRoot!==(state().settings.galleryRoot || '')){albumRoot=state().settings.galleryRoot || '';folderAlbums=[];albumOffset=0;albumsError='';collectionFolder='';folderFilter='';resetSummaries();album=null;requestId++;selectedAlbums.clear();selectedPhotos.clear();if(viewer?.open)viewer.close();queueMicrotask(()=>loadFolderAlbums());}
  if(album){const m=findAlbum(album);if(!m){album=null;return html();}
   const details=info(m),tags=mediaTags(m);
   return `<section class="panel gallery-panel"><div class="gallery-album-header"><div class="gallery-album-heading"><button class="button gallery-back" data-gallery="back">‹ 全部客片</button><div class="gallery-album-identity"><div class="gallery-album-title"><h2>${esc(m.title)}</h2>${Array.isArray(m.files)?`<span class="pill">精选 ${m.files.length} 张</span>`:''}</div>${details || tags.length?`<div class="gallery-meta">${details?`<span>${esc(details)}</span>`:''}${tags.map(t=>`<span class="pill">${esc(t)}</span>`).join('')}</div>`:''}</div></div>${canEdit(m)?`<button class="button gallery-edit" data-gallery-edit="${esc(m.id)}">编辑信息</button>`:''}</div><div class="gallery-album-controls"><div class="gallery-folder-actions"><span class="gallery-current-folder" title="${esc(folder || '当前图集目录')}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10H3z"/></svg><span>${esc(folder || '当前图集')}</span></span>${folder?'<button class="button" data-gallery="up">上一级</button>':''}${canEdit(m)?fileToolbar():''}</div><div class="gallery-selection-actions"><button class="button" data-gallery="select-page">全选本页</button><button class="button" data-gallery="clear-photos">清空选择</button><button class="button primary" data-gallery="show-photos" ${selectedPhotos.size?'':'disabled'}>展示已选照片（${selectedPhotos.size}）</button></div></div>${loading?'<p class="gallery-message">读取文件夹…</p>':''}${error?`<div class="banner error">${esc(error)}</div>`:''}<div class="photo-grid">${entries.map(e=>e.directory?`<div class="folder-item">${folderTile(e.name,[folder,e.name].filter(Boolean).join('/'),m)}${canEdit(m)?entryActions(e):''}</div>`:`<article class="photo-tile"><label><input type="checkbox" data-gallery-photo="${esc(e.name)}" ${selectedPhotos.has(recordURI(m,folder,e.name))?'checked':''}><span>${esc(e.name)}</span></label><button type="button" data-gallery-image="${esc(e.name)}" aria-label="查看 ${esc(e.name)}"><img loading="lazy" decoding="async" width="480" height="320" src="${recordURI(m,folder,e.name,'thumb',e.version || '')}" alt="${esc(e.name)}">${isVideo(e)?'<span class="gallery-video-badge">▶ 视频</span>':''}</button>${canEdit(m)?entryActions(e):''}</article>`).join('')}</div>${!entries.length&&!loading&&!error?'<p class="gallery-message">此文件夹暂无可显示图片。支持 JPG、PNG、WebP、GIF及 MP4、MOV、WebM 视频（20 GB 内）；RAW 保留在原文件夹中。</p>':''}${nextOffset?'<button class="button gallery-more" data-gallery="more">加载下一页</button>':''}</section>`;
  }
  const media=allMedia(),visible=rows(media);
  return `${!state().settings.galleryRoot?`<div class="banner info">请先由管理员在“设置与备份”中配置客片根文件夹，再添加客片。已有相册链接仍保留。${admin()?'<button class="button small" data-nav="settings">前往设置</button>':''}</div>`:''}${toolbar(media)}${albumsLoading?'<p class="gallery-message">正在识别文件夹客片…</p>':''}${albumsError?galleryAccessHelpHTML(albumsError,admin(),esc):''}<div class="toolbar gallery-view-controls"><div class="gallery-view-actions"><div class="segmented" role="group" aria-label="展示方式"><button type="button" data-gallery-view="albums" class="${galleryView==='albums'?'active':''}" aria-pressed="${galleryView==='albums'}">图集</button><button type="button" data-gallery-view="photos" class="${galleryView==='photos'?'active':''}" aria-pressed="${galleryView==='photos'}">照片</button></div>${manager()&&state().settings.galleryRoot?`<button type="button" class="gallery-refresh-button" data-gallery="refresh-folders" aria-label="刷新客片文件夹" title="刷新客片文件夹" ${albumsLoading?'disabled':''}>↻</button>`:''}</div><label>排序 <select id="gallery-sort" aria-label="图集排序"><option value="date-desc" ${sortMode==='date-desc'?'selected':''}>日期从新到旧</option><option value="name" ${sortMode==='name'?'selected':''}>名称</option><option value="manual" ${sortMode==='manual'?'selected':''}>手动排序</option></select></label></div>${manager()&&state().settings.galleryRoot&&collectionFolder?`<nav class="gallery-breadcrumb" aria-label="客片目录"><button class="link-button" data-collection-folder="">根目录</button>${collectionFolder.split('/').filter(Boolean).map((part,i,parts)=>`<span>›</span><button class="link-button" data-collection-folder="${esc(parts.slice(0,i+1).join('/'))}">${esc(part)}</button>`).join('')}</nav>`:''}${galleryView==='photos'?`<div class="gallery-directory-links">${visible.filter(m=>m.container).map(m=>`<button class="button" data-gallery-open="${esc(m.id)}">${esc(m.title)} ›</button>`).join('')}</div>${photoWall(visible)}`:`<div class="gallery-albums">${visible.map(albumCard).join('') || '<div class="empty"><h3>暂无匹配图集</h3><p>将精选照片放入年月目录下的拍摄文件夹，页面会自动更新。</p></div>'}</div>`}${albumOffset?`<button class="button gallery-more" data-gallery="more-folders" ${albumsLoading?'disabled':''}>继续识别文件夹</button>`:''}`;
 }
 async function browse(relative='',append=false){
  const id=album,seq=++requestId;loading=true;error='';if(!append) entries=[];render();
  try{const data=await api(`gallery?${new URLSearchParams({...albumQuery(id),folder:relative,offset:String(append?nextOffset:0)})}`);if(seq!==requestId || album!==id)return;folder=relative;entries=append?[...entries,...data.entries]:data.entries;nextOffset=data.nextOffset;}
  catch(e){if(seq===requestId)error=e.message;}
  finally{if(seq===requestId){loading=false;render();}}
 }
 async function openAlbum(id){const m=findAlbum(id);if(!m)return;if(m.container){collectionFolder=m.directory;album=null;await loadFolderAlbums();return;}if(m.kind!=='folder'){if(m.url)window.open(m.url,'_blank','noopener,noreferrer');else toast('请编辑此记录并关联根文件夹内的子文件夹');return;}album=id;folder='';entries=[];selectedPhotos.clear();await browse();}
 let rootContext='',rootRefresh=null,rootNavigate=null;
 const fileToolbar=()=>`<div class="gallery-file-tools"><button type="button" class="button small" data-gallery="mkdir">＋ 新建文件夹</button><button type="button" class="button primary" data-gallery="upload">上传图片</button></div>`;
 const entryActions=e=>`<div class="gallery-entry-actions"><button type="button" class="link-button" data-file-rename="${esc(e.name)}">重命名</button><button type="button" class="link-button danger" data-file-delete="${esc(e.name)}">删除</button></div>`;
 async function fileAction(action,name=''){
  const picking=!!$('[data-picker-count]');
  const context={media:picking?'':album || '',folder:picking?rootContext:folder};
  if(action==='upload'){
   const target=context.media?state().media.find(m=>m.id===context.media):null;
   Object.assign(context,{expectedRoot:state().settings.galleryRoot || '',expectedPath:target?.path || state().settings.galleryRoot || '',expectedSelection:target?.selectionKey || 'null'});
   const picker=document.createElement('input');picker.type='file';picker.accept='image/jpeg,image/png,image/webp,image/gif';picker.multiple=true;
   const refreshUploaded=picking?rootRefresh:null;picker.onchange=async()=>{const uploaded=[];try{for(const f of picker.files){await api('gallery-files','POST',{...context,action,name:f.name,uploadFile:f});uploaded.push({name:f.name,size:f.size,directory:false});await reload();}toast('上传完成，已自动选择本次上传的照片');}catch(e){toast(e.message || '上传失败');}finally{if(uploaded.length&&refreshUploaded)await refreshUploaded(uploaded);else if(album)await browse(folder);}};picker.click();return;
  }
  const navigatePicker=picking?rootNavigate:null;
  openEditor(action==='mkdir'?'新建文件夹':action==='rename'?'重命名':'删除文件',`<p>${esc(name)}</p>${action==='delete'?'<div class="banner error">将删除磁盘上的原文件，业务备份无法恢复。文件夹必须为空。</div>':''}${action==='delete'?'':field(action==='rename'?'新名称':'文件夹名称',input(action==='rename'?'newName':'name',action==='rename'?name:'','text','required maxlength="180"'),true)}`,async data=>{await api('gallery-files','POST',{...context,action,name,...Object.fromEntries(data),...(action==='delete'?{confirm:name}:{})});selectedPhotos.clear();const target=action==='mkdir'?[context.folder,String(data.get('name') || '').trim()].filter(Boolean).join('/'):context.folder;return async()=>{resetSummaries();if(navigatePicker)await navigatePicker(target);else if(album)await browse(target);};});
 }
 async function settings(preferredRoot='',notice=''){
  const owner=editorSession?.token();
  const roots=await api('gallery-roots');
  if(editorSession&&editorSession.token()!==owner)return;
  const selection=authorizedRootSelection(roots.paths,state().settings.galleryRoot || '',preferredRoot);selection.labels=roots.labels || {};const selectedRoot=selection.selected;
  authorizationEditorToken=openEditor('客片根文件夹',`${notice?`<div class="banner info">${esc(notice)}</div>`:''}<div class="banner info">应用可在此目录内新建文件夹、上传、重命名和删除图片；每次操作检查当前飞牛用户权限。删除仅支持单个文件或空文件夹，无法从业务备份恢复原片。更换根文件夹只切换访问位置，不会移动或删除原片；选择后点击保存生效。NAS 目录选择需要 fnOS 1.2.0401 或以上。</div><div class="form-grid">${field(roots.local?'本机测试根文件夹':'已授权根文件夹',roots.local?input('galleryRoot',state().settings.galleryRoot || '','text','required placeholder="填写本机已有文件夹的完整路径"'):select('galleryRoot',selectedRoot,[['','请选择目录'],...selection.paths.map(p=>[p,selection.labels?.[p] || '已授权客片目录'])]),true)}<div class="full">${!roots.local?'<small class="hint">目录名会按飞牛语义路径显示，保存时仍使用授权路径。</small><br><button type="button" class="button" data-gallery="authorize">从飞牛选择并授权文件夹</button><button type="button" class="button" data-gallery="settings">刷新授权目录</button>':'<p class="hint">本地测试路径只适用于当前电脑。安装到 NAS 后请重新选择 NAS 目录，不会自动授权。</p>'}</div></div>`,async data=>{await api('settings','PATCH',{galleryRoot:data.get('galleryRoot')});album=null;albumRoot=null;albumsError='';requestId++;resetSummaries();});
 }
 const authorizationEditorActive=()=>!$('#editor')?.open||!!editorSession?.isCurrent(authorizationEditorToken);
 async function finishAuthorization(paths,knownRoot=''){
  if(!authorizationEditorActive()){toast('目录已授权，请先完成当前表单，再从设置中选择已授权目录');return;}
  const generation=sessionGeneration,owner=editorSession?.token(),dialog=$('#editor'),ownerOpen=!!dialog?.open,ownerBody=$('#dialog-body')?.firstElementChild;
  const chosen=knownRoot || (Array.isArray(paths)&&paths.length===1?paths[0]:'');
  if(!chosen){await settings('',Array.isArray(paths)&&paths.length?'请选择本次授权的目录并保存。':'飞牛返回操作成功，但未附带目录路径。请从已授权目录中选择并保存；若列表为空，请完成系统授权后点击“刷新授权目录”。');return;}
  await api('settings','PATCH',{galleryRoot:chosen});
  if(generation!==sessionGeneration)return;
  album=null;albumRoot=chosen;folderAlbums=[];albumOffset=0;albumsError='';collectionFolder='';requestId++;resetSummaries();
  if(ownerOpen&&dialog?.open&&(editorSession?editorSession.isCurrent(owner):$('#dialog-body')?.firstElementChild===ownerBody))dialog.close();
  await reload();if(generation!==sessionGeneration)return;await loadFolderAlbums();if(generation===sessionGeneration)toast(albumsError?'目录已保存，但未能读取客片：'+albumsError:'客片目录已授权并保存');
 }
 function showAuthorizationRoute(url,connectionTimeout=false){
  const title=connectionTimeout?'飞牛宿主连接超时':'完成目录授权';
  if(typeof openEditor!=='function'){toast(connectionTimeout?'飞牛宿主连接超时，请从飞牛桌面重新打开应用，或到应用设置中授权目录':'请完成系统授权后刷新已授权目录');return;}
  authorizationEditorToken=openEditor(title,`<p>${connectionTimeout?'应用暂时未能连接飞牛客户端的页面桥接，请点击下方按钮，通过系统授权页面继续。':'请在飞牛授权页面中选择并确认目录，完成后回到此窗口。'}</p><p class="hint">若页面未自动更新，请点击“刷新授权状态”。如果系统授权页面无法打开，请从飞牛桌面重新打开应用，或在飞牛应用设置中手动授权后刷新已授权目录。</p><div class="card-actions"><a class="button primary" href="${esc(url)}" target="_blank" rel="noopener noreferrer">打开系统授权页面</a><button type="button" class="button" data-gallery="refresh-authorization">刷新授权状态</button><button type="button" class="button" data-gallery="settings">查看已授权目录</button></div>`,null,'',true);
 }
 function prepareAuthorizationRoute(knownRoot,memberId,root){
  if(authState){localStorage.removeItem(authorizationKey(authState));localStorage.removeItem(authorizationKey(authState,'result'));}
  authState=createAuthorizationState();authRoot=knownRoot;
  const method=knownRoot?'authorizeSharedFile':'pickSharedFile';
  localStorage.setItem(authorizationKey(authState),JSON.stringify({state:authState,method,memberId,root,expiresAt:Date.now()+600000}));
  const args={appName:'lumotionflow',...(knownRoot?{path:knownRoot}:{}),redirectUri:`${base}/gallery-callback.html`,state:authState};
  return {method,args,url:sharedAuthorizationURL(method,{origin:location.origin,state:authState,path:knownRoot})};
 }
 async function authorize(knownRoot=''){
  if(!admin())throw Error('目录授权需要管理员操作');
  const originalMember=String(state().user?.memberId || ''),originalRoot=state().settings.galleryRoot || '',generation=sessionGeneration;
  const ensureCurrent=()=>{if(generation!==sessionGeneration||!state()||!admin()||String(state().user?.memberId || '')!==originalMember||(state().settings.galleryRoot || '')!==originalRoot)throw Error('当前账号或客片目录已变更，请重新确认授权');};
  try{
   const sdk=folderSDK?await folderSDK():new (await import('./fnos-sdk.js')).default({appName:'lumotionflow'});
   await sdk.initPromise;ensureCurrent();
   if(!sdk.isStandaloneWeb){
    const result=knownRoot?await sdk.authorizeSharedFile(knownRoot):await sdk.pickSharedFile({title:'选择客片根文件夹',okText:'授权客片文件管理'});
    if(result?.code!==0)throw Error(authorizationMessage(result));ensureCurrent();await finishAuthorization(result.data,knownRoot);return;
   }
   const route=prepareAuthorizationRoute(knownRoot,originalMember,originalRoot);
   const url=await sdk.openAppAuth(route.method,route.args,{target:'_blank',features:'width=750,height=630'});
   ensureCurrent();if(authState)showAuthorizationRoute(typeof url==='string'?url:route.url);
  }catch(error){
   if(!isHostConnectionTimeout(error))throw error;
   ensureCurrent();const route=prepareAuthorizationRoute(knownRoot,originalMember,originalRoot);showAuthorizationRoute(route.url,true);
  }
 }
 async function consumeAuthorization(result){
  if(!authState||!state()||!admin())return;
  const pending=readAuthorization(localStorage,authState);
  if(!validAuthorizationResult(result,pending)||pending.memberId!==String(state().user?.memberId || ''))return;
  if(!authorizationEditorActive()){localStorage.setItem(authorizationKey(authState,'result'),JSON.stringify(result));toast('授权结果已保留，关闭当前表单后继续');return;}
  const current=authState;authState='';localStorage.removeItem(authorizationKey(current));localStorage.removeItem(authorizationKey(current,'result'));
  if((state().settings.galleryRoot || '')!==pending.root){toast('客片目录已变更，请重新确认授权');return;}
  if(result.status==='success'){try{await finishAuthorization(result.path,authRoot);}catch(e){toast(e.message);}}else toast(authorizationMessage(result));
 }
 async function recoverAuthorization(){
  if(!authState)return;
  try{const result=JSON.parse(localStorage.getItem(authorizationKey(authState,'result')));if(result)await consumeAuthorization(result);}catch{}
 }
 window.addEventListener('message',async event=>{if(event.origin!==location.origin||event.data?.type!=='lumotionflow-folder-auth')return;await consumeAuthorization(event.data.result);});
 window.addEventListener('focus',recoverAuthorization);
 document.addEventListener('close',()=>{if(authState)queueMicrotask(recoverAuthorization);},true);
 window.addEventListener('storage',async event=>{if(authState&&event.key===authorizationKey(authState,'result'))await recoverAuthorization();});
 async function folderChooser(onPick, initial={}){
  let relative=initial.folder || '',next=0,listed=[],currentPath='',displayPath='',sequence=0,uploadedOnly=false,newUploadMode=!!initial.uploadOnly;
  const generation=sessionGeneration,chosenRoot=state().settings.galleryRoot;
  let owner=$('#dialog-body')?.firstElementChild,ownerOpen=!!$('#editor')?.open;
  const active=()=>generation===sessionGeneration&&state()?.settings.galleryRoot===chosenRoot&&$('#dialog-body')?.firstElementChild===owner&&(!ownerOpen||$('#editor')?.open);
  const chosen=new Map();
  for(const path of initial.files || []){chosen.set(path,{url:uri('',path.split('/').slice(0,-1).join('/'),path.split('/').pop()),name:path,info:'已选客片'});}
  const photo=e=>{const path=[relative,e.name].filter(Boolean).join('/');return {path,url:uri('',relative,e.name),name:e.name,info:relative || '根文件夹'};};
  const sync=(all=true)=>{
   const button=$('[data-use-photos]');if(button){button.textContent=`使用已选照片（${chosen.size}）`;button.disabled=!chosen.size;}
   const count=$('[data-picker-count]');if(count)count.textContent=`已选 ${chosen.size} 张 · 可跨文件夹选择`;
   if(all)document.querySelectorAll('[data-picker-photo]').forEach(el=>{el.checked=chosen.has(el.dataset.pickerPhoto);el.closest('.photo-tile').classList.toggle('is-selected',el.checked);});
  };
  const draw=()=>{
   if(!active())return;
   openEditor('选择客片照片 / 文件夹',`<div class="picker-heading"><p class="hint">当前：${esc(displayPath)}</p><p class="hint">${uploadedOnly?'仅显示本次上传的照片，已自动勾选。':newUploadMode?'上传新照片后会自动勾选，已有照片默认隐藏。':'点击缩略图预览，勾选照片后可展示或保存为一组客片。'}</p></div><div class="toolbar picker-upload-toolbar">${relative?'<button type="button" class="button small" data-choose-up>‹ 上一级</button>':''}${fileToolbar()}${newUploadMode || uploadedOnly?'<button type="button" class="button" data-picker-existing>选择已有照片</button>':''}</div><div class="picker-selection toolbar"><strong data-picker-count></strong><div class="grow"></div><button type="button" class="button small" data-picker-all>全选本页</button><button type="button" class="button small" data-picker-clear>清空选择</button><button type="button" class="button small" data-picker-preview>预览已选</button></div><div class="photo-grid picker-grid">${listed.map(e=>e.directory?`<div class="folder-item">${folderTile(e.name,[relative,e.name].filter(Boolean).join('/'),'','data-choose-folder')}${entryActions(e)}</div>`:(()=>{const p=photo(e);return `<article class="photo-tile"><label><input type="checkbox" data-picker-photo="${esc(p.path)}" aria-label="选择 ${esc(e.name)}"><span>${esc(e.name)}</span></label><button type="button" data-picker-image="${esc(p.path)}" aria-label="预览 ${esc(e.name)}"><img loading="lazy" decoding="async" width="480" height="320" src="${esc(uri('',relative,e.name,'thumb',e.version || ''))}" alt="${esc(e.name)}">${isVideo(e)?'<span class="gallery-video-badge">▶ 视频</span>':''}</button>${entryActions(e)}</article>`;})()).join('')}</div>${!listed.length?`<p class="gallery-message">${newUploadMode?'点击上方“上传图片”添加新照片，上传后自动选中。':'暂无可预览照片或子文件夹。支持 JPG、PNG、WebP、GIF、MP4、MOV、WebM。'}</p>`:''}${next?'<button type="button" class="button gallery-more" data-choose-more>加载更多</button>':''}<div class="picker-footer"><button type="button" class="button" data-use-folder ${uploadedOnly || newUploadMode?'hidden':''}>使用整个当前文件夹</button><button type="button" class="button primary" data-use-photos></button></div>`,null,'',true);
   owner=$('#dialog-body')?.firstElementChild;ownerOpen=!!$('#editor')?.open;
   const existingButton=$('[data-picker-existing]');if(existingButton)existingButton.onclick=async()=>{newUploadMode=false;await paint();};rootContext=relative;rootNavigate=async target=>{if($('#editor')?.open)return;owner=$('#dialog-body')?.firstElementChild;ownerOpen=false;relative=target;await paint();};const uploadFolder=relative;rootRefresh=async uploaded=>{if(!active())return;if(!uploaded?.length)return paint();relative=uploadFolder;listed=uploaded;next=0;uploadedOnly=true;chosen.clear();for(const e of uploaded){const p=photo(e);chosen.set(p.path,p);}draw();};
   $('[data-use-folder]').onclick=()=>onPick(currentPath);
   $('[data-use-photos]').onclick=()=>{const files=[...chosen.keys()],parents=files.map(p=>p.split('/').slice(0,-1).join('/')),parent=parents[0] || '';if(parents.every(p=>p===parent))onPick([state().settings.galleryRoot.replace(/\/+$/,''),parent].filter(Boolean).join('/'),files.map(p=>p.split('/').pop()));else onPick(state().settings.galleryRoot,files);};
   $('[data-picker-preview]').onclick=()=>show([...chosen.values()]);
   $('[data-picker-clear]').onclick=()=>{chosen.clear();sync();};
   $('[data-picker-all]').onclick=()=>{for(const e of listed.filter(e=>!e.directory)){if(chosen.size>=1000)break;const p=photo(e);chosen.set(p.path,p);}sync();};
   document.querySelectorAll('[data-picker-photo]').forEach(el=>el.onchange=()=>{if(el.checked){if(chosen.size>=1000){el.checked=false;toast('每组最多选择 1000 张照片');return;}const path=el.dataset.pickerPhoto;chosen.set(path,{url:uri('',path.split('/').slice(0,-1).join('/'),path.split('/').pop()),name:path.split('/').pop(),info:path});}else chosen.delete(el.dataset.pickerPhoto);el.closest('.photo-tile').classList.toggle('is-selected',el.checked);sync(false);});
   document.querySelectorAll('[data-picker-image]').forEach(el=>el.onclick=()=>{const photos=listed.filter(e=>!e.directory).map(photo);show(photos.map(p=>({...p,info:p.info})),photos.findIndex(p=>p.path===el.dataset.pickerImage));});
   $('[data-choose-up]')?.addEventListener('click',()=>{relative=relative.split('/').slice(0,-1).join('/');paint().catch(e=>toast(e.message));});
   $('[data-choose-more]')?.addEventListener('click',()=>paint(true).catch(e=>toast(e.message)));
   document.querySelectorAll('[data-choose-folder]').forEach(btn=>btn.onclick=()=>{relative=[relative,btn.dataset.chooseFolder].filter(Boolean).join('/');paint().catch(e=>toast(e.message));});
   sync();
  };
  const paint=async(append=false)=>{uploadedOnly=false;const seq=++sequence;const data=await api(`gallery?${new URLSearchParams({folder:relative,offset:String(append?next:0)})}`);if(seq!==sequence||!active())return;currentPath=data.path;displayPath=data.displayPath || [normalizedPath(state().settings.galleryRoot).split('/').pop(),relative].filter(Boolean).join(' / ');const visibleEntries=newUploadMode?data.entries.filter(e=>e.directory):data.entries;listed=append?[...listed,...visibleEntries]:visibleEntries;next=data.nextOffset;draw();};
  await paint();
 }
 function picked(path,files,value={}){const copy={...value,path,kind:'folder',purpose:value.purpose || 'client'};delete copy.files;if(files){copy.files=files;if(!copy.title)copy.title=path.split(/[\\/]/).filter(Boolean).pop() || '精选客片';}else if(!copy.title)copy.title=path.split(/[\\/]/).pop();edit(copy);}
 function editor(m){
  if(!m && state().settings.galleryRoot && manager()) {folderChooser((path,files)=>picked(path,files,m),{uploadOnly:true}).catch(e=>toast(e.message));return;}
  edit(m);
 }
 function edit(m){
  const value=m || {},x=meta(value),labels=createPersonLabels(state().members),personOptions=(role)=>[['','暂不关联'],...state().members.filter(p=>worksAs(p,role)).map(p=>[p.id,labels(p)])];
  openEditor(value.id?'编辑客片':'添加客片',`${Array.isArray(value.files)?`<div class="banner info">已选择 ${value.files.length} 张照片，仅展示这些照片。</div>`:''}${manager()&&state().settings.galleryRoot?'<button type="button" class="button" data-repick-photos>重新选择照片 / 文件夹</button>':''}<div class="form-grid">${field('客片名称 *',input('title',value.title,'text','required maxlength="100"'),true)}<div class="field full"><span>照片所在目录</span><p class="hint">已沿用选择的照片 / 文件夹，无需填写路径。更换位置请点击“重新选择照片 / 文件夹”。</p></div>${field('原相册链接（可选）',input('url',value.url,'url','maxlength="2000"'),true)}${field('标签',input('tagsText',mediaTags(value).join('，'),'text','maxlength="1000" list="gallery-known-tags"')+`<datalist id="gallery-known-tags">${terms('tag').map(t=>`<option value="${esc(t)}">`).join('')}</datalist>`,false,'多个标签用逗号分隔；可参考已建标签。')}${field('可见范围',select('purpose',value.purpose || 'client',[['client','按客片权限'],['sample','工作室共享（含化妆师与助理）']]))}${field('关联预约',select('bookingId',value.bookingId || '',[['','不关联'],...state().bookings.filter(b=>b.editable&&b.kind==='shoot').map(b=>[b.id,b.start.slice(0,10)+' · '+b.title])]))}${field('摄影师',select('photographerId',x.photographerId || '',personOptions('photographer')))}${field('客户',select('customerId',x.customerId || '',[['','暂不关联'],...state().customers.map(c=>[c.id,c.name])]))}${field('化妆师',select('makeupArtistId',x.makeupArtistId || '',personOptions('makeup')))}<div class="field"><span>助理</span>${state().members.filter(p=>worksAs(p,'assistant')).map(p=>`<label class="staff-choice"><input type="checkbox" name="assistantIds" value="${esc(p.id)}" ${(value.assistantIds || []).includes(p.id)?'checked':''}>${esc(labels(p))}</label>`).join('') || '<small>暂无助理成员</small>'}</div>${maps.fields(x)}${field('拍摄日期时间',input('shotAt',x.shotAt,'datetime-local'))}${field('备注',textarea('notes',value.notes),true)}</div>`,async data=>{
   const b=Object.fromEntries(data);b.path=value.path || '';if(b.path&&state().settings.galleryRoot&&!String(b.path).startsWith('/'))b.path=state().settings.galleryRoot.replace(/\\+$/,'')+'/'+b.path.replace(/^\\+|^\/+/, '');b.category='';b.locationPoint=maps.read(data);if(Array.isArray(value.files))b.files=value.files;b.tags=b.tagsText.split(/[,，]/).map(x=>x.trim()).filter(Boolean);delete b.tagsText;b.assistantIds=data.getAll('assistantIds');b.kind=b.path?'folder':'album';
   await api('media'+(value.id?'/'+value.id:''),value.id?'PATCH':'POST',b);
  },value.id?`<button type="button" class="button danger small" data-delete-group="media" data-delete-id="${esc(value.id)}">移除记录</button>`:'');
  maps.bind();
  $('[data-repick-photos]')?.addEventListener('click',()=>{const data=new FormData($('#editor-form'));const draft={...value,...Object.fromEntries(data),path:value.path || '',tags:String(data.get('tagsText') || '').split(/[,，]/).map(t=>t.trim()).filter(Boolean),assistantIds:data.getAll('assistantIds'),locationPoint:maps.read(data)};folderChooser((path,files)=>picked(path,files,draft),{folder:normalizedPath(value.path).startsWith(normalizedPath(state().settings.galleryRoot)+'/')?normalizedPath(value.path).slice(normalizedPath(state().settings.galleryRoot).length+1):'',files:(value.files || []).map(p=>[normalizedPath(value.path).startsWith(normalizedPath(state().settings.galleryRoot)+'/')?normalizedPath(value.path).slice(normalizedPath(state().settings.galleryRoot).length+1):'',p].filter(Boolean).join('/'))}).catch(e=>toast(e.message));});
  $('[name=bookingId]').addEventListener('change',event=>{const b=state().bookings.find(b=>b.id===event.target.value);if(!b)return;for(const k of ['photographerId','customerId','makeupArtistId','location']){const control=$(`[name=${k}]`);control.value=b[k] || '';control.dispatchEvent(new Event('change',{bubbles:true}));}const point=$('[name=locationPoint]');point.value=b.locationPoint?JSON.stringify(b.locationPoint):'';const nav=$('[data-map-navigation]');nav.hidden=true;$('[data-map-location-hint]').textContent=b.locationPoint?'已沿用预约地图位置，保存后可查看导航。':'预约未设置地图位置，可手动填写或地图选点。';$('[name=shotAt]').value=b.start;$('[name=shotAt]').dispatchEvent(new Event('change',{bubbles:true}));document.querySelectorAll('[name=assistantIds]').forEach(c=>c.checked=(b.assistantIds || []).includes(c.value));});
 }
 let slideRequest=0,slideLoader=null,preloadImages=[];
 function ensureViewer(){
  if(viewer)return;
  viewer=document.createElement('dialog');viewer.className='gallery-viewer';
  viewer.innerHTML='<div class="viewer-top"><span class="viewer-caption"></span><button type="button" data-slide="close">关闭 ×</button></div><div class="viewer-stage"><button type="button" data-slide="prev" aria-label="上一张">‹</button><div class="viewer-image-wrap"><img alt="" decoding="async"><video controls playsinline preload="metadata" hidden></video><span class="viewer-loading" role="status"></span></div><button type="button" data-slide="next" aria-label="下一张">›</button></div><div class="viewer-bottom"><span class="viewer-info"></span><div><button type="button" data-slide="original">查看原图</button><button type="button" data-slide="preview" hidden>低码率预览</button><button type="button" data-slide="play">自动播放</button></div></div>';
  document.body.append(viewer);
  viewer.addEventListener('close',()=>{clearInterval(slideTimer);slideTimer=null;slideRequest++;if(slideLoader){slideLoader.onload=null;slideLoader.onerror=null;slideLoader.src='';slideLoader=null;}preloadImages=[];viewer.querySelector('img').removeAttribute('src');const video=viewer.querySelector('video');video.pause();video.removeAttribute('src');video.load();});
  viewer.addEventListener('click',event=>{const key=event.target.closest('[data-slide]')?.dataset.slide;if(key==='close')viewer.close();if(key==='prev')showSlide(-1);if(key==='next')showSlide(1);if(key==='original'){if(isVideo(slides[slideIndex])){slideRequest++;viewer.querySelector('.viewer-loading').hidden=true;const video=viewer.querySelector('video');video.src=imageVariant(slides[slideIndex].url,'');video.load();}else loadSlideImage(imageVariant(slides[slideIndex].url,''),true);}if(key==='preview')loadVideoPreview();if(key==='play'){if(slideTimer){clearInterval(slideTimer);slideTimer=null;event.target.textContent='自动播放';}else{slideTimer=setInterval(()=>showSlide(1),4000);event.target.textContent='暂停';}}});
  viewer.addEventListener('keydown',e=>{if(e.target.tagName==='VIDEO')return;if(e.key==='ArrowLeft'){e.preventDefault();showSlide(-1);}if(e.key==='ArrowRight'){e.preventDefault();showSlide(1);}});
 }
 function loadSlideImage(url,original=false){
  const seq=++slideRequest,img=viewer.querySelector('img'),status=viewer.querySelector('.viewer-loading');
  if(slideLoader){slideLoader.onload=null;slideLoader.onerror=null;slideLoader.src='';}
  status.textContent=original?'正在加载原图…':'正在加载清晰预览…';status.hidden=false;
  const loader=new Image();loader.decoding='async';slideLoader=loader;
  loader.onload=()=>{if(seq!==slideRequest)return;img.src=url;status.hidden=true;slideLoader=null;if(!original)preloadAdjacent();};
  loader.onerror=()=>{if(seq!==slideRequest)return;status.textContent='图片加载失败，请重试或检查目录权限';slideLoader=null;};
  if(original)loader.src=url;else waitGalleryMedia(url,{active:()=>seq===slideRequest}).then(()=>{if(seq===slideRequest)loader.src=url;}).catch(e=>{if(seq===slideRequest){status.textContent=e.message;slideLoader=null;}});
 }
 function preloadAdjacent(){
  preloadImages=[];if(slides.length<2)return;
  const urls=new Set([slides[(slideIndex+1)%slides.length].url,slides[(slideIndex+slides.length-1)%slides.length].url]);
  for(const url of urls){if(/\.(mp4|mov|webm)$/i.test(new URL(url,location.origin).searchParams.get('file') || ''))continue;const img=new Image();img.decoding='async';waitGalleryMedia(url,{active:()=>viewer.open}).then(()=>{if(viewer.open)img.src=url;}).catch(()=>{});preloadImages.push(img);}
 }
 const isVideo=p=>/\.(mp4|mov|webm)$/i.test(p.name || '');
 async function loadVideoPreview(){
  const seq=++slideRequest,p=slides[slideIndex],status=viewer.querySelector('.viewer-loading');
  status.textContent='低码率预览正在后台生成，可继续播放原视频…';status.hidden=false;
  try{const url=imageVariant(p.url,'preview');await waitGalleryMedia(url,{active:()=>seq===slideRequest&&viewer.open});if(seq!==slideRequest)return;const video=viewer.querySelector('video');video.src=url;video.load();status.hidden=true;}
  catch(e){if(seq===slideRequest)status.textContent=e.message;}
 }
 function showSlide(step=0){
  slideIndex=(slideIndex+step+slides.length)%slides.length;const p=slides[slideIndex],img=viewer.querySelector('img');
  slideRequest++;if(slideLoader){slideLoader.onload=null;slideLoader.onerror=null;slideLoader.src='';slideLoader=null;}
  const video=viewer.querySelector('video'),moving=isVideo(p);video.pause();video.removeAttribute('src');video.load();video.hidden=!moving;img.hidden=moving;
  viewer.querySelector('[data-slide=preview]').hidden=!moving;
  viewer.querySelector('[data-slide=original]').textContent=moving?'播放原视频':'查看原图';
  viewer.querySelector('[data-slide=play]').hidden=moving;
  if(moving && slideTimer){clearInterval(slideTimer);slideTimer=null;}
  if(!moving){img.src=imageVariant(p.url,'thumb');img.alt=p.name;}
  else{video.src=imageVariant(p.url,'');video.onerror=()=>{const status=viewer.querySelector('.viewer-loading');status.textContent='当前浏览器无法播放此编码，可尝试低码率预览';status.hidden=false;};}

  viewer.querySelector('.viewer-caption').textContent=`${slideIndex+1} / ${slides.length} · ${p.name}`;
  viewer.querySelector('.viewer-info').textContent=p.info || '';
  if(!moving)loadSlideImage(p.url);else viewer.querySelector('.viewer-loading').hidden=true;
 }
 function show(items,start=0){if(!items.length){toast('请先选择照片或含照片的文件夹');return;}ensureViewer();clearInterval(slideTimer);slideTimer=null;viewer.querySelector('[data-slide=play]').textContent='自动播放';slides=items;slideIndex=Math.max(0,start);showSlide();if(!viewer.open)viewer.showModal();}
 function syncAlbumSelection(){
  const button=$('[data-gallery="show-photos"]');if(button){button.textContent=`展示已选照片（${selectedPhotos.size}）`;button.disabled=!selectedPhotos.size;}
  document.querySelectorAll('[data-gallery-photo]').forEach(el=>{el.checked=selectedPhotos.has(uri(album,folder,el.dataset.galleryPhoto));el.closest('.photo-tile').classList.toggle('is-selected',el.checked);});
 }
 async function showAlbums(){const ids=[...selectedAlbums].filter(id=>allMedia().some(m=>m.id===id));if(!ids.length){toast('请先勾选要展示的客片');return;}const photos=[];for(const id of ids){const m=findAlbum(id);if(m.kind!=='folder'||m.container)continue;if(Array.isArray(m.files)){photos.push(...m.files.map(path=>({url:uri(id,path.split('/').slice(0,-1).join('/'),path.split('/').pop()),name:path.split('/').pop(),info:m.title+' · '+info(m)})));continue;}let offset=0;do{const data=await api(`gallery?${new URLSearchParams({...albumQuery(id),offset:String(offset)})}`);photos.push(...data.entries.filter(e=>!e.directory).map(e=>({url:uri(id,'',e.name),name:e.name,info:m.title+' · '+info(m)})));offset=data.nextOffset;}while(offset && photos.length<1000);if(photos.length>=1000)break;}if(photos.length>=1000)toast('本次最多展示 1000 张图片');show(photos.slice(0,1000));}
 document.addEventListener('error',event=>{
  const img=event.target;if(!img.matches?.('.gallery-cover img,.folder-tile-cover img,.photo-tile img,.gallery-wall-item img,.gallery-cover-choices img'))return;
  const url=img.getAttribute('src');if(!url || img.dataset.mediaRetry===url)return;img.dataset.mediaRetry=url;img.alt='后台处理中…';
  waitGalleryMedia(url,{active:()=>img.isConnected&&img.getAttribute('src')===url}).then(()=>{if(img.isConnected&&img.getAttribute('src')===url)img.src=url;}).catch(()=>{if(img.isConnected){img.classList.add('image-unavailable');img.alt='媒体暂不可用，可查看原文件';}});
 },true);
 document.addEventListener('load',event=>{if(event.target.matches?.('.folder-tile-cover img'))event.target.parentElement.classList.add('has-cover');if(event.target.matches?.('.gallery-cover img')){const img=event.target;img.closest('.gallery-cover')?.classList.add('has-cover');if(img.parentElement.firstElementChild===img)img.parentElement.classList.toggle('portrait-first',img.naturalHeight>img.naturalWidth);}},true);
 document.addEventListener('change',event=>{const t=event.target;if(t.id==='gallery-sort'){sortMode=t.value;remember('sort',sortMode);render();return;}if(t.dataset.galleryAlbum){t.checked?selectedAlbums.add(t.dataset.galleryAlbum):selectedAlbums.delete(t.dataset.galleryAlbum);render();}if(t.dataset.galleryPhoto){const url=uri(album,folder,t.dataset.galleryPhoto);t.checked?selectedPhotos.set(url,{url,name:t.dataset.galleryPhoto,info:info(findAlbum(album))}):selectedPhotos.delete(url);t.closest('.photo-tile').classList.toggle('is-selected',t.checked);const button=$('[data-gallery="show-photos"]');if(button){button.textContent=`展示已选照片（${selectedPhotos.size}）`;button.disabled=!selectedPhotos.size;}}});
 document.addEventListener('input',event=>{if(event.target.id!=='gallery-search')return;search=event.target.value;const cursor=event.target.selectionStart;render();$('#gallery-search').focus();$('#gallery-search').setSelectionRange(cursor,cursor);});
 document.addEventListener('click',async event=>{const btn=event.target.closest('button');if(!btn)return;try{
  if(btn.dataset.galleryView){wallLimit=120;galleryView=btn.dataset.galleryView;remember('view',galleryView);render();return;}
  if(btn.hasAttribute('data-collection-folder')){collectionFolder=btn.dataset.collectionFolder;await loadFolderAlbums();return;}
  if(btn.dataset.galleryPin){const m=findAlbum(btn.dataset.galleryPin);if(m)await savePresentation(m,{pinned:!presentation(m).pinned});return;}
  if(btn.dataset.galleryArrange){const m=findAlbum(btn.dataset.galleryArrange);if(m)arrange(m);return;}
  if(btn.dataset.wallAlbum){const m=findAlbum(btn.dataset.wallAlbum),photos=summaryData.get(summaryKey(m))?.photos || [];show(photos.map(p=>({url:photoURL(m,p,'preview'),name:p.name,info:m.title})),Math.max(0,photos.findIndex(p=>p.relative===btn.dataset.wallPhoto)));return;}
  if(btn.dataset.galleryFilter){if(btn.dataset.galleryFilter==='folder')folderFilter=btn.dataset.filterValue;else if(btn.dataset.galleryFilter==='category')category=btn.dataset.filterValue;else tag=btn.dataset.filterValue;render();return;}
  if(btn.dataset.taxonomyTab){taxonomyKind=btn.dataset.taxonomyTab;taxonomyManager();return;}
  if(btn.dataset.taxonomyAction){taxonomyEditor(btn.dataset.taxonomyAction,btn.dataset.taxonomyName || '');return;}
  if(btn.hasAttribute('data-file-rename')){await fileAction('rename',btn.dataset.fileRename);return;}if(btn.hasAttribute('data-file-delete')){await fileAction('delete',btn.dataset.fileDelete);return;}
  if(btn.dataset.galleryOpen){await openAlbum(btn.dataset.galleryOpen);return;}if(btn.dataset.galleryEdit){edit(state().media.find(m=>m.id===btn.dataset.galleryEdit));return;}
  if(btn.dataset.galleryRegister){const m=findAlbum(btn.dataset.galleryRegister);if(m)edit({title:m.title,path:m.path,kind:'folder'});return;}
  if(btn.hasAttribute('data-gallery-folder')){await browse([folder,btn.dataset.galleryFolder].filter(Boolean).join('/'));return;}
  if(btn.hasAttribute('data-gallery-image')){const m=findAlbum(album);show([{url:uri(album,folder,btn.dataset.galleryImage),name:btn.dataset.galleryImage,info:info(m)}]);return;}
  const key=btn.dataset.gallery;
  if(key==='refresh-folders'){resetSummaries();await loadFolderAlbums();return;}
  if(key==='more-folders'){await loadFolderAlbums(true);return;}
  if(key==='more-wall'){wallLimit+=120;render();return;}
  if(key==='batch-start'){batchMode=true;render();return;}
  if(key==='batch-done'){batchMode=false;selectedAlbums.clear();render();return;}
  if(key==='taxonomy'){taxonomyManager();return;}
  if(key==='manage-root'){album=null;await folderChooser((path,files)=>picked(path,files));return;}if(['mkdir','upload'].includes(key)){await fileAction(key);return;}
  if(key==='retry-folders'){await loadFolderAlbums();return;}
  if(key==='refresh-authorization'){await recoverAuthorization();if(authState)await settings();return;}
  if(key==='reauthorize'){await authorize(state().settings.galleryRoot || '');return;}
  if(key==='choose-root'){const roots=await api('gallery-roots');if(roots.local)await settings();else await authorize();return;}if(key==='settings')await settings();if(key==='authorize')await authorize();if(key==='back'){album=null;requestId++;render();}if(key==='up')await browse(folder.split('/').slice(0,-1).join('/'));if(key==='more')await browse(folder,true);
  if(key==='select-albums'){rows().filter(m=>!m.container).forEach(m=>selectedAlbums.add(m.id));render();}if(key==='clear-albums'){selectedAlbums.clear();render();}if(key==='show-albums'){btn.disabled=true;try{await showAlbums();}finally{btn.disabled=false;}}
  if(key==='select-page'){entries.filter(e=>!e.directory).forEach(e=>{const url=uri(album,folder,e.name);selectedPhotos.set(url,{url,name:e.name,info:info(findAlbum(album))});});syncAlbumSelection();}if(key==='clear-photos'){selectedPhotos.clear();syncAlbumSelection();}if(key==='show-photos')show([...selectedPhotos.values()]);
 }catch(e){toast(e.message);}});
 function settingsHTML(){
  if(!manager())return '';
  const root=state().settings.galleryRoot;
  return `<article class="card"><h3>客片存储</h3><p>选择根文件夹后，有图片的子文件夹会以文件夹名称自动显示为客片；也可手动登记相册，补充客户、标签与权限。自动识别客片仅管理员和统筹可见。</p><div class="gallery-storage-row"><div class="gallery-storage-location"><small>照片存储目录</small><strong>${root?esc(root.replaceAll('\\','/').split('/').filter(Boolean).pop()):'尚未选择目录'}</strong></div>${admin()?'<button type="button" class="button primary" data-gallery="choose-root">▱ 选择目录</button>':''}</div><div class="card-actions">${admin()?'<button type="button" class="button" data-gallery="settings">查看已授权目录</button>':''}${root?'<button class="button" data-gallery="manage-root">管理照片文件</button>':''}</div>${!admin()?'<p class="hint">根文件夹由管理员设置。</p>':''}<p class="hint">原始照片不包含在业务备份中，请另行备份。</p></article>`;
 }
 function resetSession(){
  sessionGeneration++;
  if(authState){try{localStorage.removeItem(authorizationKey(authState));localStorage.removeItem(authorizationKey(authState,'result'));}catch{}}
  authState='';authRoot='';album=null;albumRoot=null;folder='';entries=[];folderAlbums=[];requestId++;albumSequence++;selectedAlbums.clear();selectedPhotos.clear();resetSummaries();if(viewer?.open)viewer.close();
 }
 return {html,editor,settingsHTML,headingActions:batchTools,refresh:refreshFolders,resetSession};
}

