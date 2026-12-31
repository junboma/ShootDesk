import assert from 'node:assert/strict';
import {createTeam} from '../package/app/www/team.js';

// Exercise the same interface as the personnel page, without a browser or NAS.
globalThis.document={addEventListener(){}};
const member={id:'p',name:'基准人员',role:'photographer',active:true,availability:{mode:'dates',overrides:[]}};
for(const size of [1000,10000]){
 let visits=0;
 const rows=Array.from({length:size},(_,i)=>({id:String(i),status:'confirmed',photographerId:i%2?'other':'p',start:'2026-12-20T10:00'}));
 const bookings=new Proxy(rows,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(target,key,receiver);}});
 const state={members:[member],user:{memberId:'p'},bookings};
 const team=createTeam({getState:()=>state,today:()=>'2026-12-31',esc:String,manager:()=>true,admin:()=>true,person:()=>member});
 const samples=[];let html='';
 for(let i=0;i<11;i++){visits=0;const start=performance.now();html=team.html();const elapsed=performance.now()-start;if(i)samples.push(elapsed);}
 assert.ok(html.includes(`2026-12-20 未开放，${size/2} 项占用`));
 samples.sort((a,b)=>a-b);
 console.log(JSON.stringify({bookings:size,cells:(html.match(/data-team-day=/g)||[]).length,bookingVisits:visits,medianMs:Number(samples[Math.floor(samples.length/2)].toFixed(3))}));
}
