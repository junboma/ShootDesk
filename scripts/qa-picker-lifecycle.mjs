import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const output=path.join(os.tmpdir(),'lumotionflow-picker-070');fs.mkdirSync(output,{recursive:true});
const html=`<!doctype html><meta charset="utf-8"><body><form id="form"><fieldset id="fields">${Array.from({length:20},(_,i)=>`<label>选项${i}<select name="s${i}"><option value="a">甲</option><option value="b">乙</option></select></label>`).join('')}</fieldset></form><section id="gallery"></section><script type="module">import {installControlPickers} from '/control-pickers.js';window.pickers=installControlPickers();window.ready=true;</script>`;
const server=http.createServer((req,res)=>{
 const name=req.url.slice(1);
 if(!name){res.setHeader('Content-Type','text/html;charset=utf-8');return res.end(html);}
 if(!['control-pickers.js','dialog-session.js','ui.js'].includes(name)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type','text/javascript');res.end(fs.readFileSync(path.join('package/app/www',name)));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[];
try{
 const page=await browser.newPage();page.on('pageerror',error=>errors.push(error.message));
 await page.addInitScript(()=>{
  window.work={documentScans:0,selectedReads:0};
  const query=document.querySelectorAll.bind(document);
  document.querySelectorAll=function(selector){if(selector==='select,input[type=date],input[type=time],input[type=datetime-local],input[type=month]')window.work.documentScans++;return query(selector);};
  const descriptor=Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'selectedOptions');
  Object.defineProperty(HTMLSelectElement.prototype,'selectedOptions',{...descriptor,get(){window.work.selectedReads++;return descriptor.get.call(this);}});
 });
 await page.goto(`http://127.0.0.1:${server.address().port}/`);await page.waitForFunction(()=>window.ready);
 await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
 assert.equal(await page.locator('.ui-picker-trigger').count(),20);
 const work=await page.evaluate(async()=>{
  window.work={documentScans:0,selectedReads:0};const gallery=document.querySelector('#gallery');
  for(let batch=0;batch<50;batch++){
   gallery.innerHTML='<span>缩略图已更新</span>'.repeat(10);gallery.hidden=batch%2===0;
   await new Promise(resolve=>requestAnimationFrame(resolve));
  }
  return window.work;
 });
 console.log('Unrelated DOM churn:',JSON.stringify(work));
 fs.writeFileSync(path.join(output,process.env.PICKER_BASELINE==='1'?'baseline.json':'optimized.json'),JSON.stringify(work,null,2));
 if(process.env.PICKER_BASELINE==='1')process.exitCode=0;
 else{
  assert.equal(work.documentScans,0,'unrelated gallery updates must not scan the document');
  assert.equal(work.selectedReads,0,'unrelated updates must not resync every select');
  await page.evaluate(()=>{const select=document.createElement('select');select.id='dynamic';select.innerHTML='<option value="a">动态甲</option><option value="b">动态乙</option>';document.body.append(select);});
  await page.locator('#dynamic+button').waitFor();
  await page.evaluate(()=>document.querySelector('#dynamic').options[0].textContent='更新后的甲');
  await page.locator('#dynamic+button').filter({hasText:'更新后的甲'}).waitFor();
  await page.locator('#dynamic+button').click();
  await page.evaluate(()=>{const extra=document.createElement('input');extra.type='date';document.body.append(extra);document.querySelector('#dynamic').options[1].disabled=true;});
  await page.waitForFunction(()=>!document.querySelector('#ui-control-picker').open);
  await page.locator('#dynamic+button').click();assert.equal(await page.locator('[data-option="1"]').isDisabled(),true);await page.locator('[data-picker-close]').click();
  await page.locator('#dynamic').evaluate(node=>{node.value='a';node.dispatchEvent(new Event('change',{bubbles:true}));});await page.locator('#dynamic+button').filter({hasText:'更新后的甲'}).waitFor();
  await page.evaluate(()=>document.querySelector('#fields').disabled=true);await page.waitForFunction(()=>document.querySelector('#fields button').disabled);
  await page.evaluate(()=>document.querySelector('#dynamic').remove());await page.waitForFunction(()=>document.querySelectorAll('.ui-picker-trigger').length===21);
  await page.evaluate(()=>{const input=document.createElement('input');input.id='native';input.type='date';input.setAttribute('tabindex','2');input.setAttribute('aria-hidden','false');document.body.append(input);});
  await page.locator('#native+button').waitFor();await page.locator('#native').evaluate(node=>node.dataset.nativePicker='true');
  await page.waitForFunction(()=>!document.querySelector('#native').classList.contains('ui-picker-source'));
  assert.equal(await page.locator('#native').getAttribute('tabindex'),'2');assert.equal(await page.locator('#native').getAttribute('aria-hidden'),'false');
  await page.locator('#native').evaluate(node=>{node.dataset.nativePicker='false';node.type='time';});await page.locator('#native+button').waitFor();
  await page.locator('#native').evaluate(node=>node.type='text');await page.waitForFunction(()=>!document.querySelector('#native').classList.contains('ui-picker-source'));
  await page.evaluate(()=>{const dialog=document.createElement('dialog');dialog.id='owner';dialog.innerHTML='<input type="time" value="09:00">';document.body.append(dialog);dialog.showModal();});
  await page.locator('#owner .ui-picker-trigger').click();assert.equal(await page.locator('#ui-control-picker').evaluate(node=>node.open),true);
  await page.locator('#owner').evaluate(node=>node.close());await page.waitForFunction(()=>!document.querySelector('#ui-control-picker').open);
  assert.deepEqual(errors,[]);console.log('PASS dynamic controls/options, disabled ancestors, native opt-out, source type changes, owner close, removal cleanup.');
 }
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
