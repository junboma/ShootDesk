import {feishuFieldHelp,feishuSyncPermissionsHTML} from './feishu-help.js';
import {feishuUsageHTML} from './feishu-usage.js';
export function staffIntegrationsHTML(view,state,esc,isAdmin){
 const own=state.user?.memberId;
 const unfinished=own?(state.bookings||[]).filter(b=>b.staffManaged&&b.status==='completed'&&[b.photographerId,b.makeupArtistId,...(b.assistantIds||[])].includes(own)&&!view.executions?.some(w=>w.bookingId===b.id&&w.memberId===own&&w.done)).sort((a,b)=>(b.end||'').localeCompare(a.end||'')).slice(0,30):[];
 const base=`<section class="staff-hub-panel"><h3>岗位执行与回填</h3><p class="hint">接单确认与岗位完成分别记录。飞书原生任务按人建立；回填一人的岗位不会把整场拍摄标为完成。</p><button type="button" class="button" data-staff="sync-check">核对飞书任务状态</button>${unfinished.length?`<h4>拍摄已结束，仍待本人回填</h4>${unfinished.map(b=>`<p>${esc(b.title)} · ${esc((b.end||'').replace('T',' '))} <button type="button" class="link-button" data-staff="work-complete" data-id="${esc(b.id)}">回填本人岗位</button></p>`).join('')}`:''}</section>`;
 if(!isAdmin)return base;
 const e=view.external||{},c=e.config||{},names=new Map(state.members.map(m=>[m.id,m.name]));
 const labels={task:'个人任务',calendar:'日程邀请',bitable:'多维记录','waiting-confirmation':'等待重新确档','poll-failed':'任务回读失败',pending:'待同步',sending:'同步中',synced:'已同步',failed:'失败',uncertain:'创建结果待核对',cancelled:'已停用／移除'};
 const paused=Number(e.pausedUntil)>Date.now()/1000;
 return `${base}<details class="staff-hub-fold" ${(view.bindingRequests||[]).length?'open':''}><summary>员工邀请与绑定申请 <span class="staff-count">${(view.bindingRequests||[]).length}</span></summary><section class="staff-fold-body"><p class="hint">不要求开通系统登录账号。把专属邀请消息私下交给本人；员工在同企业机器人发送后，由你再次核对飞书身份并批准。邀请码十分钟有效，不按昵称自动认领。</p><button type="button" class="button" data-staff="invite-code">邀请工作人员绑定飞书</button>${(view.bindingRequests||[]).map(r=>`<article class="banner info"><strong>${esc(r.name)}</strong><p>申请身份：<span class="preserve">${esc(r.openId)}</span></p><p class="hint">请与员工在飞书核对本人身份，再批准；仅有相同昵称不能证明是本人。</p><div class="card-actions"><button type="button" class="button" data-staff="approve-binding" data-id="${esc(r.id)}">核对并批准</button><button type="button" class="button" data-staff="reject-binding" data-id="${esc(r.id)}">驳回</button></div></article>`).join('')}</section></details><details class="staff-hub-fold"><summary>日历、任务与多维表格联动</summary><section class="staff-fold-body"><p>任务 ${c.tasks?'已启用':'未启用'} · 日程 ${c.calendar?'已启用':'未启用'} · 表格 ${c.bitable?'已启用':'未启用'}</p><p class="hint">${esc(e.month||'本月')} 本地计数 ${Number(e.used)||0} / ${c.monthlyBudget?Number(c.monthlyBudget):'未设置预算'}。${esc(e.usageScope||'本地计数不是企业官方用量或余额。')}</p>${c.monthlyBudget&&Number(e.used)>=c.monthlyBudget*.9?'<p class="banner info">本地预算已使用至少90%，请核对官方企业余量；到达本地上限会暂停正式REST投递。</p>':''}${paused?'<p class="banner error">飞书已返回企业月度额度耗尽，暂停至下月；若已升级权益，可核对后台后恢复。</p>':''}<div class="card-actions"><button type="button" class="button" data-staff="sync-config">配置可选联动与预算</button>${paused?'<button type="button" class="button" data-staff="sync-resume-quota">核对官方额度后恢复</button>':''}</div><p class="hint">新增联动默认关闭。日历发送邀请，不代替员工接受或统一设置提醒。多维表格仅作管理看板，不向员工公开客户及财务；高级行列权限以当前企业权益为准；本看板仍须限制整张表的访问范围。</p><h4>最近联动记录</h4>${(e.jobs||[]).slice(0,30).map(j=>`<p>${esc(labels[j.kind]||j.kind)} · ${esc(names.get(j.memberId)||'管理汇总')} · ${esc(labels[j.status]||j.status)}${j.error?' · '+esc(j.error):''}${(['failed','uncertain','poll-failed'].includes(j.status)||(j.needsResourceCheck&&j.status!=='sending'))?` <button type="button" class="link-button" data-staff="sync-retry" data-id="${esc(j.id)}">核对处理</button>${(j.status==='uncertain'||j.needsResourceCheck)?`<button type="button" class="link-button" data-staff="sync-confirm-absent" data-id="${esc(j.id)}">核实未创建</button>`:''}`:''}</p>`).join('')||'<p class="staff-empty">暂无联动记录</p>'}</section></details>`;
}

