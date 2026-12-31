import test from 'node:test';
import assert from 'node:assert/strict';
import { parseChecklist, preparationHTML } from '../package/app/www/preparation.js';
import { reusableBooking } from '../package/app/www/booking-view.js';
import { mergeChanges, editableFields } from '../package/app/www/editing.js';
import { bookingTimeHint, createFeatures, avatarCropRect, customerShootProfileHTML } from '../package/app/www/features.js';

test('预约表单及时提示整段越界，允许边界且不承诺没有占用冲突',()=>{
 const slots=[{start:'09:00',end:'12:00'},{start:'14:00',end:'18:00'}];
 for(const [start,end]of [['11:00','13:00'],['08:00','10:00'],['11:00','15:00'],['12:00','12:00']])assert.equal(bookingTimeHint('2026-12-23T'+start,'2026-12-23T'+end,slots).invalid,true);
 const ok=bookingTimeHint('2026-12-23T09:00','2026-12-23T12:00',slots);assert.equal(ok.invalid,false);assert.ok(ok.text.includes('仍会检查'));
 assert.equal(bookingTimeHint('2026-12-23T11:00','2026-12-24T12:00',slots).invalid,true);
 assert.equal(bookingTimeHint('2026-12-23T11:00','2026-12-23T12:00',[]).invalid,true);
});
const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

test('客户合作字段直接显示并转义输入，不使用折叠区域',()=>{
 const empty=customerShootProfileHTML({},esc);
 assert.ok(!empty.includes('<details'));
 const html=customerShootProfileHTML({shootingPreferences:'</textarea><script>',visualStyles:['自然','"><img>'],shootingRestrictions:'避免低角度'},esc);
 assert.ok(!html.includes('<details'));
 assert.ok(html.includes('&lt;script&gt;'));
 assert.ok(!html.includes('<img>'));
 for(const name of ['shootingPreferences','shootingRestrictions','deliveryRequirements'])assert.ok(html.includes(`name="${name}"`));
 assert.ok(html.includes('视觉风格标签'));
});

test('头像方形裁剪居中，缩放与拖动不会露出图片边缘', () => {
  assert.deepEqual(avatarCropRect(1200,800), {x:200,y:0,side:800});
  assert.deepEqual(avatarCropRect(800,1200), {x:0,y:200,side:800});
  assert.deepEqual(avatarCropRect(1200,800,2,9999,-9999), {x:800,y:0,side:400});
  assert.deepEqual(avatarCropRect(800,1200,4,-9999,9999), {x:0,y:1000,side:200});
});

test('按行调整清单保留未改文字的勾选，改写项目清空进度，重复文字逐项匹配', () => {
  const old = [{id:'a',text:'电池',done:true},{id:'b',text:'合影',done:false},{id:'c',text:'电池',done:false}];
  const next = parseChecklist(' 合影\r\n电池\n\n电池\n存储卡',old);
  assert.deepEqual(next.slice(0,3),[old[1],old[0],old[2]]);
  assert.equal(next[3].done,false);
  assert.ok(next[3].id);
  assert.equal(old.length,3);
  assert.throws(()=>parseChecklist(Array(41).fill('镜头').join('\n')),/40/);
  assert.throws(()=>parseChecklist('字'.repeat(201)),/200/);
  assert.deepEqual(parseChecklist(' \n'),[]);
});

test('复用只带清单文字，清空勾选，不复制需求、参考图或客户确认', () => {
  const old = {checklist:[{id:'a',text:'备份照片',done:true}],preparation:{requirements:'客户隐私',referenceImages:[{id:'secret'}]},clientConfirmation:{status:'recorded'}};
  const next = reusableBooking(old,[]);
  assert.deepEqual(next.checklist,[{id:'task-0',text:'备份照片',done:false}]);
  assert.equal(next.preparation,undefined);
  assert.equal(next.clientConfirmation,undefined);
  next.checklist[0].done=true;
  assert.equal(old.checklist[0].done,true);
  next.checklist[0].text='其他';
  assert.equal(old.checklist[0].text,'备份照片');
});

