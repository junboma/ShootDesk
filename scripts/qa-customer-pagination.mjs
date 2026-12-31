import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const availability={mode:'dates',overrides:[]};
const state={revision:1,user:{memberId:'p',name:'分页测试',role:'admin',workRoles:['photographer']},members:[{id:'p',name:'分页测试',role:'admin',workRoles:['photographer'],active:true,availability}],customers:Array.from({length:105},(_,i)=>({id:'c'+i,name:'客户'+String(i).padStart(3,'0'),ownerId:'p',tags:[]})),bookings:[],packages:[],media:[],payments:[],dailyIncome:[],shares:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],settings:{availability},features:{deadlineReminders:true},feishuApp:{configured:false}};
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');res.setHeader('Cache-Control','no-store');
  if(route==='/api/state')return res.end(JSON.stringify(state));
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
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-customer-pagination-075');fs.mkdirSync(output,{recursive:true});
try{
 for(const width of [320,390,411,432,480,768,1280]){
  const page=await browser.newPage({viewport:{width,height:950},isMobile:width<=480,hasTouch:width<=1024});page.on('pageerror',e=>errors.push(e.message));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor({state:'attached'});
  await page.locator('.sidebar [data-nav=customers]').evaluate(el=>el.click());
  const footer=page.locator('.customer-pagination');
  assert.ok((await footer.innerText()).includes('显示第 1–50 位 · 共 105 位客户'));
  assert.equal(await page.locator('[data-customer-page=previous]').isDisabled(),true);
  await page.locator('[data-customer-page=next]').click();assert.equal(await page.locator('.customer-page-state').innerText(),'第 2 / 3 页');
  await page.locator('[data-customer-page=next]').click();assert.equal(await page.locator('.customer-page-state').innerText(),'第 3 / 3 页');
  assert.ok((await footer.innerText()).includes('显示第 101–105 位 · 共 105 位客户'));assert.equal(await page.locator('[data-customer-page=next]').isDisabled(),true);
  const measure=await footer.evaluate(el=>{
   const box=node=>{const r=node.getBoundingClientRect();return {x:r.x,y:r.y,right:r.right,bottom:r.bottom,height:r.height};};
   return {footer:box(el),info:box(el.querySelector('p')),previous:box(el.querySelector('[data-customer-page=previous]')),page:box(el.querySelector('.customer-page-state')),next:box(el.querySelector('[data-customer-page=next]')),viewport:innerWidth,overflow:document.documentElement.scrollWidth-innerWidth};
  });
  assert.ok(measure.footer.x>=0&&measure.footer.right<=measure.viewport&&measure.overflow<=1,`${width}: clipped pagination`);
  assert.ok(measure.previous.right<=measure.page.x&&measure.page.right<=measure.next.x,`${width}: overlapping page status`);
  if(width<=480)assert.ok(measure.info.bottom<=measure.previous.y,`${width}: record range should have its own row`);
  if(width===411){await footer.scrollIntoViewIfNeeded();await page.screenshot({path:path.join(output,'pagination-411.png'),scale:'css'});}
  await page.locator('#customer-search').fill('客户104');await footer.getByText('共 1 位客户',{exact:true}).waitFor();
  assert.equal(await page.locator('[data-customer-page]').count(),0);assert.ok(!(await footer.innerText()).includes('1–1'));
  await page.locator('#customer-search').fill('不存在的客户');await footer.getByText('暂无匹配客户',{exact:true}).waitFor();assert.equal(await page.locator('[data-customer-page]').count(),0);
  await page.locator('#customer-search').fill('');await page.locator('.customer-page-state').filter({hasText:'第 1 / 3 页'}).waitFor();
  results.push({width,...measure});await page.close();
 }
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,errors},null,2));
 console.log(`PASS ${results.length} customer widths: separated range/page controls, next/previous and single/empty search. ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
