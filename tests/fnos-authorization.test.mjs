import test from 'node:test';
import assert from 'node:assert/strict';
import {authorizationKey,readAuthorization,validAuthorizationResult,authorizationMessage,deliverAuthorizationResult,isHostConnectionTimeout,sharedAuthorizationURL,createAuthorizationState} from '../package/app/www/fnos-authorization.js';

function fixture(){
 const values=new Map(),storage={getItem:k=>values.get(k)??null,setItem:(k,v)=>values.set(k,v)};
 const pending={state:'random-request',method:'pickSharedFile',expiresAt:Date.now()+600000};
 storage.setItem(authorizationKey(pending.state),JSON.stringify(pending));
 const result={state:pending.state,method:pending.method,appName:'lumotionflow',status:'success',path:['/photos']};
 return {storage,pending,result};
}

test('授权回调拒绝错误应用、错误方法和过期请求，空路径回执只允许进入复核流程',()=>{
 const {storage,pending,result}=fixture();
 assert.ok(validAuthorizationResult(result,readAuthorization(storage,pending.state)));
 for(const change of [{appName:'other'},{method:'authorizeSharedFile'},{state:'other'},{status:'unknown'},{path:['relative']}]){
  assert.equal(validAuthorizationResult({...result,...change},pending),false);
 }
 assert.ok(validAuthorizationResult({...result,path:[]},pending));assert.ok(validAuthorizationResult({...result,path:undefined},pending));
 assert.equal(readAuthorization(storage,pending.state,pending.expiresAt+1),null);
 assert.equal(readAuthorization(storage,'missing'),null);
});

test('没有 opener 仍保存可恢复结果，正常窗口通知后关闭，无效结果不通知',()=>{
 const {storage,result}=fixture();let messages=0,closed=0;
 const options={storage,origin:'https://nas.test',close:()=>closed++};
 assert.equal(deliverAuthorizationResult(result,{...options,opener:null}),true);
 assert.deepEqual(JSON.parse(storage.getItem(authorizationKey(result.state,'result'))),result);assert.equal(closed,0);
 const opener={closed:false,postMessage:(message,origin)=>{messages++;assert.equal(origin,options.origin);assert.equal(message.type,'lumotionflow-folder-auth');}};
 assert.equal(deliverAuthorizationResult({...result,state:'wrong'},{...options,opener}),false);assert.equal(messages,0);
 assert.equal(deliverAuthorizationResult(result,{...options,opener}),true);assert.equal(messages,1);assert.equal(closed,1);
});

test('取消选择保留取消文案，权限不足和认证失败分别提示',()=>{
 assert.equal(authorizationMessage({code:1,msg:'已取消'}),'已取消');
 assert.match(authorizationMessage({code:1,msg:'仅管理员可进行此操作'}),/NAS 管理员/);
 assert.match(authorizationMessage({error:'access_denied'}),/NAS 管理员/);
 assert.match(authorizationMessage({code:1000001}),/认证/);
 assert.match(authorizationMessage({code:1000002}),/Scope/);
});

test('连接超时才启用恢复入口，系统路由固定在当前网关且完整编码目录和回调',()=>{
 assert.ok(isHostConnectionTimeout({code:'ConnectionTimeout'}));assert.ok(isHostConnectionTimeout(Error('Connection timed out after 1500ms')));
 assert.equal(isHostConnectionTimeout(Error('Scope denied')),false);assert.equal(isHostConnectionTimeout({code:200004}),false);
 const root='/vol2/1000/婚礼 & #1';const link=new URL(sharedAuthorizationURL('authorizeSharedFile',{origin:'https://nas.test',state:'request-1',path:root}));
 assert.equal(link.origin,'https://nas.test');assert.equal(link.pathname,'/app-auth/authorize-shared-file');assert.equal(link.searchParams.get('path'),root);assert.equal(link.searchParams.get('state'),'request-1');assert.equal(link.searchParams.get('redirectUri'),'/app/lumotionflow/gallery-callback.html');assert.equal(link.searchParams.get('appName'),'lumotionflow');
 const choose=new URL(sharedAuthorizationURL('pickSharedFile',{origin:'https://nas.test',state:'request-2'}));assert.equal(choose.pathname,'/app-auth/pick-shared-file');assert.equal(choose.searchParams.has('path'),false);
 assert.throws(()=>sharedAuthorizationURL('other',{origin:'https://nas.test',state:'request-3'}));assert.throws(()=>sharedAuthorizationURL('pickSharedFile',{origin:'file:///test',state:'request-4'}));
});

test('HTTP 环境缺少 randomUUID 时使用浏览器随机接口，不使用时间或 Math.random',()=>{
 assert.equal(createAuthorizationState({randomUUID:()=> 'native-id'}),'native-id');
 assert.equal(createAuthorizationState({getRandomValues:bytes=>bytes.fill(0xab)}),'ab'.repeat(16));
 assert.throws(()=>createAuthorizationState({}),/无法创建安全的授权请求/);
});
