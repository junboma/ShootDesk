import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
const user={memberId:'p',name:'摄影师测试',role:'admin',workRoles:['photographer']};
let state={revision:1,user,members:[{id:'p',name:user.name,role:'admin',workRoles:['photographer'],active:true,availability}],bookings:[{id:'b',kind:'shoot',title:'长中文标题测试人像摄影',category:'人像摄影',photographerId:'p',start:day+'T16:00',end:day+'T17:00',status:'confirmed',assistantIds:[],editable:true,pricing:{mode:'custom',totalCents:16800},customerId:'c',location:'彩虹沙滩'}],customers:[{id:'c',name:'测试客户',ownerId:'p',phone:'13800000000',notes:'备注',tags:[]}],packages:[{id:'pkg',name:'人像摄影',published:true,priceCents:16800,unit:'套',durationMinutes:60,retouchedPhotos:9,originalPhotos:20,extraPhotoPriceCents:2000}],media:[],payments:[],shares:[],dailyIncome:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability,amapKey:'test-map-key-1234567890',amapCity:'厦门'},mapConfigured:true,mapKeyConfigured:true,mapSecretConfigured:true,weatherKey:'local-test-weather-key',feishuApp:{configured:true,appId:'cli_settings_local',tenantKey:'tenant_settings_local',appSecretConfigured:true}};
let rejectSave=false;const writes=[];
const feishu={enabled:true,appReady:true,runtime:{status:'connected'},bindings:2,pendingBindings:1,used:12,config:{tasks:true,calendar:true,bitable:true,monthlyBudget:1000,pollMinutes:60,calendarId:'cal_local',baseToken:'base_local',tableId:'table_local'}};
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');
  if(route==='/api/staff'&&req.method==='POST'){
   let body='';req.on('data',data=>body+=data);req.on('end',()=>{const command=JSON.parse(body);writes.push(command);if(command.action==='sync-toggle')feishu.config[command.feature]=command.enabled;else if(command.action==='sync-config')feishu.config=command.config;else if(command.action==='enable-service')feishu.enabled=command.enabled;state.revision++;res.end(JSON.stringify({revision:state.revision,staff:{}}));});return;
  }
  if(route==='/api/staff'&&new URL(req.url,'http://localhost').searchParams.get('kind')==='settings')return res.end(JSON.stringify({...feishu,revision:state.revision}));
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
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-enterprise-067');fs.mkdirSync(output,{recursive:true});
try{
 const page=await browser.newPage({viewport:{width:1280,height:950}});page.on('pageerror',error=>errors.push(error.message));
 await page.context().route('https://open.feishu.cn/**',route=>route.fulfill({contentType:'text/html',body:'<title>Official documentation click regression</title>'}));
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
  await page.locator('[data-feishu-controls="config"]:enabled').click();
  await page.locator('#dialog-title').filter({hasText:'飞书同步设置与调用保护'}).waitFor();
  if(width===390||width===1280)await page.screenshot({path:path.join(output,'sync-config-'+width+'.png')});
  if(width===390){
   await page.locator('#editor [name=monthlyBudget]').fill('900000');const prior=writes.length;state.revision++;
   await page.locator('#save').click();await page.waitForFunction(()=>!document.querySelector('#save').disabled);
   assert.equal(writes.length,prior+1);assert.equal(await page.locator('#form-error').isVisible(),false);assert.equal(await page.locator('#write-conflict').evaluate(el=>el.open),false);assert.equal(await page.locator('#editor').evaluate(el=>el.open),true);
   assert.equal(await page.locator('#editor [name=monthlyBudget]').inputValue(),'900000');
  }
  await page.locator('#editor .feishu-usage>summary').click();
  for(const name of ['monthlyBudget','pollMinutes','calendarId','baseToken','tableId'])assert.ok(await page.locator(`#editor label.field:has([name="${name}"]) .feishu-doc-link`).count()>0,'missing help '+name);
  await page.locator('#editor summary').filter({hasText:'待办、日历、表格各需要哪些权限'}).click();
  if(width===390){
   await page.locator('#editor label.field:has([name="calendarId"]) .sync-field-guide>summary').click();
   const link=page.locator('#editor label.field:has([name="calendarId"]) a').filter({hasText:'获取应用主日历 ID'});
   const href=await link.getAttribute('href'),before=writes.length;
   const [popup]=await Promise.all([page.waitForEvent('popup'),link.click()]);await popup.waitForLoadState();assert.equal(popup.url(),href);await popup.close();assert.equal(writes.length,before);assert.equal(await page.locator('#editor').evaluate(node=>node.open),true);
  }

  assert.match(await page.locator('#editor .feishu-usage').innerText(),/机器人卡片/);
  assert.ok(await page.locator('#editor').evaluate(node=>node.scrollWidth<=node.clientWidth+1),'expanded usage dialog overflow '+width);
  await page.locator('#editor [data-close]').last().click();
  await page.locator('#feishu-controls-card .feishu-usage>summary').click();
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'expanded usage page overflow '+width);
  await page.locator('#feishu-controls-card .feishu-usage>summary').click();
  await page.locator('[data-notification-settings]').click();
  for(const name of ['notificationWebhook','notificationSecret'])assert.ok(await page.locator(`#editor label.field:has([name="${name}"]) .feishu-doc-link`).count()>0,'missing group webhook help '+name);
  assert.ok(await page.locator('#editor').evaluate(node=>node.scrollWidth<=node.clientWidth+1),'webhook help overflow '+width);
  await page.locator('#editor [data-close]').last().click();
  await page.locator('[data-feishu-app-settings]').click();
  for(const name of ['appId','appSecret','tenantKey','detailBaseUrl'])assert.ok(await page.locator(`#editor label.field:has([name="${name}"]) .feishu-doc-link`).count()>0,'missing application help '+name);
  assert.equal(await page.locator('#editor [name="appSecret"]').inputValue(),'');
  assert.ok(await page.locator('#editor').evaluate(node=>node.scrollWidth<=node.clientWidth+1),'application help overflow '+width);
  await page.locator('#editor [data-close]').last().click();
  await page.locator('.feishu-setup-guide>summary').click();
  assert.match(await page.locator('.feishu-setup-guide').innerText(),/事件配置/);assert.match(await page.locator('.feishu-setup-guide').innerText(),/回调配置/);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'setup guide overflow '+width);
  await page.locator('.feishu-setup-guide>summary').click();
 }
 await page.setViewportSize({width:390,height:950});await page.locator('.sidebar [data-nav="settings"]').evaluate(button=>button.click());
 await page.locator('[data-feishu-feature="bitable"]:enabled').waitFor();
 assert.equal(await page.locator('[data-feishu-feature="tasks"]').getAttribute('aria-checked'),'true');
 await page.locator('[data-feishu-feature="bitable"]').click();await page.waitForFunction(()=>document.querySelector('[data-feishu-feature="bitable"]')?.getAttribute('aria-checked')==='false');
 assert.equal(feishu.config.tasks,true);assert.equal(feishu.config.calendar,true);assert.equal(feishu.config.baseToken,'base_local');
 await page.locator('[data-feishu-feature="bitable"]').click();await page.locator('#dialog-title').filter({hasText:'开启多维表格'}).waitFor();await page.locator('#save').click();await page.waitForFunction(()=>!document.querySelector('#editor').open);await page.waitForFunction(()=>document.querySelector('[data-feishu-feature="bitable"]')?.getAttribute('aria-checked')==='true');
 await page.locator('[data-feishu-controls="config"]').click();await page.locator('#dialog-title').filter({hasText:'飞书同步设置与调用保护'}).waitFor();assert.equal(await page.locator('#editor [name=bitable]').isChecked(),true);await page.locator('#editor [data-close]:visible').last().click();
 await page.locator('[data-feishu-app-settings]').click();assert.equal(await page.locator('#editor [name=tenantKey]').isVisible(),true);assert.equal(await page.locator('#editor [name=testOpenId]').isVisible(),false);for(const name of ['appId','appSecret','tenantKey','detailBaseUrl'])assert.ok(await page.locator(`#editor label.field:has([name="${name}"]) .feishu-doc-link`).count()>0,'missing basic field help '+name);await page.screenshot({path:path.join(output,'enterprise-fields-390.png')});await page.locator('#editor [data-close]:visible').last().click();
 await page.locator('#toast').waitFor({state:'hidden'});assert.equal(await page.locator('.settings-navigation a').count(),4);assert.equal(await page.locator('.settings-section').count(),4);assert.equal(await page.locator('#feishu-diagnostics,[data-feishu-app-test]').count(),0);await page.locator('.settings-navigation').scrollIntoViewIfNeeded();await page.screenshot({path:path.join(output,'settings-page-390.png'),fullPage:true});await page.locator('#feishu-controls-card').screenshot({path:path.join(output,'feishu-controls-390.png')});
 await page.locator('#feishu-controls-card').evaluate(node=>node.dataset.beforeResize='yes');await page.setViewportSize({width:1280,height:950});await page.waitForFunction(()=>!document.querySelector('#feishu-controls-card')?.dataset.beforeResize);await page.locator('[data-feishu-feature=bitable]:enabled').waitFor();await page.locator('#feishu-controls-card').screenshot({path:path.join(output,'feishu-controls-1280.png')});
 await page.locator('.settings-navigation').scrollIntoViewIfNeeded();await page.screenshot({path:path.join(output,'settings-page-1280.png'),fullPage:true});await page.screenshot({path:path.join(output,'settings-preview-1280.png')});await page.locator('.settings-navigation a[href="#settings-data"]').click();await page.locator('#settings-data .settings-note summary').click();assert.equal(await page.locator('#settings-data .settings-note').evaluate(node=>node.open),true);assert.equal(await page.locator('#restore-file').count(),1);
 state={...state,revision:state.revision+1,media:[{id:'qa-media',kind:'album',purpose:'client',title:'客片回填回归',url:'https://example.invalid/album',ownerId:'p',photographerId:'',customerId:'',makeupArtistId:'',assistantIds:[]}]};
 await Promise.all([page.waitForResponse(response=>response.url().endsWith('/api/state')),page.locator('#refresh').click()]);
 await page.locator('.sidebar [data-nav="media"]').evaluate(node=>node.click());await page.locator('[data-gallery-edit="qa-media"]').click();
 const beforeAssociation=writes.length;
 await page.locator('#editor [name="bookingId"]').evaluate(node=>{node.value='b';node.dispatchEvent(new Event('change',{bubbles:true}));});
 assert.equal(await page.locator('#editor [name="photographerId"]').inputValue(),'p');assert.equal(await page.locator('#editor [name="customerId"]').inputValue(),'c');assert.equal(await page.locator('#editor [name="shotAt"]').inputValue(),state.bookings[0].start);
 await page.locator('#editor [name="photographerId"]+button').filter({hasText:user.name}).waitFor();await page.locator('#editor [name="customerId"]+button').filter({hasText:'测试客户'}).waitFor();await page.locator('#editor [name="shotAt"]+button').filter({hasText:'16:00'}).waitFor();assert.equal(writes.length,beforeAssociation);await page.locator('#editor').evaluate(node=>node.close());
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,commands:writes,errors},null,2));
 console.log(`PASS ${results.length} layouts; independent Base off/on, other flags/resources preserved; direct config/credentials entry; formal enterprise config; field links open safely; expanded guidance fits; retired test UI absent; gallery booking fields and picker labels stay synced. Screenshots: ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
