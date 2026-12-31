import test from 'node:test';
import assert from 'node:assert/strict';
import {dialogSession,resetDialogSessions} from '../package/app/www/dialog-session.js';

test('身份失效先作废异步工作，再按上层优先关闭业务窗口',t=>{
 const previous=globalThis.document;t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const order=[],work=dialogSession();let invalidated=false;
 const dialog=name=>({open:true,isConnected:true,close(){assert.equal(work(),false);assert.equal(invalidated,true);this.open=false;order.push(name);}});
 const main=dialog('editor'),confirmation=dialog('confirmation'),picker=dialog('picker'),active=dialogSession(confirmation);
 globalThis.document={querySelectorAll:()=>[main,confirmation,picker]};
 resetDialogSessions(()=>{invalidated=true;});assert.deepEqual(order,['picker','confirmation','editor']);assert.equal(active(),false);
 assert.equal(dialogSession()(),true);
});

test('关闭或移除原窗口后旧异步结果不可继续回填，新窗口仍有效',()=>{
 const old={open:true,isConnected:true},active=dialogSession(old);assert.equal(active(),true);
 old.open=false;assert.equal(active(),false);old.open=true;old.isConnected=false;assert.equal(active(),false);
 assert.equal(dialogSession({open:true,isConnected:true})(),true);
});
