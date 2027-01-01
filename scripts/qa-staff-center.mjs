import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[{date:day,slots:[]}]};
let identity='a',rules=[],requests=[],statusRequests=0;
const snapshot=who=>({revision:who==='a'?1:2,user:{memberId:who,name:who==='a'?'旧账号私密姓名':'新账号姓名',role:'admin',workRoles:['photographer']},members:[{id:who,name:who==='a'?'旧账号私密姓名':'新账号姓名',role:'admin',workRoles:['photographer'],active:true,availability}],bookings:[{id:`booking-${who}`,kind:'shoot',title:who==='a'?'旧账号私密预约':'新账号预约',photographerId:who,start:day+'T15:00',end:day+'T16:00',editable:true,status:'confirmed',assistantIds:[],pricing:{mode:'custom',totalCents:10000}}],customers:[],payments:[],dailyIncome:[{id:'income-'+who,date:day,ownerId:who,location:'',amountCents:100,wechatCents:100,alipayCents:0,updatedAt:'v1',events:[{action:'total',wechatCents:100,alipayCents:0}]}],packages:[],media:[],shares:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability},feishuApp:{configured:false}});
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');
  res.setHeader('Cache-Control','no-store');
  if(route==='/api/auth/status'){statusRequests++;return res.end('{"setupRequired":false}');}
  if(route==='/api/auth/logout'){identity=null;return res.end('{}');}
  if(route==='/api/auth/login'){
   let body='';req.on('data',chunk=>body+=chunk);req.on('end',()=>{identity=JSON.parse(body).username==='new-account'?'b':'a';res.end('{}');});return;
  }
  const who=identity;requests.push({route,who});
  const data=route==='/api/state'?(who?snapshot(who):{error:'请登录'}):route==='/api/revenue'?{rows:[{name:who==='a'?'旧账号营业统计':'新账号营业统计',netCents:100,costCents:0}]}:route==='/api/revision'?{revision:who==='a'?1:2}:route==='/api/gallery-roots'?{paths:[],local:true}:route==='/api/staff'?{enabled:false,bindings:[],tasks:[],jobs:[{id:'j1',memberId:who,title:'拍摄档期 · 等待接单',status:'sent',attempts:1,updatedAt:1798760000},{id:'j2',memberId:who,title:'预约申请',status:'failed',attempts:3,error:'权限不足，请核对应用权限',updatedAt:1798760100}],jobTotal:2,audit:[],requests:[],total:0}:route==='/api/notifications/jobs'?{jobs:[],total:0,offset:0,nextOffset:-1,status:new URL(req.url,'http://localhost').searchParams.get('status')||''}:{};
  const rule=rules.find(rule=>!rule.used&&rule.route===route&&rule.who===who);
  if(rule){rule.used=true;rule.release=()=>{res.setHeader('X-QA-Held',rule.id);res.statusCode=rule.status;if(rule.html){res.setHeader('Content-Type','text/html; charset=utf-8');res.end('<html>NAS login</html>');}else res.end(JSON.stringify(rule.status===200?data:{error:`旧请求错误 ${rule.status}`}));};rule.ready();return;}
  if(route==='/api/state'&&!who)res.statusCode=401;
  return res.end(JSON.stringify(data));
 }
 const name=route==='/'||!route?'index.html':route.slice(1);
 if(!/^[a-z0-9.-]+$/.test(name)){res.writeHead(404);return res.end();}
 const file=path.join('package/app/www',name);if(!fs.existsSync(file)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(file));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),results=[],errors=[];
// Capture only the application's 30-second intervals; invoke them explicitly
// instead of delaying this regression for real wall-clock polling periods.
const controlledTimers=async page=>page.addInitScript(()=>{const original=window.setInterval;window.__qaIntervals=[];window.setInterval=(callback,delay,...args)=>{if(delay===30000){window.__qaIntervals.push(()=>callback(...args));return -window.__qaIntervals.length;}return original(callback,delay,...args);};});
const poll=page=>page.evaluate(()=>{for(const run of window.__qaIntervals)void run();});
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-session-072');fs.mkdirSync(output,{recursive:true});
const arm=(route,who,status)=>{
 let ready;const pending=new Promise(resolve=>ready=resolve),rule={id:`held-${rules.length}`,route,who,status,used:false,ready,pending};rules.push(rule);return rule;
};
const frames=page=>page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
const release=async(page,rule)=>{const response=page.waitForResponse(r=>r.headers()['x-qa-held']===rule.id);rule.release();await response;await frames(page);};
async function logout(page){await page.locator('#account-menu').evaluate(el=>el.open=true);await page.locator('#account-menu [data-action="logout"]').click();await page.locator('.auth-screen [name=username]').waitFor();}
async function login(page){await page.locator('.auth-screen [name=username]').fill('new-account');await page.locator('.auth-screen [name=password]').fill('test-password');await page.locator('.auth-screen [type=submit]').click();}
try{
 for(const width of [390,768,1280]){
 const page=await browser.newPage({viewport:{width,height:1000}});page.on('pageerror',e=>errors.push(e.message));
 await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#account-name').waitFor({state:'attached'});
 await page.locator('#account-menu').evaluate(el=>el.open=true);await page.locator('#account-menu [data-staff-center]').evaluate(el=>el.click());
 await page.locator('.staff-hub').waitFor();
 assert.equal(await page.locator('.staff-hub-status').count(),1);assert.equal(await page.locator('.staff-hub-columns>.staff-hub-panel').count(),2);
 assert.ok(await page.locator('.staff-hub').evaluate(el=>el.scrollWidth<=el.clientWidth+1));
 await page.screenshot({path:path.join(output,`staff-center-${width}.png`)});
 assert.equal(await page.locator('[data-staff="job-filter"]').first().isVisible(),false);
 await page.locator('[data-staff-tab="people"]').click();assert.equal(await page.locator('[data-staff="invite-code"]').count(),1);assert.equal(await page.locator('[data-staff="invite-code"]').isVisible(),true);assert.equal(await page.locator('.staff-hub-work').isVisible(),false);
 await page.locator('[data-staff-tab="records"]').click();assert.equal(await page.locator('[data-staff="job-filter"]').count(),6);assert.equal(await page.locator('.staff-delivery-row').count(),2);assert.match(await page.locator('.staff-delivery-row').first().innerText(),/等待接单[\s\S]*已尝试 1 次/);assert.equal(await page.locator('[data-staff="retry-job"]').isVisible(),true);
 await page.locator('[data-staff="job-filter"][data-status="failed"]').click();await page.locator('[data-staff="job-filter"][data-status="failed"][aria-pressed="true"]').waitFor();assert.equal(await page.locator('.staff-delivery-row').first().isVisible(),true);
 assert.equal(await page.locator('[data-staff="service"],[data-staff="sync-config"]').count(),0);
 assert.ok(await page.locator('.staff-hub').evaluate(el=>el.scrollWidth<=el.clientWidth+1));await page.screenshot({path:path.join(output,`staff-records-${width}.png`)});
 await page.close();
 }
 assert.deepEqual(errors,[]);console.log('PASS collaboration center desktop/tablet/mobile layout and notification disclosure: '+output);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
