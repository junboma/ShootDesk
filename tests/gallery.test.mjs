import test from 'node:test';
import assert from 'node:assert/strict';
import { createGallery, galleryAccessHelpHTML, authorizedRootSelection, waitGalleryMedia } from '../package/app/www/gallery.js';
const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
function fixture(api){
 const events={};
 globalThis.document={querySelectorAll:()=>[],addEventListener:(name,fn)=>{events[name]=fn;},querySelector:()=>null};
 globalThis.window={addEventListener:()=>{}};
 const state={media:[],settings:{galleryRoot:'/photos'},members:[],customers:[],bookings:[]};
 let manager=true;
 const gallery=createGallery({getState:()=>state,api,esc,toast:()=>{},reload:async()=>{},render:()=>{},manager:()=>manager,admin:()=>manager,ownMedia:()=>true});
 return {state,gallery,events,staff:()=>{manager=false;}};
}
const tick=()=>new Promise(resolve=>setImmediate(resolve));

test('照片墙只生成当前120张，加载更多后继续显示并保留所属图集',async()=>{
 let allowed=120;
 const photos=Array.from({length:250},(_,i)=>({relative:`${i}.jpg`,get name(){if(i>=allowed)throw Error('读取了窗口外的照片');return `${i}.jpg`;}}));
 const f=fixture(async route=>route.startsWith('gallery-albums')?{albums:[],nextOffset:0}:{photos,count:250,complete:true});
 f.state.media=[{id:'a',title:'边界图集',kind:'folder',path:'/photos/a'}];
 f.gallery.html();await tick();
 await f.events.click({target:{closest:()=>({dataset:{galleryView:'photos'},hasAttribute:()=>false})}});
 let html=f.gallery.html();assert.equal((html.match(/所属图集/g)||[]).length,120);assert.match(html,/加载更多照片/);
 allowed=240;await f.events.click({target:{closest:()=>({dataset:{gallery:'more-wall'},hasAttribute:()=>false})}});
 html=f.gallery.html();assert.equal((html.match(/所属图集/g)||[]).length,240);
 allowed=250;await f.events.click({target:{closest:()=>({dataset:{gallery:'more-wall'},hasAttribute:()=>false})}});
 html=f.gallery.html();assert.equal((html.match(/所属图集/g)||[]).length,250);assert.doesNotMatch(html,/加载更多照片/);
 f.gallery.resetSession();
});

test('同批图集摘要合并重绘，退出会话取消延迟重绘',async()=>{
 const events={};let renders=0;
 globalThis.document={querySelector:s=>s==='[data-gallery-view]'?{}:null,querySelectorAll:()=>[],addEventListener:(name,fn)=>events[name]=fn};globalThis.window={addEventListener(){}};
 const state={settings:{},media:[],members:[],customers:[],bookings:[]};
 const gallery=createGallery({getState:()=>state,api:async()=>({photos:[],count:0,complete:true}),esc,render:()=>renders++,manager:()=>false,admin:()=>false,ownMedia:()=>false});
 gallery.html();await tick();renders=0;
 state.media=[1,2,3].map(i=>({id:String(i),title:String(i),kind:'folder'}));
 gallery.html();await new Promise(resolve=>setTimeout(resolve,30));assert.equal(renders,1);
 state.media.push({id:'4',title:'4',kind:'folder'});gallery.html();await tick();gallery.resetSession();await new Promise(resolve=>setTimeout(resolve,30));assert.equal(renders,1);
});

test('目录请求延迟返回时，不覆盖后来打开的预约表单',async()=>{
 const events={},elements=new Map();let finish,opens=0;
 const element=selector=>{if(!elements.has(selector))elements.set(selector,{addEventListener(){}});return elements.get(selector);};
 const body=element('#dialog-body'),editor=element('#editor');body.firstElementChild={id:'original'};editor.open=false;
 globalThis.document={querySelector:element,querySelectorAll:()=>[],addEventListener:(name,fn)=>events[name]=fn};globalThis.window={addEventListener(){}};
 const state={settings:{galleryRoot:'/photos'},media:[],members:[],customers:[],bookings:[]};
 const gallery=createGallery({getState:()=>state,api:()=>new Promise(resolve=>finish=resolve),esc,toast(){},render(){},manager:()=>true,admin:()=>true,openEditor(){opens++;}});
 gallery.editor();await tick();
 const bookingDraft={title:'正在填写的预约'};body.firstElementChild=bookingDraft;editor.open=true;
 finish({path:'/photos',entries:[],nextOffset:0});await tick();
 assert.equal(opens,0);assert.equal(body.firstElementChild,bookingDraft);
});

