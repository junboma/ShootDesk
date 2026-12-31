import { createDraftGuard } from './editing.js';

// Owns the shared editor lifecycle. A token identifies one opening, even when
// the same dialog and controls are reused for a different record.
export function createEditorSession({dialog,form,getState,reload,toast,getBusy,setBusy,prepare=()=>{},guard,FormDataType=globalThis.FormData}) {
  const $=selector=>dialog.querySelector(selector);
  const draftGuard=guard || createDraftGuard({dialog,form,getBusy});
  let current=null, generation=0;
  function dispose(){const previous=current;current=null;previous?.cleanups.forEach(cleanup=>cleanup());}
  function open(title,html,save,extra='',readOnly=false){
    dispose();
    const session={generation:++generation,save,continuation:null,warning:'',baseline:save&&!readOnly?structuredClone(getState()):null,cleanups:[]};
    current=session;
    dialog.classList.remove('booking-simple','booking-create','booking-grouped');
    $('#dialog-title').textContent=title;$('#dialog-body').innerHTML=html;$('#dialog-extra').innerHTML=extra;
    $('#form-error').hidden=true;$('#save').hidden=readOnly;$('#save').disabled=false;$('#save').textContent='保存';
    $('#save-continue').hidden=true;$('#save-continue').disabled=false;
    if(!dialog.open)dialog.showModal();
    prepare();draftGuard.begin(!!save&&!readOnly);
    return session;
  }
  const isCurrent=token=>!!token&&current===token&&dialog.open;
  async function submit(event){
    event.preventDefault();const session=current;
    if(getBusy()||!session?.save)return;
    const data=new FormDataType(event.target),continuation=event.submitter?.id==='save-continue'?session.continuation:null;
    session.warning='';setBusy(true);$('#save').disabled=true;$('#save-continue').disabled=true;$('#form-error').hidden=true;
    try{
      const resume=await session.save(data);
      if(!isCurrent(session))return;
      dialog.close();toast('已保存');
      const refreshed=await reload();
      if(generation!==session.generation)return;
      if(typeof resume==='function')await resume();
      else if(continuation&&refreshed)continuation(data);
      else if(continuation)toast('上一单已保存，刷新失败，请刷新后再建下一单');
      if(session.warning)toast(session.warning);
    }catch(error){
      if(!isCurrent(session))return;
      if(error.discardIncome){dialog.close();draftGuard.reset();toast(error.message);return;}
      $('#form-error').textContent=error.message;$('#form-error').hidden=false;
    }finally{
      setBusy(false);
      if(!current||current===session){$('#save').disabled=false;$('#save-continue').disabled=false;}
    }
  }
  form.addEventListener('submit',submit);
  dialog.addEventListener('close',()=>{if(!dialog.open)dispose();});
  return {open,submit,guard:draftGuard,token:()=>current,isCurrent,
    baseline:()=>current?.baseline??null,
    updateBaseline:change=>{if(current?.baseline)current.baseline=change(current.baseline);},
    continuation:action=>{if(current)current.continuation=action;},
    warning:message=>{if(current)current.warning=message;else toast(message);},
    onDispose:cleanup=>{if(current)current.cleanups.push(cleanup);},
    reset:()=>{dispose();generation++;draftGuard.reset();}
  };
}
