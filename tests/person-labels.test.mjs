import test from 'node:test';
import assert from 'node:assert/strict';
import {createPersonLabels,personLabel} from '../package/app/www/people.js';
import {personLabel as oldLabel} from './fixtures/people-baseline-072.mjs';
import {createTeam as oldTeam} from './fixtures/team-baseline-072.mjs';
import {createTeam} from '../package/app/www/team.js';

test('姓名投影逐值保持旧标签：Unicode空白、大小写、合并、顺序及外来人员',()=>{
 const groups=[
  [],
  [{id:'a',name:' M 君 '},{id:'b',name:'m\u3000君'},{id:'merged',name:'m君',mergedInto:'a'}],
  [{id:'a',name:'ALICE'},{id:'b',name:'alice'},{id:'a',name:'Alice'},{id:'foreign',name:'Else'}],
  [{id:undefined,name:''},{id:null,name:null},{id:0,name:undefined},{id:NaN,name:''}],
  [{id:'a',name:'one',mergedInto:'other'},{id:'b',name:'two'}],
  [{id:'a',name:'A\u200bB'},{id:'b',name:'AB'},{id:'c',name:'a b'}],
  [{id:'a',name:123},{id:'b',name:'1 23'},{id:'c',name:false},{id:'d',name:'False'}],
 ];
 for(const members of groups){
  const before=structuredClone(members),label=createPersonLabels(members);
  const people=[null,undefined,false,0,...members,...members.map(m=>({...m})),...members.map(m=>({...m,id:'outside'})),...members.map(m=>({...m,name:'outside'})),{id:'missing',name:undefined}];
  for(const person of people){assert.equal(label(person),oldLabel(person,members));assert.equal(personLabel(person,members),oldLabel(person,members));}
  assert.deepEqual(members,before);
 }
 assert.equal(createPersonLabels()(null),'未设置');
});
test('单次构建扫描一次人员，重复标签和副本查询不再访问集合',()=>{
 let visits=0;
 const rows=Array.from({length:500},(_,i)=>({id:`p${i}`,name:i%5?'Normal '+i:'Duplicate'}));
 const members=new Proxy(rows,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(target,key,receiver);}}),label=createPersonLabels(members);
 assert.equal(visits,rows.length);
 for(let i=0;i<1000;i++)assert.equal(label({...rows[i%rows.length]}),oldLabel(rows[i%rows.length],rows));
 assert.equal(visits,rows.length);
});
test('每次投影反映改名、合并和排序，不依赖数组引用永久缓存',()=>{
 const members=[{id:'a',name:'M君'},{id:'b',name:'m 君'}];
 const check=()=>{const label=createPersonLabels(members);for(const person of members)assert.equal(label(person),oldLabel(person,members));};
 check();members.reverse();check();members[0].name='新名字';check();members[0].name='M君';members[1].mergedInto='b';check();members.splice(0,2,{id:'a',name:'另一账号'},{id:'b',name:'另一账号'});check();
});
test('真实人员html对照旧版，改名/合并/排序/换号重新绘制时更新全部标签',t=>{
 const previous=globalThis.document;t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 let state={members:[{id:'a',name:' M 君 ',role:'admin',workRoles:['photographer','makeup'],active:true},{id:'b',name:'m君',role:'member',workRoles:['assistant'],active:true},{id:'h',name:'历史',role:'member',active:false,mergedInto:'a'}],bookings:[],user:{memberId:'a'}};
 const build=factory=>{
  const events={};globalThis.document={addEventListener:(name,fn)=>events[name]=fn};
  const team=factory({getState:()=>state,esc:String,manager:()=>true,admin:()=>true,person:id=>state.members.find(m=>m.id===id),today:()=>'2026-12-31',render(){}});
  return {team,tab:value=>events.click({target:{closest:()=>({dataset:{teamTab:value},hasAttribute:()=>false})}})};
 };
 const current=build(createTeam),before=build(oldTeam);
 const compare=()=>{for(const tab of ['schedule','people']){current.tab(tab);before.tab(tab);assert.equal(current.team.html().replaceAll('<small class="hint"> · 独立业务</small>',''),before.team.html());}};
 compare();state.members[0].name='改名';compare();state.members[0].name='M君';state.members.reverse();compare();state.members.find(m=>m.id==='b').mergedInto='a';compare();
 state={members:[{id:'a',name:'新账号人员',role:'member',workRoles:['photographer'],active:true}],bookings:[],user:{memberId:'a'}};compare();
});
test('人员页输入工作量线性，不为每个选项重新扫描重名',t=>{
 const previous=globalThis.document;t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const rows=Array.from({length:500},(_,i)=>({id:`p${i}`,name:'Person '+i,role:'member',workRoles:['photographer'],active:true})),byId=new Map(rows.map(p=>[p.id,p]));let visits=0;
 const members=new Proxy(rows,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))visits++;return Reflect.get(target,key,receiver);}});
 globalThis.document={addEventListener(){}};
 const team=createTeam({getState:()=>({members,user:{memberId:'viewer'},bookings:[]}),esc:String,manager:()=>true,admin:()=>true,person:id=>byId.get(id),today:()=>'2026-12-31'});
 const html=team.html();assert.equal((html.match(/<option /g)||[]).length,rows.length);assert.equal(visits,rows.length*2);
});
