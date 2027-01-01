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
  const data=route==='/api/state'?(who?snapshot(who):{error:'请登录'}):route==='/api/revenue'?{rows:[{name:who==='a'?'旧账号营业统计':'新账号营业统计',netCents:100,costCents:0}]}:route==='/api/revision'?{revision:who==='a'?1:2}:route==='/api/gallery-roots'?{paths:[],local:true}:route==='/api/staff'?{enabled:false,bindings:[],tasks:[],jobs:[],audit:[],requests:[],total:0}:route==='/api/notifications/jobs'?{jobs:[],total:0,offset:0,nextOffset:-1,status:new URL(req.url,'http://localhost').searchParams.get('status')||''}:{};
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
 for(const route of ['/api/state','/api/revenue'])for(const status of [200,401,500])for(const mode of ['logout','switch']){
  identity='a';rules=[];requests=[];statusRequests=0;
  const page=await browser.newPage({viewport:{width:1280,height:950}});page.on('pageerror',e=>errors.push(e.message));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#account-name').filter({hasText:'旧账号私密姓名'}).waitFor({state:'attached'});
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
 await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#account-name').filter({hasText:'旧账号私密姓名'}).waitFor({state:'attached'});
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
 await pollingPage.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await pollingPage.locator('#account-name').filter({hasText:'旧账号私密姓名'}).waitFor({state:'attached'});
 const oldPoll=arm('/api/revision','a',200);await poll(pollingPage);await oldPoll.pending;await logout(pollingPage);await login(pollingPage);await pollingPage.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached'});
 const currentPoll=arm('/api/revision','b',200);await poll(pollingPage);
 await Promise.race([currentPoll.pending,new Promise((_,reject)=>setTimeout(()=>reject(Error('new session poll blocked by old request')),2500))]);
 await release(pollingPage,oldPoll);await poll(pollingPage);await frames(pollingPage);
 assert.equal(requests.filter(r=>r.route==='/api/revision'&&r.who==='b').length,1,'old poll finally cleared new pending poll');
 await release(pollingPage,currentPoll);await pollingPage.close();results.push({newPollIndependent:true,oldPollFinallyIgnored:true});

 // Dynamic business dialogs and confirmation/control dialogs must all leave
 // the top layer when the identity is invalidated by a current request.
 async function fresh(){
  identity='a';rules=[];requests=[];statusRequests=0;
  const page=await browser.newPage({viewport:{width:1280,height:950}});page.on('pageerror',e=>errors.push(e.message));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor();return page;
 }
 for(const kind of ['income-place','contract-template','contract-field','contract-preview','picker','discard']){
  const page=await fresh();
  if(kind==='income-place')await page.locator('.sidebar [data-nav=schedule]').click();
  else if(kind.startsWith('contract')){await page.locator('.sidebar [data-nav=workspace]').click();await page.locator('#content [data-nav=contracts]').click();}
  else await page.locator('.sidebar [data-nav=team]').click();
  const expired=arm('/api/state','a',401);await page.locator('#refresh').click();await expired.pending;
  if(kind==='income-place'){await page.locator('#calendar-income-action').click();await page.locator('[data-place-create]').click();await page.locator('.income-subdialog [name=target]').fill('旧账号地点');}
  else if(kind.startsWith('contract')){
   await page.locator('[data-contract-new=photo]').click();
   await page.locator(kind==='contract-template'?'[data-contract-save-template]':kind==='contract-preview'?'[data-contract-draft-preview]':'[data-contract-field=partyA]').first().click();
  }else{
   await page.locator('#primary-action').click();
   if(kind==='picker')await page.locator('#editor .ui-picker-trigger').first().click();
   else {await page.locator('#editor [name=name]').fill('旧草稿');await page.locator('#editor [data-close]').last().click();await page.locator('#discard-dialog').waitFor({state:'visible'});}
  }
  assert.ok(await page.locator('dialog[open]').count()>=2,kind+': secondary dialog opened');
  await release(page,expired);await page.locator('.auth-screen [name=username]').waitFor();
  assert.equal(await page.locator('dialog[open]').count(),0,kind+': no modal may cover login');
  await page.locator('.auth-screen [name=username]').click();await login(page);await page.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached'});
  await frames(page);assert.equal(await page.locator('dialog[open]').count(),0,kind+': old close callback reopened dialog');
  await page.close();results.push({secondaryIdentityReset:kind});
 }
 // Direct popup failures keep the original fields for retry. A 401 on that
 // retry closes it before the async catch can repaint detached old content.
 for(const kind of ['income-place','contract-template']){
  const page=await fresh();if(kind==='income-place')await page.locator('.sidebar [data-nav=schedule]').click();else {await page.locator('.sidebar [data-nav=workspace]').click();await page.locator('#content [data-nav=contracts]').click();}
  if(kind==='income-place'){await page.locator('#calendar-income-action').click();await page.locator('[data-place-create]').click();await page.locator('.income-subdialog [name=target]').fill('可重试地点');}
  else {await page.locator('[data-contract-new=photo]').click();await page.locator('[data-contract-save-template]').click();}
  const selector=kind==='income-place'?'.income-subdialog':'.contract-small-dialog',route=kind==='income-place'?'/api/income-places':'/api/contractTemplates';
  const failed=arm(route,'a',500);await page.locator(selector+' [type=submit]').click();await failed.pending;await release(page,failed);
  assert.equal(await page.locator(selector).evaluate(el=>el.open),true);assert.equal(await page.locator(selector+' [type=submit]').isEnabled(),true);
  const expired=arm(route,'a',401);await page.locator(selector+' [type=submit]').click();await expired.pending;await release(page,expired);
  await page.locator('.auth-screen [name=username]').waitFor();assert.equal(await page.locator('dialog[open]').count(),0);await page.locator('.auth-screen [name=username]').fill('new-account');
  await page.close();results.push({popupRetryThenUnauthorized:kind});
 }

 // Closing an income merge confirmation during invalidation must resolve as
 // cancellation, without resuming an old POST under the next identity.
 {
  const page=await fresh();await page.locator('.sidebar [data-nav=schedule]').click();
  const expired=arm('/api/state','a',401);await page.locator('#refresh').click();await expired.pending;
  await page.locator('#calendar-income-action').click();await page.locator('[name=entryAmount]').fill('10');await page.locator('#save').click();await page.locator('[data-merge]').waitFor();
  await release(page,expired);await page.locator('.auth-screen [name=username]').waitFor();await login(page);await page.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached'});
  assert.equal(await page.locator('dialog[open]').count(),0);assert.equal(requests.filter(r=>r.route==='/api/daily-income').length,0);await page.close();results.push({incomeConfirmationInvalidated:true});
 }
 // Image decoding may complete after auth has already removed the original
 // editor. It must release the bitmap without opening an old avatar cropper.
 {
  const page=await fresh();await page.locator('.sidebar [data-nav=customers]').click();
  const expired=arm('/api/state','a',401);await page.locator('#refresh').click();await expired.pending;await page.locator('#primary-action').click();
  await page.evaluate(()=>{const original=createImageBitmap;window.createImageBitmap=(...args)=>new Promise(resolve=>{window.__finishAvatar=async()=>resolve(await original(...args));});});
  const png=await page.evaluate(()=>{const canvas=document.createElement('canvas');canvas.width=canvas.height=2;return canvas.toDataURL('image/png').split(',')[1];});
  await page.locator('[data-image=avatar]').setInputFiles({name:'avatar.png',mimeType:'image/png',buffer:Buffer.from(png,'base64')});
  await page.waitForFunction(()=>!!window.__finishAvatar);await release(page,expired);await page.locator('.auth-screen [name=username]').waitFor();
  await login(page);await page.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached'});await page.evaluate(()=>window.__finishAvatar());await frames(page);
  assert.equal(await page.locator('dialog[open]').count(),0);await page.close();results.push({lateAvatarDecodeIgnored:true});
 }

 // The original reset-default repro: a delayed old write must not close a
 // later editor, and repeated reset clicks share the editor submission lock.
 {
  const page=await fresh();await page.locator('.sidebar [data-nav=team]').click();await page.locator(`[data-team-day="${day}"]`).click();
  const failed=arm('/api/members/a','a',500);await page.locator('[data-team-default]').click();await failed.pending;await release(page,failed);
  await page.locator('#form-error').filter({hasText:'旧请求错误 500'}).waitFor();assert.equal(await page.locator('#editor').evaluate(el=>el.open),true);
  const pending=arm('/api/members/a','a',200);await page.locator('[data-team-default]').click();await pending.pending;
  await page.locator('[data-team-default]').evaluate(button=>button.click());
  assert.equal(requests.filter(r=>r.route==='/api/members/a').length,2,'only failure and one retry');
  await page.locator('#editor [data-close]').last().evaluate(button=>button.click());assert.equal(await page.locator('#editor').evaluate(el=>el.open),true,'busy prevents ordinary close');
  await page.evaluate(()=>{document.querySelector('#editor').close();document.querySelector('#primary-action').click();});
  await page.locator('#editor [name=name]').fill('后打开的人员草稿');await release(page,pending);
  assert.equal(await page.locator('#editor').evaluate(el=>el.open),true);assert.equal(await page.locator('#editor [name=name]').inputValue(),'后打开的人员草稿');
  await page.close();results.push({defaultAvailabilityRetryAndOwnership:true});
 }
 // Read-only windows opened after asynchronous work still belong to the
 // editor which initiated them, even if no editor was initially open.
 for(const kind of ['staff','notification-open','notification-filter']){
  const page=await fresh();
  if(kind!=='staff')await page.locator('.sidebar [data-nav=settings]').click();
  if(kind==='notification-filter'){
   await page.locator('[data-notification-jobs]').click();await page.locator('#dialog-title').filter({hasText:'通知记录'}).waitFor();
  }
  const delayed=arm(kind==='staff'?'/api/staff':'/api/notifications/jobs','a',200);
  if(kind==='staff'){await page.locator('#account-menu').evaluate(el=>el.open=true);await page.locator('#account-menu [data-staff-center]').click();}
  else if(kind==='notification-filter')await page.locator('#notification-status').evaluate(el=>{el.value='failed';el.dispatchEvent(new Event('change',{bubbles:true}));});
  else await page.locator('[data-notification-jobs]').click();
  await delayed.pending;
  await page.evaluate(()=>document.querySelector('#editor').close());
  await page.locator('.sidebar [data-nav=team]').click();await page.locator('#primary-action').click();await page.locator('#editor [name=name]').fill('后来打开的人员草稿');
  await release(page,delayed);
  assert.equal(await page.locator('#editor [name=name]').inputValue(),'后来打开的人员草稿',kind);
  assert.equal(await page.locator('#editor').evaluate(el=>el.open),true);await page.close();results.push({lateReadWindow:kind});
 }
 for(const mode of ['logout','new-editor']){
  const page=await fresh(),data=snapshot('a');data.packages=[{id:'p',name:'待生成套餐',published:true,billing:'package',priceCents:10000,durationMinutes:60,includedPhotos:1}];
  await page.route('**/api/state',route=>route.fulfill({contentType:'application/json',body:JSON.stringify(data)}));await page.locator('#refresh').click();await frames(page);
  await page.evaluate(()=>Object.defineProperty(document.fonts,'ready',{configurable:true,value:new Promise(resolve=>window.__finishPosters=resolve)}));
  await page.locator('.sidebar [data-nav=packages]').click();await page.locator('[data-export-package=p]').click();
  if(mode==='logout')await logout(page);
  else {await page.locator('.sidebar [data-nav=team]').click();await page.locator('#primary-action').click();await page.locator('#editor [name=name]').fill('保留人员草稿');}
  await page.evaluate(()=>window.__finishPosters());await frames(page);
  if(mode==='logout'){assert.equal(await page.locator('dialog[open]').count(),0);assert.equal(await page.locator('.auth-screen').isVisible(),true);}
  else assert.equal(await page.locator('#editor [name=name]').inputValue(),'保留人员草稿');
  await page.close();results.push({latePoster:mode});
 }
 // Browser downloads must never turn HTTP error JSON into a .json backup.
 for(const mode of ['error','html','success','switch']){
  const page=await fresh();await page.locator('.sidebar [data-nav=settings]').click();let downloads=0;page.on('download',()=>downloads++);
  const backup=arm('/api/backup','a',mode==='error'?413:200);backup.html=mode==='html';await page.locator('[data-backup-download]').click();await backup.pending;
  if(mode==='switch'){await logout(page);await login(page);await page.locator('#account-name').filter({hasText:'新账号姓名'}).waitFor({state:'attached'});}
  const downloading=mode==='success'?page.waitForEvent('download'):null;await release(page,backup);
  if(mode==='success')assert.equal((await downloading).suggestedFilename(),'lumotionflow-backup.json');
  else {assert.equal(downloads,0);if(mode==='error'||mode==='html'){assert.match(await page.locator('#error').innerText(),mode==='html'?/响应格式异常/:/413/);assert.equal(await page.locator('[data-backup-download]').isEnabled(),true);}}
  assert.ok(page.url().endsWith('/app/lumotionflow/'));await page.close();results.push({backupDownload:mode});
 }

 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,errors},null,2));
 console.log(`PASS ${results.length} lifecycle cases: old state/revenue 200/401/500 after logout/switch; independent login/poll, dialog identity, reset-default and safe backup download. ${output}`);
}finally{
 for(const rule of rules)if(rule.used&&rule.release)try{rule.release();}catch{}
 await browser.close();await new Promise(resolve=>server.close(resolve));
}
