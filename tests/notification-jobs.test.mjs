import test from 'node:test';
import assert from 'node:assert/strict';
import { notificationJobsHTML } from '../package/app/www/notification-jobs.js';

test('通知任务仅为失败项提供重试，错误和任务编号安全转义', () => {
  const esc = v => String(v ?? '').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('"','&quot;');
  const html = notificationJobsHTML([
    {id:'"<failed>',status:'failed',provider:'feishu',attempts:5,error:'<script>bad</script>',createdAt:1,nextAt:2},
    {id:'pending',status:'pending',provider:'feishu',attempts:1,createdAt:1,nextAt:2},
    {id:'sent',status:'sent',provider:'feishu',attempts:1,createdAt:1,nextAt:0}
  ],esc);
  assert.doesNotMatch(html, /<script>|"<failed>/);
  assert.match(html, /&lt;script>/);
  assert.equal((html.match(/data-notification-retry=/g)||[]).length,1);
  assert.match(html,/重复/);
});

test('通知记录显示积压告警、筛选和分页，仅待发和失败任务可批量选择', () => {
  const html=notificationJobsHTML([
    {id:'waiting',status:'pending',createdAt:1},
    {id:'sending',status:'sending',createdAt:1},
    {id:'sent',status:'sent',createdAt:1}
  ],v=>String(v??''),{offset:50,nextOffset:100,total:121,status:'pending',queued:5000,skipped:7,failed:2});
  assert.match(html,/通知队列已满/);
  assert.match(html,/累计未入队 7/);
  assert.match(html,/value="pending" selected/);
  assert.match(html,/data-notification-offset="0"/);
  assert.match(html,/data-notification-offset="100"/);
  assert.equal((html.match(/data-notification-select/g)||[]).length,1);
  assert.match(html,/data-notification-cancel/);
  assert.match(html,/正在发送的任务无法撤回/);
});
