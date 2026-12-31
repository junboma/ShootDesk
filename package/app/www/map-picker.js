import {mapFailureMessage} from './map-errors.js';
const $=s=>document.querySelector(s),BASE='/app/lumotionflow';
let token='',initial=null,map,marker,geocoder,selected=null,request=0,searchFlight=null,searchReady=false;
const status=text=>{$('#map-status').textContent=text;};
function choose(p){
 if(searchFlight){searchFlight.abort();searchFlight=null;$('#map-search').disabled=false;}
 const name=p.name?.trim()==='地图选点'?'':p.name?.trim() || '',address=p.address?.trim() || '';
 selected={...p,name,address};$('#map-name').textContent=name || address || '地图坐标点';$('#map-address').textContent=address || `${p.lng.toFixed(6)}, ${p.lat.toFixed(6)}`;$('#map-use').disabled=false;
 const markerContent='<div class="lumotionflow-map-pin" aria-label="已选地点"><span>●</span></div>';
 if(!marker){marker=new window.AMap.Marker({position:[p.lng,p.lat],content:markerContent,offset:new window.AMap.Pixel(-12,-24),zIndex:200});map.add(marker);}else {marker.setContent(markerContent);marker.setPosition([p.lng,p.lat]);}
 map.setCenter([p.lng,p.lat]);
}
async function search(){
 const query=$('#map-query').value.trim();
 if(!query){status('请输入景点、公园、摄影棚或详细地址。');return;}
 if(!searchReady){status('搜索服务尚未加载完成，请稍候再试。');return;}
 const id=++request;searchFlight?.abort();const flight=new AbortController();searchFlight=flight;
 $('#map-search').disabled=true;$('#map-results').replaceChildren();status('正在搜索…');
 const timeout=setTimeout(()=>flight.abort(),12000);
 try{
  const response=await fetch(BASE+'/api/maps/search?'+new URLSearchParams({keywords:query,city:$('#map-city').value.trim()}),{credentials:'same-origin',signal:flight.signal});
  const data=await response.json();if(id!==request)return;
  if(!response.ok){status(response.status===401?'登录已失效，请重新登录后搜索。':mapFailureMessage(data,'search'));return;}
  const pois=Array.isArray(data.pois)?data.pois:[];
  if(!pois.length){status('没有找到地点，请更换关键词、调整城市或在地图上点选。');return;}
  status(`找到 ${pois.length} 个地点，点击结果选择。`);
  for(const point of pois){
   const button=document.createElement('button');button.type='button';button.className='map-result';
   const title=document.createElement('strong'),address=document.createElement('small');title.textContent=point.name;address.textContent=point.address;button.append(title,address);
   button.addEventListener('click',()=>{++request;choose(point);map.setZoom(16);status('已选地点，点击“使用此地点”回填。');});$('#map-results').append(button);
  }
 }catch(error){if(id===request)status(error.name==='AbortError'?'搜索超时，请重试。':'地点搜索网络异常，请检查NAS网络后重试。');}
 finally{clearTimeout(timeout);if(searchFlight===flight){searchFlight=null;$('#map-search').disabled=false;}}
}
$('#map-search').addEventListener('click',search);$('#map-query').addEventListener('keydown',e=>{if(e.key==='Enter'&&!e.isComposing){e.preventDefault();search();}});
$('#map-use').addEventListener('click',()=>{if(selected&&token)window.parent.postMessage({type:'lumotionflow-map-selected',token,point:selected},location.origin);});
window.addEventListener('message',event=>{
 if(event.source!==window.parent || event.origin!==location.origin || event.data?.type!=='lumotionflow-map-init' || token)return;
 token=event.data.token;initial=event.data.point;$('#map-query').value=event.data.query || '';start().catch(e=>status(e.message));
});
async function start(){
 const res=await fetch(BASE+'/api/maps/config',{credentials:'same-origin'});if(!res.ok)throw Error('登录已失效，请关闭地图并重新登录。');const config=await res.json();
 if(!config.configured)throw Error('请管理员先在设置与备份中配置高德地图。');
 $('#map-city').value=config.city || '';
 // The application endpoint is same-origin and proxies AMap requests on the
 // server. This also works when the fnOS gateway is opened over HTTP.
 window._AMapSecurityConfig={serviceHost:location.origin+BASE+'/api/maps/_AMapService'};
 status('正在加载高德地图…');
 await new Promise((resolve,reject)=>{const script=document.createElement('script');const timer=setTimeout(()=>reject(Error('地图加载超时，请检查浏览器网络或高德域名白名单。')),20000);script.src='https://webapi.amap.com/maps?v=2.0&key='+encodeURIComponent(config.key)+'&plugin=AMap.Geocoder';script.onload=()=>{clearTimeout(timer);window.AMap?resolve():reject(Error('地图加载失败，请检查 Key 配置。'));};script.onerror=()=>{clearTimeout(timer);reject(Error('无法加载高德地图，请检查网络后重新打开。'));};document.head.append(script);});
 map=new window.AMap.Map('map-canvas',{zoom:12,viewMode:'2D',isHotspot:true,resizeEnable:true,...(initial?{center:[initial.lng,initial.lat]}:{})});
 if(!window.AMap.Geocoder)await new Promise((resolve,reject)=>{const timeout=setTimeout(()=>reject(Error('地址解析插件加载超时，请重新打开地图。')),12000);window.AMap.plugin(['AMap.Geocoder'],()=>{clearTimeout(timeout);resolve();});});
 geocoder=new window.AMap.Geocoder({extensions:'all'});searchReady=true;
 status(config.searchConfigured?'搜索地点或点击地图，选择后点击“使用此地点”。':'地图已打开。地点搜索还需在“天气与地点搜索”中配置Web服务Key。');
 function resolvePoint(p){
  const id=++request;choose({...p,name:'',address:''});status('正在获取所选地点的地址，请稍候…');
  geocoder.getAddress([p.lng,p.lat],(resultStatus,result)=>{
   if(id!==request)return;
   const regeocode=result?.regeocode,pois=regeocode?.pois || [],nearest=pois.find(item=>item?.name?.trim());
   const address=typeof regeocode?.formattedAddress==='string'?regeocode.formattedAddress.trim():'';
   const name=nearest?.name?.trim() || regeocode?.addressComponent?.streetNumber?.street?.trim() || regeocode?.addressComponent?.township?.trim() || regeocode?.addressComponent?.district?.trim() || '';
   if(resultStatus==='complete'&&(name||address)){choose({...p,name,address});status(`已识别地点${name?`：${name}`:''}，点击“使用此地点”回填。`);}
   else {choose({...p,name:'',address:''});status(mapFailureMessage(result)+' 可直接点选地图地名。');}
  });
 }
 if(initial){if((initial.address?.trim()) || (initial.name?.trim()&&initial.name.trim()!=='地图选点'))choose(initial);else resolvePoint(initial);}else if(config.city)map.setCity(config.city);
 let hotspotAt=0,clickTimer;
 map.on('hotspotclick',event=>{
  const p=event.lnglat,name=typeof event.name==='string'?event.name.trim():'';
  if(!p || !name)return;
  hotspotAt=Date.now();clearTimeout(clickTimer);++request;
  choose({lng:p.lng,lat:p.lat,name,address:''});
  status(`已选择：${name}，点击“使用此地点”回填。`);
 });
 map.on('click',event=>{
  clearTimeout(clickTimer);if(Date.now()-hotspotAt<300)return;
  clickTimer=setTimeout(()=>resolvePoint({lng:event.lnglat.lng,lat:event.lnglat.lat}),200);
 });
}
window.parent.postMessage({type:'lumotionflow-map-ready'},location.origin);