test('整批上传始终携带最初选择的目标，即使刷新取得新根目录',async()=>{
 const events={},elements=new Map(),writes=[];let upload;
 const element=selector=>{if(!elements.has(selector))elements.set(selector,{addEventListener(){}});return elements.get(selector);};
 globalThis.document={querySelector:element,querySelectorAll:()=>[],addEventListener:(n,fn)=>events[n]=fn,createElement:()=>upload={click(){},files:[{name:'a.jpg',size:20},{name:'b.jpg',size:20}]}};globalThis.window={addEventListener(){}};
 const state={settings:{galleryRoot:'/photos'},media:[],members:[],customers:[],bookings:[]};
 const gallery=createGallery({getState:()=>state,api:async(route,method,body)=>{if(route==='gallery-files')writes.push({...body});return {path:'/photos',entries:[],nextOffset:0};},esc,toast(){},reload:async()=>state.settings.galleryRoot='/changed',render(){},manager:()=>true,admin:()=>true,openEditor(){}});
 gallery.editor();await tick();
 await events.click({target:{closest:()=>({dataset:{gallery:'upload'},hasAttribute:()=>false})}});await upload.onchange();
 assert.equal(writes.length,2);
 for(const body of writes){assert.equal(body.expectedRoot,'/photos');assert.equal(body.expectedPath,'/photos');assert.equal(body.expectedSelection,'null');}
});

test('宿主 SDK 握手超时后提供系统授权链接，不绕过后端也不直接保存目录',async()=>{
 const events={},messages=[],calls=[];let html='';
 const previousStorage=globalThis.localStorage,previousLocation=globalThis.location;
 const saved=new Map();globalThis.localStorage={getItem:k=>saved.get(k)??null,setItem:(k,v)=>saved.set(k,v),removeItem:k=>saved.delete(k)};globalThis.location={origin:'https://nas.test'};
 try{
  globalThis.document={querySelector:()=>null,querySelectorAll:()=>[],addEventListener:(n,fn)=>events[n]=fn};globalThis.window={addEventListener(){}};
  const state={settings:{galleryRoot:'/photos'},user:{memberId:'admin'},media:[],members:[],customers:[],bookings:[]};
  createGallery({getState:()=>state,api:async(route,method,body)=>{calls.push({route,method,body});return {};},esc,toast:m=>messages.push(m),reload:async()=>{},render(){},manager:()=>true,admin:()=>true,openEditor:(title,body)=>html=title+body,folderSDK:()=>({initPromise:Promise.reject(Object.assign(Error('Connection timed out after 1500ms'),{code:'ConnectionTimeout'}))})});
  await events.click({target:{closest:()=>({dataset:{gallery:'reauthorize'},hasAttribute:()=>false})}});
  assert.match(html,/宿主连接超时/);assert.match(html,/app-auth\/authorize-shared-file/);assert.match(html,/打开系统授权页面/);
  assert.equal(calls.filter(c=>c.route==='settings').length,0);assert.equal(state.settings.galleryRoot,'/photos');assert.doesNotMatch(messages.join(),/Connection timed out/);
 }finally{if(previousStorage===undefined)delete globalThis.localStorage;else globalThis.localStorage=previousStorage;if(previousLocation===undefined)delete globalThis.location;else globalThis.location=previousLocation;}
});

