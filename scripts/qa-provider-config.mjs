import http from 'node:http';import fs from 'node:fs';import path from 'node:path';import assert from 'node:assert/strict';
// Optional browser QA dependency: set PLAYWRIGHT_MODULE to a module URL if Playwright is installed outside the project.
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const availability={mode:'dates',weekly:{},overrides:[]};
let state={revision:10,user:{memberId:'one',name:'M君',role:'admin',workRoles:['photographer']},members:[{id:'one',name:'M君',username:'musk',role:'admin',workRoles:['photographer'],active:true,hasAccount:true,account:{username:'musk',enabled:true},availability},{id:'two',name:'M君',username:'person_two',role:'admin',workRoles:['photographer'],active:false,hasAccount:false,availability}],customers:[],bookings:[],media:[],dailyIncome:[],contracts:[],contractTemplates:[],contractExports:[],payments:[],packages:[],shares:[],settings:{},feishuApp:{configured:true,testConfigured:true,appId:'cli_saved',tenantKey:'tenant_saved',testOpenId:'ou_saved',appSecretConfigured:true},features:{deadlineReminders:true}};
state.settings={amapKey:'map-saved-1234567890',amapCity:'厦门'};state.weatherKey='weather-saved-1234567890';state.mapKeyConfigured=true;state.mapSecretConfigured=true;let requests=[];
const server=http.createServer((req,res)=>{let target=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');if(target.startsWith('/api/')){res.setHeader('Content-Type','application/json');if(target==='/api/state')return res.end(JSON.stringify(state));if(target==='/api/revision')return res.end(JSON.stringify({revision:state.revision}));if(target==='/api/members/merge'){let body='';req.on('data',b=>body+=b);req.on('end',()=>{const p=JSON.parse(body);requests.push(p);const source=state.members.find(m=>m.id===p.sourceId);source.active=false;source.mergedInto=p.targetId;state.revision++;res.end(JSON.stringify({revision:state.revision}));});return;}return res.end('{}');}const file=target==='/'||target===''?'index.html':target.slice(1);if(!/^[a-z0-9.-]+$/.test(file)){res.writeHead(404);return res.end();}const local=path.join('package/app/www',file);if(!fs.existsSync(local)){res.writeHead(404);return res.end();}res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(local));});await new Promise(r=>server.listen(0,'127.0.0.1',r));const browser=await chromium.launch({headless:true});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];
 page.on('pageerror',e=>errors.push(e.message));
 await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);
 await page.locator('#profile .avatar').waitFor();
 await page.locator('.sidebar [data-nav=settings]').click();
 for(const width of [1440,820,390,320]) {
  await page.setViewportSize({width,height:1000});
  await page.locator('[data-map-settings]').click();
  assert.equal(await page.locator('[name=amapKey]').inputValue(),'map-saved-1234567890');
  assert.equal(await page.locator('[name=amapKey]').getAttribute('type'),'text');
  assert.equal(await page.locator('[name=amapSecurityCode]').inputValue(),'');
  assert.equal(await page.locator('[name=amapSecurityCode]').getAttribute('type'),'password');
  assert.equal(await page.locator('[name=amapCity]').inputValue(),'厦门');
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'map overflow '+width);
  await page.locator('#editor [data-close]').last().click();
  await page.locator('[data-weather-config]').click();
  assert.equal(await page.locator('[name=weatherKey]').inputValue(),'weather-saved-1234567890');
  assert.equal(await page.locator('[name=weatherKey]').getAttribute('type'),'text');
  const checkbox=page.locator('[name=clearWeatherKey]');assert.equal(await checkbox.isChecked(),false);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'weather overflow '+width);
  await page.locator('#editor [data-close]').last().click();
 }
 assert.deepEqual(errors,[]);
 console.log('PASS map/weather keys refill on reopen at 4 widths, map security code empty, weather clear opt-in, no script errors');
}finally{await browser.close();await new Promise(r=>server.close(r));}