test('拍前详情区分人工确认和过期，参考图与清单文字转义，协作与占用不展示', () => {
  const b={id:'b1',editable:true,kind:'shoot',preparation:{requirements:'<script>隐私</script>',referenceImages:[{id:'a'.repeat(64),caption:'<img onerror=x>'}]},checklist:[{id:'a',text:'<b>器材</b>',done:true}],clientConfirmation:{status:'outdated',recordedAt:'2026-12-25T10:00:00Z',recordedBy:'<x>',note:'<i>微信</i>',snapshot:{}}};
  const html=preparationHTML(b,esc);
  assert.ok(html.includes('需重新确认'));
  assert.ok(html.includes('工作人员登记'));
  assert.ok(html.includes('value="1" max="1"'));
  assert.ok(html.includes('loading="lazy"'));
  assert.ok(html.includes('&lt;script&gt;'));
  assert.ok(!html.includes('<script>'));
  assert.ok(!html.includes('<b>'));
  assert.equal(preparationHTML({...b,editable:false,assigned:true},esc),'');
  assert.equal(preparationHTML({...b,kind:'block'},esc),'');
});

test('多人修改清单需要核对，改需求时保留远端未改动的清单进度', () => {
  const before={preparation:{requirements:'旧'},checklist:[{id:'a',text:'合影',done:false}]};
  const latest={...before,checklist:[{...before.checklist[0],done:true}]};
  const plan=mergeChanges(before,latest,{...before,preparation:{requirements:'新'}},editableFields.bookings);
  assert.equal(plan.payload.checklist[0].done,true);
  assert.equal(plan.changes[0].overlap,false);
  const overlap=mergeChanges(before,{...before,checklist:[{id:'a',text:'合影改版',done:false}]},{...before,checklist:[{...before.checklist[0],done:true}]},editableFields.bookings);
  assert.equal(overlap.changes[0].key,'checklist');
  assert.equal(overlap.changes[0].overlap,true);
});

test('客户来源与标签参与冲突合并，可保留未修改的客户标签', () => {
  assert.ok(editableFields.customers.includes('source'));
  assert.ok(editableFields.customers.includes('tags'));
  const before = {name:'小林',source:'小红书',tags:['熟客']};
  const latest = {...before,tags:['熟客','重点客户']};
  const draft = {...before,source:'抖音'};
  const plan = mergeChanges(before,latest,draft,editableFields.customers);
  assert.deepEqual(plan.payload.tags,['熟客','重点客户']);
  assert.equal(plan.payload.source,'抖音');
});

test('客户列表兼容旧档案，来源和标签可搜索筛选且安全转义', async t => {
  const previous = globalThis.document, listeners = {};
  const rows = {innerHTML:''}, count = {textContent:''}, pagination={innerHTML:''}, search={id:'customer-search',value:''};
  globalThis.document = {
    addEventListener(type, fn) { (listeners[type] ??= []).push(fn); },
    querySelector(selector) { return ({'#customer-rows':rows,'#customer-count':count,'#customer-pagination':pagination,'#customer-search':search})[selector] || null; },
    querySelectorAll() { return []; }
  };
  t.after(() => { if (previous === undefined) delete globalThis.document; else globalThis.document = previous; });
  const features = createFeatures({esc,getState:() => ({settings:{customerTaxonomy:{tag:{'重点客户':'#123456'}}},customers:[
    {id:'old',name:'旧客户'},
    {id:'new',name:'小林',source:'小红书',tags:['重点客户','<b>自定义</b>']}
  ]})});
  const html = features.customersHTML();
  assert.ok(html.includes('旧客户'));
  assert.ok(html.includes('小红书'));
  assert.match(html,/class="tag-choice customer-filter-colored" style="--customer-color:#123456;[^"]+" data-customer-filter="重点客户"/);
  assert.ok(html.includes('&lt;b&gt;自定义&lt;/b&gt;'));
  assert.ok(!html.includes('<b>自定义</b>'));
  search.value='小红书';for (const fn of listeners.input) fn({target:search});
  await new Promise(resolve=>setTimeout(resolve,150));
  assert.equal(count.textContent,'1 / 2 位客户');
  assert.ok(!rows.innerHTML.includes('旧客户'));
  search.value='自定义';for (const fn of listeners.input) fn({target:search});
  await new Promise(resolve=>setTimeout(resolve,150));
  assert.equal(count.textContent,'1 / 2 位客户');
  search.value='';for (const fn of listeners.input) fn({target:search});
  for (const fn of listeners.click) fn({target:{closest:selector => selector === '[data-customer-filter]' ? {dataset:{customerFilter:'untagged'}} : null}});
  assert.equal(count.textContent,'1 / 2 位客户');
  assert.ok(rows.innerHTML.includes('旧客户'));
  assert.ok(!rows.innerHTML.includes('小林'));
});