test('重新授权已知目录成功但未返回路径时，由后端复核而不误报取消',async()=>{
 for(const granted of [true,false]){
  const events={},calls=[],messages=[];
  globalThis.document={querySelector:()=>null,querySelectorAll:()=>[],addEventListener:(n,fn)=>events[n]=fn};globalThis.window={addEventListener(){}};
  const state={settings:{galleryRoot:'/photos'},media:[],members:[],customers:[],bookings:[]};
  createGallery({getState:()=>state,api:async(route,method,body)=>{calls.push({route,method,body});if(route==='settings'&&!granted)throw Error('根文件夹尚未授权或授权已撤销');return {albums:[],nextOffset:0};},esc,toast:m=>messages.push(m),reload:async()=>{},render(){},manager:()=>true,admin:()=>true,folderSDK:async()=>({isStandaloneWeb:false,authorizeSharedFile:async()=>({code:0,data:[]})})});
  await events.click({target:{closest:()=>({dataset:{gallery:'reauthorize'},hasAttribute:()=>false})}});
  assert.equal(calls.filter(c=>c.route==='settings').length,1,'成功回执没有路径也应验证已知目录');
  assert.doesNotMatch(messages.join(),/未选择授权目录/);
  assert.equal(messages.some(m=>m==='客片目录已授权并保存'),granted);
 }
});

test('选择新目录成功但没有返回路径时刷新已授权目录供确认，不覆盖原设置',async()=>{
 const events={},messages=[],calls=[];let html='';
 globalThis.document={querySelector:()=>null,querySelectorAll:()=>[],addEventListener:(n,fn)=>events[n]=fn};globalThis.window={addEventListener(){}};
 const state={settings:{galleryRoot:'/old'},media:[],members:[],customers:[],bookings:[]};
 createGallery({getState:()=>state,api:async(route,method,body)=>{calls.push({route,method,body});return {paths:['/new'],labels:{'/new':'新目录'},local:false};},esc,toast:m=>messages.push(m),reload:async()=>{},render(){},manager:()=>true,admin:()=>true,openEditor:(title,body)=>html=body,field:(label,body)=>label+body,select:()=>'<select></select>',folderSDK:async()=>({isStandaloneWeb:false,pickSharedFile:async()=>({code:0})})});
 await events.click({target:{closest:()=>({dataset:{gallery:'choose-root'},hasAttribute:()=>false})}});
 assert.match(html,/已授权根文件夹/);assert.equal(calls.filter(c=>c.route==='settings').length,0);assert.equal(state.settings.galleryRoot,'/old');
 assert.doesNotMatch(messages.join(),/未选择授权目录/);
});

test('等待 SDK 初始化后识别独立浏览器，并恢复没有 opener 的授权结果',async()=>{
 const events={},windowEvents={},saved=new Map(),calls=[],toasts=[];
 globalThis.document={querySelector:()=>null,querySelectorAll:()=>[],addEventListener:(n,fn)=>events[n]=fn};
 globalThis.window={addEventListener:(n,fn)=>windowEvents[n]=fn};
 globalThis.localStorage={getItem:k=>saved.get(k)??null,setItem:(k,v)=>saved.set(k,v),removeItem:k=>saved.delete(k)};
 globalThis.location={origin:'https://nas.test'};
 const sdk={isStandaloneWeb:false,pickSharedFile:async()=>{throw Error('错误地调用了宿主接口');},openAppAuth:async(method,args)=>calls.push({method,args})};
 sdk.initPromise=new Promise(resolve=>setImmediate(()=>{sdk.isStandaloneWeb=true;resolve();}));
 const state={settings:{galleryRoot:'/old'},media:[],members:[],customers:[],bookings:[]};
 createGallery({getState:()=>state,api:async(route,method,body)=>{if(route==='gallery-roots')return {local:false,paths:[]};if(route==='settings'){calls.push({route,body});state.settings.galleryRoot=body.galleryRoot;}return {albums:[],nextOffset:0};},esc,toast:m=>toasts.push(m),reload:async()=>{},render(){},manager:()=>true,admin:()=>true,folderSDK:()=>sdk});
 await events.click({target:{closest:()=>({dataset:{gallery:'choose-root'},hasAttribute:()=>false})}});
 assert.equal(calls[0]?.method,'pickSharedFile',toasts.join());
 const result={appName:'lumotionflow',method:'pickSharedFile',state:calls[0].args.state,status:'success',path:['/new']};
 saved.set('lumotionflow-folder-auth-result:'+result.state,JSON.stringify(result));
 globalThis.document.querySelector=selector=>selector==='#editor'?{open:true}:selector==='#dialog-title'?{textContent:'编辑客户'}:null;
 await windowEvents.focus();assert.equal(state.settings.galleryRoot,'/old','授权回调不能关闭或覆盖其他表单');
 globalThis.document.querySelector=()=>null;
 await windowEvents.focus();assert.equal(state.settings.galleryRoot,'/new');
 // Delivery through a second channel cannot trigger another settings write.
 await windowEvents.message({origin:location.origin,data:{type:'lumotionflow-folder-auth',result}});
 assert.equal(calls.filter(c=>c.route==='settings').length,1);
 delete globalThis.localStorage;delete globalThis.location;
});

