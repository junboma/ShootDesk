import test from 'node:test';
import assert from 'node:assert/strict';
import { bookingDuration, reusableBooking, bookingMoney, bookingDeadlines, readDeadlines, deadlineFieldsHTML, scheduleFocus, scheduleFocusHTML, bookingDetailHTML } from '../package/app/www/booking-view.js';
import { mergeChanges, editableFields } from '../package/app/www/editing.js';

const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const base = {id:'b1',kind:'shoot',title:'写真',category:'人像',location:'公园',start:'2026-12-25T10:00',end:'2026-12-25T11:30',status:'confirmed',editable:true};
const context = {esc,name:()=> '摄影师',customer:()=> null,statusNames:{confirmed:'已确认',completed:'已拍摄'},payments:[],media:[],money:n=>'¥'+(n/100).toFixed(2),canPay:true,navigation:()=> 'https://example.test/map'};

test('截止日期按北京时间展示临近与逾期，完成结清取消或关闭后停止提醒',()=>{
 const b={...base,pricing:{mode:'custom',totalCents:10000},deadlines:{deliveryDate:'2026-12-30',paymentDate:'2026-12-29',advanceDays:'3'}};
 const rows=bookingDeadlines(b,[],'2026-12-29');assert.equal(rows.length,2);assert.equal(rows[0].text,'交付还剩 1 天');assert.equal(rows[1].text,'收款今天到期');assert.ok(rows.every(row=>row.urgent));
 assert.equal(bookingDeadlines(b,[],'2027-01-01')[0].text,'交付已逾期 2 天');
 assert.ok(bookingDeadlines(b,[],'2026-12-01').every(row=>!row.urgent));
 assert.deepEqual(bookingDeadlines({...b,deliveryStatus:'delivered'},[{bookingId:b.id,type:'receipt',amountCents:10000}],'2026-12-29'),[]);
 assert.deepEqual(bookingDeadlines(b,[],'2026-12-29',10000),bookingDeadlines(b,[{bookingId:b.id,type:'receipt',amountCents:10000}],'2026-12-29'));
 for(const change of [{status:'cancelled'},{editable:false},{deadlines:{...b.deadlines,advanceDays:'off'}}])assert.deepEqual(bookingDeadlines({...b,...change},[],'2026-12-29'),[]);
 assert.deepEqual(readDeadlines(new Map()),{deliveryDate:'',paymentDate:'',advanceDays:'3'});
 const html=deadlineFieldsHTML(b,esc);assert.ok(html.includes('value="2026-12-30"'));assert.ok(html.includes('value="off"'));assert.ok(html.includes('提前 7 天'));
 assert.ok(!reusableBooking(b,[]).deadlines);
});

test('复用仅保留通用设置，报价重新读取当前上架套餐', () => {
  const source = {...base,serviceTypes:['主摄','视频'],customerId:'private',notes:'隐私',crewNotes:'其他客户要求',makeupArtistId:'m1',assistantIds:['a1'],deliveryStatus:'delivered',confirmations:{p1:'time'},locationPoint:{lng:120,lat:30},pricing:{mode:'package',packageId:'p1',unitPriceCents:10000,quantity:1,extraPhotos:5}};
  const copy = reusableBooking(source,[{id:'p1',name:'新套餐名',published:true,billing:'package',priceCents:20000,extraPhotoPriceCents:3000}]);
  assert.deepEqual(Object.keys(copy).sort(), ['title','category','serviceTypes','location','locationPoint','pricing','checklist'].sort());
  assert.deepEqual(copy.serviceTypes,['主摄','视频']);
  copy.serviceTypes.push('航拍');assert.equal(source.serviceTypes.length,2);
  assert.equal(copy.pricing.totalCents,20000);
  assert.equal(copy.pricing.extraPhotos,0);
  assert.equal(bookingDuration(source),90);
  copy.locationPoint.lng=100;
  assert.equal(source.locationPoint.lng,120);
  assert.deepEqual(reusableBooking(source,[]).pricing,{mode:'none'});
});

