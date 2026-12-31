import test from 'node:test';
import assert from 'node:assert/strict';
import {createApiClient} from '../package/app/www/api-client.js';
import {editorFixture} from './editor-fixture.mjs';
const deferred=()=>{let resolve;return {promise:new Promise(done=>resolve=done),resolve:value=>resolve(value)};};
function fixture(fetcher){
 const f=editorFixture(),effects={unauthorized:0,notifications:0,writes:0};let session=1;
 const api=createApiClient({base:'',getState:f.getState,setState:value=>{effects.writes++;f.setState(value);},getSession:()=>session,editor:f.editor,getBusy:f.getBusy,notify:()=>effects.notifications++,onUnauthorized:async()=>effects.unauthorized++,esc:String,fetcher});
 return {...f,api,effects,switch:()=>session++};
}
test('换号后旧API成功/401/500响应不读正文、不重开登录、不弹通知',async()=>{
 for(const status of [200,401,500]){
  const pendingResponse=deferred();let reads=0;
  const f=fixture(()=>pendingResponse.promise),request=f.api('state');f.switch();
  pendingResponse.resolve({status,ok:status===200,json:async()=>{reads++;return {warning:'旧通知',error:'旧错误'};}});
  await assert.rejects(request,error=>error.staleSession===true);
  assert.equal(reads,0);assert.deepEqual(f.effects,{unauthorized:0,notifications:0,writes:0});
 }
});
test('正文读取中退出账号，旧上传结果不能推进新状态修订或显示警告',async()=>{
 const body=deferred(),headers=deferred();
 const f=fixture(async()=>{headers.resolve();return {ok:true,status:200,json:()=>body.promise};});
 const before=structuredClone(f.getState()),request=f.api('gallery-files','POST',{action:'upload'});
 await headers.promise;await Promise.resolve();f.switch();body.resolve({revision:Number(before.revision)+1,warning:'旧上传警告'});
 await assert.rejects(request,error=>error.staleSession===true);
 assert.deepEqual(f.getState(),before);assert.deepEqual(f.effects,{unauthorized:0,notifications:0,writes:0});
});
test('旧409的嵌套state读取跨会话后，不进入合并窗口或重试写入',async()=>{
 const nested=deferred(),started=deferred(),routes=[];
 const f=fixture(async route=>{routes.push(route);if(routes.length===1)return {ok:false,status:409,json:async()=>({error:'conflict'})};started.resolve();return nested.promise;});
 f.editor.open('旧客户','',async()=>{});f.setBusy(true);
 const before=structuredClone(f.getState()),request=f.api('customers/c','PATCH',{notes:'old draft'});
 await started.promise;f.switch();f.editor.reset();nested.resolve({ok:true,status:200,json:async()=>({...before,revision:Number(before.revision)+1})});
 await assert.rejects(request,error=>error.staleSession===true);
 assert.deepEqual(routes,['/api/customers/c','/api/state']);assert.deepEqual(f.effects,{unauthorized:0,notifications:0,writes:0});assert.deepEqual(f.getState(),before);
});
test('当前会话401仍执行登录处理，私有API请求禁用HTTP缓存复用',async()=>{
 let options;
 const f=fixture(async(_route,init)=>{options=init;return {ok:false,status:401,json:async()=>({error:'请登录'})};});
 await assert.rejects(f.api('state'),error=>error.status===401);
 assert.equal(f.effects.unauthorized,1);assert.equal(options.cache,'no-store');assert.equal(options.credentials,'same-origin');
});
