import {createApiClient} from '../package/app/www/api-client.js';
import test from 'node:test';
import assert from 'node:assert/strict';
import {editorFixture} from './editor-fixture.mjs';
const event=()=>({preventDefault(){},target:{}});
test('只读窗口不复制编辑基线，编辑窗口拥有独立草稿',()=>{
 const state={revision:1,settings:{value:'before'},nonCloneable:()=>{}};
 const f=editorFixture(state);assert.doesNotThrow(()=>f.editor.open('详情','',null,'',true));assert.equal(f.editor.baseline(),null);
 delete state.nonCloneable;f.editor.open('编辑','',async()=>{});state.settings.value='after';assert.equal(f.editor.baseline().settings.value,'before');
});
test('异步保存旧结果不能关闭或覆盖后来打开的窗口',async()=>{
 let resolve;const f=editorFixture();f.editor.open('旧窗口','',()=>new Promise(done=>{resolve=done;}));
 const pending=f.editor.submit(event());f.editor.open('新窗口','new',null,'',true);resolve();await pending;
 assert.equal(f.dialog.open,true);assert.equal(f.nodes.get('#dialog-title').textContent,'新窗口');assert.deepEqual(f.order,[]);assert.equal(f.getBusy(),false);
});
test('失败保留草稿与错误，关闭或更换会话执行清理',async()=>{
 const f=editorFixture();f.editor.open('编辑','',async()=>{throw new Error('拒绝保存');});let cleaned=0;const token=f.editor.token();f.editor.onDispose(()=>cleaned++);
 await f.editor.submit(event());assert.equal(f.dialog.open,true);assert.equal(f.nodes.get('#form-error').textContent,'拒绝保存');assert.equal(f.editor.isCurrent(token),true);
 f.editor.open('另一个','',null,'',true);assert.equal(cleaned,1);assert.equal(f.editor.isCurrent(token),false);
});
test('刷新期间打开其他窗口，旧保存不会执行继续建档回调',async()=>{
 let resolve;const f=editorFixture(undefined,{reload:()=>new Promise(done=>{resolve=done;})});let continued=false;
 f.editor.open('编辑','',async()=>()=>{continued=true;});const pending=f.editor.submit(event());await Promise.resolve();f.editor.open('新窗口','',null,'',true);resolve(true);await pending;assert.equal(continued,false);assert.equal(f.dialog.open,true);
});
test('只在成功刷新后继续建档，退出账号作废异步会话',async()=>{
 const f=editorFixture();let continued=false;f.editor.open('预约','',async()=>{});f.editor.continuation(()=>{continued=true;});await f.editor.submit({...event(),submitter:{id:'save-continue'}});assert.equal(continued,true);
 f.editor.open('编辑','',async()=>{});const token=f.editor.token();f.editor.reset();assert.equal(f.editor.isCurrent(token),false);assert.equal(f.editor.baseline(),null);
});

test('窗口变更后旧409响应不再打开合并窗口或重试写入',async()=>{
 const f=editorFixture();f.editor.open('编辑客户','',async()=>{});f.setBusy(true);let resolve,calls=0;
 const api=createApiClient({base:'',getState:f.getState,setState:f.setState,editor:f.editor,getBusy:f.getBusy,esc:String,notify(){},onUnauthorized:async()=>{},fetcher:()=>{calls++;return new Promise(done=>{resolve=done;});}});
 const pending=api('customers/c','PATCH',{notes:'draft'});f.editor.open('其他窗口','',null,'',true);resolve({ok:false,status:409,json:async()=>({error:'conflict'})});
 await assert.rejects(pending,/当前编辑窗口已变化/);assert.equal(calls,1);assert.equal(f.nodes.get('#dialog-title').textContent,'其他窗口');
});
