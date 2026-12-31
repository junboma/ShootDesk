import test from 'node:test';
import assert from 'node:assert/strict';
import { mergeChanges, sameValue, formSnapshot } from '../package/app/www/editing.js';
import { planWrite, resolveConflict } from '../package/app/www/conflicts.js';

test('飞书应用配置未变时，无关团队更新保留密钥草稿并允许重试',async()=>{
 const payload={feishuAppConfig:{appId:'cli_example',appSecret:'test-draft-only',tenantKey:'',clear:false}};
 const baseline={revision:5,settings:{},feishuApp:{configRevision:'same-version'}};
 const latest={revision:6,settings:{weatherRecords:{example:{summary:'新实况'}}},feishuApp:{configRevision:'same-version'}};
 const result=await resolveConflict({route:'settings',method:'PATCH',payload,baseline,latest},String);
 assert.deepEqual(result,payload);
 assert.notEqual(result,payload);
});

test('飞书配置确实变化或旧服务不提供版本时不自动覆盖，也不在错误中泄露草稿',async()=>{
 const payload={feishuAppConfig:{appSecret:'draft-secret-must-stay-private'}};
 for(const [before,after] of [['v1','v2'],[undefined,undefined],['v1',undefined]]) {
  await assert.rejects(resolveConflict({route:'settings',method:'PATCH',payload,baseline:{feishuApp:{configRevision:before}},latest:{feishuApp:{configRevision:after}}},String),error=>error.feishuConfigChanged===true && !error.message.includes(payload.feishuAppConfig.appSecret));
 }
 assert.equal(planWrite({route:'settings',method:'PATCH',payload:{...payload,notificationSecret:'other-private-config'},baseline:{feishuApp:{configRevision:'v1'}},latest:{feishuApp:{configRevision:'v1'}}}),null);
});

test('无关团队更新不弹窗，收入重试保持金额、请求编号及记录版本不变',async t=>{
 const previous=globalThis.document;globalThis.document={querySelector(){throw Error('不应打开冲突窗口');}};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 const payload={date:'2026-12-29',location:'海边',requestId:'one-receipt',expectedUpdatedAt:'original-version',wechatCents:12000,action:'entry'};
 const baseline={revision:1,settings:{}},latest={revision:2,settings:{incomePlaces:{海边:{color:'#123456'}}}};
 const result=await resolveConflict({route:'daily-income',method:'POST',payload,baseline,latest},String);
 assert.deepEqual(result,payload);assert.notEqual(result,payload);
 const edited=await resolveConflict({route:'customers/c',method:'PATCH',payload:{name:'客户',notes:'我的备注'},baseline:{customers:[{id:'c',name:'客户',notes:'',phone:'1'}]},latest:{customers:[{id:'c',name:'客户',notes:'',phone:'2'}]}},String);
 assert.equal(edited.notes,'我的备注');
});

test('真正同字段冲突仍走交互确认，敏感操作仍拒绝自动重试',async t=>{
 const previous=globalThis.document;globalThis.document={querySelector(){throw Error('需要交互确认');}};
 t.after(()=>{if(previous===undefined)delete globalThis.document;else globalThis.document=previous;});
 await assert.rejects(resolveConflict({route:'customers/c',method:'PATCH',payload:{name:'客户',notes:'我的'},baseline:{customers:[{id:'c',name:'客户',notes:'旧'}]},latest:{customers:[{id:'c',name:'客户',notes:'别人'}]}},String),/需要交互确认/);
 await assert.rejects(resolveConflict({route:'bookings/b',method:'PATCH',payload:{quickReceipt:{mode:'paid'}},baseline:{},latest:{}},String),/需要重新核对/);
});

test('保留自己的备注，同时沿用他人更新的时间和地点', () => {
  const before = { start: '2026-12-29T09:00', location: '公园', notes: '原备注' };
  const latest = { ...before, start: '2026-12-29T10:00', location: '影棚' };
  const draft = { ...before, notes: '自带服装' };
  const result = mergeChanges(before, latest, draft, ['start', 'location', 'notes']);
  assert.deepEqual(result.payload, { ...latest, notes: '自带服装' });
  assert.equal(result.changes.some(c => c.overlap), false);
  assert.equal(draft.location, '公园');
});

