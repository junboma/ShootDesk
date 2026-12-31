import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
let role='admin';
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'09:00',end:'18:00'}]])),overrides:[]};
const state=()=>({revision:1,user:{memberId:'p',name:'摄影师张三很长的姓名',role,workRoles:['photographer','makeup','assistant']},members:[{id:'p',name:'摄影师张三很长的姓名',role,workRoles:['photographer','makeup','assistant'],active:true,availability},{id:'q',name:'李四',role:'photographer',workRoles:['photographer'],active:true,availability}],bookings:[],customers:[],packages:[],payments:[],dailyIncome:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],media:[],shares:[],features:{deadlineReminders:true},settings:{availability},feishuApp:{configured:false}});
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');res.setHeader('Cache-Control','no-store');
  if(route==='/api/state')return res.end(JSON.stringify(state()));
  if(route==='/api/revision')return res.end('{"revision":1}');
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
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-team-controls-075');fs.mkdirSync(output,{recursive:true});
try{
 for(const currentRole of ['admin','photographer'])for(const width of [320,360,375,390,411,414,430,432,480,768,1024,1280]){
  // Hypothetical density profiles for a 1440x3200 panel, not a reading from
  // the user's device: WebView/display settings determine its actual viewport.
  const mobile=width<=480,dpr=mobile?1440/width:1,height=mobile?Math.round(3200/dpr):950;
  role=currentRole;const page=await browser.newPage({viewport:{width,height},deviceScaleFactor:dpr,isMobile:mobile,hasTouch:width<=1024});page.on('pageerror',e=>errors.push(e.message));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor({state:'attached'});
  await page.locator('.sidebar [data-nav=team]').evaluate(el=>el.click());
  await page.locator('.team-calendar-person>.ui-picker-trigger').waitFor();
  const measure=await page.locator('.team-calendar-person').evaluate(holder=>{
   const picker=holder.querySelector('.ui-picker-trigger'),rules=holder.querySelector('[data-team-rules]'),label=picker.firstElementChild;
   const rect=el=>{const r=el.getBoundingClientRect();return {x:r.x,y:r.y,right:r.right,width:r.width,height:r.height};};
   return {holder:rect(holder),picker:rect(picker),rules:rect(rules),label:rect(label),labelLine:parseFloat(getComputedStyle(label).lineHeight),viewport:innerWidth,overflow:document.documentElement.scrollWidth-innerWidth};
  });
  if([320,411,432,480].includes(width)&&currentRole==='admin')await page.screenshot({path:path.join(output,`${process.env.TEAM_LAYOUT_BASELINE?'before':'after'}-${width}.png`),fullPage:true,scale:'css'});
  results.push({role:currentRole,width,...measure});
  if(!process.env.TEAM_LAYOUT_BASELINE){
   assert.ok(Math.abs(measure.picker.y-measure.rules.y)<=1,`${currentRole}/${width}: person and rules wrapped`);
   assert.ok(Math.abs(measure.picker.height-measure.rules.height)<=1,`${currentRole}/${width}: heights differ`);
   assert.ok(measure.picker.width>45&&measure.rules.width>80,`${currentRole}/${width}: control squeezed`);
   assert.ok(measure.label.height<=measure.labelLine+1,`${currentRole}/${width}: person label wrapped`);
   assert.ok(measure.rules.x>=measure.picker.right+3&&measure.rules.right<=measure.holder.right+1,`${currentRole}/${width}: overlap/overflow`);
   assert.ok(measure.holder.x>=0&&measure.holder.right<=measure.viewport,`${currentRole}/${width}: controls clipped outside viewport`);
   assert.ok(measure.overflow<=1,`${currentRole}/${width}: page overflow`);
   await page.locator('.team-calendar-person>.ui-picker-trigger').click();await page.locator('#ui-control-picker[open]').waitFor();
   await page.locator('#ui-control-picker [data-option="1"]').click();
   await page.waitForFunction(()=>document.querySelector('#staff-calendar-person')?.value==='q');
   assert.ok((await page.locator('.team-calendar-person>.ui-picker-trigger').innerText()).includes('李四'));
   assert.equal(await page.locator('[data-team-rules]').count(),currentRole==='admin'?1:0);
   if(currentRole==='admin'){await page.locator('[data-team-rules]').click();await page.locator('#editor[open]').waitFor();assert.ok((await page.locator('#dialog-title').innerText()).includes('排班'));await page.locator('#editor').evaluate(el=>el.close());}
  }
  await page.close();
 }
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,process.env.TEAM_LAYOUT_BASELINE?'baseline.json':'results.json'),JSON.stringify({results,errors},null,2));
 console.log(`${process.env.TEAM_LAYOUT_BASELINE?'BASELINE':'PASS'} ${results.length} team role/width scenarios: picker/rules alignment, no wrapping, personnel switch and rules dialog. ${output}`);
 if(process.env.TEAM_LAYOUT_BASELINE)console.log(JSON.stringify(results.filter(row=>row.role==='admin'&&row.width<=390)));
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