test('新建文件夹保存后进入新目录，上传选片保留目录并以文件夹名命名',async()=>{
 const events={},elements=new Map(),calls=[];let html='',save,upload,picking=false;
 const element=s=>{if(s==='[data-picker-count]'&&!picking)return null;if(!elements.has(s))elements.set(s,{addEventListener(){}});return elements.get(s);};
 globalThis.document={querySelector:element,querySelectorAll:()=>[],addEventListener:(n,fn)=>events[n]=fn,createElement:()=>upload={click(){},files:[{name:'a.jpg',size:20}]}};
 globalThis.window={addEventListener(){}};
 const state={settings:{galleryRoot:'/photos'},media:[],members:[],customers:[],bookings:[]};
 const gallery=createGallery({getState:()=>state,api:async(route,method,body)=>{calls.push({route,body});if(route.startsWith('gallery?')){const folder=new URLSearchParams(route.split('?')[1]).get('folder');return {path:'/photos'+(folder?'/'+folder:''),entries:[],nextOffset:0};}return {};},esc,toast(){},reload:async()=>{},render(){},manager:()=>true,admin:()=>true,ownMedia:()=>true,openEditor:(title,body,fn)=>{html=body;save=fn;picking=title==='选择客片照片 / 文件夹';},field:()=>'',input:()=>'',select:()=>'',textarea:()=>'',maps:{fields:()=>'',bind(){},read:()=>null}});
 const click=action=>events.click({target:{closest:()=>({dataset:{gallery:action},hasAttribute:()=>false})}});
 gallery.editor();await tick();await click('mkdir');
 const form=new FormData();form.set('name','新疆');const after=await save(form);
 assert.equal(typeof after,'function','目录创建后需在保存并关闭表单后恢复选片器');await after();
 assert.match(html,/当前：photos \/ 新疆/);assert.doesNotMatch(html,/当前：\/photos/);
 await click('upload');await upload.onchange();
 assert.equal(calls.find(c=>c.body?.action==='upload').body.folder,'新疆');
 element('[data-use-photos]').onclick();
 const mediaForm=new FormData();mediaForm.set('title','新疆');mediaForm.set('tagsText','');await save(mediaForm);
 const saved=calls.find(c=>c.route==='media');assert.equal(saved.body.path,'/photos/新疆');assert.deepEqual(saved.body.files,['a.jpg']);
});

test('已登记的根目录精选照片不遮蔽子文件夹，卡片显示所属文件夹',async()=>{
 const f=fixture(async()=>({albums:[{id:'directory:新疆',directory:'新疆',title:'新疆',path:'/photos/新疆',automatic:true,kind:'folder'}],nextOffset:0}));
 f.state.media=[{id:'old',title:'精选客片',kind:'folder',path:'/photos',files:['old.jpg']},{id:'saved',title:'旅行精选',kind:'folder',path:'/photos/旅行',files:['a.jpg']}];
 f.gallery.html();await tick();const html=f.gallery.html();assert.match(html,/data-gallery-open="directory:新疆"/);assert.match(html,/文件夹：旅行/);
 await f.events.click({target:{closest:()=>({dataset:{galleryFilter:'folder',filterValue:'旅行'},hasAttribute:()=>false})}});
 const filtered=f.gallery.html();assert.match(filtered,/data-gallery-open="saved"/);assert.doesNotMatch(filtered,/data-gallery-open="old"|data-gallery-open="directory:新疆"/);
});

