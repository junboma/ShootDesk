import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
let role='admin';const requests=[];
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
const saved='saved & #',directory='自动 # &',fileName='照片 & #1.jpg';
const state=()=>({revision:1,user:{memberId:'p',name:'测试摄影师',role,workRoles:['photographer']},members:[{id:'p',name:'测试摄影师',role,workRoles:['photographer'],active:true,availability}],bookings:[],customers:[],packages:[],payments:[],dailyIncome:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],shares:[],features:{deadlineReminders:true},settings:{availability,galleryRoot:'/photos'},media:[{id:saved,title:'登记图集',kind:'folder',purpose:'client',ownerId:'p',path:'/photos/登记',tags:['外景'],updatedAt:'1'},{id:'empty',title:'空精选',kind:'folder',purpose:'client',ownerId:'p',path:'/photos',files:[],updatedAt:'1'}]});
const pixel=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aN3sAAAAASUVORK5CYII=','base64');
const server=http.createServer((req,res)=>{
 const url=new URL(req.url,'http://localhost'),route=url.pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  const q=url.searchParams;res.setHeader('Content-Type','application/json');res.setHeader('Cache-Control','no-store');
  if(route==='/api/state')return res.end(JSON.stringify(state()));
  if(route==='/api/revision')return res.end('{"revision":1}');
  if(route==='/api/gallery-albums')return res.end(JSON.stringify({albums:[{id:'directory:'+directory,title:'自动图集',kind:'folder',automatic:true,directory,path:'/photos/'+directory,updatedAt:'1'}],nextOffset:0}));
  if(route==='/api/gallery'){
   requests.push({role,method:req.method,query:Object.fromEntries(q)});
   if(q.has('file')||q.has('cover')){res.setHeader('Content-Type','image/png');return res.end(req.method==='HEAD'?undefined:pixel);}
   const empty=q.get('media')==='empty';
   if(q.has('summary'))return res.end(JSON.stringify({photos:empty?[]:[{relative:'子目录 # &/'+fileName,name:fileName,version:'v # &'}],count:empty?0:1,complete:true}));
   return res.end(JSON.stringify({path:'/photos',entries:empty?[]:[{name:'子目录 # &',directory:true},{name:fileName,version:'v # &'}],nextOffset:0}));
  }
  if(route==='/api/gallery-roots')return res.end('{"paths":[],"local":true}');
  if(route==='/api/staff')return res.end('{"enabled":false,"bindings":[],"tasks":[],"jobs":[],"audit":[]}');
  return res.end('{}');
 }
 const name=route==='/'||!route?'index.html':route.slice(1);
 if(!/^[a-z0-9.-]+$/.test(name)){res.writeHead(404);return res.end();}
 const local=path.join('package/app/www',name);if(!fs.existsSync(local)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(local));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[],results=[];
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-gallery-073');fs.mkdirSync(output,{recursive:true});
try{
 for(const currentRole of ['admin','photographer'])for(const width of [320,390,768,1280]){
  role=currentRole;
  const page=await browser.newPage({viewport:{width,height:950}});page.on('pageerror',e=>errors.push(e.message));
  await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor({state:'attached'});
  await page.locator('.sidebar [data-nav=media]').evaluate(el=>el.click());
  await page.locator('[data-gallery-open="'+saved+'"] img').first().waitFor({state:'attached'});
  const src=new URL(await page.locator('[data-gallery-open="'+saved+'"] img').first().getAttribute('src'),'https://nas.test');
  assert.equal(src.searchParams.get('media'),saved);assert.equal(src.searchParams.get('folder'),'子目录 # &');assert.equal(src.searchParams.get('file'),fileName);assert.equal(src.searchParams.get('v'),'v # &');
  assert.equal(await page.locator('[data-gallery-open=empty] img').count(),0);
  assert.equal(await page.locator('[data-gallery-open="directory:'+directory+'"]').count(),currentRole==='admin'?2:0);
  if(currentRole==='admin'){
   const auto=page.locator('[data-gallery-open="directory:'+directory+'"] img').first();await auto.waitFor({state:'attached'});
   const url=new URL(await auto.getAttribute('src'),'https://nas.test');assert.equal(url.searchParams.get('directory'),directory);assert.equal(url.searchParams.has('media'),false);
  }
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`${currentRole}/${width}: overview overflow`);
  if(currentRole==='admin'&&(width===390||width===1280))await page.screenshot({path:path.join(output,`albums-${width}.png`),fullPage:true});
  await page.locator('[data-gallery-open="'+saved+'"]').first().click();await page.locator('[data-gallery-photo]').waitFor({state:'attached'});
  const detail=new URL(await page.locator('.photo-tile img').getAttribute('src'),'https://nas.test');assert.equal(detail.searchParams.get('media'),saved);assert.equal(detail.searchParams.get('file'),fileName);
  await page.locator('[data-gallery-folder]').click();await page.waitForFunction(()=>document.querySelector('.gallery-current-folder')?.textContent.includes('子目录 # &'));
  const nested=new URL(await page.locator('.photo-tile img').getAttribute('src'),'https://nas.test');assert.equal(nested.searchParams.get('folder'),'子目录 # &');assert.equal(nested.searchParams.get('media'),saved);
  await page.locator('[data-gallery=back]').click();await page.locator('[data-gallery-view=photos]').click();await page.locator('.gallery-wall-item img').first().waitFor({state:'attached'});
  assert.equal(await page.locator('.gallery-wall-item').count(),currentRole==='admin'?2:1);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`${currentRole}/${width}: wall overflow`);
  results.push({role:currentRole,width,saved:true,automatic:currentRole==='admin',emptySelection:true,nested:true,wall:true});await page.close();
 }
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,requests,errors},null,2));
 console.log(`PASS ${results.length} gallery role/width scenarios: encoded media/directory URLs, empty selection, nested folders and photo wall. ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
