import {performance} from 'node:perf_hooks';
import {annualLedger,ledgerModel,ledgerHTML} from '../package/app/www/ledger.js';
import {annualLedger as baseline,ledgerModel as baselineModel,ledgerHTML as baselineHTML} from '../tests/fixtures/ledger-baseline-070.mjs';

// Same synthetic input and exported interface; no network, DOM or NAS time.
const count=Number(process.env.LEDGER_ROWS||3000),year='2026';
const bookings=Array.from({length:count},(_,i)=>({id:`b${i}`,title:'Synthetic',kind:'shoot',editable:true,photographerId:'p',start:`2026-${String(i%12+1).padStart(2,'0')}-15T10:00`,status:'confirmed',pricing:{mode:'custom',totalCents:50000},costs:[{category:'Synthetic',amountCents:5000,status:'paid'}]}));
const payments=bookings.flatMap((b,i)=>[2025,2026,2027].map(y=>({id:`p${y}-${i}`,bookingId:b.id,photographerId:'p',date:`${y}-${String(i%12+1).padStart(2,'0')}-20`,type:y===2027?'refund':'receipt',method:'wechat',amountCents:10000})));
const dailyIncome=bookings.map((b,i)=>({id:`d${i}`,date:b.start.slice(0,10),ownerId:'p',amountCents:1000,wechatCents:1000,alipayCents:0}));
const htmlProps={from:'2026-01-01',to:'2026-12-31',mode:'year',esc:x=>String(x??''),money:n=>String(n),name:id=>id};
for(const [scenario,implementations] of [
 ['annual-totals',[['baseline-070',baseline],['current',annualLedger]]],
 ['annual-html',[['baseline-070',state=>baselineHTML({...htmlProps,state})],['current',state=>ledgerHTML({...htmlProps,state})]]],
 ['monthly-details',[['baseline-070',state=>baselineModel(state,'2026-12-01','2026-12-31')],['current',state=>ledgerModel(state,'2026-12-01','2026-12-31')]]],
])for(const [label,run] of implementations){
 let visits={bookings:0,payments:0,dailyIncome:0};
 const track=(rows,key)=>new Proxy(rows,{get(target,prop,receiver){if(typeof prop==='string'&&/^\d+$/.test(prop))visits[key]++;return Reflect.get(target,prop,receiver);}});
 const state={user:{role:'admin',memberId:'admin'},bookings:track(bookings,'bookings'),payments:track(payments,'payments'),dailyIncome:track(dailyIncome,'dailyIncome')};
 const times=[];let result;
 for(let i=0;i<8;i++){visits={bookings:0,payments:0,dailyIncome:0};const start=performance.now();result=run(state,year);if(i)times.push(performance.now()-start);}
 times.sort((a,b)=>a-b);
 console.log(JSON.stringify({scenario,label,bookings:count,payments:payments.length,medianMs:times[3],visits,result:scenario==='annual-totals'?result.reduce((s,m)=>s+m.profit,0):scenario==='annual-html'?result.length:result.total.profit}));
}
