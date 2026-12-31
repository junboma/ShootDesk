import test from 'node:test';
import assert from 'node:assert/strict';
import {createTeam} from '../package/app/www/team.js';

function fixture(t){
 const previous=globalThis.document,events={},editor={},freeEvents={};
 const freeCalendar={innerHTML:''},freeEditor={innerHTML:''};
 const freeRoot={addEventListener(type,fn){freeEvents[type]=fn;},querySelector(selector){return selector==='[data-free-calendar]'?freeCalendar:selector==='[data-free-editor]'?freeEditor:null;}};
 globalThis.document={addEventListener(type,fn){events[type]=fn;},querySelectorAll:()=>[],querySelector:selector=>selector==='#team-free-dates'?freeRoot:null};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const members=['p','q'].map(id=>({id,name:id,role:'member',workRoles:['photographer'],active:true,availability:{mode:'dates',weekly:{},overrides:[]}}));
 let state={members,user:{memberId:'viewer'},bookings:[]},visits=0;
 const setBookings=rows=>{state={...state,bookings:new Proxy(rows,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(target,key,receiver);}})};};
 let manage=false;
 const team=createTeam({getState:()=>state,today:()=>'2026-12-31',esc:String,manager:()=>manage,admin:()=>false,person:id=>state.members.find(m=>m.id===id),openEditor(title,html){editor.title=title;editor.html=html;}});
 const click=(dataset={},attributes=[])=>events.click({target:{closest:()=>({dataset,hasAttribute:name=>attributes.includes(name)})}});
 return {team,editor,freeCalendar,setBookings,click,freeEvents,setManager(){manage=true;},resetVisits(){visits=0;},get visits(){return visits;}};
}
const booking=(id,extra={})=>({id,title:id,start:'2026-12-20T23:00',end:'2026-12-21T01:00',status:'confirmed',photographerId:'p',...extra});

test('人员月历一次扫描，取消不占用，跨身份和重复助理只算一次，仍按开始日归属',t=>{
 const f=fixture(t),rows=[booking('all-roles',{makeupArtistId:'p',assistantIds:['p','p']}),booking('makeup',{photographerId:'q',makeupArtistId:'p'}),booking('assistant',{photographerId:'q',assistantIds:['p','p']}),booking('cancelled',{status:'cancelled'}),booking('other',{photographerId:'q'}),booking('block',{kind:'block'}),booking('adjacent-month',{start:'2027-01-01T09:00',status:'completed'})];
 f.setBookings(rows);const html=f.team.html();
 assert.equal(f.visits,rows.length);
 assert.ok(html.includes('2026-12-20 未开放，4 项占用'));
 assert.ok(html.includes('2026-12-21 未开放，0 项占用'));
 assert.ok(html.includes('2027-01-01 未开放，1 项占用'));
 f.click({teamDay:'2026-12-20'});
 assert.ok(f.editor.html.indexOf('all-roles')<f.editor.html.indexOf('makeup'));
 assert.ok(f.editor.html.indexOf('makeup')<f.editor.html.indexOf('assistant'));
 assert.ok(f.editor.html.indexOf('assistant')<f.editor.html.indexOf('block'));
 assert.doesNotMatch(f.editor.html,/cancelled|other/);
});

test('每次html读取最新state，换人员和换月不复用旧占用',t=>{
 const f=fixture(t);f.setBookings([booking('old')]);assert.match(f.team.html(),/2026-12-20 未开放，1 项占用/);
 f.setBookings([booking('new',{photographerId:'q',start:'2027-01-02T09:00'})]);f.resetVisits();
 assert.match(f.team.html(),/2026-12-20 未开放，0 项占用/);assert.equal(f.visits,1);
 assert.equal(f.team.openCalendar('q','2027-01-02'),true);f.resetVisits();
 const html=f.team.html();assert.equal(f.visits,1);assert.match(html,/2027-01-02 未开放，1 项占用/);
});

test('自由排班每次重绘只投影一次，新state会立即反映在网格',t=>{
 const f=fixture(t);f.setManager();f.setBookings([booking('first')]);f.team.html();f.resetVisits();
 f.click({},['data-team-rules']);
 // One calendar projection plus the selected day's existing detail lookup.
 assert.equal(f.visits,2);assert.match(f.freeCalendar.innerHTML,/data-free-day="2026-12-20"[^]*?phone-order-count">1项/);
 f.setBookings([booking('second'),booking('third')]);f.resetVisits();
 f.freeEvents.input({target:{closest:()=>({dataset:{}})}});
 assert.equal(f.visits,2);assert.match(f.freeCalendar.innerHTML,/data-free-day="2026-12-20"[^]*?phone-order-count">2项/);
});