test('未报价、互勉、部分收款、退款与取消分别计算，不伪造未收款', () => {
  const b={...base,pricing:{mode:'custom',totalCents:30000}};
  const payments=[{bookingId:'b1',type:'receipt',amountCents:15000},{bookingId:'b1',type:'refund',amountCents:5000},{bookingId:'other',type:'receipt',amountCents:99000}];
  assert.deepEqual(bookingMoney(b,payments),{receipts:15000,refunds:5000,net:10000,total:30000,due:20000,excess:0});
  assert.equal(bookingMoney({...b,status:'cancelled'},payments).due,null);
  assert.equal(bookingMoney({...b,pricing:{mode:'none'}},[]).due,null);
  assert.equal(bookingMoney({...b,pricing:{mode:'mutual',totalCents:0}},[]).due,0);
  assert.equal(bookingMoney({...b,pricing:{mode:'custom',totalCents:0}},payments).excess,10000);
});

test('下一场包含正在进行的拍摄，排除休息、取消、已拍摄和过期安排', () => {
  const rows=[{...base,id:'old',start:'2026-12-25T08:00',end:'2026-12-25T09:00'},{...base,id:'cancelled',status:'cancelled'}, {...base,id:'block',kind:'block'}, {...base,id:'completed',status:'completed'}, {...base,id:'ongoing'}, {...base,id:'next',start:'2027-01-01T08:00',end:'2027-01-01T09:00'}];
  const focus=scheduleFocus(rows,'2026-12-25T11:00');
  assert.equal(focus.next.id,'ongoing');
  assert.equal(focus.today.length,3);
  assert.equal(scheduleFocus(rows,'2026-12-25T11:30').next.id,'next');
  assert.equal(scheduleFocus(rows,'2027-01-01T09:00').next,undefined);
});

test('空的今日安排不再占桌面卡片，有安排时保留时间线',()=>{
 const props={...context,now:'2026-12-24T09:00'};
 const empty=scheduleFocusHTML([base],props);assert.ok(!empty.includes('today-timeline'));assert.ok(empty.includes('schedule-focus is-single'));
 const filled=scheduleFocusHTML([base],{...props,now:'2026-12-25T09:00'});assert.ok(filled.includes('today-timeline'));
});

test('下一场卡片显示已分配化妆师并转义姓名，未分配时省略',()=>{
 const names=id=>id==='m'?'小美 <化妆>':'林间';
 const props={...context,name:names,now:'2026-12-25T09:00',compact:true};
 const html=scheduleFocusHTML([{...base,photographerId:'p',makeupArtistId:'m'}],props);
 assert.ok(html.includes('shoot-summary-crew'));assert.ok(html.includes('林间'));assert.ok(html.includes('小美 &lt;化妆&gt;'));
 assert.ok(!html.includes('<化妆>'));
 assert.ok(!scheduleFocusHTML([{...base,photographerId:'p'}],props).includes('化妆'));
});

test('详情同时显示已拍摄、后期制作、剩余未收，并转义主题与备注', () => {
  const html=bookingDetailHTML({...base,status:'completed',title:'<script>x</script>',notes:'<img src=x>',deliveryStatus:'retouching',pricing:{mode:'custom',totalCents:30000}},context);
  assert.ok(html.includes('已拍摄'));
  assert.ok(html.includes('aria-current="step">后期制作'));
  assert.ok(html.includes('¥300.00'));
  assert.ok(html.includes('剩余未收'));
  assert.ok(html.includes('&lt;script&gt;'));
  assert.ok(!html.includes('<script>'));
  assert.ok(!html.includes('<img'));
});

test('无编辑权限的团队占用详情不显示财务、交付修改与客户资料', () => {
  const html=bookingDetailHTML({...base,editable:false}, {...context,customer:()=>({name:'保密客户',phone:'123'})});
  assert.ok(!html.includes('收款情况'));
  assert.ok(!html.includes('data-payment-booking'));
  assert.ok(!html.includes('data-delivery-booking'));
  assert.ok(!html.includes('保密客户'));
  const focus=scheduleFocusHTML([{...base,title:'<img src=x>'}],{...context,now:'2026-12-25T09:00'});
  assert.ok(!focus.includes('<img'));
});

test('多人编辑将交付阶段纳入冲突核对，未改阶段时保留团队最新值', () => {
  const before={...base,deliveryStatus:'selecting'}, latest={...before,deliveryStatus:'ready'};
  const untouched=mergeChanges(before,latest,{...before,title:'新主题'},editableFields.bookings);
  assert.equal(untouched.payload.deliveryStatus,'ready');
  assert.equal(untouched.changes[0].overlap,false);
  const conflict=mergeChanges(before,latest,{...before,deliveryStatus:'retouching'},editableFields.bookings);
  assert.equal(conflict.changes[0].key,'deliveryStatus');
  assert.equal(conflict.changes[0].overlap,true);
});
