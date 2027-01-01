import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
let role='admin',revision=1,daily=[],stateReads=0,revenueReads=0,writes=[];
const user=()=>({memberId:'p',name:'测试人员',role:role==='admin'?'admin':'member',businessAccess:role!=='participant',workRoles:[role==='admin'?'other':role==='participant'?'assistant':role]});
const booking=(id,owner,total,cost)=>({id,kind:'shoot',title:id,category:'人像摄影',photographerId:owner,start:'2026-12-15T10:00',end:'2026-12-15T11:00',status:'confirmed',editable:true,pricing:{mode:'custom',totalCents:total},costs:[{category:'场地',amountCents:cost,status:'paid'}],assistantIds:[],location:'摄影棚'});
function reset(){revision=1;stateReads=0;revenueReads=0;writes=[];daily=[{id:'dp',date:'2026-12-15',ownerId:'p',location:'海边',amountCents:5000,wechatCents:3000,alipayCents:2000,updatedAt:'v1',events:[{id:'entry',action:'entry',wechatCents:1000,alipayCents:0},{id:'total',action:'total',wechatCents:3000,alipayCents:2000}]},{id:'zero',date:'2026-12-16',ownerId:'p',location:'归零地点',amountCents:0,wechatCents:0,alipayCents:0,updatedAt:'v1',events:[]},{id:'dq',date:'2026-12-15',ownerId:'q',location:'其他人员地点',amountCents:2000,wechatCents:0,alipayCents:2000,updatedAt:'v1',events:[]}];}
const state=()=>({revision,user:user(),members:[{id:'p',name:'测试人员',role:user().role,businessAccess:user().businessAccess,workRoles:user().workRoles,active:true,availability},{id:'q',name:'其他摄影师',role:'photographer',workRoles:['photographer'],active:true,availability}],bookings:[booking('本人拍摄','p',10000,1000),booking('他人拍摄','q',20000,2000)],payments:[{id:'early',bookingId:'本人拍摄',photographerId:'p',date:'2025-12-31',type:'receipt',amountCents:4000,method:'wechat'},{id:'current',bookingId:'本人拍摄',photographerId:'p',date:'2026-12-15',type:'receipt',amountCents:3000,method:'alipay'},{id:'future',bookingId:'本人拍摄',photographerId:'p',date:'2027-01-01',type:'refund',amountCents:1000,method:'wechat'},{id:'other',bookingId:'他人拍摄',photographerId:'q',date:'2026-12-15',type:'receipt',amountCents:5000,method:'wechat'}],dailyIncome:daily,customers:[],packages:[],media:[],shares:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability},feishuApp:{configured:false}});
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');res.setHeader('Cache-Control','no-store');
  if(route==='/api/daily-income'&&req.method==='POST'){
   let raw='';req.on('data',chunk=>raw+=chunk);req.on('end',()=>{const body=JSON.parse(raw);writes.push(body);let row=daily.find(row=>row.ownerId===body.ownerId&&row.date===body.date&&row.location===body.location);if(body.action==='entry'){if(!row){row={id:'new-entry',ownerId:body.ownerId,date:body.date,location:body.location,wechatCents:0,alipayCents:0,amountCents:0,events:[]};daily.push(row);}row.wechatCents+=body.wechatCents;row.alipayCents+=body.alipayCents;row.amountCents=row.wechatCents+row.alipayCents;row.updatedAt='new-version';row.events.push({id:'new-event',action:'entry',wechatCents:body.wechatCents,alipayCents:body.alipayCents});assert.match(body.requestId,/^[a-f0-9]{32}$/);revision++;res.end(JSON.stringify({revision}));return;}assert.ok(row);assert.equal(body.action,'total');Object.assign(row,{wechatCents:body.wechatCents,alipayCents:body.alipayCents,amountCents:body.wechatCents+body.alipayCents,updatedAt:'v2'});row.events.push({id:'new-total',action:'total',wechatCents:body.wechatCents,alipayCents:body.alipayCents});revision++;res.end(JSON.stringify({revision}));});return;
  }
  if(route==='/api/state'){stateReads++;return res.end(JSON.stringify(state()));}
  if(route==='/api/revision')return res.end(JSON.stringify({revision}));
  if(route==='/api/revenue'){revenueReads++;return res.end('{"rows":[{"name":"混合团队汇总","netCents":15000,"costCents":3000}]}');}
  if(route==='/api/staff')return res.end('{"enabled":false,"bindings":[],"tasks":[],"jobs":[],"audit":[]}');
  if(route==='/api/gallery-roots')return res.end('{"paths":[],"local":true}');
  return res.end('{}');
 }
 const name=route==='/'||!route?'index.html':route.slice(1),file=path.join('package/app/www',name);
 if(!/^[a-z0-9.-]+$/.test(name)||!fs.existsSync(file)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(file));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[],results=[];
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-ledger-scopes-075');fs.mkdirSync(output,{recursive:true});
try{
 for(const currentRole of ['admin','photographer','makeup','assistant','other'])for(const width of [320,390,768,1280]){
  role=currentRole;reset();const page=await browser.newPage({viewport:{width,height:950}});page.on('pageerror',error=>errors.push(error.message));
  const nav=view=>page.locator(`.sidebar [data-nav="${view}"]`).evaluate(button=>button.click());
  await page.addInitScript(()=>Object.defineProperty(Crypto.prototype,'randomUUID',{value:undefined,configurable:true}));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor({state:'attached'});
  await nav('workspace');
  for(const target of ['schedule','customers','media','dailyIncome'])assert.equal(await page.locator(`.workbench [data-nav="${target}"]`).count(),0);
  for(const target of ['schedule','customers','media'])assert.equal(await page.locator(`#mobile-nav [data-nav="${target}"]`).count(),1);
  const business=page.locator('[data-tool-group]').filter({has:page.locator('h3',{hasText:/^经营$/})});assert.equal(await business.locator('[data-nav="packages"]').count(),1);assert.equal(await business.locator('[data-nav="revenue"]').count(),1);
  await nav('schedule');
  if(width===1280){await page.locator('#primary-action').click();await page.locator('#editor [name=photographerId]').waitFor({state:'attached'});assert.equal(await page.locator('#editor [name=photographerId]').inputValue(),'p');assert.ok(await page.locator('#dialog-body').textContent().then(t=>t.includes('主导人员')));await page.locator('#editor').evaluate(el=>el.close());}
  if(await page.locator('#calendar-income-action').isVisible()){
   const boxes=await page.locator('#calendar-income-action,#primary-action').evaluateAll(nodes=>nodes.map(n=>n.getBoundingClientRect().top));assert.ok(Math.abs(boxes[0]-boxes[1])<2,'calendar actions should align');await page.locator('#calendar-income-action').click();
  }else{await page.locator('#mobile-create').click();await page.locator('[data-mobile-create="income"]').click();}
  await page.locator('#dialog-title').filter({hasText:'零散收入 · 记收入'}).waitFor();
  if(role==='admin'&&width===1280){await page.locator('[name=entryAmount]').fill('12.50');await page.locator('#save').click();await page.waitForFunction(()=>!document.querySelector('#editor').open);assert.equal(writes[0].wechatCents,1250);}else await page.locator('#editor').evaluate(el=>el.close());
  await nav('revenue');await page.locator('.ledger-scope').waitFor();assert.equal(await page.locator('#primary-action').isVisible(),false);assert.equal(await page.locator('#content [data-income-new]').count(),0);
  await page.locator('#revenue-month').evaluate(el=>{el.value='2026-12';el.dispatchEvent(new Event('change',{bubbles:true}));});await page.waitForFunction(()=>document.querySelector('.revenue-period-range')?.textContent.includes('2026-12-01'));
  assert.equal(await page.locator('.ledger-main-number').textContent(),role==='admin'?'¥340.00':'¥140.00');
  const before={stateReads,revenueReads};
  await page.locator('[data-ledger-scope=projects]').click();assert.equal(await page.locator('.ledger-main-number').textContent(),role==='admin'?'¥270.00':'¥90.00');assert.equal(await page.locator('.ledger-team').count(),0);
  await page.locator('[data-ledger-scope=daily]').click();assert.equal(await page.locator('.ledger-main-number').textContent(),role==='admin'?'¥70.00':'¥50.00');assert.equal(await page.locator('.ledger-team').count(),0);assert.equal(await page.locator('[data-income-edit="zero"]').count(),1);
  assert.equal(await page.locator('[data-income-edit="dq"]').count(),role==='admin'?1:0);assert.ok((await page.locator('.income-place-analysis').textContent()).includes('海边'));
  assert.deepEqual({stateReads,revenueReads},before,'scope switch fetched data');
  await page.locator('[data-income-location="zero"]').click();await page.locator('#dialog-title').filter({hasText:'设置零散地点'}).waitFor();await page.locator('#editor').evaluate(dialog=>dialog.close());
  await page.locator('[data-revenue-period=year]').click();await page.locator('#revenue-year').fill('2026');await page.locator('#revenue-year').dispatchEvent('change');await page.locator('.ledger-title h2').filter({hasText:'2026 年经营总览'}).waitFor();
  assert.equal(await page.locator('[data-ledger-scope=daily]').getAttribute('aria-pressed'),'true');assert.equal(await page.locator('[data-ledger-select-month]').count(),12);
  for(const metric of ['daily','wechat','alipay'])assert.equal(await page.locator(`[data-ledger-metric="${metric}"]`).count(),1);
  await page.locator('[data-ledger-metric=wechat]').click();await page.locator('[data-ledger-select-month="12"]').click();assert.equal(await page.locator('.ledger-chart-heading b').textContent(),'¥30.00');
  await page.locator('[data-ledger-open-month="2026-12"]').click();await page.locator('#revenue-month').waitFor({state:'attached'});assert.equal(await page.locator('[data-ledger-scope=daily]').getAttribute('aria-pressed'),'true');
  assert.equal(await page.locator('#income-month,#income-year,[data-income-period]').count(),0,'separate income period controls survived');
  if(role==='admin'&&width===1280){
   await page.locator('[data-income-edit="dp"]').click();await page.locator('[data-income-mode=total]').click();await page.locator('[name=wechatAmount]').fill('40.00');await page.locator('[name=alipayAmount]').fill('20.00');await page.locator('#save').click();await page.waitForFunction(()=>!document.querySelector('#editor').open);assert.equal(writes.length,2);await page.waitForFunction(()=>document.querySelector('.ledger-main-number')?.textContent==='¥80.00');
   await page.locator('[data-ledger-scope=all]').click();assert.equal(await page.locator('.ledger-main-number').textContent(),'¥350.00');
   await page.evaluate(()=>{const button=document.createElement('button');button.dataset.nav='dailyIncome';button.textContent='旧入口';document.body.append(button);button.click();button.remove();});await page.waitForFunction(()=>document.querySelector('[data-ledger-scope=daily]')?.getAttribute('aria-pressed')==='true');assert.equal(await page.locator('#page-title').textContent(),'营业统计');
  }
  if(width===390)await page.screenshot({path:path.join(output,`${role}-390.png`)});
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`${role}/${width}: overflow`);results.push({role,width,scopeSwitchLocal:true,yearToMonth:true,zeroHistory:true});await page.close();
 }
 role='participant';reset();const crew=await browser.newPage();crew.on('pageerror',error=>errors.push(error.message));await crew.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await crew.locator('#profile .avatar').waitFor({state:'attached'});await crew.locator('.sidebar [data-nav=workspace]').evaluate(button=>button.click());assert.equal(await crew.locator('.workbench [data-nav=revenue],.workbench [data-nav=packages]').count(),0);assert.equal(await crew.locator('.ledger-scope').count(),0);await crew.locator('.sidebar [data-nav=schedule]').evaluate(button=>button.click());assert.equal(await crew.locator('#calendar-income-action').isVisible(),false);await crew.close();
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,crew:true,errors},null,2));
 console.log(`PASS ${results.length} role/width scope cases plus crew permissions; workspace, local scope, shared dates, year/month and income correction. ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
