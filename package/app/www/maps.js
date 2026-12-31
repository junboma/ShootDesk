import {createAuthorizationState} from './fnos-authorization.js';
export function createMaps({getState,api,openEditor,field,input,esc,admin,toast,editor}) {
 const BASE='/app/lumotionflow';
 let picker=null;
 const pointFrom=value=>{try{return value?JSON.parse(value):null;}catch{return null;}};
 const navigation=p=>`https://uri.amap.com/marker?position=${p.lng},${p.lat}&name=${encodeURIComponent(p.name || p.address || '拍摄地点')}&coordinate=gaode&callnative=0`;
 function fields(b={},editable=true){
  const p=b.locationPoint;
  return `<div class="field full map-location-field"><span>拍摄地点</span>${input('location',b.location,'text','maxlength="200" aria-label="拍摄地点" placeholder="输入地址，或通过地图选点"')}${input('locationPoint',p?JSON.stringify(p):'','hidden')}<div class="map-location-actions">${editable?'<button type="button" class="button small" data-map-pick>地图选点</button>':''}<a class="button small" data-map-navigation href="${p?esc(navigation(p)):'#'}" target="_blank" rel="noopener noreferrer" ${p?'':'hidden'}>查看地图 / 导航 ↗</a><small class="hint" data-map-location-hint>${p?'已保存地图位置 · 高德坐标':getState().mapConfigured?'支持地点搜索、地图点选，也可手动填写。':'尚未配置地图，可先手动填写；管理员可在设置与备份中配置。'}</small></div></div>`;
 }
 function bind(){
  const root=document.querySelector('#dialog-body .map-location-field'); if(!root)return;
  const session=editor?.token(),active=()=>!editor||editor.isCurrent(session);
  editor?.onDispose(()=>{picker?.close();});
  const address=root.querySelector('[name=location]'),hidden=root.querySelector('[name=locationPoint]'),hint=root.querySelector('[data-map-location-hint]'),link=root.querySelector('[data-map-navigation]');
  address.addEventListener('input',()=>{hidden.value='';link.hidden=true;hint.textContent='地址已手动修改，可重新选点保存地图位置。';});
  root.querySelector('[data-map-pick]')?.addEventListener('click',()=>{
   if(!getState().mapConfigured){hint.textContent='请管理员先在“设置与备份 → 高德地图”填写 Key 和安全密钥。当前可手动填写地点。';return;}
   let token;
   try { token=createAuthorizationState(); }
   catch { hint.textContent='当前浏览器无法创建安全的地图会话，请更新浏览器后重新打开。';return; }
   picker?.close();picker?.remove();
   const dialog=document.createElement('dialog');picker=dialog;dialog.className='map-picker-dialog';
   dialog.innerHTML='<header><div><strong>选择拍摄地点</strong><small>搜索地点或点击地图选点，确认后回填预约。</small></div><button type="button" class="button small">关闭</button></header><iframe title="高德地图选点" referrerpolicy="no-referrer"></iframe>';
   const frame=dialog.querySelector('iframe');
   const cleanup=()=>{window.removeEventListener('message',receive);frame.src='about:blank';dialog.remove();if(picker===dialog)picker=null;};
   const receive=event=>{
    if(!active())return;
    if(event.origin!==location.origin || event.source!==frame.contentWindow)return;
    if(event.data?.type==='lumotionflow-map-ready'){frame.contentWindow.postMessage({type:'lumotionflow-map-init',token,point:pointFrom(hidden.value),query:address.value},location.origin);return;}
    if(event.data?.type!=='lumotionflow-map-selected' || event.data.token!==token)return;
    const p=event.data.point;
    if(!p || !Number.isFinite(p.lng) || !Number.isFinite(p.lat) || Math.abs(p.lng)>180 || Math.abs(p.lat)>90 || typeof p.address!=='string' || typeof p.name!=='string')return;
    const value={lng:p.lng,lat:p.lat,name:(p.name.trim()==='地图选点'?'':p.name.trim()).slice(0,100),address:p.address.trim().slice(0,200),coordinateSystem:'GCJ-02'};
    if(!value.name && !value.address)value.address=`坐标 ${value.lng.toFixed(6)}, ${value.lat.toFixed(6)}`;
    hidden.value=JSON.stringify(value);address.value=(value.address.includes(value.name)?value.address:[value.name,value.address].filter(Boolean).join(' · ')).slice(0,200);
    link.href=navigation(value);link.hidden=false;hint.textContent='已选择地图位置 · 保存预约后生效';dialog.close();
   };
   window.addEventListener('message',receive);dialog.addEventListener('close',cleanup,{once:true});dialog.querySelector('button').addEventListener('click',()=>dialog.close());
   try { document.body.append(dialog);frame.src=BASE+'/api/maps/picker';dialog.showModal(); }
   catch { cleanup();hint.textContent='无法打开地图窗口，请更新浏览器或重新打开应用后重试。'; }
  });
 }
 function read(data){return pointFrom(data.get('locationPoint'));}
 function settingsHTML(){return `<article class="card"><h3>高德地图</h3><p>预约可搜索拍摄地点、地图选点并保存位置，详情可打开导航。</p><p class="hint">${getState().mapConfigured?'已配置 · 默认城市：'+esc(getState().settings.amapCity || '全国'):'尚未配置，当前可手动填写拍摄地点。'} · Key ${getState().mapKeyConfigured?'·':'空'} · 安全密钥 ${getState().mapSecretConfigured?'·':'空'}</p>${admin()?'<div class="card-actions"><button class="button" type="button" data-map-settings>配置高德地图</button><a class="button" href="https://console.amap.com/dev/key/app" target="_blank" rel="noopener noreferrer">申请高德 Key ↗</a></div>':'<p class="hint">由管理员配置地图服务。</p>'}</article>`;}
 document.addEventListener('click',event=>{
  if(!event.target.closest('[data-map-settings]') || !admin())return;
  const s=getState().settings;
  openEditor('高德地图配置',`<div class="banner info">在高德开放平台创建“Web端（JS API）”Key，并设置允许访问的域名。已保存的 Web端 Key 会显示原值；安全密钥不回显。Key 或安全密钥留空均表示保留。地点搜索使用“天气与地点搜索”中单独配置的Web服务Key，不使用这里的JS Key。</div><p><a href="https://console.amap.com/dev/key/app" target="_blank" rel="noopener noreferrer">前往高德控制台申请 Web端（JS API）Key ↗</a></p><div class="form-grid">${field('Web端（JS API）Key',input('amapKey',s.amapKey || '','text',`maxlength="128" autocomplete="off" placeholder="${getState().mapKeyConfigured?'· 已保存':''}"`),true)}${field('安全密钥（securityJsCode）',input('amapSecurityCode','','password',`maxlength="128" autocomplete="new-password" placeholder="${getState().mapSecretConfigured?'********************************':''}"`),true)}${field('默认城市',input('amapCity',s.amapCity,'text','maxlength="60" placeholder="例如：杭州；留空为全国"'),true)}<label class="staff-choice full"><input type="checkbox" name="clearMapSecurityCode">清除已保存的安全密钥并停用地图</label><p class="hint full">浏览器与 NAS 均需联网。打开选点地图时会连接高德；搜索词和选点坐标将发送给高德以获取地点信息。安全密钥不包含在业务备份中，迁移设备后需重新填写。</p></div>`,async data=>{await api('settings','PATCH',{amapKey:data.get('amapKey'),amapSecurityCode:data.get('amapSecurityCode'),amapCity:data.get('amapCity'),clearMapSecurityCode:data.get('clearMapSecurityCode')==='on'});});
 });
  return {fields,bind,read,settingsHTML,navigation};
}
