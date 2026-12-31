import assert from 'node:assert/strict';
import * as people from '../package/app/www/people.js';
import {personLabel as baselineLabel} from '../tests/fixtures/people-baseline-072.mjs';
import {createTeam as baselineTeam} from '../tests/fixtures/team-baseline-072.mjs';
import {createTeam} from '../package/app/www/team.js';

// Timings include projection construction. Numeric array reads are counted via
// Proxy and amplify timings; visits are the more stable work measurement.
globalThis.document={addEventListener(){}};
for(const count of [50,500]){
 const rows=Array.from({length:count},(_,i)=>({id:`p${i}`,name:i<2?' M 君 ':`Person ${i}`,role:'photographer',active:true,availability:{mode:'dates',overrides:[]}}));
 for(const [implementation,run] of [['baseline-072',members=>person=>baselineLabel(person,members)],...(people.createPersonLabels?[['current',people.createPersonLabels]]:[])]){
  let visits=0;
  const members=new Proxy(rows,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(target,key,receiver);}});
  const samples=[];let last;
  for(let i=0;i<8;i++){visits=0;const start=performance.now(),label=run(members);for(let n=0;n<1000;n++)last=label(rows[n%rows.length]);if(i)samples.push(performance.now()-start);}
  assert.equal(last,baselineLabel(rows[999%rows.length],rows));samples.sort((a,b)=>a-b);
  console.log(JSON.stringify({interface:'labels',implementation,people:count,labels:1000,memberVisits:visits,medianMs:samples[3]}));
 }
 for(const [implementation,factory] of [['baseline-072',baselineTeam],['current',createTeam]]){
  let visits=0;
  const members=new Proxy(rows,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(target,key,receiver);}});
  const state={members,user:{memberId:'viewer'},bookings:[]},byId=new Map(rows.map(p=>[p.id,p]));
  const team=factory({getState:()=>state,today:()=>'2026-12-31',esc:String,manager:()=>true,admin:()=>true,person:id=>byId.get(id)}),samples=[];
  let html;
  for(let i=0;i<8;i++){visits=0;const start=performance.now();html=team.html();if(i)samples.push(performance.now()-start);}
  assert.equal((html.match(/<option /g)||[]).length,count);samples.sort((a,b)=>a-b);
  console.log(JSON.stringify({interface:'team.html',implementation,people:count,memberVisits:visits,medianMs:samples[3]}));
 }
}
