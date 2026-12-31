import {createGallery} from '../package/app/www/gallery.js';
import {escapeHTML,field,input,select,textarea} from '../package/app/www/ui.js';

export const renderCases=[
 {name:'registered',manager:false,view:'albums'},
 {name:'automatic',manager:true,view:'albums'},
 {name:'wall',manager:true,view:'photos'},
];

export function galleryRenderFixture({manager=false,view='albums',size=0,track=false}={}){
 const events={},calls=[],storage=new Map([['lumotionflow-gallery-view',view]]);
 globalThis.document={querySelector:()=>null,querySelectorAll:()=>[],addEventListener:(name,fn)=>events[name]=fn};
 globalThis.window={addEventListener(){}};
 globalThis.localStorage={getItem:key=>storage.get(key)??null,setItem:(key,value)=>storage.set(key,value),removeItem:key=>storage.delete(key)};
 globalThis.location={origin:'https://nas.test'};
 let visits=0,isManager=manager;
 const saved=size?Array.from({length:size},(_,i)=>({id:`m${i}`,title:`图集 ${String(i).padStart(5,'0')}`,kind:'folder',path:`/photos/${i}`,updatedAt:'1',tags:[]})):[
  {id:'saved & #',title:'婚礼 <客片>',kind:'folder',path:'/photos/登记',updatedAt:'1',tags:['外景']},
  {id:'empty',title:'明确空精选',kind:'folder',path:'/photos',files:[],updatedAt:'1'},
  {id:'picked',title:'根目录精选',kind:'folder',path:'/photos',files:['指定/a & 1.jpg'],updatedAt:'1'},
  {id:'link',title:'外部相册',kind:'album',url:'https://example.invalid/album',tags:['外景']},
 ];
 let automatic=size?[]:[
  {id:'directory:2026',title:'2026',kind:'folder',path:'/photos/2026',directory:'2026',automatic:true,container:true},
  {id:'directory:被登记覆盖',title:'不应重复出现',kind:'folder',path:'/photos/登记/下级',directory:'登记/下级',automatic:true},
  {id:'directory:自动 # &',title:'自动 # &',kind:'folder',path:'/photos/自动 # &',directory:'自动 # &',automatic:true,updatedAt:'1'},
 ];
 const state={user:{memberId:'p',role:manager?'admin':'photographer'},settings:{galleryRoot:'/photos'},members:[],customers:[],bookings:[],media:track?new Proxy(saved,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(target,key,receiver);}}):saved};
 const photos=query=>{
  if(query.get('media')==='empty')return [];
  if(query.get('media')==='picked')return [{relative:'指定/a & 1.jpg',name:'a & 1.jpg',version:'v # 1'}];
  return [1,2,3,4].map(i=>({relative:`子目录 ${i}/照片 & #${i}.jpg`,name:`照片 & #${i}.jpg`,version:`v ${i}`}));
 };
 const api=async route=>{
  calls.push(route);
  const query=new URL(route,'https://nas.test/').searchParams;
  if(route.startsWith('gallery-albums'))return {albums:automatic,nextOffset:0};
  const items=photos(query);
  if(query.has('summary'))return {photos:items,count:items.length,complete:true};
  return {path:'/photos',entries:[{name:'子目录 & #',directory:true},{name:'照片 & #1.jpg',version:'v # 1'}],nextOffset:0};
 };
 const gallery=createGallery({getState:()=>state,api,esc:escapeHTML,field,input,select,textarea,toast(){},reload:async()=>{},render(){},manager:()=>isManager,admin:()=>isManager,ownMedia:()=>true,maps:{fields:()=>'',bind(){},read:()=>null},openEditor(){}});
 const settle=async()=>{for(let i=0;i<4;i++)await new Promise(resolve=>setImmediate(resolve));};
 const click=async dataset=>events.click({target:{closest:()=>({dataset,hasAttribute:()=>false})}});
 return {gallery,state,calls,click,settle,change:target=>events.change({target}),get visits(){return visits;},resetVisits(){visits=0;},setManager:value=>{isManager=value;},setAutomatic:value=>{automatic=value;},async warm(){gallery.html();await settle();gallery.html();await settle();},cleanup(){gallery.resetSession();}};
}