test('同一字段被双方修改时必须选择，尚未选择不会覆盖团队内容', () => {
  const result = mergeChanges({ location: '公园' }, { location: '影棚' }, { location: '湖边' }, ['location']);
  assert.equal(result.changes[0].overlap, true);
  assert.equal(result.changes[0].mine, '湖边');
  assert.equal(result.changes[0].latest, '影棚');
});

test('双方最终填写相同内容不产生冲突', () => {
  assert.equal(mergeChanges({ notes: '' }, { notes: '集合' }, { notes: '集合' }, ['notes']).changes[0].overlap, false);
});

test('只修改排班的请求保持部分更新，避免改变权限判断', () => {
  const before = { name: '小林', availability: { mode: 'dates', overrides: [] } };
  const latest = { ...before, name: '林老师' };
  const payload = { availability: { mode: 'dates', overrides: [{ date: '2026-12-29', slots: [] }] } };
  assert.deepEqual(mergeChanges(before, latest, payload, ['name', 'availability']).payload, payload);
});

test('对象属性顺序不导致报价或地图位置被误判', () => {
  assert.equal(sameValue({ lng: 118, lat: 24 }, { lat: 24, lng: 118 }), true);
  assert.equal(sameValue(null, undefined), true);
});

test('地址和地图坐标作为整体选择，避免自动合并出错误导航', () => {
  const before = { location: '旧地址', locationPoint: { lng: 118, lat: 24 } };
  const latest = { ...before, location: '影棚' };
  const draft = { ...before, locationPoint: { lng: 119, lat: 25 } };
  const result = mergeChanges(before, latest, draft, ['location', 'locationPoint']);
  assert.equal(result.changes.length, 1);
  assert.equal(result.changes[0].overlap, true);
  assert.deepEqual(result.changes[0].keys, ['location', 'locationPoint']);
});

test('开始与结束时间一起选择，保留双方对整段时间的修改意图', () => {
  const result = mergeChanges({ start: '09:00', end: '10:00' }, { start: '09:30', end: '10:00' }, { start: '09:00', end: '11:00' }, ['start', 'end']);
  assert.equal(result.changes[0].overlap, true);
  assert.deepEqual(result.changes[0].latest, { start: '09:30', end: '10:00' });
});

test('冲突再次发生时以刚核对的版本继续比较', () => {
  const first = mergeChanges({ location: '公园', notes: '' }, { location: '影棚', notes: '' }, { location: '公园', notes: '带伞' }, ['location', 'notes']);
  const second = mergeChanges({ location: '影棚', notes: '' }, { location: '影棚', notes: '下雨改期' }, first.payload, ['location', 'notes']);
  assert.equal(second.payload.location, '影棚');
  assert.equal(second.changes[0].overlap, true);
});

test('记录删除或权限收回后不能继续覆盖', () => {
  assert.throws(() => planWrite({ route: 'bookings/b1', method: 'PATCH', payload: { title: '新' }, baseline: { bookings: [{ id: 'b1', title: '旧' }] }, latest: { bookings: [] } }), /已删除/);
});

test('接单、账号与磁盘删除不会被当作普通表单合并重试', () => {
  const state = { bookings: [{ id: 'b1', title: '拍摄' }] };
  for (const [route, method, payload] of [['bookings/b1', 'PATCH', { action: 'confirm' }], ['accounts/m1', 'POST', {}], ['gallery-files', 'POST', { action: 'delete' }], ['bookings/b1', 'DELETE', {}]]) {
    assert.equal(planWrite({ route, method, payload, baseline: state, latest: state }), null);
  }
});

test('其他数据变更不会丢弃新建表单', () => {
  const payload = { title: '新预约', start: '2026-12-29T09:00' };
  assert.deepEqual(planWrite({ route: 'bookings', method: 'POST', payload, baseline: {}, latest: {} }), { payload, changes: [] });
});

