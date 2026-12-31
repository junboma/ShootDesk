import test from 'node:test';
import assert from 'node:assert/strict';
import {createApiClient} from '../package/app/www/api-client.js';
import {editorFixture} from './editor-fixture.mjs';

function client(fetcher){
 const f=editorFixture();f.editor.open('编辑','',async()=>{});
 const api=createApiClient({base:'',getState:f.getState,setState:f.setState,editor:f.editor,getBusy:f.getBusy,fetcher,notify(){},onUnauthorized:async()=>{},esc:String});
 return {api,state:f.getState,draft:f.editor.baseline};
}
const response=(status,data)=>({ok:status===200,status,json:async()=>data});

test('保存目录后先关闭创建表单并刷新，再恢复文件夹选片界面',async()=>{
 const f=editorFixture();f.editor.open('创建目录','',async()=>{f.order.push('mkdir');return ()=>f.order.push('open-picker');});
 await f.editor.submit({preventDefault(){},target:{}});
 assert.deepEqual(f.order,['mkdir','close','reload','open-picker']);
});

test('连续上传后同步自身修订号，保留选片表单基线数据',async()=>{
 const revisions=[];const c=client(async(url,options)=>{revisions.push(options.headers['If-Match']);return response(200,{revision:Number(options.headers['If-Match'])+1});});
 for(const name of ['a.jpg','b.jpg'])await c.api('gallery-files','POST',{action:'upload',name,uploadFile:new Blob(['photo'])});
 assert.deepEqual(revisions,['1','2']);assert.equal(c.draft().revision,3);assert.equal(c.draft().settings.galleryRoot,'/old');
});

test('直接选择目录遇到无关修订更新时安全重试，不丢失目录选择',async()=>{
 const writes=[];const c=client(async(url,options)=>{
  if(options.method==='GET')return response(200,{revision:2,settings:{galleryRoot:'/old'}});
  writes.push({revision:options.headers['If-Match'],body:JSON.parse(options.body)});
  return writes.length===1?response(409,{error:'团队数据已更新'}):response(200,{revision:3});
 });
 await c.api('settings','PATCH',{galleryRoot:'/new'});
 assert.deepEqual(writes,[{revision:'1',body:{galleryRoot:'/new'}},{revision:'2',body:{galleryRoot:'/new'}}]);
});

test('他人同时更换根目录时仍要求人工确认，不能直接覆盖',async t=>{
 const previous=globalThis.document;globalThis.document={querySelector(){throw Error('需要人工确认目录冲突');}};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 let writes=0;const c=client(async(url,options)=>{
  if(options.method==='GET')return response(200,{revision:2,settings:{galleryRoot:'/changed-by-other'}});
  writes++;return response(409,{error:'团队数据已更新'});
 });
 await assert.rejects(c.api('settings','PATCH',{galleryRoot:'/mine'}),/需要人工确认目录冲突/);assert.equal(writes,1);
});

test('上传遇到无关修订可重试，目标根目录变化则停止重传',async()=>{
 for(const changed of [false,true]){
  let writes=0;const blob=new Blob(['photo']);const c=client(async(url,options)=>{
   if(options.method==='GET')return response(200,{revision:2,settings:{galleryRoot:changed?'/other':'/old'}});
   writes++;assert.equal(await options.body.text(),await blob.text());
   return writes===1?response(409,{error:'团队数据已更新'}):response(200,{revision:3});
  });
  const pending=c.api('gallery-files','POST',{action:'upload',expectedRoot:'/old',expectedPath:'/old',expectedSelection:'null',name:'photo.jpg',uploadFile:blob});
  if(changed){await assert.rejects(pending,/目录或照片范围已变更/);assert.equal(writes,1);}
  else{await pending;assert.equal(writes,2);}
 }
});
