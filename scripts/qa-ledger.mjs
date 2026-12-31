import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
let role='admin';
const user=()=>({memberId:'p',name:'测试摄影师',role,workRoles:['photographer']});
const booking=(id,owner,date,total,cost)=>({id,kind:'shoot',title:id,category:'人像摄影',photographerId:owner,start:date+'T10:00',end:date+'T11:00',status:'confirmed',editable:true,pricing:{mode:'custom',totalCents:total},costs:[{category:'场地',amountCents:cost,status:'paid'}],assistantIds:[],location:'摄影棚'});
const state=()=>({revision:1,user:user(),members:[{id:'p',name:'测试摄影师',role,workRoles:['photographer'],active:true,availability},{id:'q',name:'其他摄影师',role:'photographer',workRoles:['photographer'],active:true,availability}],bookings:[booking('本月拍摄','p','2026-12-15',10000,1000),booking('他人拍摄','q','2026-12-18',20000,2000)],payments:[{id:'early',bookingId:'本月拍摄',photographerId:'p',date:'2025-12-31',type:'receipt',amountCents:5000,method:'wechat'},{id:'current',bookingId:'本月拍摄',photographerId:'p',date:'2026-12-15',type:'receipt',amountCents:3000,method:'alipay'},{id:'refund',bookingId:'本月拍摄',photographerId:'p',date:'2026-12-16',type:'refund',amountCents:1000,method:'wechat'}],dailyIncome:[{id:'daily',date:'2026-12-15',ownerId:'p',amountCents:2000,wechatCents:2000,alipayCents:0}],customers:[],packages:[],media:[],shares:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability},feishuApp:{configured:false}});
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');
  if(route==='/api/state')return res.end(JSON.stringify(state()));
  if(route==='/api/revision')return res.end('{"revision":1}');
  if(route==='/api/revenue')return res.end('{"rows":[]}');
  if(route==='/api/staff')return res.end('{"enabled":false,"bindings":[],"tasks":[],"jobs":[],"audit":[]}');
  if(route==='/api/gallery-roots')return res.end('{"paths":[],"local":true}');
  return res.end('{}');
 }
 const name=route==='/'||!route?'index.html':route.slice(1);
 if(!/^[a-z0-9.-]+$/.test(name)){res.writeHead(404);return res.end();}
 const file=path.join('package/app/www',name);if(!fs.existsSync(file)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(file));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[],results=[];
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-ledger-071');fs.mkdirSync(output,{recursive:true});
try{
 const page=await browser.newPage();page.on('pageerror',e=>errors.push(e.message));
 for(const currentRole of ['admin','photographer'])for(const width of [320,390,768,1280]){
  role=currentRole;await page.setViewportSize({width,height:950});
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor({state:'attached'});
  await page.locator('.sidebar [data-nav="revenue"]').evaluate(el=>el.click());
  await page.locator('[data-revenue-period="year"]').click();
  await page.locator('#revenue-year').fill('2026');await page.locator('#revenue-year').dispatchEvent('change');
  await page.locator('.ledger-title h2').filter({hasText:'2026 年经营总览'}).waitFor();
  assert.equal(await page.locator('[data-ledger-select-month]').count(),12);
  assert.equal(await page.locator('.ledger-main-number').innerText(),currentRole==='admin'?'¥290.00':'¥110.00');
  assert.equal(await page.locator('.ledger-project-link').count(),0);
  await page.locator('[data-ledger-metric="count"]').click();await page.locator('[data-ledger-select-month="12"]').click();
  assert.equal(await page.locator('.ledger-chart-heading b').innerText(),currentRole==='admin'?'2 单':'1 单');
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`${currentRole} ${width}: annual overflow`);
  if(currentRole==='admin'&&(width===390||width===1280))await page.screenshot({path:path.join(output,`annual-${width}.png`)});
  await page.locator('[data-ledger-open-month="2026-12"]').click();await page.locator('.ledger-project-link').first().waitFor();
  assert.equal(await page.locator('.ledger-project-link').count(),currentRole==='admin'?2:1);
  assert.ok((await page.locator('.ledger-received-breakdown').innerText()).includes('项目 ¥70.00'));
  await page.locator('[data-ledger-tab="cash"]').click();
  assert.equal(await page.locator('.ledger-main-number').innerText(),currentRole==='admin'?'¥10.00':'¥30.00');
  assert.ok(!(await page.locator('#content').innerText()).includes('2025-12-31'),'cross-year receipt leaked into current cash details');
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`${currentRole} ${width}: monthly overflow`);
  results.push({role:currentRole,width,annual:true,monthly:true});
 }
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,errors},null,2));
 console.log(`PASS ${results.length} role/width combinations: annual metrics, month navigation, cash/project basis, scope and overflow. ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
