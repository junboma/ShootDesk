import { resolveConflict } from './conflicts.js';

// Backups can be large. Keep the successful response binary all the way to
// the browser download instead of parsing and serializing its JSON again.
export function createBackupDownload({base,getSession,onUnauthorized,fetcher=(...args)=>globalThis.fetch(...args)}){
 return async function downloadBackup(){
  const session=getSession();
  const requireSession=()=>{if(session!==getSession()){const error=Error('登录状态已变化，请在当前账号中重新操作。');error.staleSession=true;throw error;}};
  const response=await fetcher(base+'/api/backup',{headers:{'X-LumotionFlow-Request':'1'},credentials:'same-origin',cache:'no-store'});
  requireSession();
  if(!response.ok){
   let data;try{data=await response.json();}catch{}
   requireSession();
   if(response.status===401){await onUnauthorized();requireSession();}
   const error=Error(data?.error||'备份导出失败，请稍后重试');error.status=response.status;throw error;
  }
  if(response.headers.get('Content-Type')?.split(';',1)[0].trim().toLowerCase()!=='application/json')throw Error('备份响应格式异常，未生成下载文件；请检查 NAS 登录状态后重试');
  const blob=await response.blob();requireSession();
  return {blob,filename:'lumotionflow-backup.json'};
 };
}

// Transport and conflict reconciliation share the editor's explicit baseline;
// business modules still own payloads and policies for sensitive operations.
export function createApiClient({base,getState,setState,getSession=()=>null,editor,getBusy,notify,onUnauthorized,esc,fetcher=(...args)=>globalThis.fetch(...args)}) {
  return async function api(route,method='GET',payload){
    const session=getSession();
    const requireSession=()=>{if(session!==getSession()){const error=new Error('登录状态已变化，请在当前账号中重新操作。');error.staleSession=true;throw error;}};
    if((payload?.deadlines?.deliveryDate||payload?.deadlines?.paymentDate)&&!getState()?.features?.deadlineReminders)throw new Error('日期提醒需要更新后台服务，请重启服务后刷新页面再保存。');
    const upload=route==='gallery-files'&&method==='POST'&&payload?.action==='upload';
    const rootSelection=route==='settings'&&method==='PATCH'&&Object.keys(payload||{}).every(key=>key==='galleryRoot');
    const token=editor.token();
    const editorWrite=payload!==undefined&&getBusy()&&editor.isCurrent(token)&&!!editor.baseline();
    let baseline=editorWrite?editor.baseline():(upload||rootSelection)?structuredClone(getState()):null;
    for(let attempt=0;attempt<4;attempt++){
      const headers={'X-LumotionFlow-Request':'1'},revision=baseline?.revision??getState()?.revision;
      const binary=payload?.uploadFile instanceof Blob;let target=route;
      if(binary){const {uploadFile,...metadata}=payload;target+='?'+new URLSearchParams(metadata);}
      if(payload!==undefined){headers['Content-Type']=binary?'application/octet-stream':'application/json';headers['If-Match']=String(revision);}
      const response=await fetcher(base+'/api/'+target,{method,headers,body:binary?payload.uploadFile:payload===undefined?undefined:JSON.stringify(payload),credentials:'same-origin',cache:'no-store'});
      requireSession();
      const data=await response.json();
      requireSession();
      if(response.ok){
        if(upload&&Number(data.revision)===Number(revision)+1){
          const state=getState();if(state?.revision===revision)setState({...state,revision:data.revision});
          if(editor.isCurrent(token))editor.updateBaseline(before=>before.revision===revision?{...before,revision:data.revision}:before);
        }
        if(data.warning){if(getBusy()&&editor.isCurrent(token))editor.warning(data.warning);else notify(data.warning);}
        return data;
      }
      if(response.status===401)await onUnauthorized();
      if(response.status===409&&baseline){
        if(editorWrite&&!editor.isCurrent(token))throw new Error('当前编辑窗口已变化，请在原记录中核对保存结果。');
        const latest=await api('state');
        requireSession();
        if(latest.revision!==revision){
          let resolved;
          try{resolved=await resolveConflict({route,method,payload,baseline,latest},esc);requireSession();}
          catch(error){requireSession();if(error.feishuConfigChanged||error.notificationConfigChanged)setState(latest);throw error;}
          if(!resolved)throw new Error('尚未保存，当前表单内容已保留。');
          payload=resolved;baseline=latest;continue;
        }
      }
      const error=new Error(data.error||'请求失败');error.status=response.status;throw error;
    }
    throw new Error('团队数据仍在更新，当前表单已保留，请稍后再次保存。');
  };
}
