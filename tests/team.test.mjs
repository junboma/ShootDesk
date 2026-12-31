import test from 'node:test';
import assert from 'node:assert/strict';
import { createTeam, applyWorkPeriod } from '../package/app/www/team.js';

test('快捷时段组合自动合并，重复点击移除该区间',()=>{
  const morning=applyWorkPeriod([],'morning');
  const combined=applyWorkPeriod(morning,'afternoon');
  assert.equal(combined.length,2);
  assert.deepEqual(applyWorkPeriod(combined,'noon'),[{start:'09:00',end:'18:00'}]);
  assert.deepEqual(applyWorkPeriod([{start:'09:00',end:'18:00'}],'noon'),combined);
  assert.deepEqual(morning,[{start:'09:00',end:'12:00'}]);
});
test('全天覆盖零点到24点，凌晨和晚上可选，可拆开全天',()=>{
  const full=applyWorkPeriod([{start:'10:00',end:'11:00'}],'all');
  assert.deepEqual(full,[{start:'00:00',end:'24:00'}]);
  assert.deepEqual(applyWorkPeriod(full,'all'),[]);
  assert.deepEqual(applyWorkPeriod(full,'noon'),[{start:'00:00',end:'12:00'},{start:'14:00',end:'24:00'}]);
  assert.deepEqual(applyWorkPeriod([],'midnight'),[{start:'00:00',end:'06:00'}]);
  assert.deepEqual(applyWorkPeriod([],'evening'),[{start:'18:00',end:'24:00'}]);
  assert.throws(()=>applyWorkPeriod([{start:'',end:'18:00'}],'all'),/补全/);
});

test('从日历进入排班选择对应摄影师月份，非法人员不切换',t=>{
 const previous=globalThis.document;globalThis.document={addEventListener(){}};t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const members=[{id:'a',name:'甲',role:'member',workRoles:['photographer'],active:true,availability:{mode:'dates'}},{id:'b',name:'乙',role:'member',workRoles:['photographer'],active:true,availability:{mode:'dates'}}];
 const team=createTeam({getState:()=>({members,bookings:[],user:{role:'admin',memberId:'admin'}}),today:()=>'2026-12-29',esc:String,manager:()=>true,admin:()=>true,person:id=>members.find(m=>m.id===id),weatherIcon:()=>'',shift:(day,n)=>new Date(Date.parse(day+'T00:00:00Z')+n*86400000).toISOString().slice(0,10)});
 assert.equal(team.openCalendar('b','2027-02-10'),true);const html=team.html();assert.ok(html.includes('2027年2月'));assert.ok(html.includes('value="b" selected'));
 assert.equal(team.openCalendar('missing','2027-02-10'),false);
});