test('客片路径或精选范围变化后不能自动重试上传',()=>{
 const original={id:'m',kind:'folder',path:'/photos/a',files:['a.jpg']};
 const baseline={settings:{galleryRoot:'/photos'},media:[original]};
 const request={route:'gallery-files',method:'POST',payload:{action:'upload',media:'m',folder:''},baseline};
 for(const media of [[],[{...original,path:'/photos/b'}],[{...original,files:['b.jpg']}],[{...original,kind:'album'}]]){
  assert.throws(()=>planWrite({...request,latest:{...baseline,media}}),/目录或照片范围已变更/);
 }
 assert.deepEqual(planWrite({...request,latest:{...baseline,media:[{...original,title:'新名称'}]}}).payload,request.payload);
});

test('草稿检测覆盖多选、隐藏地图字段和动态排班，不依赖 name 属性', () => {
  const fields = [{ name: 'title', type: 'text', value: '' }, { type: 'time', dataset: { teamStart: '' }, value: '09:00' }, { name: 'assistantIds', type: 'checkbox', value: 'a1', checked: false }, { name: 'locationPoint', type: 'hidden', value: '' }];
  const form = { querySelectorAll: () => fields };
  const original = formSnapshot(form);
  fields[2].checked = true;
  assert.notEqual(formSnapshot(form), original);
  fields[2].checked = false;
  assert.equal(formSnapshot(form), original);
  fields[3].value = '{"lng":118}';
  assert.notEqual(formSnapshot(form), original);
  fields[3].value = '';
  fields.splice(1, 1);
  assert.notEqual(formSnapshot(form), original);
});


test('天气 Key 仍不自动重试，通知凭据缺少专用版本时必须重新核对', () => {
 const state = { settings: { notificationProvider: 'feishu' } };
 for (const payload of [{weatherKey: 'private'}, {clearWeatherKey: true}]) {
  assert.equal(planWrite({route:'settings', method:'PATCH', payload, baseline:state, latest:state}), null);
 }
 for (const payload of [{notificationWebhook:'private'},{notificationSecret:'private'},{clearNotification:true}]) {
  assert.throws(()=>planWrite({route:'settings',method:'PATCH',payload,baseline:state,latest:state}),error=>error.notificationConfigChanged===true&&!error.message.includes('private'));
 }
});

test('通知配置未变时保留Webhook和密钥草稿，无关预约更新无需重新填写',async()=>{
 const baseline={revision:1,settings:{notificationProvider:'feishu',notificationEnabled:false},notification:{configRevision:'opaque-version'}};
 const latest={...baseline,revision:2,bookings:[{id:'new-appointment'}]};
 const payload={notificationProvider:'feishu',notificationEnabled:true,notificationWebhook:'draft-url-only',notificationSecret:'draft-secret-only',clearNotification:false};
 const result=await resolveConflict({route:'settings',method:'PATCH',payload,baseline,latest},String);
 assert.deepEqual(result,payload);assert.notEqual(result,payload);
 for(const changed of [{...latest,notification:{configRevision:'changed'}},{...latest,settings:{...latest.settings,notificationProvider:'wecom'}},{...latest,settings:{...latest.settings,notificationEnabled:true}}]) {
  await assert.rejects(resolveConflict({route:'settings',method:'PATCH',payload,baseline,latest:changed},String),error=>error.notificationConfigChanged===true&&!/draft-url|draft-secret/.test(error.message));
 }
 assert.equal(planWrite({route:'settings',method:'PATCH',payload:{...payload,weatherKey:'other-private-setting'},baseline,latest}),null);
});
test('多人修改通知服务商会显示字段冲突', () => {
 const result = planWrite({ route:'settings', method:'PATCH', payload:{notificationProvider:'wecom'}, baseline:{settings:{notificationProvider:'feishu'}}, latest:{settings:{notificationProvider:'dingtalk'}} });
 assert.equal(result.changes.find(v => v.key === 'notificationProvider').overlap, true);
});
