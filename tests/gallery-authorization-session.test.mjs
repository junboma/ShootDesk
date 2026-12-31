import test from 'node:test';
import assert from 'node:assert/strict';
import {createGallery} from '../package/app/www/gallery.js';

test('授权目录保存的迟到响应只关闭原窗口，保留后来打开的预约草稿',async()=>{
 for(const initial of ['closed','settings','same-settings']){
  const events={},body={firstElementChild:null};let finish,closed=0,current=null,saved=0;
  const dialog={open:false,close(){closed++;this.open=false;current=null;}};
  const openEditor=()=>{dialog.open=true;body.firstElementChild={};return current={};};
  globalThis.document={querySelector:s=>s==='#editor'?dialog:s==='#dialog-body'?body:null,querySelectorAll:()=>[],addEventListener:(name,fn)=>events[name]=fn};
  globalThis.window={addEventListener(){}};
  const state={settings:{galleryRoot:'/photos'},user:{memberId:'admin'},media:[],members:[],customers:[],bookings:[]};
  const gallery=createGallery({getState:()=>state,api:async(route,method,payload)=>{
   if(route==='gallery-roots')return {local:false,paths:['/photos']};
   if(route==='settings'){saved++;await new Promise(resolve=>finish=resolve);state.settings.galleryRoot=payload.galleryRoot;return {};}
   return {albums:[],nextOffset:0};
  },esc:String,toast(){},reload:async()=>{},render(){},manager:()=>true,admin:()=>true,openEditor,field:(_label,value)=>value,select:()=>'',editor:{token:()=>current,isCurrent:token=>!!token&&token===current&&dialog.open},folderSDK:async()=>({isStandaloneWeb:false,authorizeSharedFile:async()=>({code:0,data:[]})})});
  const click=action=>events.click({target:{closest:()=>({dataset:{gallery:action},hasAttribute:()=>false})}});
  if(initial!=='closed')await click('settings');
  const pending=click('reauthorize');while(!finish)await new Promise(resolve=>setImmediate(resolve));
  const draft=initial==='same-settings'?null:{title:'尚未保存的预约'};
  if(draft){openEditor();body.firstElementChild=draft;}
  finish();await pending;
  assert.equal(saved,1);assert.equal(closed,initial==='same-settings'?1:0,initial);
  if(draft){assert.equal(dialog.open,true,initial);assert.equal(body.firstElementChild,draft,initial);}
  gallery.resetSession();
 }
});

test('目录保存期间身份失效后不关闭新窗口或继续刷新旧目录',async()=>{
 const events={},dialog={open:false,close(){throw Error('不应关闭新账号窗口');}};let finish,reloads=0;
 globalThis.document={querySelector:s=>s==='#editor'?dialog:null,querySelectorAll:()=>[],addEventListener:(name,fn)=>events[name]=fn};globalThis.window={addEventListener(){}};
 const state={settings:{galleryRoot:'/photos'},user:{memberId:'admin'},media:[],members:[],customers:[],bookings:[]};
 const gallery=createGallery({getState:()=>state,api:async route=>route==='settings'?new Promise(resolve=>finish=resolve):{albums:[],nextOffset:0},esc:String,toast(){},reload:async()=>reloads++,render(){},manager:()=>true,admin:()=>true,editor:{token:()=>null,isCurrent:()=>false},folderSDK:async()=>({isStandaloneWeb:false,authorizeSharedFile:async()=>({code:0,data:[]})})});
 const pending=events.click({target:{closest:()=>({dataset:{gallery:'reauthorize'},hasAttribute:()=>false})}});while(!finish)await new Promise(resolve=>setImmediate(resolve));
 gallery.resetSession();dialog.open=true;finish({});await pending;assert.equal(reloads,0);assert.equal(dialog.open,true);
});