test('系统选择目录成功后直接保存并刷新，取消不修改配置',async()=>{
 for(const success of [true,false]){
  const events={},calls=[];let dialogs=0;
  globalThis.document={querySelector:()=>null,querySelectorAll:()=>[],addEventListener:(name,fn)=>{events[name]=fn;}};
  globalThis.window={addEventListener(){}};
  const state={settings:{galleryRoot:'/photos/old'},media:[],members:[],customers:[],bookings:[]};
  const gallery=createGallery({getState:()=>state,api:async(route,method,body)=>{calls.push({route,method,body});if(route==='gallery-roots')return {paths:[],local:false};if(route==='settings'){state.settings.galleryRoot=body.galleryRoot;return {};}return {albums:[],nextOffset:0};},esc,toast:()=>{},reload:async()=>{},render:()=>{},manager:()=>true,admin:()=>true,openEditor:()=>dialogs++,folderSDK:async()=>({isStandaloneWeb:false,pickSharedFile:async()=>success?{code:0,data:['/photos/new']}:{code:1,msg:'已取消'}})});
  assert.match(gallery.settingsHTML(),/选择目录/);
  await events.click({target:{closest:()=>({dataset:{gallery:'choose-root'},hasAttribute:()=>false})}});
  const saves=calls.filter(c=>c.route==='settings');assert.equal(saves.length,success?1:0);
  assert.equal(state.settings.galleryRoot,success?'/photos/new':'/photos/old');assert.equal(dialogs,0);
 }
});

test('上传后仅显示并自动选择本次成功上传的照片，保存不混入旧照片',async()=>{
 const events={},elements=new Map();let html='',submit,uploadInput;const calls=[];
 const element=selector=>{if(!elements.has(selector))elements.set(selector,{addEventListener(){}});return elements.get(selector);};
 globalThis.document={addEventListener:(name,fn)=>{events[name]=fn;},querySelector:element,querySelectorAll:()=>[],createElement:()=>{uploadInput={click(){},files:[{name:'new-a.jpg',size:14000000},{name:'new-b.jpg',size:200}]};return uploadInput;}};
 globalThis.window={addEventListener(){}};
 const state={settings:{galleryRoot:'/photos'},media:[],members:[],customers:[],bookings:[]};
 const gallery=createGallery({getState:()=>state,api:async(route,method,body)=>{calls.push({route,method,body});return route.startsWith('gallery?')?{path:'/photos',entries:[{name:'old.jpg'}],nextOffset:0}:{};},esc,toast:()=>{},reload:async()=>{},render:()=>{},manager:()=>true,admin:()=>true,ownMedia:()=>true,openEditor:(title,body,save)=>{html=body;submit=save;},field:()=>'',input:()=>'',select:()=>'',textarea:()=>'',maps:{fields:()=>'',bind(){},read:()=>null}});
 gallery.editor();await tick();assert.doesNotMatch(html,/old\.jpg/);assert.match(html,/选择已有照片/);
 await element('[data-picker-existing]').onclick();assert.match(html,/old\.jpg/);
 await events.click({target:{closest:()=>({dataset:{gallery:'upload'},hasAttribute:()=>false})}});
 await uploadInput.onchange();
 assert.doesNotMatch(html,/old\.jpg/);assert.match(html,/new-a\.jpg/);assert.match(html,/new-b\.jpg/);
 assert.equal(element('[data-use-photos]').textContent,'使用已选照片（2）');
 element('[data-use-photos]').onclick();assert.match(html,/已选择 2 张照片/);
 const form=new FormData();form.set('title','新客片');form.set('tagsText','');await submit(form);
 const saved=calls.find(call=>call.route==='media');assert.deepEqual(saved.body.files,['new-a.jpg','new-b.jpg']);assert.equal(saved.body.path,'/photos');
 gallery.editor();await tick();assert.doesNotMatch(html,/old\.jpg|new-a\.jpg|new-b\.jpg/);assert.equal(element('[data-use-photos]').textContent,'使用已选照片（0）');
});

