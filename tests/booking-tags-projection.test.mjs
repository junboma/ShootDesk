import test from 'node:test';
import assert from 'node:assert/strict';
import {createBookingTags,defaultShootTags} from '../package/app/www/booking-tags.js';

const esc=value=>String(value??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('"','&quot;');
function fixture(t,{multiple=false,state}={}){
 const previous=globalThis.document;t.after(()=>{globalThis.document=previous;});
 let source=state,visits=0,click,popup;
 const picker={innerHTML:''},hidden={innerHTML:''};
 const root={querySelectorAll:()=>[],querySelector:selector=>selector==='[data-shoot-tag-picker]'?picker:hidden,addEventListener:(type,fn)=>{if(type==='click')click=fn;},dispatchEvent(){}};
 globalThis.document={querySelector:()=>root,body:{append(){}},createElement:()=>popup={innerHTML:'',querySelector:()=>({}),querySelectorAll:()=>[],addEventListener(){},showModal(){},close(){}}};
 const getState=()=>({...source,bookings:new Proxy(source.bookings,{get:(rows,key,receiver)=>{if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(rows,key,receiver);}})});
 const tags=createBookingTags({getState,esc,manager:()=>true,multiple,toast(){throw Error('unexpected toast');}});
 return {tags,resetVisits(){visits=0;},get visits(){return visits;},setState(value){source=value;},get popup(){return popup;},picker,click(attr,dataset={}){return click({target:{closest:()=>({dataset,hasAttribute:name=>name===attr})}});}};
}

test('拍摄标签每次渲染只扫描一次预约，交互后读取最新state并保留转义和颜色',t=>{
 const settings={shootTags:Object.fromEntries(Array.from({length:100},(_,i)=>['标签'+i,'#123456']))};
 const bookings=Array.from({length:10000},(_,i)=>({kind:'shoot',category:'标签'+i%100}));
 const f=fixture(t,{state:{settings,bookings}});
 const html=f.tags.fields('未保存<标签>');assert.equal(f.visits,bookings.length);assert.equal((html.match(/data-shoot-tag=/g)||[]).length,101);assert.match(html,/未保存&lt;标签>/);assert.match(html,/#123456/);
 f.tags.bind();f.resetVisits();f.click('data-shoot-tag',{shootTag:'标签0'});assert.equal(f.visits,bookings.length);
 f.setState({settings:{shootTags:{'新<标签>':'#abcdef'}},bookings:[{kind:'shoot',category:'新<标签>'}]});f.resetVisits();
 const latest=f.tags.fields();assert.equal(f.visits,1);assert.match(latest,/新&lt;标签>/);assert.match(latest,/#abcdef/);assert.doesNotMatch(latest,/data-shoot-tag="标签0"/);
});

test('服务类型管理按预约去重计数，一次投影绘制全部选项',t=>{
 const state={settings:{bookingServices:{视频:'#123456',主摄:''}},bookings:[{kind:'shoot',serviceTypes:['视频','视频','主摄']},{kind:'shoot',serviceTypes:['视频']},{kind:'block',serviceTypes:['视频']}]};
 const f=fixture(t,{multiple:true,state});f.tags.bind();f.click('data-shoot-tag-manage');
 assert.equal(f.visits,state.bookings.length);assert.match(f.popup.innerHTML,/视频<\/strong><small>2 单拍摄/);assert.match(f.popup.innerHTML,/主摄<\/strong><small>1 单拍摄/);
});

test('没有自定义分类时保留默认选项，管理只有一个值时禁用合并',t=>{
 const f=fixture(t,{state:{settings:{},bookings:[]}});assert.equal((f.tags.fields().match(/data-shoot-tag=/g)||[]).length,defaultShootTags.length);
 f.setState({settings:{shootTags:{唯一:''}},bookings:[]});f.tags.bind();f.click('data-shoot-tag-manage');assert.match(f.popup.innerHTML,/data-action="merge"[^>]+disabled/);
});

test('预约中的对象属性同名标签仍作为普通选项展示',t=>{
 const f=fixture(t,{state:{settings:{shootTags:{}},bookings:[{kind:'shoot',category:'__proto__'}]}});
 assert.match(f.tags.fields(),/data-shoot-tag="__proto__"/);
});
