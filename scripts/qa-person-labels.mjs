import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
import {personLabel as oldLabel,workRoles} from '../tests/fixtures/people-baseline-072.mjs';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
let phase=0,session='a';
function members(){
 const rows=[{id:'p',name:session==='b'?'另一账号':' M 君 ',role:'admin',workRoles:['photographer'],active:true,availability},{id:'q',name:session==='b'?'另一账号':phase===1?'改名后':'m君',role:'photographer',workRoles:['photographer','makeup','assistant'],active:true,availability}];
 if(phase===2&&session==='a')rows.reverse();
 if(phase===3&&session==='a')Object.assign(rows[1],{mergedInto:'p',active:false});
 return rows;
}
const state=()=>({revision:phase+1,user:{memberId:'p',name:session==='b'?'另一账号':' M 君 ',role:'admin',workRoles:['photographer']},members:members(),bookings:[],customers:[],payments:[],dailyIncome:[],packages:[{id:'pkg',name:'测试套餐',published:true,billing:'package',priceCents:16800,extraPhotoPriceCents:2000,includedPhotos:9,durationMinutes:60}],media:[],shares:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability},feishuApp:{configured:false}});
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');res.setHeader('Cache-Control','no-store');
  if(route==='/api/auth/logout'){session=null;return res.end('{}');}
  if(route==='/api/auth/status')return res.end('{"setupRequired":false}');
  if(route==='/api/auth/login'){session='b';return res.end('{}');}
  if(route==='/api/state')return res.end(JSON.stringify(state()));
  if(route==='/api/revision')return res.end(JSON.stringify({revision:phase+1}));
  if(route==='/api/gallery-roots')return res.end('{"paths":[],"local":true}');
  if(route==='/api/staff')return res.end('{"enabled":false,"bindings":[],"tasks":[],"jobs":[],"audit":[]}');
  return res.end('{}');
 }
 const name=route==='/'||!route?'index.html':route.slice(1),file=path.join('package/app/www',name);
 if(!/^[a-z0-9.-]+$/.test(name)||!fs.existsSync(file)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(file));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[],results=[];
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-person-labels-073');fs.mkdirSync(output,{recursive:true});
try{
 const page=await browser.newPage({viewport:{width:1280,height:950}});page.on('pageerror',error=>errors.push(error.stack));
 const nav=view=>page.locator(`.sidebar [data-nav="${view}"]`).evaluate(button=>button.click());
 async function check(label){
  const rows=members(),photographers=rows.filter(m=>workRoles(m).includes('photographer'));
  await nav('schedule');
  for(const member of photographers)assert.equal(await page.locator(`#photographer-filter option[value="${member.id}"]`).textContent(),oldLabel(member,rows));
  assert.equal(await page.locator('#photographer-filter option').count(),photographers.length+1);
  await page.locator('#primary-action').click();await page.locator('#editor[open] [name=photographerId]').waitFor({state:'attached'});
  for(const member of photographers)assert.equal(await page.locator(`#editor [name=photographerId] option[value="${member.id}"]`).textContent(),oldLabel(member,rows));
  const setPrice=(name,value,event='change')=>page.locator(`#editor [name="${name}"]`).evaluate((el,{value,event})=>{el.value=value;el.dispatchEvent(new Event(event,{bubbles:true}));},{value,event});
  await setPrice('priceChoice','custom');await setPrice('customAmount','123.45','input');assert.equal(await page.locator('#price-preview').textContent(),'¥123.45');
  await setPrice('priceChoice','package');await setPrice('packageId','pkg');assert.equal(await page.locator('#price-preview').textContent(),'¥168.00');
  await setPrice('extraPhotos','2','input');assert.equal(await page.locator('#price-preview').textContent(),'¥208.00');
  await page.locator('#editor').evaluate(dialog=>dialog.close());
  await nav('team');
  await page.locator('[data-team-tab=schedule]').click();
  for(const member of rows.filter(m=>workRoles(m).length))assert.ok((await page.locator(`#staff-calendar-person option[value="${member.id}"]`).textContent()).startsWith(oldLabel(member,rows)));
  assert.equal(await page.locator('#staff-calendar-person option').count(),rows.filter(m=>workRoles(m).length).length);
  await page.locator('[data-team-tab=people]').click();
  if(phase===3&&session==='a')assert.equal(await page.locator('[data-member="q"]').count(),0);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));results.push({label,session,phase});
 }
 await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor({state:'attached'});
 await check('initial historical duplicates');
 for(phase=1;phase<=3;phase++){
  await page.locator('#refresh').click();await page.locator('#sync-status').filter({hasText:`修订 ${phase+1}`}).waitFor();await check(['','rename','reorder','merge'][phase]);
 }
 phase=4;
 await page.locator('#account-menu').evaluate(menu=>menu.open=true);await page.locator('#account-menu [data-action=logout]').click();await page.locator('.auth-screen [name=username]').fill('new-account');await page.locator('.auth-screen [name=password]').fill('test-password');await page.locator('.auth-screen [type=submit]').click();
 await page.locator('#account-name').filter({hasText:'另一账号'}).waitFor({state:'attached'});await check('new login with reused personnel IDs');
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,errors},null,2));
 console.log(`PASS ${results.length} app label lifecycles: schedule/editor/team duplicates, rename, order, merge and new login. ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
