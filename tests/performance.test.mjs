import test from 'node:test';
import assert from 'node:assert/strict';
import {bookingMoney,paymentTotals} from '../package/app/www/booking-view.js';
import {calendarStatusHTML} from '../package/app/www/mobile.js';
import {createFeatures} from '../package/app/www/features.js';
const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

test('收退款索引保留金额、取消和未报价语义，重新汇总读取最新流水',()=>{
 const payments=[{bookingId:'b',type:'receipt',amountCents:12345},{bookingId:'b',type:'refund',amountCents:2345},{bookingId:'other',type:'receipt',amountCents:99999}];
 const b={id:'b',status:'confirmed',pricing:{mode:'custom',totalCents:15000}};
 const expected={receipts:12345,refunds:2345,net:10000,total:15000,due:5000,excess:0};
 assert.deepEqual(bookingMoney(b,paymentTotals(payments)),expected);
 assert.deepEqual(bookingMoney(b,payments),expected);
 assert.equal(bookingMoney({...b,status:'cancelled'},paymentTotals(payments)).due,null);
 assert.equal(bookingMoney({...b,pricing:{mode:'none'}},paymentTotals(payments)).total,null);
 payments.push({bookingId:'b',type:'receipt',amountCents:6000});
 assert.equal(bookingMoney(b,paymentTotals(payments)).excess,1000);
 const rows=[{...b,editable:true,kind:'shoot'},{...b,id:'other',editable:false,kind:'shoot'}];
 const html=calendarStatusHTML(rows,'',payments,esc);
 assert.match(html,/data-calendar-status="paid"[^]*?已全款<span>1<\/span>/);
});

test('客户按50位分页，末页、搜索与删除后的范围保持正确',async()=>{
 const listeners={},nodes=new Map(['#customer-rows','#customer-count','#customer-pagination','#customer-search'].map(k=>[k,{innerHTML:'',textContent:''}]));
 globalThis.document={querySelector:s=>nodes.get(s)||null,querySelectorAll:()=>[],addEventListener:(name,fn)=>(listeners[name]??=[]).push(fn)};
 const state={customers:Array.from({length:105},(_,i)=>({id:`c${i}`,name:`客户${String(i).padStart(3,'0')}`,tags:[]})),settings:{}};
 const features=createFeatures({getState:()=>state,esc});
 const html=features.customersHTML();assert.equal((html.match(/<tr>/g)||[]).length,51);assert.match(html,/显示第 1–50 位 · 共 105 位客户/);assert.match(html,/第 1 \/ 3 页/);assert.doesNotMatch(html,/客户050/);
 const click=async direction=>{for(const fn of listeners.click)await fn({target:{closest:s=>s==='[data-customer-page]'?{dataset:{customerPage:direction}}:null}});};
 await click('next');assert.match(nodes.get('#customer-rows').innerHTML,/客户050/);assert.doesNotMatch(nodes.get('#customer-rows').innerHTML,/客户049/);
 await click('next');assert.equal((nodes.get('#customer-rows').innerHTML.match(/<tr>/g)||[]).length,5);assert.match(nodes.get('#customer-pagination').innerHTML,/显示第 101–105 位 · 共 105 位客户/);assert.match(nodes.get('#customer-pagination').innerHTML,/第 3 \/ 3 页/);
 state.customers=state.customers.slice(0,65);features.customersHTML();assert.match(features.customersHTML(),/显示第 51–65 位 · 共 65 位客户/);
 const search=nodes.get('#customer-search');search.id='customer-search';search.value='客户064';
 for(const fn of listeners.input)fn({target:search});
 await new Promise(resolve=>setTimeout(resolve,150));
 assert.match(nodes.get('#customer-rows').innerHTML,/客户064/);assert.match(nodes.get('#customer-pagination').innerHTML,/共 1 位客户/);assert.doesNotMatch(nodes.get('#customer-pagination').innerHTML,/data-customer-page|1–1/);
 search.value='没有这个客户';for(const fn of listeners.input)fn({target:search});await new Promise(resolve=>setTimeout(resolve,150));
 assert.match(nodes.get('#customer-pagination').innerHTML,/暂无匹配客户/);assert.doesNotMatch(nodes.get('#customer-pagination').innerHTML,/data-customer-page|0–0/);
});
