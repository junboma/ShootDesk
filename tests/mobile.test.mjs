import test from 'node:test';
import assert from 'node:assert/strict';
import { shootTagColor } from '../package/app/www/booking-tags.js';
import { dayIncomeSummary, incomeCalendarCounts, calendarCountLabel, calendarMonthSummaryHTML, revenuePeriodRange, revenuePeriodHTML, calendarTagsHTML, calendarStatusMatches, calendarStatusHTML, monthCells, mobileAgendaHTML, mobileCalendarHTML, mobileWorkspaceHTML, mobileRevenueHTML } from '../package/app/www/mobile.js';

const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const context = { esc, color: () => '#177e75', name: () => '摄影师', customer: () => null, statusNames: {pending:'待确认'} };

test('日历预约卡片展示摄影和化妆角色，未分配及休息记录不显示化妆',()=>{
 const row={id:'b',kind:'shoot',title:'写真',photographerId:'p',makeupArtistId:'m',start:'2026-12-30T09:00',end:'2026-12-30T10:00',status:'pending'};
 const props={...context,name:id=>id==='m'?'小美 <化妆>':'林间'};
 const html=mobileAgendaHTML([row],props);
 assert.ok(html.includes('shoot-summary-crew'));assert.ok(html.includes('林间'));assert.ok(html.includes('小美 &lt;化妆&gt;'));
 assert.ok(!html.includes('<化妆>'));
 assert.ok(!mobileAgendaHTML([{...row,makeupArtistId:''}],props).includes('化妆'));
 assert.ok(!mobileAgendaHTML([{...row,kind:'block'}],props).includes('化妆'));
});

