import test from 'node:test';
import assert from 'node:assert/strict';
import {rainbowColors,colorLuminance,readableColor,colorVariables,installColorPresets,paymentMethodCards} from '../package/app/www/payment-methods.js';

test('浅色深色以及自定义颜色提供清晰的文字对比',()=>{
 assert.equal(new Set(rainbowColors.map(([,color])=>color)).size,40);
 for(const color of [...rainbowColors.map(([,color])=>color),'#ffff00','#00ff00','#fafafa']){
  const on=colorVariables(color,'--customer-color').match(/--color-on:(#[0-9a-f]{6})/)[1];
  const values=[colorLuminance(on),colorLuminance(color)].sort((a,b)=>b-a);
  assert.ok((values[0]+.05)/(values[1]+.05)>=4.5,color);
  assert.ok(1.05/(colorLuminance(readableColor(color))+.05)>=4.5,color);
 }
 assert.ok(!colorVariables('red;position:fixed','--customer-color').includes('position'));
});

function fakeDOM(t){
 const previous={document:globalThis.document,MutationObserver:globalThis.MutationObserver};
 class Node{
  constructor(tag){this.tag=tag;this.children=[];this.dataset={};this.attrs={};this.listeners={};this.nodeType=1;this.value='';this.style={setProperty:(key,value)=>this.attrs[key]=value};this.classList={toggle(){}};}
  setAttribute(key,value){this.attrs[key]=value;}
  append(...nodes){this.children.push(...nodes);}
  replaceChildren(){this.children=[];}
  before(node){this.host=node;}
  after(node){this.host=node;}
  addEventListener(type,fn){(this.listeners[type]??=[]).push(fn);}
  dispatchEvent(event){for(const fn of this.listeners[event.type] || [])fn(event);return true;}
  matches(selector){return selector===':disabled'?!!this.disabled:selector==='input[type=color]'&&this.tag==='input';}
  querySelectorAll(){return this.inputs || [];}
 }
 const doc=new Node('document');doc.nodeType=9;doc.createElement=tag=>{const node=new Node(tag);node.ownerDocument=doc;return node;};doc.inputs=[];
 const observers=[];
 globalThis.document=doc;globalThis.MutationObserver=class{constructor(callback){this.callback=callback;observers.push(this);}observe(){}};
 t.after(()=>{for(const [key,value]of Object.entries(previous))if(value===undefined)delete globalThis[key];else globalThis[key]=value;});
 return {doc,observers,input(value){const input=doc.createElement('input');input.value=value;doc.inputs.push(input);return input;}};
}

test('动态色板不重复，点选触发表单事件，重置与禁用保持同步',async t=>{
 const {doc,observers,input}=fakeDOM(t),first=input('#ffffff');
 installColorPresets(doc);
 let changes=0;first.addEventListener('change',()=>changes++);
 const buttons=first.host.children[0].children;
 assert.equal(buttons.length,40);
 const blue=buttons.find(button=>button.attrs['aria-label']==='蓝色');
 blue.onclick({preventDefault(){}});
 assert.equal(first.value,'#527fbd');assert.equal(changes,1);assert.equal(blue.attrs['aria-pressed'],'true');
 observers[0].callback([{type:'childList',addedNodes:[first]}]);assert.equal(first.host.children[0].children,buttons);
 const second=input('#c6535c');observers[0].callback([{type:'childList',addedNodes:[second]}]);
 assert.equal(second.host.children[0].children.length,40);assert.equal(doc.listeners.reset.length,1);
 first.value='#ffffff';doc.listeners.reset[0]({target:doc});await Promise.resolve();assert.equal(blue.attrs['aria-pressed'],'false');
 first.disabled=true;observers[0].callback([{type:'attributes',target:first}]);
 assert.ok(buttons.every(button=>button.disabled));blue.onclick({preventDefault(){}});assert.equal(changes,1);
});

test('重复初始化收款控件不阻止后续新字段转换',t=>{
 const {doc}=fakeDOM(t);
 const existing=doc.createElement('select');existing.dataset.cardPicker='true';
 const next=doc.createElement('select');next.options=[{value:'wechat'},{value:'alipay'}];next.value='wechat';
 doc.inputs=[existing,next];paymentMethodCards(doc);
 assert.equal(next.hidden,true);assert.equal(next.host.children.length,2);
 const original=next.host.children[1];original.onclick();assert.equal(next.value,'alipay');assert.equal(next.host.children[1],original);assert.equal(original.attrs['aria-pressed'],'true');
 next.disabled=true;original.onclick();assert.equal(next.value,'alipay');
});
