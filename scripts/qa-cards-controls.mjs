import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
const availability={mode:'weekly',weekly:Object.fromEntries([0,1,2,3,4,5,6].map(d=>[d,[{start:'00:00',end:'24:00'}]])),overrides:[]};
const user={memberId:'p',name:'摄影师测试',role:'admin',workRoles:['photographer']};
let state={revision:1,user,members:[{id:'p',name:user.name,role:'admin',workRoles:['photographer'],active:true,availability},{id:'m',name:'小美',role:'member',workRoles:['makeup'],active:true,availability},{id:'a',name:'小林',role:'member',workRoles:['assistant'],active:true,availability}],bookings:[{id:'b',kind:'shoot',title:'长中文标题测试人像摄影',category:'人像摄影',photographerId:'p',makeupArtistId:'m',assistantIds:['a'],start:day+'T16:00',end:day+'T17:00',status:'confirmed',editable:true,pricing:{mode:'custom',totalCents:16800},customerId:'c',location:'彩虹沙滩'}],customers:[{id:'c',name:'测试客户',ownerId:'p',phone:'13800000000',wechat:'client-wechat',notes:'备注',tags:[]}],packages:[{id:'pkg',name:'人像摄影',published:true,priceCents:16800,unit:'套',durationMinutes:60,retouchedPhotos:9,originalPhotos:20,extraPhotoPriceCents:2000}],media:[],payments:[],shares:[],dailyIncome:[],contracts:[],contractTemplates:[],contractExports:[],staffWorkflows:[],features:{deadlineReminders:true},settings:{availability,amapKey:'test-map-key-1234567890',amapCity:'厦门'},mapConfigured:true,mapKeyConfigured:true,mapSecretConfigured:true,weatherKey:'local-test-weather-key',feishuApp:{configured:false}};
let rejectSave=false;const writes=[];
const server=http.createServer((req,res)=>{
 const route=new URL(req.url,'http://localhost').pathname.replace('/app/lumotionflow','');
 if(route.startsWith('/api/')){
  res.setHeader('Content-Type','application/json');
  if(req.method==='PATCH'&&route==='/api/settings'){
   let body='';req.on('data',data=>body+=data);req.on('end',()=>{const data=JSON.parse(body);writes.push(data);if(rejectSave){rejectSave=false;res.writeHead(400);res.end(JSON.stringify({error:'用于回归测试的保存失败'}));return;}state={...state,revision:state.revision+1,settings:{...state.settings,...data}};res.end(JSON.stringify({revision:state.revision}));});return;
  }
  if(route==='/api/maps/config')return res.end(JSON.stringify({configured:true,key:'local-sdk-test-key',city:'厦门',searchConfigured:true}));
  if(route==='/api/maps/search'){const query=new URL(req.url,'http://localhost').searchParams.get('keywords');if(query==='错误密钥'){res.writeHead(502);return res.end(JSON.stringify({info:'USERKEY_PLAT_NOMATCH'}));}return res.end(JSON.stringify({pois:query==='无结果'?[]:[{name:'搜索到的摄影棚',address:'厦门测试街道',lng:118,lat:24}]}));}
  if(route==='/api/maps/picker'){res.setHeader('Content-Type','text/html;charset=utf-8');return res.end(fs.readFileSync('package/app/www/map-picker.html'));}
  if(route==='/api/state')return res.end(JSON.stringify(state));
  if(route==='/api/revision')return res.end(JSON.stringify({revision:state.revision}));
  if(route==='/api/gallery-roots')return res.end(JSON.stringify({paths:[],local:true}));
  if(route==='/api/notifications/jobs')return res.end(JSON.stringify({jobs:[],total:0}));
  if(route==='/api/weather/config')return res.end(JSON.stringify({enabled:false,configured:false,cities:[]}));
  if(route==='/api/staff')return res.end(JSON.stringify({enabled:false,bindings:[],tasks:[],audit:[],jobs:[],bindingRequests:[],external:{config:{},jobs:[]}}));
  return res.end('{}');
 }
 const name=route==='/'||!route?'index.html':route.slice(1);
 if(!/^[a-z0-9.-]+$/.test(name)){res.writeHead(404);return res.end();}
 const file=path.join('package/app/www',name);if(!fs.existsSync(file)){res.writeHead(404);return res.end();}
 res.setHeader('Content-Type',name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html;charset=utf-8');res.end(fs.readFileSync(file));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({headless:true}),errors=[],results=[];
const output=process.env.LUMOTIONFLOW_QA_OUTPUT||path.join(os.tmpdir(),'lumotionflow-ui-064');fs.mkdirSync(output,{recursive:true});
try{
 const page=await browser.newPage({viewport:{width:1280,height:950}});page.on('pageerror',error=>errors.push(error.message));
 // The fixture's 16:00 shoot must remain upcoming even when QA runs at night.
 await page.clock.setFixedTime(new Date(day+'T08:00:00+08:00'));
 await page.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/`);await page.locator('#profile .avatar').waitFor();
 for(const width of [320,360,390,430,768,1280]){
  await page.setViewportSize({width,height:950});
  for(const view of ['schedule','customers','packages','media','team','settings','workspace']){
   await page.locator(`.sidebar [data-nav="${view}"]`).evaluate(button=>button.click());
   const overflow=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth);assert.ok(overflow<=1,`${view} overflow ${width}: ${overflow}`);
   if(view==='schedule'&&width<=430){await page.locator('[data-action="toggle-filters"]:visible').click();assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'filters overflow '+width);await page.locator('[data-action="toggle-filters"]:visible').click();}
   if(view==='schedule'){
    const measure=await page.locator('.next-shoot .shoot-summary').evaluate(card=>{const title=card.querySelector('.shoot-summary-title'),place=card.querySelector('.shoot-summary-place'),subject=card.querySelector('.shoot-summary-subject'),crew=card.querySelector('.shoot-summary-crew');return {titleHeight:title.getBoundingClientRect().height,lineHeight:parseFloat(getComputedStyle(title).lineHeight),placeSize:parseFloat(getComputedStyle(place).fontSize),subjectRight:subject.getBoundingClientRect().right,crewLeft:crew.getBoundingClientRect().left};});
    assert.ok(measure.titleHeight<=2*measure.lineHeight+1,'title exceeds two lines '+width);assert.ok(measure.placeSize>=(width<=430?13:14),'place text too small '+width);assert.ok(measure.crewLeft>=measure.subjectRight,'subject overlaps crew '+width);
   }
   results.push({width,view,overflow});
  }
  await page.locator('.sidebar [data-nav="settings"]').evaluate(button=>button.click());
  await page.locator('[data-map-settings]').click();
  assert.equal(await page.locator('#editor').evaluate(dialog=>dialog.open),true);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'dialog overflow '+width);
  const size=await page.locator('#save').evaluate(button=>({height:button.getBoundingClientRect().height,radius:getComputedStyle(button).borderRadius}));
  assert.ok(size.height>=(width<=430?44:38),'primary button too short '+width+': '+size.height);
  if(width===390||width===1280)await page.screenshot({path:path.join(output,'settings-'+width+'.png')});
  await page.locator('#editor [data-close]:visible').last().click();
 }
 await page.setViewportSize({width:390,height:950});await page.locator('.sidebar [data-nav="schedule"]').evaluate(button=>button.click());
 await page.locator('.next-shoot').waitFor();assert.equal(await page.locator('.next-shoot .shoot-summary').count(),1);
 for(const text of ['13800000000','client-wechat','小美','小林'])assert.ok((await page.locator('.next-shoot').innerText()).includes(text),'missing card text: '+text);
 await page.screenshot({path:path.join(output,'cards-390.png')});await page.locator('.next-shoot').screenshot({path:path.join(output,'card-preview.png')});
 await page.setViewportSize({width:1280,height:950});await page.screenshot({path:path.join(output,'cards-1280.png')});await page.setViewportSize({width:390,height:950});
 const savedTitle=state.bookings[0].title;state.bookings[0].title='跨年人像摄影与城市街拍主题'.repeat(12);state.revision++;await page.locator('#mobile-refresh').click();
 await page.waitForFunction(()=>document.querySelector('.shoot-summary-title')?.getAttribute('title').length>60);
 const longTitle=await page.locator('.next-shoot .shoot-summary-title').evaluate(title=>({height:title.getBoundingClientRect().height,line:parseFloat(getComputedStyle(title).lineHeight),overflow:title.scrollHeight>title.clientHeight}));assert.ok(longTitle.height<=2*longTitle.line+1);assert.equal(longTitle.overflow,true);
 state.bookings[0].title=savedTitle;state.revision++;await page.locator('#mobile-refresh').click();
 await page.locator('#mobile-create').click();await page.locator('[data-mobile-create=booking]').click();await page.locator('#editor').waitFor();
 const source=page.locator('#editor [name=start]');await source.locator('xpath=following-sibling::button[contains(@class,"ui-picker-trigger")][1]').click();
 await page.locator('#ui-control-picker [data-date="'+day+'"]').click();await page.locator('#ui-control-picker [data-hour="10"]').click();await page.locator('#ui-control-picker [data-minute="35"]').click();await page.locator('[data-picker-confirm]').click();
 assert.equal(await source.inputValue(),day+'T10:35');
 const select=page.locator('#editor [name=photographerId]');await select.locator('xpath=following-sibling::button[contains(@class,"ui-picker-trigger")][1]').click();await page.locator('[data-picker-search]').fill(user.name);await page.locator('[data-option]:visible').first().click();assert.equal(await select.inputValue(),'p');
 await source.locator('xpath=following-sibling::button[contains(@class,"ui-picker-trigger")][1]').click();await page.screenshot({path:path.join(output,'picker-390.png')});await page.keyboard.press('Escape');
 await page.locator('#editor [data-close]:visible').last().click();if(await page.locator('#discard-dialog').evaluate(dialog=>dialog.open))await page.locator('[data-discard]').click();
 // Original controls retain validation, step constraints and multi-value form data.
 await page.evaluate(day=>{const form=document.createElement('form');form.id='qa-controls';form.style.cssText='position:fixed;top:100px;left:20px;width:300px;background:white;z-index:5;padding:10px';form.innerHTML=`<label>日期<input name="qaDate" type="date" required min="${day}" max="${day}"></label><label>时间<input name="qaTime" type="time" min="09:00" max="18:00" step="900"></label><label>多选<select name="qaMulti" multiple><option value="a" selected>甲</option><option value="b">乙</option><option value="c" disabled>禁用</option></select></label>`;document.body.append(form);},day);
 await page.waitForFunction(()=>document.querySelector('#qa-controls .ui-picker-trigger'));
 assert.equal(await page.locator('#qa-controls').evaluate(form=>form.checkValidity()),false);await page.locator('#ui-control-picker[open]').waitFor();await page.locator('[data-picker-confirm]').click();assert.equal(await page.locator('[name=qaDate]').inputValue(),day);
 await page.locator('[name=qaTime]').locator('xpath=following-sibling::button[1]').click();await page.locator('[data-hour="10"]').click();await page.locator('[data-minute="7"]').click();await page.locator('[data-picker-confirm]').click();assert.equal(await page.locator('.ui-picker-error').isVisible(),true);await page.locator('[data-minute="15"]').click();await page.locator('[data-picker-confirm]').click();assert.equal(await page.locator('[name=qaTime]').inputValue(),'10:15');
 await page.locator('[name=qaMulti]').locator('xpath=following-sibling::button[1]').click();await page.locator('[data-option="1"]').click();assert.equal(await page.locator('[data-option="2"]').isDisabled(),true);await page.locator('[data-picker-confirm]').click();assert.deepEqual(await page.locator('#qa-controls').evaluate(form=>new FormData(form).getAll('qaMulti')),['a','b']);await page.locator('#qa-controls').evaluate(form=>form.remove());
 // The SDK stub allows error/success and search interactions without real credentials or requests.
 const picker=await browser.newPage({viewport:{width:390,height:800}});picker.on('pageerror',error=>errors.push(error.message));
 await picker.route('https://webapi.amap.com/**',route=>route.fulfill({contentType:'text/javascript',body:`window.AMap={Map:class{on(){}setCity(){}setCenter(){}setZoom(){}add(){}},Marker:class{setContent(){}setPosition(){}},Pixel:class{},Geocoder:class{},PlaceSearch:class{constructor(){throw Error("Legacy SDK search must not be called")}setCity(){}search(query,callback){setTimeout(()=>callback(query==='错误密钥'?'error':'complete',query==='错误密钥'?{info:'INVALID_USER_SCODE'}:query==='无结果'?{poiList:{pois:[]}}:{poiList:{pois:[{name:'搜索到的摄影棚',address:'厦门测试街道',location:{lng:118,lat:24}}]}}),0);}}};`}));
 await picker.goto(`http://127.0.0.1:${server.address().port}/app/lumotionflow/api/maps/picker`);await picker.evaluate(()=>window.postMessage({type:'lumotionflow-map-init',token:'local-qa-token',query:'',point:null},location.origin));
 await picker.locator('#map-status').filter({hasText:'搜索地点或点击地图'}).waitFor();await picker.locator('#map-query').fill('错误密钥');await picker.locator('#map-search').click();await picker.locator('#map-status').filter({hasText:'地点搜索需要Web服务类型'}).waitFor();
 await picker.locator('#map-query').fill('无结果');await picker.locator('#map-search').click();await picker.locator('#map-status').filter({hasText:'没有找到地点'}).waitFor();
 await picker.locator('#map-query').fill('摄影棚');await picker.locator('#map-search').click();await picker.locator('.map-result').click();assert.equal(await picker.locator('#map-name').innerText(),'搜索到的摄影棚');assert.equal(await picker.locator('#map-use').isEnabled(),true);await picker.screenshot({path:path.join(output,'map-search.png')});await picker.close();
 assert.deepEqual(errors,[]);fs.writeFileSync(path.join(output,'results.json'),JSON.stringify({results,errors,pickers:'date/time/select passed',map:'mock search and key diagnosis passed'},null,2));
 console.log(`PASS ${results.length} layouts; three-column cards/contact/crew; custom date/time/select; mock map search and key diagnostics. Screenshots: ${output}`);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
