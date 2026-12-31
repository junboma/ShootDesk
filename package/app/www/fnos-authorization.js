export const authorizationKey=(state,kind='pending')=>`lumotionflow-folder-auth-${kind}:${state}`;

export function createAuthorizationState(provider=globalThis.crypto){
 if(typeof provider?.randomUUID==='function')return provider.randomUUID();
 if(typeof provider?.getRandomValues==='function'){const bytes=new Uint8Array(16);provider.getRandomValues(bytes);return [...bytes].map(n=>n.toString(16).padStart(2,'0')).join('');}
 throw Error('当前浏览环境无法创建安全的授权请求，请从飞牛桌面或受支持的浏览器重新打开');
}

export function isHostConnectionTimeout(error){
 return error?.code==='ConnectionTimeout'||/^Connection timed out after \d+ms$/.test(error?.message || '')||/^Bridge request timed out:/.test(error?.message || '');
}

// These are fnOS authorization routes, not application permission grants.
// Keep them on the gateway origin so callbacks retain the same origin/storage.
export function sharedAuthorizationURL(method,{origin,state,path=''}){
 const routes={pickSharedFile:'pick-shared-file',authorizeSharedFile:'authorize-shared-file'};
 if(!Object.hasOwn(routes,method)||!state)throw Error('授权请求无效，请重新发起');
 const url=new URL('/app-auth/'+routes[method],origin);
 if(!['http:','https:'].includes(url.protocol))throw Error('请从飞牛统一网关打开应用后授权');
 url.searchParams.set('appName','lumotionflow');url.searchParams.set('redirectUri','/app/lumotionflow/gallery-callback.html');url.searchParams.set('state',state);
 if(method==='authorizeSharedFile'){if(typeof path!=='string'||!path)throw Error('请先选择需要授权的目录');url.searchParams.set('path',path);}
 return url.href;
}

export function readAuthorization(storage,state,now=Date.now()){
 try{const value=JSON.parse(storage.getItem(authorizationKey(state)));return value?.state===state&&['pickSharedFile','authorizeSharedFile'].includes(value.method)&&Number.isFinite(value.expiresAt)&&value.expiresAt>now?value:null;}catch{return null;}
}

export function validAuthorizationResult(result,pending){
 return !!pending&&result?.state===pending.state&&result.appName==='lumotionflow'&&result.method===pending.method&&['success','error'].includes(result.status)&&(result.status!=='success'||(result.path==null||Array.isArray(result.path)&&result.path.every(p=>typeof p==='string'&&p.startsWith('/')&&!p.includes('\0'))));
}

export function authorizationMessage(result){
 if(result?.error==='access_denied'||result?.code===1&&/管理员/.test(result?.msg || '')||result?.code===1003201)return '此授权操作需要 NAS 管理员，请使用飞牛管理员账号打开应用';
 const messages={1000000:'飞牛授权服务异常，请稍后重试',1000001:'飞牛登录或认证已失效，请重新登录后授权',1000002:'飞牛管理员权限或 API Scope 不足，请检查系统账号与应用权限',1000030:'所选路径不支持此操作，请重新选择目录',1000300:'未找到已安装的拍摄档期，请在应用中心检查应用状态',1000701:'所选目录不存在，请重新选择',1003103:'飞牛应用权限校验失败，请检查应用安装和注册状态'};
 return messages[result?.code]||result?.msg||'目录授权未完成，请重新选择或刷新授权目录';
}

// The callback page may have no opener on mobile/tablet browsers. Persist only
// the validated result so the original page can consume it on focus/storage.
export function deliverAuthorizationResult(result,{storage,opener,origin,close}){
 const pending=readAuthorization(storage,result?.state);
 if(!validAuthorizationResult(result,pending))return false;
 storage.setItem(authorizationKey(result.state,'result'),JSON.stringify(result));
 if(opener&&!opener.closed){opener.postMessage({type:'lumotionflow-folder-auth',result},origin);close();}
 return true;
}
