import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
const user={memberId:'p',name:'摄影师测试',role:'admin',workRoles:['photographer']};
let state={revision:1,user,members:[{id:'p',name:user.name,role:'admin',workRoles:['photographer'],active:true,availability}],bookings:[{id:'b',kind:'shoot',title:'长中文标题测试人像摄影',category:'人像摄影',photographerId:'p',start:day+'T16:00',end:day+'T17:00',status:'confirmed',assistantIds:[],editable:true,pricing:{mode:'custom',totalCents:16800},customerId:'c',location:'彩虹沙滩'}],customers:[{id:'c',name:'测试客户',ownerId:'p',phone:'13800000000',notes:'备注',tags:[]}],packages:[{id:'pkg',name:'人像摄影',published:true,priceCents:16800,unit:'套',durationMinutes:60,retouchedPhotos:9,originalPhotos:20,extraPhotoPriceCents:2000}],media:[],payments:[],shares:[],dailyIncome:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability,amapKey:'test-map-key-1234567890',amapCity:'厦门'},mapConfigured:true,mapKeyConfigured:true,mapSecretConfigured:true,weatherKey:'local-test-weather-key',feishuApp:{configured:false}};
let rejectSave=false;const writes=[];
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');
  if(req.method==='PATCH'&&route==='/api/settings'){
   let body='';req.on('data',data=>body+=data);req.on('end',()=>{const data=JSON.parse(body);writes.push(data);if(rejectSave){rejectSave=false;res.writeHead(400);res.end(JSON.stringify({error:'用于回归测试的保存失败'}));return;}state={...state,revision:state.revision+1,settings:{...state.settings,...data}};res.end(JSON.stringify({revision:state.revision}));});return;
  }
  if(route==='/api/state')return res.end(JSON.stringify(state));
  if(route==='/api/revision')return res.end(JSON.stringify({revision:state.revision}));
  if(route==='/api/gallery-roots')return res.end(JSON.stringify({paths:[],local:true}));
  if(route==='/api/notifications/jobs')return res.end(JSON.stringify({jobs:[],total:0}));
  if(route==='/api/weather/config')return res.end(JSON.stringify({enabled:false,configured:false,cities:[]}));
  if(route==='/api/staff')return res.end(JSON.stringify({enabled:false,bindings:[],tasks:[],audit:[],jobs:[],bindingRequests:[],external:{config:{},jobs:[]}}));
  return res.end('{}');
 }
 const name=route==='/'||!route?'index.html':route.slice(1);
 if(!/^[a-z0-9.-]+$/.test(name)){res.writeHead(404);return res.end();}
 const file=path.join('package/app/www',name);if(!fs.existsSync(file)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(file));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[],results=[];
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-ui-061');fs.mkdirSync(output,{recursive:true});
try{
 const page=await browser.newPage({viewport:{width:1280,height:950}});page.on('pageerror',error=>errors.push(error.message));
 await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor();
 for(const width of [320,360,390,430,768,1280]){
  await page.setViewportSize({width,height:950});
  for(const view of ['schedule','customers','packages','media','team','settings','workspace']){
   await page.locator(`.sidebar [data-nav="${view}"]`).evaluate(button=>button.click());
   const overflow=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth);assert.ok(overflow<=1,`${view} overflow ${width}: ${overflow}`);
   results.push({width,view,overflow});
  }
  await page.locator('.sidebar [data-nav="settings"]').evaluate(button=>button.click());
  await page.locator('[data-map-settings]').click();
  assert.equal(await page.locator('#editor').evaluate(dialog=>dialog.open),true);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'dialog overflow '+width);
  const size=await page.locator('#save').evaluate(button=>({height:button.getBoundingClientRect().height,radius:getComputedStyle(button).borderRadius}));
  assert.ok(size.height>=(width<=430?44:38),'primary button too short '+width+': '+size.height);
  if(width===390||width===1280)await page.screenshot({path:path.join(output,'settings-'+width+'.png')});
  await page.locator('#editor [data-close]').last().click();
 }
 await page.setViewportSize({width:390,height:950});await page.locator('[data-map-settings]').click();await page.locator('[name=amapCity]').fill('泉州');
 rejectSave=true;await page.locator('#save').click();await page.locator('#form-error').filter({hasText:'用于回归测试的保存失败'}).waitFor();
 assert.equal(await page.locator('[name=amapCity]').inputValue(),'泉州');assert.equal(await page.locator('#editor').evaluate(dialog=>dialog.open),true);
 await page.locator('#save').click();await page.waitForFunction(()=>!document.querySelector('#editor').open);assert.equal(state.settings.amapCity,'泉州');assert.equal(writes.length,2);
 await page.locator('[data-gallery="settings"]').first().click();await page.locator('#dialog-title').filter({hasText:'客片根文件夹'}).waitFor();await page.locator('#editor [data-close]').last().click();
 const picker=await browser.newPage({viewport:{width:390,height:800}});picker.on('pageerror',error=>errors.push(error.message));await picker.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/map-picker.html`);
 assert.equal(await picker.evaluate(()=>getComputedStyle(document.documentElement).getPropertyValue('--green').trim()),'#177e75');assert.ok(await picker.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));await picker.close();
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,writes:writes.length,errors},null,2));
 console.log(`PASS ${results.length} page/width layouts; 6 editor sizes; failed-save draft and retry; screenshots: ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