export function staffSyncConfigHTML(c,{field,input,esc}){
 const guide=key=>`<details class="sync-field-guide"><summary>在哪里填写 / 查看文档</summary>${feishuFieldHelp(key)}</details>`;
 const toggle=(name,title,description)=>`<label class="sync-option"><span><strong>${title}</strong><small>${description}</small></span><input type="checkbox" name="${name}" ${c[name]?'checked':''}></label>`;
 return `<div class="staff-sync-form"><div class="sync-intro"><strong>按需开启，让飞书配合你的工作</strong><p>只用机器人卡片时，无需开启下方三项。保存配置后，仍需确保飞书端权限和资源授权已就绪。</p></div>
 <section class="sync-config-card"><div class="sync-card-heading"><span class="sync-card-number">01</span><div><h3>调用保护</h3><p>设置本系统的请求预算，避免意外消耗。</p></div></div>
 ${field('每月请求保护上限 · 次',input('monthlyBudget',c.monthlyBudget??1000000,'number','required min="0" max="100000000" step="1"'),true,'默认 1,000,000 次/月，按当前企业后台额度设置，可修改。所有自建应用共用企业额度；本系统计数不等于官方余额。0 表示卡片不设本地上限。'+guide('monthlyBudget'))}
 </section>
 <section class="sync-config-card"><div class="sync-card-heading"><span class="sync-card-number">02</span><div><h3>个人任务</h3><p>确档后为每位已绑定工作人员创建独立待办。</p></div></div>
 ${toggle('tasks','同步个人待办','员工可在飞书完成任务，系统按规则回读状态。')}
 <div class="sync-card-fields">${field('完成状态检查间隔 · 分钟',input('pollMinutes',c.pollMinutes||60,'number','required min="60" max="1440" step="1"'),true,'默认每 60 分钟检查一次，不是每分钟调用 60 次。'+guide('pollMinutes'))}</div>
 <details class="sync-field-guide"><summary>任务完成与回填规则</summary><p>完成一人的待办不代表整场拍摄完成。未完成任务在开拍至结束后一天内按间隔检查；已完成任务两天内最多每天复核一次。员工可发送“同步任务”核对本人前后七天关联任务。</p></details></section>
 <section class="sync-config-card"><div class="sync-card-heading"><span class="sync-card-number">03</span><div><h3>日历同步</h3><p>创建拍摄日程，并邀请对应工作人员。</p></div></div>
 ${toggle('calendar','同步日程邀请','提醒和邀请接受状态由员工的飞书客户端决定。')}
 <div class="sync-card-fields">${field('应用可写日历 · calendar_id',input('calendarId',c.calendarId||'','text','maxlength="256"'),true,guide('calendarId'))}</div></section>
 <section class="sync-config-card"><div class="sync-card-heading"><span class="sync-card-number">04</span><div><h3>多维表格</h3><p>把安排同步到管理看板，便于集中查看。</p></div></div>
 ${toggle('bitable','同步管理看板','直接通过 API 更新记录，不使用表格自动化流程额度；目标表格仅供管理人员访问。')}
 <div class="sync-card-fields form-grid">${field('多维表格 · app_token',input('baseToken',c.baseToken||'','text','maxlength="128"'),false,guide('baseToken'))}${field('数据表 · table_id',input('tableId',c.tableId||'','text','maxlength="128"'),false,guide('tableId'))}</div></section>
 <div class="sync-reference">${feishuUsageHTML()}${feishuSyncPermissionsHTML()}</div>
 <section class="sync-save-confirm">${field('输入“确认”保存',input('confirm','','text','required pattern="确认"'),true)}</section></div>`;
}