test('后台媒体处理中只发 HEAD 查询，完成后才加载缓存，遵守重试间隔',async()=>{
 const codes=[202,503,200],requests=[],delays=[];
 const url='/api/gallery?file=a.jpg&view=thumb';
 const result=await waitGalleryMedia(url,{fetcher:async(url,options)=>{requests.push({url,...options});return {status:codes.shift(),headers:new Headers({'Retry-After':'2'})};},delay:async ms=>delays.push(ms)});
 assert.equal(result,url);assert.deepEqual(delays,[2000,2000]);assert.equal(requests.length,3);
 assert.ok(requests.every(r=>r.method==='HEAD'&&r.credentials==='same-origin'));
});

test('媒体权限失效与处理失败立即结束重试，退出视图后停止查询',async()=>{
 for(const status of [403,404,422]){
  let count=0;
  await assert.rejects(waitGalleryMedia('/media',{fetcher:async()=>{count++;return {status};}}),/媒体不可用/);
  assert.equal(count,1);
 }
 let count=0;
 await assert.rejects(waitGalleryMedia('/media',{active:()=>false,fetcher:async()=>count++}),/后台处理中/);
 assert.equal(count,0);
});

test('授权失败提供直接修复入口，非管理员不显示授权按钮，未授权路径不被回填',()=>{
 const html=galleryAccessHelpHTML('根文件夹尚未授权或授权已撤销 <x>',true,esc);
 assert.match(html,/data-gallery="reauthorize"/);assert.match(html,/&lt;x&gt;/);assert.match(html,/当前飞牛账号/);
 assert.doesNotMatch(galleryAccessHelpHTML('根文件夹尚未授权',false,esc),/data-gallery="reauthorize"/);
 assert.equal(authorizedRootSelection(['/photos'],'/private').selected,'');
 assert.equal(authorizedRootSelection(['/photos'],'/photoshoot').selected,'');
 assert.deepEqual(authorizedRootSelection(['/photos'],'/photos/wedding'),{paths:['/photos','/photos/wedding'],selected:'/photos/wedding'});
 assert.equal(authorizedRootSelection(['/photos','/new'],'/private','/new').selected,'/new');
 const filesystem=galleryAccessHelpHTML('应用无法打开客片目录，请检查目录权限、挂载状态及应用日志',true,esc);
 assert.doesNotMatch(filesystem,/data-gallery="reauthorize"/);
 assert.doesNotMatch(filesystem,/尚未授权|授权已撤销/);
});

test('旧分类统一作为标签展示与筛选，不再出现分类控件',async()=>{
 const f=fixture(async()=>({albums:[],nextOffset:0}));
 f.state.media=[{id:'a',title:'客片',kind:'album',category:'婚纱照',tags:['婚纱照','外景']},{id:'b',title:'旅行',kind:'album',tags:['旅拍']}];
 f.gallery.html();await tick();
 let html=f.gallery.html();assert.match(html,/标签管理/);assert.doesNotMatch(html,/分类与标签管理|data-gallery-filter="category"|未分类/);
 assert.match(html,/data-gallery-filter="tag" data-filter-value="婚纱照"/);
 await f.events.click({target:{closest:()=>({dataset:{galleryFilter:'tag',filterValue:'婚纱照'},hasAttribute:()=>false})}});
 html=f.gallery.html();assert.match(html,/data-gallery-open="a"/);assert.doesNotMatch(html,/data-gallery-open="b"/);
});

