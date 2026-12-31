import {createEditorSession} from '../package/app/www/editor-session.js';
export function editorFixture(initial={revision:1,settings:{galleryRoot:'/old'},customers:[]},options={}){
 let state=initial,busy=false;const order=[],nodes=new Map(),listeners={};
 const node=()=>({hidden:false,disabled:false,textContent:'',innerHTML:''});
 const dialog={open:false,classList:{remove(){}},querySelector(selector){if(!nodes.has(selector))nodes.set(selector,node());return nodes.get(selector);},showModal(){this.open=true;},close(){this.open=false;order.push('close');listeners.close?.();},addEventListener(name,fn){listeners[name]=fn;}};
 const form={addEventListener(name,fn){listeners[name]=fn;}};
 const editor=createEditorSession({dialog,form,getState:()=>state,getBusy:()=>busy,setBusy:value=>{busy=value;},toast:()=>{},reload:async()=>{order.push('reload');return true;},guard:{begin(){},reset(){},request(fn){fn();}},FormDataType:class{},...options});
 return {editor,dialog,form,order,nodes,getState:()=>state,setState:value=>{state=value;},getBusy:()=>busy,setBusy:value=>{busy=value;}};
}
