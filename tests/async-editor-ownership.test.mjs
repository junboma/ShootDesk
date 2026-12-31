import test from 'node:test';
import assert from 'node:assert/strict';
import {createStaff} from '../package/app/www/staff.js';
import {createFeatures} from '../package/app/www/features.js';
import {resetDialogSessions} from '../package/app/www/dialog-session.js';

const tick=()=>new Promise(resolve=>setImmediate(resolve));
function editorFixture(){
 let current=null,title='';const editor={token:()=>current,isCurrent:owner=>!!owner&&owner===current};
 return {editor,openEditor(value){title=value;return current={};},title:()=>title};
}
test('协作中心的读取结果只回到发起时的窗口，正常读取仍可打开',async()=>{
 for(const stage of ['reload','query','unchanged','logout']){
  const f=editorFixture(),events={};let finish,requests=0;
  globalThis.document={addEventListener:(name,fn)=>events[name]=fn,querySelectorAll:()=>[]};
  const state={user:{memberId:'a',role:'admin',workRoles:['photographer']},members:[],bookings:[]};
  const staff=createStaff({api:async()=>{requests++;return stage==='reload'?{}:new Promise(resolve=>finish=resolve);},getState:()=>state,editor:f.editor,openEditor:f.openEditor,esc:String,reload:async()=>stage==='reload'?new Promise(resolve=>finish=resolve):undefined,toast(){},manager:()=>true,admin:()=>true});
  const pending=staff.center();while(!finish)await tick();
  if(stage==='logout')resetDialogSessions();
  if(stage!=='unchanged')f.openEditor('未保存的新预约');
  finish({requests:[],audit:[],total:0});await pending;
  assert.equal(f.title(),stage==='unchanged'?'工作人员协作中心':'未保存的新预约',stage);
  if(stage==='reload')assert.equal(requests,0);
 }
});

test('绑定码请求晚到时保留后来编辑的草稿',async()=>{
 const f=editorFixture(),events={};let finish;
 globalThis.document={addEventListener:(name,fn)=>events[name]=fn,querySelectorAll:()=>[]};
 const state={user:{memberId:'a',role:'admin',workRoles:['photographer']},members:[],bookings:[]};
 const staff=createStaff({api:async(_route,method)=>method==='POST'?new Promise(resolve=>finish=resolve):{requests:[],audit:[],total:0},getState:()=>state,editor:f.editor,openEditor:f.openEditor,field:()=>'',input:()=>'',esc:String,reload:async()=>{},toast(){},manager:()=>true,admin:()=>true});
 await staff.center();
 const pending=events.click({target:{closest:()=>({dataset:{staff:'binding-code'},hasAttribute:()=>false})}});while(!finish)await tick();
 f.openEditor('未保存的客户');finish({staff:{code:'private-code'}});await pending;assert.equal(f.title(),'未保存的客户');
});

test('套餐出图期间退出或打开新草稿，不再弹出旧预览；已创建的临时图片会释放',async()=>{
 for(const mode of ['logout','new-editor','success']){
  const f=editorFixture();let finish,rendered=0,revoked=0;
  const g=new Proxy({measureText:()=>({width:10}),createRadialGradient:()=>({addColorStop(){}}),createImageData:()=>({data:new Uint8ClampedArray(256*256*4)})},{get:(obj,key)=>obj[key]||(()=>{})});
  const previousCreate=URL.createObjectURL,previousRevoke=URL.revokeObjectURL;
  URL.createObjectURL=()=>`blob:test-${rendered}`;URL.revokeObjectURL=()=>revoked++;
  const listeners={};
  globalThis.document={fonts:{ready:Promise.resolve()},createElement:()=>({getContext:()=>g,toBlob:done=>{rendered++;if(rendered===1)done(new Blob(['first']));else finish=()=>done(new Blob(['second']));}}),querySelector:()=>({addEventListener:(type,listener)=>listeners[type]=listener}),querySelectorAll:()=>[],addEventListener(){}};
  try{
   const pkg={id:'p',published:true,name:'拍摄套餐',billing:'package',priceCents:100,durationMinutes:60,includedPhotos:1};
   const features=createFeatures({getState:()=>({packages:[pkg,{...pkg,id:'p2'}]}),editor:f.editor,openEditor:f.openEditor,esc:String,toast(){}});
   const pending=features.exportAllPackages();while(!finish)await tick();
   if(mode==='logout')resetDialogSessions();
   if(mode==='new-editor')f.openEditor('未保存的新预约');
   finish();await pending;
   assert.equal(f.title(),mode==='success'?'套餐图片已生成':mode==='new-editor'?'未保存的新预约':'',mode);
   if(mode==='success'){assert.equal(revoked,0);listeners.close();assert.equal(revoked,2);}
   else assert.equal(revoked,1,'取消时释放此前套餐已经创建的Blob URL');
  }finally{URL.createObjectURL=previousCreate;URL.revokeObjectURL=previousRevoke;}
 }
});