test('自动刷新保留当前图集，成功后发现新文件夹',async()=>{
 let fail=false,version=0;
 const f=fixture(async()=>{if(fail)throw Error('暂时离线');return {albums:[{id:'directory:'+version,title:'目录'+version,directory:String(version),kind:'folder',automatic:true}],nextOffset:0};});
 f.gallery.html();await tick();assert.match(f.gallery.html(),/目录0/);
 fail=true;await f.gallery.refresh();assert.match(f.gallery.html(),/目录0/);assert.match(f.gallery.html(),/重试/);
 fail=false;version=1;await f.gallery.refresh();assert.match(f.gallery.html(),/目录1/);assert.doesNotMatch(f.gallery.html(),/目录0/);
});
test('文件夹客片使用专用目录请求，显示名称并可登记，不显示直接文件删除操作',async()=>{
 const calls=[];
 const f=fixture(async route=>{calls.push(route);return route.startsWith('gallery-albums')?{albums:[{id:'directory:婚礼 #1',directory:'婚礼 #1',title:'婚礼 #1',path:'/photos/婚礼 #1',automatic:true,kind:'folder'}],nextOffset:20}:{entries:[{name:'a.png',version:'v1'}],nextOffset:0};});
 f.gallery.html();await tick();
 const html=f.gallery.html();
 assert.match(html,/婚礼 #1/);assert.match(html,/登记信息/);assert.match(html,/继续识别文件夹/);assert.match(html,/图集/);
 assert.doesNotMatch(html,/data-gallery-edit=/);
 const button={dataset:{galleryOpen:'directory:婚礼 #1'},hasAttribute:()=>false};
 await f.events.click({target:{closest:()=>button}});
 assert.ok(calls.some(route=>route.startsWith('gallery?directory=')));
 assert.match(f.gallery.html(),/a.png/);assert.doesNotMatch(f.gallery.html(),/data-file-delete/);
 f.staff();assert.doesNotMatch(f.gallery.html(),/婚礼 #1/);
});
test('更换根目录立即清空旧客片，过期请求不能写入新目录列表',async()=>{
 const pending=[];
 const f=fixture(()=>new Promise(resolve=>pending.push(resolve)));
 f.gallery.html();await tick();
 f.state.settings.galleryRoot='/new';f.gallery.html();await tick();
 pending[0]({albums:[{id:'old',title:'旧根目录照片',automatic:true,kind:'folder'}],nextOffset:0});await tick();
 assert.doesNotMatch(f.gallery.html(),/旧根目录照片/);
 pending[1]({albums:[{id:'new',title:'新客片',directory:'新客片',automatic:true,kind:'folder'}],nextOffset:0});await tick();
 assert.match(f.gallery.html(),/新客片/);
 f.state.settings.galleryRoot='';assert.doesNotMatch(f.gallery.html(),/新客片/);await tick();
});
test('手动登记相册优先，文件夹名转义，失败后允许刷新',async()=>{
 let failed=true;
 const f=fixture(async()=>{if(failed)throw Error('目录授权已撤销');return {albums:[{id:'directory:x',directory:'<x>',title:'<x>',path:'/photos/x',automatic:true,kind:'folder'}],nextOffset:0};});
 f.gallery.html();await tick();assert.match(f.gallery.html(),/目录授权已撤销/);
 failed=false;
 await f.events.click({target:{closest:()=>({dataset:{gallery:'refresh-folders'},hasAttribute:()=>false})}});
 assert.match(f.gallery.html(),/&lt;x&gt;/);assert.doesNotMatch(f.gallery.html(),/<x>/);
 f.state.media=[{id:'saved',title:'已登记',path:'/photos/x',kind:'folder'}];
 const html=f.gallery.html();assert.match(html,/已登记/);assert.doesNotMatch(html,/data-gallery-register=/);
});

test('拼图按照片数量排版，计数准确，照片视图保留所属图集入口',async()=>{
 const photos=Array.from({length:6},(_,i)=>({name:`${i+1}.jpg`,relative:`${i+1}.jpg`,version:'v'}));
 const f=fixture(async route=>route.startsWith('gallery-albums')?{albums:[{id:'directory:客片',directory:'客片',title:'客片',path:'/photos/客片',kind:'folder',automatic:true}],nextOffset:0}:{photos,count:6,complete:true,displayKey:'a'.repeat(64)});
 f.gallery.html();await tick();f.gallery.html();await tick();
 let html=f.gallery.html();assert.match(html,/collage-4/);assert.match(html,/共6 张/);assert.equal((html.match(/alt="[1-6]\.jpg"/g)||[]).length,4);
 await f.events.click({target:{closest:()=>({dataset:{galleryView:'photos'},hasAttribute:()=>false})}});
 html=f.gallery.html();assert.equal((html.match(/所属图集/g)||[]).length,6);assert.match(html,/data-wall-photo="6.jpg"/);
});

test('置顶优先于名称和手动顺序，操作提交独立接口并保留其他设置',async()=>{
 const calls=[];const ka='a'.repeat(64),kb='b'.repeat(64);
 const f=fixture(async(route,method,body)=>{calls.push({route,body});if(route==='gallery-presentation')return {};return {albums:[],nextOffset:0,photos:[],count:0,complete:true};});
 f.state.media=[{id:'a',title:'A',kind:'folder',path:'/photos/a',displayKey:ka},{id:'b',title:'B',kind:'folder',path:'/photos/b',displayKey:kb}];
 f.state.settings.galleryPresentation={[ka]:{rank:10},[kb]:{pinned:true,rank:20}};
 f.gallery.html();await tick();let html=f.gallery.html();
 assert.ok(html.indexOf('data-gallery-open="b"')<html.indexOf('data-gallery-open="a"'));
 f.events.change({target:{id:'gallery-sort',value:'name'}});html=f.gallery.html();assert.ok(html.indexOf('data-gallery-open="b"')<html.indexOf('data-gallery-open="a"'));
 // Verify the independent pin mutation.
 globalThis.document.querySelector=()=>null;
 await f.events.click({target:{closest:()=>({dataset:{galleryPin:'b'},hasAttribute:()=>false})}}).catch(()=>{});
 const sent=calls.find(c=>c.route==='gallery-presentation');assert.deepEqual(sent.body,{media:'b',pinned:false});
 f.state.settings.galleryPresentation[kb].pinned=false;f.state.settings.galleryPresentation[ka].rank=30;
 f.events.change({target:{id:'gallery-sort',value:'manual'}});html=f.gallery.html();assert.ok(html.indexOf('data-gallery-open="b"')<html.indexOf('data-gallery-open="a"'));
});

test('年月目录是分组入口，不请求拼图摘要；手动图集不遮蔽年份入口',async()=>{
 const calls=[];const f=fixture(async route=>{calls.push(route);return {albums:[{id:'directory:2026年',directory:'2026年',title:'2026年',path:'/photos/2026年',kind:'folder',container:true,automatic:true}],nextOffset:0};});
 f.state.media=[{id:'saved',title:'小林',kind:'folder',path:'/photos/2026年/12月/小林'}];
 f.gallery.html();await tick();let html=f.gallery.html();assert.match(html,/按年月浏览/);await tick();
 assert.ok(!html.includes('class="gallery-breadcrumb"'));
 assert.ok(!calls.some(route=>route.includes('directory=2026')&&route.includes('summary')));
 await f.events.click({target:{closest:()=>({dataset:{galleryOpen:'directory:2026年'},hasAttribute:()=>false})}});
 assert.ok(calls.some(route=>route.includes('parent=2026')));
 html=f.gallery.html();assert.ok(html.includes('class="gallery-breadcrumb"'));assert.ok(html.includes('data-collection-folder=""'));
});

test('手动封面顺序优先，缺失照片自动补位',async()=>{
 const key='a'.repeat(64),photos=[1,2,3,4,5].map(i=>({name:`${i}.jpg`,relative:`${i}.jpg`}));
 const f=fixture(async route=>route.startsWith('gallery-albums')?{albums:[],nextOffset:0}:{photos,count:5,complete:true,displayKey:key});
 f.state.media=[{id:'a',title:'客片',path:'/photos/a',kind:'folder'}];f.state.settings.galleryPresentation={[key]:{covers:['5.jpg','missing.jpg','3.jpg']}};
 f.gallery.html();await tick();f.gallery.html();await tick();const html=f.gallery.html();
 const alts=[...html.matchAll(/alt="(\d.jpg)"/g)].map(m=>m[1]);assert.deepEqual(alts,['5.jpg','3.jpg','1.jpg']);
});
