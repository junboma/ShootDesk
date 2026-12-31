import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
let identity='a',rules=[],requests=[],statusRequests=0;
const snapshot=who=>({revision:who==='a'?1:2,user:{memberId:who,name:who==='a'?'旧账号私密姓名':'新账号姓名',role:'admin',workRoles:['photographer']},members:[{id:who,name:who==='a'?'旧账号私密姓名':'新账号姓名',role:'admin',workRoles:['photographer'],active:true,availability}],bookings:[{id:`booking-${who}`,kind:'shoot',title:who==='a'?'旧账号私密预约':'新账号预约',photographerId:who,start:day+'T15:00',end:day+'T16:00',editable:true,status:'confirmed',assistantIds:[],pricing:{mode:'custom',totalCents:10000}}],customers:[],payments:[],dailyIncome:[],packages:[],media:[],shares:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability},feishuApp:{configured:false}});
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/shootdesk','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');
  res.setHeader('Cache-Control','no-store');
  if(route==='/api/auth/status'){statusRequests++;return res.end('{"setupRequired":false}');}
  if(route==='/api/auth/logout'){identity=null;return res.end('{}');}
  if(route==='/api/auth/login'){
   let body='';req.on('data',chunk=>body+=chunk);req.on('end',()=>{identity=JSON.parse(body).username==='new-account'?'b':'a';res.end('{}');});return;
  }
  const who=identity;requests.push({route,who});
  const data=route==='/api/state'?(who?snapshot(who):{error:'请登录'}):route==='/api/revenue'?{rows:[{name:who==='a'?'旧账号营业统计':'新账号营业统计',netCents:100,costCents:0}]}:route==='/api/revision'?{revision:who==='a'?1:2}:route==='/api/gallery-roots'?{paths:[],local:true}:route==='/api/staff'?{enabled:false,bindings:[],tasks:[],jobs:[],audit:[]}:{};
  const rule=rules.find(rule=>!rule.used&&rule.route===route&&rule.who===who);
  if(rule){rule.used=true;rule.release=()=>{res.setHeader('X-QA-Held',rule.id);res.statusCode=rule.status;res.end(JSON.stringify(rule.status===200?data:{error:`旧请求错误 ${rule.status}`}));};rule.ready();return;}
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
const output=process.env.SHOOTDESK_QA_OUTPUT||path.join(os.tmpdir(),'shootdesk-session-072');fs.mkdirSync(output,{recursive:true});
const arm=(route,who,status)=>{
 let ready;const pending=new Promise(resolve=>ready=resolve),rule={id:`held-${rules.length}`,route,who,status,used:false,ready,pending};rules.push(rule);return rule;
};
const frames=page=>page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
const release=async(page,rule)=>{const response=page.waitForResponse(r=>r.headers()['x-qa-held']===rule.id);rule.release();await response;await frames(page);};
async function logout(page){await page.locator('#account-menu').evaluate(el=>el.open=true);await page.locator('#account-menu [data-action="logout"]').click();await page.locator('.auth-screen [name=username]').waitFor();}
async function login(page){await page.locator('.auth-screen [name=username]').fill('new-account');await page.locator('.auth-screen [name=password]').fill('test-password');await page.locator('.auth-screen [type=submit]').click();}
try{
 for(const route of ['/api/state','/api/revenue'])for(const status of [200,401,500])for(const mode of ['logout','switch']){
  identity='a';rules=[];requests=[];statusRequests=0;
  const page=await browser.newPage({viewport:{width:1280,height:950}});page.on('pageerror',e=>errors.push(e.message));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/shootdesk/`);await page.locator('#account-name').filter({hasText:'旧账号私密姓名'}).waitFor({state:'attached'});
  const old=arm(route,'a',status);
  if(route==='/api/state')await page.locator('#refresh').click();else await page.locator('.sidebar [data-nav=revenue]').click();
  await old.pending;await logout(page);assert.equal(await page.locator('#content').innerHTML(),'');
  if(mode==='switch'){
   await login(page);
   await page.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached',timeout:2500}).catch(async error=>{console.error({route,status,mode,identity,requests,auth:await page.locator('.auth-screen').innerText(),errors});throw error;});
  }
  const statusBefore=statusRequests;
  await release(page,old);
  assert.equal(statusRequests,statusBefore,`${route}/${status}/${mode}: old 401 restarted auth`);
  assert.ok(!(await page.locator('#content').innerText()).includes('旧账号'),`${route}/${status}/${mode}: old content returned`);
  assert.equal(await page.locator('#error').isHidden(),true,`${route}/${status}/${mode}: stale load error painted`);
  if(mode==='switch'){
   assert.equal(await page.locator('#account-name').textContent(),'新账号姓名');
   assert.equal(await page.locator('.auth-screen').isHidden(),true);
   if(route==='/api/revenue')assert.ok(!(await page.locator('.ledger-team').textContent()).includes('旧账号'));
  }else{
   assert.equal(await page.locator('#content').innerHTML(),'');
   assert.equal(await page.locator('#profile').innerText(),'尚未登录');
  }
  results.push({route,status,mode});await page.close();
 }
 // A superseded finally must not detach a new session's pending refresh.
 identity='a';rules=[];requests=[];statusRequests=0;
 const page=await browser.newPage();page.on('pageerror',e=>errors.push(e.message));
 await page.goto(`http://127.0.0.1:${server.address().port}/app/shootdesk/`);await page.locator('#account-name').filter({hasText:'旧账号私密姓名'}).waitFor({state:'attached'});
 const old=arm('/api/state','a',200);await page.locator('#refresh').click();await old.pending;await logout(page);
 const current=arm('/api/state','b',200);await login(page);
 await Promise.race([current.pending,new Promise((_,reject)=>setTimeout(()=>reject(Error('new login reused old syncPromise')),2500))]);
 await release(page,old);await page.locator('#refresh').evaluate(el=>el.click());await frames(page);
 assert.equal(requests.filter(r=>r.route==='/api/state'&&r.who==='b').length,1,'old finally detached current refresh');
 await release(page,current);await page.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached'});await page.close();
 results.push({newLoginIndependent:true,oldFinallyIgnored:true});
 // A pending old revision check cannot block or clear the new session's poll.
 identity='a';rules=[];requests=[];statusRequests=0;
 const pollingPage=await browser.newPage();await controlledTimers(pollingPage);pollingPage.on('pageerror',e=>errors.push(e.message));
 await pollingPage.goto(`http://127.0.0.1:${server.address().port}/app/shootdesk/`);await pollingPage.locator('#account-name').filter({hasText:'旧账号私密姓名'}).waitFor({state:'attached'});
 const oldPoll=arm('/api/revision','a',200);await poll(pollingPage);await oldPoll.pending;await logout(pollingPage);await login(pollingPage);await pollingPage.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached'});
 const currentPoll=arm('/api/revision','b',200);await poll(pollingPage);
 await Promise.race([currentPoll.pending,new Promise((_,reject)=>setTimeout(()=>reject(Error('new session poll blocked by old request')),2500))]);
 await release(pollingPage,oldPoll);await poll(pollingPage);await frames(pollingPage);
 assert.equal(requests.filter(r=>r.route==='/api/revision'&&r.who==='b').length,1,'old poll finally cleared new pending poll');
 await release(pollingPage,currentPoll);await pollingPage.close();results.push({newPollIndependent:true,oldPollFinallyIgnored:true});
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,errors},null,2));
 console.log(`PASS ${results.length} lifecycle cases: old state/revenue 200/401/500 after logout/switch; independent login/poll and finally ownership. ${output}`);
}finally{
 for(const rule of rules)if(rule.used&&rule.release)try{rule.release();}catch{}
 await browser.close();await new Promise(resolve=>server.close(resolve));
}
