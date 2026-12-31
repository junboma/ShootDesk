import test from 'node:test';
import assert from 'node:assert/strict';
import {createBackupDownload} from '../package/app/www/api-client.js';

test('完整备份保持blob，不解析或重新序列化成功正文',async()=>{
 const blob=new Blob(['{"images":{"example":"payload"}}']);let options;
 const download=createBackupDownload({base:'/app/lumotionflow',getSession:()=>1,onUnauthorized:async()=>{},fetcher:async(route,init)=>{assert.equal(route,'/app/lumotionflow/api/backup');options=init;return {ok:true,headers:new Headers({'Content-Type':'application/json; charset=utf-8'}),blob:async()=>blob,json(){throw Error('成功正文不应进入JSON解析');}};}});
 assert.deepEqual(await download(),{blob,filename:'lumotionflow-backup.json'});assert.equal(options.cache,'no-store');assert.equal(options.credentials,'same-origin');
});

test('损坏和超限备份返回可展示错误，不读取下载blob',async()=>{
 for(const status of [409,413]){
  const download=createBackupDownload({base:'',getSession:()=>1,onUnauthorized:async()=>{},fetcher:async()=>({ok:false,status,json:async()=>({error:'未生成完整备份'}),blob(){throw Error('错误响应不能下载');}})});
  await assert.rejects(download(),error=>error.status===status&&error.message==='未生成完整备份');
 }
});

test('下载正文读取期间换号，作废旧文件；当前401进入登录',async()=>{
 let session=1,resolve,unauthorized=0;
 const download=createBackupDownload({base:'',getSession:()=>session,onUnauthorized:async()=>{unauthorized++;session++;},fetcher:async()=>({ok:true,headers:new Headers({'Content-Type':'application/json'}),blob:()=>new Promise(done=>resolve=done)})});
 const pending=download();await Promise.resolve();session++;resolve(new Blob(['old']));await assert.rejects(pending,error=>error.staleSession===true);
 const rejected=createBackupDownload({base:'',getSession:()=>session,onUnauthorized:async()=>{unauthorized++;session++;},fetcher:async()=>({ok:false,status:401,json:async()=>({error:'请登录'})})});
 await assert.rejects(rejected(),error=>error.staleSession===true);assert.equal(unauthorized,1);
});

test('网关跳转到200 HTML登录页时不读取或下载正文',async()=>{
 for(const type of ['text/html; charset=utf-8','']){
  const download=createBackupDownload({base:'',getSession:()=>1,onUnauthorized:async()=>{},fetcher:async()=>({ok:true,headers:new Headers(type?{'Content-Type':type}:{}),blob(){throw Error('HTML登录页不能作为备份下载');},json(){throw Error('异常响应无需解析');}})});
  await assert.rejects(download(),/响应格式异常.*登录状态/);
 }
});
