import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
let entered=false,chosen=[],commands=[],members=[],revision=1;
const user=()=>({memberId:'owner',name:'工作室主理人',role:'admin',businessAccess:true,workRoles:chosen});
const snapshot=()=>({revision,user:user(),members,bookings:[],customers:[],payments:[],dailyIncome:[],packages:[],media:[],shares:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{},feishuApp:{configured:false}});
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');res.setHeader('Cache-Control','no-store');
  if(route==='/api/auth/status')return res.end(JSON.stringify({setupRequired:!entered,canSetup:true}));
  if(route==='/api/state'){if(!entered){res.statusCode=401;return res.end('{"error":"请初始化"}');}return res.end(JSON.stringify(snapshot()));}
  if(route==='/api/revision')return res.end(JSON.stringify({revision}));
  if(req.method==='POST'&&(route==='/api/auth/setup'||route==='/api/members')){
   let text='';req.on('data',part=>text+=part);req.on('end',()=>{const body=JSON.parse(text);commands.push({route,body});
    if(route==='/api/auth/setup'){chosen=body.workRoles;entered=true;members=[{...user(),id:'owner',active:true,availability:{mode:'dates',weekly:{},overrides:[]}}];}
    else members.push({...body,id:'new-person',username:'new-person'});
    revision++;res.end(JSON.stringify({revision,id:'new-person'}));});return;
  }
  if(route==='/api/gallery-roots')return res.end('{"paths":[],"local":true}');
  if(route==='/api/staff')return res.end('{"enabled":false,"bound":false,"requests":[],"jobs":[],"audit":[],"bindings":[]}');
  return res.end('{}');
 }
 const name=route==='/'||!route?'index.html':route.slice(1),file=path.join('package/app/www',name);
 if(!/^[a-z0-9.-]+$/.test(name)||!fs.existsSync(file)){res.statusCode=404;return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(file));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[];
const output=path.join(os.tmpdir(),'lumotionflow-onboarding-identities');fs.mkdirSync(output,{recursive:true});
try{
 for(const width of [390,1280]){
  entered=false;chosen=[];commands=[];members=[];revision=1;
  const page=await browser.newPage({viewport:{width,height:1000}});page.on('pageerror',error=>errors.push(error.message));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);
  await page.locator('.auth-screen [name=name]').fill('工作室主理人');await page.locator('.auth-screen [name=username]').fill('owner');
  for(const name of ['password','confirm'])await page.locator(`.auth-screen [name=${name}]`).fill('Only-for-QA-2027!');
  assert.equal(await page.locator('.auth-screen [name=workRoles]:checked').count(),0);
  for(const role of ['makeup','videographer'])await page.locator(`.auth-screen [name=workRoles][value=${role}]`).check();
  assert.ok(await page.locator('.auth-card').evaluate(el=>el.scrollWidth<=el.clientWidth+1));
  await page.screenshot({path:path.join(output,`setup-${width}.png`)});
  await page.locator('.auth-screen [type=submit]').click();await page.locator('#profile .avatar').waitFor({state:'attached'});
  assert.deepEqual(chosen,['makeup','videographer']);assert.equal(await page.locator('#primary-action').isDisabled(),false);
  await page.locator('.sidebar [data-nav=team]').evaluate(el=>el.click());if(await page.locator('#primary-action').isVisible())await page.locator('#primary-action').click();else{await page.locator('#mobile-create').click();await page.locator('[data-mobile-create=primary]').click();}
  assert.equal(await page.locator('#editor [name=workRoles]:checked').count(),0);
  await page.locator('#editor [name=name]').fill('化妆伙伴');await page.locator('#editor [name=workRoles][value=makeup]').check();await page.locator('#editor [name=businessAccess]').check();
  assert.ok(await page.locator('#editor').evaluate(el=>el.scrollWidth<=el.clientWidth+1));
  await page.locator('#save').click();await page.waitForFunction(()=>!document.querySelector('#editor').open);
  const saved=commands.find(command=>command.route==='/api/members').body;assert.equal(saved.businessAccess,true);assert.deepEqual(saved.workRoles,['makeup']);
  await page.close();
 }
 assert.deepEqual(errors,[]);console.log('PASS makeup/video onboarding and independent-business grant on mobile/desktop: '+output);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
