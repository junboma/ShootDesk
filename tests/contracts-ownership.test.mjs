import test from 'node:test';
import assert from 'node:assert/strict';
import {blankContract,createContracts} from '../package/app/www/contracts.js';
import {resetDialogSessions} from '../package/app/www/dialog-session.js';

const tick=()=>new Promise(resolve=>setImmediate(resolve));
function completeContract(){
 const contract={...blankContract(),id:'c',body:'双方核对后的合同',pricingKnown:true,totalCents:100};
 for(const key of ['partyA','partyB','contactA','contactB','project','location','services','delivery','acceptance','revisions','rawFiles','payment','extras','cancellation','copyright'])contract.fields[key]='已填写';
 contract.fields.start='2026-12-31T10:00';contract.fields.end='2026-12-31T11:00';return contract;
}

test('合同导出迟到时不盖住新草稿，关闭原窗口或退出后也不打开预览',async t=>{
 const previous=globalThis.document;t.after(()=>{globalThis.document=previous;});
 for(const mode of ['api-new','reload-new','closed','logout','success']){
  let current=mode==='closed'?{}:null,open=!!current,handler,finish,previews=0,reloads=0;
  const editor={token:()=>current,isCurrent:owner=>!!owner&&owner===current&&open};
  globalThis.document={addEventListener:(type,fn)=>{if(type==='click')handler=fn;},querySelectorAll:()=>[],body:{append(){}},createElement:()=>({querySelector:()=>({addEventListener(){}}),addEventListener(){},showModal(){previews++;}})};
  const state={contracts:[completeContract()],contractExports:[{id:'export',title:'合同导出',text:'双方核对后的合同'}]};
  createContracts({editor,api:async()=>mode==='reload-new'?{id:'export'}:new Promise(resolve=>finish=resolve),getState:()=>state,openEditor(){throw Error('不应打开编辑器');},esc:String,toast(message){throw Error(message);},reload:async()=>{reloads++;if(mode==='reload-new')return new Promise(resolve=>finish=resolve);},money:String,render(){},getBusy:()=>false});
  const pending=handler({target:{closest:()=>({dataset:{contractPreview:'c'}})}});while(!finish)await tick();
  if(mode==='api-new'||mode==='reload-new'){current={};open=true;}
  if(mode==='closed'){current=null;open=false;}
  if(mode==='logout')resetDialogSessions();
  finish({id:'export'});await pending;
  assert.equal(previews,mode==='success'?1:0,mode);
  assert.equal(reloads,mode==='success'||mode==='reload-new'?1:0,mode);
 }
});
