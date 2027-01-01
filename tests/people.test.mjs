import test from 'node:test';
import assert from 'node:assert/strict';
import {workRoles,worksAs,canManage,canRunBusiness,duplicatePeople,personLabel,roleLabel,nameKey} from '../package/app/www/people.js';
import {createTeam} from '../package/app/www/team.js';
import {planWrite} from '../package/app/www/conflicts.js';

test('独立业务权限与职业无关，显式撤销不因摄影身份重新获得权限',()=>{
 for(const workRoles of [[],['makeup'],['assistant'],['videographer'],['other']]){
  assert.equal(canRunBusiness({role:'member',businessAccess:true,workRoles}),true);
  assert.equal(canRunBusiness({role:'member',businessAccess:false,workRoles}),false);
 }
 assert.equal(canRunBusiness({role:'member',businessAccess:false,workRoles:['photographer']}),false);
 assert.equal(canManage({role:'member',businessAccess:true,workRoles:['makeup']}),false);
});

test('工作身份仅使用明确岗位列表，不从旧单角色推导权限',()=>{
 const person={role:'member',workRoles:['photographer','makeup','assistant']};
 assert.equal(canManage(person),false);assert.equal(canRunBusiness(person),true);
 assert.equal(worksAs(person,'makeup'),true);assert.equal(worksAs(person,'admin'),false);
 assert.deepEqual(workRoles({role:'photographer'}),[]);
 assert.deepEqual(workRoles({role:'photographer',workRoles:[]}),[]);
 assert.equal(canRunBusiness({role:'member',workRoles:['makeup']}),false);
 assert.equal(roleLabel({role:'admin',workRoles:['photographer','makeup']}),'管理员 · 摄影师 · 化妆师');
});

test('历史同名标签区分人员，但不合并ID或修改原姓名',()=>{
 const members=[{id:'a',name:'M君',role:'admin'},{id:'b',name:'M君',role:'photographer'}];
 assert.equal(nameKey(' M 君 '),nameKey('m君'));
 assert.equal(duplicatePeople(members).length,1);
 assert.equal(personLabel(members[0],members),'M君（重名 1）');
 assert.equal(personLabel(members[1],members),'M君（重名 2）');
 assert.deepEqual(members.map(m=>m.name),['M君','M君']);
});

test('合并成功的历史档案不再参与重名、人员操作和排班选择',()=>{
 const events={};globalThis.document={addEventListener:(name,fn)=>events[name]=fn};
 const members=[{id:'a',name:'M君',role:'admin',workRoles:['photographer'],active:true},{id:'b',name:'M君',role:'admin',workRoles:['photographer'],active:false,mergedInto:'a'}];
 assert.equal(duplicatePeople(members).length,0);
 assert.equal(personLabel(members[0],members),'M君');
 assert.equal(worksAs(members[1],'photographer'),false);
 const state={members,bookings:[],user:{role:'admin',memberId:'a'}};
 const team=createTeam({getState:()=>state,esc:String,manager:()=>true,admin:()=>true,person:id=>members.find(m=>m.id===id),today:()=>'2026-12-30',shift:(d,n)=>new Date(Date.parse(d+'T00:00:00Z')+n*86400000).toISOString().slice(0,10),render(){}});
 assert.doesNotMatch(team.html(),/<option value="b"/);
 events.click({target:{closest:()=>({dataset:{teamTab:'people'},hasAttribute:()=>false})}});
 const html=team.html();assert.doesNotMatch(html,/data-member-merge=/);assert.doesNotMatch(html,/data-member="b"|data-account="b"|data-team-person="b"/);assert.match(html,/已合并历史档案/);
});

test('管理权限与工作身份在多人编辑时作为整体核对',()=>{
 const before={id:'a',name:'甲',role:'member',workRoles:['makeup']};
 const latest={...before,role:'coordinator'};
 const plan=planWrite({route:'members/a',method:'PATCH',baseline:{members:[before]},latest:{members:[latest]},payload:{role:'member',workRoles:['photographer','makeup']}});
 assert.equal(plan.changes.length,1);assert.equal(plan.changes[0].overlap,true);
 assert.deepEqual(plan.changes[0].keys,['role','workRoles','businessAccess']);
});

test('人员页提示历史重名，多身份人员在排班中只出现一次',()=>{
 const events={};globalThis.document={addEventListener:(name,fn)=>events[name]=fn};
 const members=[{id:'a',name:'M君',role:'admin',workRoles:['photographer','makeup'],active:true},{id:'b',name:'M君',role:'member',workRoles:['assistant'],active:true}];
 const state={members,bookings:[],user:{role:'admin',memberId:'a'}};
 const team=createTeam({getState:()=>state,esc:String,manager:()=>true,admin:()=>true,person:id=>members.find(m=>m.id===id),today:()=>'2026-12-30',shift:(d,n)=>new Date(Date.parse(d+'T00:00:00Z')+n*86400000).toISOString().slice(0,10),render(){}});
 const html=team.html();assert.equal((html.match(/<option value="a"/g)||[]).length,1);assert.match(html,/M君（重名 1）/);assert.match(html,/摄影师 · 化妆师/);
 events.click({target:{closest:()=>({dataset:{teamTab:'people'},hasAttribute:()=>false})}});
 const people=team.html();assert.match(people,/历史同名人员/);assert.match(people,/不会仅凭姓名合并/);assert.match(people,/管理权限 \/ 工作身份/);
});
