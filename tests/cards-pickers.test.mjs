import test from 'node:test';
import assert from 'node:assert/strict';
import {shootCardHTML} from '../package/app/www/shoot-card.js';
import {escapeHTML as esc} from '../package/app/www/ui.js';
import {pickerDisplay,calendarDays} from '../package/app/www/control-pickers.js';
import {mapFailureMessage} from '../package/app/www/map-errors.js';
const booking={id:'b',kind:'shoot',editable:true,title:'人像 <摄影>',photographerId:'p',makeupArtistId:'m',assistantIds:['a','a'],start:'2026-12-31T10:00',end:'2026-12-31T11:00',location:'彩虹沙滩',customerId:'c',status:'confirmed'};
const context={esc,name:id=>({p:'摄影师',m:'化妆师',a:'助理 <一>'}[id]),customer:()=>({name:'客人',phone:'13800000000',wechat:'wechat-client'}),statusNames:{confirmed:'已确认'}};
test('三段摘要包括时间地点、客户联系方式和全部岗位，转义且助理去重',()=>{
 const html=shootCardHTML(booking,context);for(const value of ['shoot-summary-when','shoot-summary-subject','shoot-summary-crew','10:00','彩虹沙滩','客人','13800000000','wechat-client','助理 &lt;一&gt;'])assert.ok(html.includes(value),value);
 assert.equal((html.match(/助理 &lt;一&gt;/g)||[]).length,1);assert.ok(!html.includes('<摄影>'));
});
test('无编辑权限的安排不显示客户和联系方式，休息不显示协作岗位',()=>{
 const html=shootCardHTML({...booking,editable:false},context);for(const value of ['客人','13800000000','wechat-client'])assert.ok(!html.includes(value));
 const block=shootCardHTML({...booking,kind:'block'},context);assert.ok(!block.includes('化妆师'));assert.ok(!block.includes('助理 &lt;一&gt;'));
});
test('自有日期显示与日历网格覆盖跨年和闰年',()=>{
 assert.equal(pickerDisplay('datetime-local','2026-12-31T09:30'),'2026年12月31日 09:30');assert.equal(pickerDisplay('time','08:05'),'08:05');
 const days=calendarDays(2024,2);assert.equal(days.length,42);assert.ok(days.includes('2024-02-29'));assert.ok(calendarDays(2027,1).some(day=>day.startsWith('2026-12')));
});
test('地图错误分类指明平台、安全密钥与白名单，不显示任意服务端内容',()=>{
 assert.match(mapFailureMessage({info:'USERKEY_PLAT_NOMATCH'}),/Web端/);assert.match(mapFailureMessage('INVALID_USER_SCODE'),/安全密钥/);assert.match(mapFailureMessage({info:'INVALID_USER_DOMAIN'}),/白名单/);
 assert.ok(!mapFailureMessage({info:'https://secret.example/key=private'}).includes('private'));
});

test('地点搜索与地图显示的Key类型提示分开，缺少服务端Key有明确入口',()=>{
 assert.match(mapFailureMessage({info:'USERKEY_PLAT_NOMATCH'},'search'),/需要Web服务类型/);
 assert.match(mapFailureMessage({info:'SEARCH_KEY_MISSING'},'search'),/天气与地点搜索/);
 assert.match(mapFailureMessage({info:'NEW_PROVIDER_RESTRICTION'},'search'),/NEW_PROVIDER_RESTRICTION/);
});
