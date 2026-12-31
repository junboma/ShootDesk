import TrimApp from './fnos-sdk.js';
import { deliverAuthorizationResult, authorizationMessage } from './fnos-authorization.js';
const sdk=new TrimApp({appName:'lumotionflow'});
// Parsing a callback does not require a host bridge. Consume any independent
// initialization failure so a valid callback is not accompanied by a rejection.
sdk.initPromise?.catch(()=>{});
const result=sdk.parseAppAuthCallback(location.href);
const message=document.querySelector('#authorization-result');
try{
 const delivered=deliverAuthorizationResult(result,{storage:localStorage,opener:window.opener,origin:location.origin,close:()=>window.close()});
 message.textContent=delivered?(result.status==='success'?'授权已完成。请回到原拍摄档期页面，页面会重新读取授权结果；也可在设置中刷新已授权目录。':authorizationMessage(result)):'此授权回调无效或已过期，请回到拍摄档期重新发起授权。';
}catch{message.textContent='无法自动通知原页面，请回到拍摄档期，在设置中刷新已授权目录。';}