test('月历使用标签管理的颜色，非法颜色不会注入样式',()=>{
 assert.equal(shootTagColor('婚礼',{'婚礼':'#123456'}),'#123456');
 assert.match(shootTagColor('婚礼',{'婚礼':'red;bad'}),/^#[0-9a-f]{6}$/i);
 assert.ok(calendarTagsHTML([{category:'婚礼'}],esc,{'婚礼':'#123456'}).includes('--tag-color:#123456'));
});

test('营业统计月年选择覆盖完整期间，兼容闰年并限制输入范围',()=>{
 assert.deepEqual(revenuePeriodRange('month','2024-02'),{from:'2024-02-01',to:'2024-02-29'});
 assert.deepEqual(revenuePeriodRange('month','2026-02'),{from:'2026-02-01',to:'2026-02-28'});
 assert.deepEqual(revenuePeriodRange('month','2026-12'),{from:'2026-12-01',to:'2026-12-31'});
 assert.deepEqual(revenuePeriodRange('year','2026'),{from:'2026-01-01',to:'2026-12-31'});
 for(const value of ['1999','2200','2026-02','2e3',''])assert.throws(()=>revenuePeriodRange('year',value));
 for(const value of ['2026-00','2026-13','2026-2',''])assert.throws(()=>revenuePeriodRange('month',value));
 const props={from:'2026-01-01',to:'2026-12-31',esc};
 assert.ok(revenuePeriodHTML({...props,mode:'year'}).includes('id="revenue-year"'));
 assert.ok(revenuePeriodHTML({...props,mode:'month'}).includes('id="revenue-month"'));
 assert.ok(revenuePeriodHTML({...props,mode:'custom'}).includes('id="revenue-from"'));
});

test('日历标签按单展示同名标签，超过两项折叠，旧分类与自定义文字可用', () => {
  const rows = [{category:'约拍'},{category:'约拍'},{category:'婚礼'}];
  const html = calendarTagsHTML(rows,esc);
  assert.equal((html.match(/>约拍<\/span>/g)||[]).length,2);
  assert.ok(html.includes('＋1项'));
  assert.ok(!html.includes('>婚礼</span>'));
  assert.ok(calendarTagsHTML([{category:'<img onerror=x>'}],esc).includes('&lt;img'));
  assert.ok(calendarTagsHTML([{category:'人像写真'}],esc).includes('人像写真'));
  assert.ok(calendarTagsHTML([{kind:'block'}],esc).includes('休息'));
});

test('打野标签独立显示并与拍摄共存，不占预约单数；跨月日期也能显示',()=>{
 const rows=[{category:'婚礼'},{category:'写真'},{category:'商拍'}];
 const tags=calendarTagsHTML(rows,esc,{},true);
 assert.ok(tags.includes('>婚礼</span>'));assert.ok(tags.includes('>打野</span>'));assert.ok(tags.includes('＋2项'));
 assert.equal((tags.match(/calendar-income-tag/g)||[]).length,1);
 assert.ok(!calendarTagsHTML([],esc).includes('>打野</span>'));
 const html=mobileCalendarHTML({anchor:'2026-12-01',selected:'2026-12-28',today:'2026-12-28',rows:[],availability:()=>({kind:'closed',label:'未开放'}),agenda:'收入详情',esc,canCreate:true,incomeDays:new Set(['2026-12-28','2027-01-01'])});
 assert.equal((html.match(/calendar-income-tag/g)||[]).length,2);
 assert.ok(html.includes('有打野收入'));assert.ok(!html.includes('phone-order-count has-booking'));
 assert.ok(html.includes('收入详情'));
});

test('状态条收款筛选按累计净收款计算，排除未报价互勉取消及无权限订单', () => {
  const b = {id:'a',kind:'shoot',editable:true,status:'completed',pricing:{mode:'custom',totalCents:10000}};
  const receipt = {bookingId:'a',type:'receipt',amountCents:10000};
  const refund = {bookingId:'a',type:'refund',amountCents:1000};
  assert.equal(calendarStatusMatches(b,'due',[]),true);
  assert.equal(calendarStatusMatches(b,'paid',[receipt]),true);
  assert.equal(calendarStatusMatches(b,'due',[receipt,refund]),true);
  assert.equal(calendarStatusMatches(b,'paid',[receipt,refund]),false);
  for (const excluded of [{...b,editable:false},{...b,status:'cancelled'},{...b,kind:'block'},{...b,pricing:{mode:'none'}},{...b,pricing:{mode:'mutual',totalCents:0}}]) {
    for (const key of ['due','paid']) assert.equal(calendarStatusMatches(excluded,key,[receipt]),false);
  }
  const html = calendarStatusHTML([b],'completed',[],esc);
  assert.ok(html.includes('data-calendar-status="completed" aria-pressed="true"'));
  assert.ok(html.includes('待收款<span>1</span>'));
  assert.ok(!calendarStatusHTML([b],'',[],esc,false).includes('待收款'));
});

test('打野逐单与日结计数不重复，零总额清除旧笔数后可重新逐单',()=>{
 const entries={id:'d',date:'2026-12-28',amountCents:12000,events:[{action:'entry'},{action:'entry'}]};
 assert.deepEqual(incomeCalendarCounts([entries]),{orders:2,settlements:0,amount:12000});
 const total={...entries,events:[...entries.events,{action:'total',wechatCents:12000,alipayCents:0}]};
 assert.deepEqual(incomeCalendarCounts([total]),{orders:0,settlements:1,amount:12000});
 const after={...total,amountCents:13000,events:[...total.events,{action:'entry'}]};
 assert.equal(calendarCountLabel(incomeCalendarCounts([after]),2),'3单＋1日结');
 const clear={...after,amountCents:0,events:[...after.events,{action:'total',wechatCents:0,alipayCents:0}]};
 assert.deepEqual(incomeCalendarCounts([clear]),{orders:0,settlements:0,amount:0});
 assert.deepEqual(incomeCalendarCounts([{...clear,amountCents:100,events:[...clear.events,{action:'entry'}]}]),{orders:1,settlements:0,amount:100});
});

test('顶部月份计入打野金额与已知单数，日结单独显示，状态已完成已全款同时计入',()=>{
 const bookings=[{kind:'shoot',status:'pending',editable:true,pricing:{mode:'custom',totalCents:20000}}];
 const money=n=>'¥'+(n/100).toFixed(2),income=[{id:'d',date:'2026-12-28',amountCents:12000,events:[{action:'entry'},{action:'entry'}]}];
 const html=calendarMonthSummaryHTML(bookings,esc,money,true,income);
 assert.ok(html.includes('本月 <b>3单</b>'));assert.ok(html.includes('合计 <b>¥320.00</b>'));
 let statuses=calendarStatusHTML(bookings,'completed',[],esc,true,income);
 assert.ok(statuses.includes('已完成<span>2单</span>'));assert.ok(statuses.includes('已全款<span>2单</span>'));assert.ok(statuses.includes('待确认<span>1</span>'));
 income[0].events.push({action:'total',wechatCents:12000,alipayCents:0});
 assert.ok(calendarMonthSummaryHTML(bookings,esc,money,true,income).includes('本月 <b>1单＋1日结</b>'));
 statuses=calendarStatusHTML(bookings,'paid',[],esc,true,income);
 assert.ok(statuses.includes('已完成<span>1日结</span>'));assert.ok(statuses.includes('已全款<span>1日结</span>'));
 assert.ok(!calendarStatusHTML(bookings,'completed',[],esc,false,income).includes('日结'));
 const item={...income[0],kind:'income'};
 for(const key of ['', 'completed','paid'])assert.equal(calendarStatusMatches(item,key),true);
 for(const key of ['pending','confirmed','due','cancelled'])assert.equal(calendarStatusMatches(item,key),false);
});

test('打野日历标签和筛选记录显示实际单数，日总额显示日结且不伪造时间',()=>{
 const income={id:'d',ownerId:'p',date:'2026-12-28',start:'2026-12-28T00:00',kind:'income',amountCents:12000,wechatCents:12000,alipayCents:0,events:[{action:'entry'},{action:'entry'}]};
 const props={anchor:'2026-12-01',selected:'2026-12-28',today:'2026-12-28',rows:[],availability:()=>({kind:'closed',label:'未开放'}),agenda:'',esc,canCreate:true};
 let html=mobileCalendarHTML({...props,incomeRows:[income]});
 assert.ok(html.includes('>打野2单</span>'));assert.ok(html.includes('>2单</small>'));
 const agenda=mobileAgendaHTML([income],context);assert.ok(agenda.includes('data-income-view="d"'));assert.ok(agenda.includes('已完成<br>已全款'));assert.ok(!agenda.includes('00:00'));assert.ok(agenda.includes('¥120.00'));
 income.events.push({action:'total',wechatCents:12000,alipayCents:0});html=mobileCalendarHTML({...props,incomeRows:[income]});
 assert.ok(html.includes('>打野</span>'));assert.ok(html.includes('>日结</small>'));
});

test('手机月历使用完整周，覆盖跨年、闰年和六行月份', () => {
  for (const [anchor, length, first, last] of [
    ['2026-12-25',35,'2026-11-30','2027-01-03'],
    ['2027-02-15',28,'2027-02-01','2027-02-28'],
    ['2024-02-29',35,'2024-01-29','2024-03-03'],
    ['2026-03-15',42,'2026-02-23','2026-04-05']
  ]) {
    const cells = monthCells(anchor);
    assert.equal(cells.length, length);
    assert.equal(cells[0], first);
    assert.equal(cells.at(-1), last);
    assert.equal(new Set(cells).size, length);
    assert.ok(cells.includes(anchor));
  }
});

test('手机日程列表按日期分组，并转义用户填写的内容', () => {
  const rows = ['2026-12-25','2026-12-25','2026-12-26'].map((day,i)=>({id:String(i),title:'<img src=x onerror=1>',start:day+'T09:00',end:day+'T10:00',status:'pending',location:'A & B'}));
  const html = mobileAgendaHTML(rows,{...context,groupDays:true});
  assert.equal((html.match(/class="phone-agenda-date"/g) || []).length,2);
  assert.equal((html.match(/data-booking=/g) || []).length,3);
  assert.ok(html.includes('&lt;img'));
  assert.ok(!html.includes('<img'));
  assert.ok(html.includes('A &amp; B'));
});

test('选中的日期、今天及预约计数各自保留，月历不产生桌面宽表格', () => {
  const html = mobileCalendarHTML({anchor:'2026-12-25',selected:'2026-12-26',today:'2026-12-25',rows:[{start:'2026-12-26T09:00'}],availability:()=>({kind:'available',label:'可预约'}),agenda:'日程内容',esc,canCreate:false});
  assert.ok(html.includes('data-mobile-day="2026-12-26" aria-pressed="true"'));
  assert.ok(html.includes('2026-12-26，1 项安排'));
  assert.ok(html.includes('2026-12-25，今天'));
  assert.ok(!html.includes('data-mobile-availability'));
  assert.ok(!html.includes('month-board'));
});

test('协作人员工作台不显示客户、报价和营业统计入口', () => {
  const state = {user:{name:'化妆师',role:'makeup'}};
  const html = mobileWorkspaceHTML({state,esc,roleNames:{makeup:'化妆师'},canSchedule:false,icons:{}});
  assert.ok(html.includes('data-nav="team"'));
  assert.ok(!html.includes('data-nav="revenue"'));
  assert.ok(!html.includes('data-nav="packages"'));
  assert.ok(!html.includes('data-nav="customers"'));
});

test('手机收退款区分本期明细和预约累计净收款，保留管理权限', () => {
  const booking = {id:'b1',title:'拍摄',start:'2026-12-25T09:00',status:'pending'};
  const earlier = {bookingId:'b1',type:'receipt',amountCents:10000,date:'2026-11-30'};
  const refund = {bookingId:'b1',type:'refund',amountCents:2000,date:'2026-12-25'};
  const options = {data:{scope:'self',total:{count:1,unpricedCount:1},rows:[]},cards:[],bookings:[booking],payments:[refund],allPayments:[earlier,refund],allBookings:[booking],from:'2026-12-01',to:'2026-12-25',esc,money:n=>'¥'+(n/100).toFixed(2),name:()=> '摄影师',statusNames:{pending:'待确认'},manager:true};
  const html = mobileRevenueHTML(options);
  assert.ok(html.includes('¥80.00'));
  assert.ok(html.includes('−¥20.00'));
  assert.ok(html.includes('data-payment-booking="b1"'));
  assert.ok(!html.includes('<table'));
  assert.ok(!mobileRevenueHTML({...options,manager:false}).includes('data-payment-booking'));
});


test('手机日期靠左，天气与单数在右侧，简短提醒归属选中当天行程', () => {
  const html=mobileCalendarHTML({anchor:'2026-12-25',selected:'2026-12-26',today:'2026-12-25',rows:[],availability:()=>({kind:'closed',label:'未开放'}),agenda:'<aside>当天简短天气</aside>日程',esc,canCreate:false,weatherIcon:day=>day==='2026-12-26'?'<span class="calendar-weather">☀️</span>':''});
  assert.match(html,/<span class="phone-date-number">26<\/span>/);
  assert.match(html,/<span class="phone-weather-slot"><span class="calendar-weather">☀️<\/span><\/span>/);
  assert.ok(html.indexOf('当天简短天气')>html.indexOf('class="phone-day-panel"'));
});

test('当天收入合并约拍实际净收与打野，不把其他日期收款算进来',()=>{
 const payments=[{date:'2026-12-28',photographerId:'p',type:'receipt',amountCents:10000},{date:'2026-12-28',photographerId:'p',type:'refund',amountCents:1000},{date:'2026-12-29',photographerId:'p',type:'receipt',amountCents:99999}];
 const income=[{date:'2026-12-28',ownerId:'p',amountCents:24000}];assert.deepEqual(dayIncomeSummary('2026-12-28',payments,income),{project:9000,field:24000,total:33000});assert.equal(dayIncomeSummary('2026-12-28',payments,income,'q').total,0);
});
test('日历打野地点使用管理颜色，非法样式回退并转义地点名',()=>{
 const row={id:'d',kind:'income',date:'2026-12-28',start:'2026-12-28T00:00',ownerId:'p',location:'海边',amountCents:100,wechatCents:100,alipayCents:0,events:[]};
 let html=mobileAgendaHTML([row],{...context,incomePlaces:{海边:{color:'#123456'}}});assert.ok(html.includes('--place-color:#123456'));assert.ok(html.includes('calendar-income-place'));assert.ok(html.includes('⌖ 海边'));
 html=mobileAgendaHTML([{...row,location:'<img>'}],{...context,incomePlaces:{'<img>':{color:'red;bad'}}});assert.ok(html.includes('--place-color:#9a7949'));assert.ok(!html.includes('red;bad'));assert.ok(html.includes('&lt;img&gt;'));
});
