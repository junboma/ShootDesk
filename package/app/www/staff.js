import {staffIntegrationsHTML,staffSyncConfigHTML} from './staff-integrations.js';
import {createAuthorizationState} from './fnos-authorization.js';
import {dialogSession} from './dialog-session.js';
import {workRoles,canRunBusiness} from './people.js';
export function createStaff({api,getState,openEditor,field,input,select,textarea,esc,reload,toast,manager,admin,editor}) {
 let view=null,waiting=false,jobOffset=0,jobStatus='',centerLoad=0,hubTab='work';
 const captureEditor=()=>{const active=dialogSession(),owner=editor?.token();return ()=>active()&&(!editor||editor.token()===owner&&(!owner||editor.isCurrent(owner)));};
 const person=id=>getState().members.find(m=>m.id===id);
 const name=id=>person(id)?.name||'人员已失效';
 const label=status=>({pending:'待处理',sending:'发送中',draft:'草稿',approved:'已通过',rejected:'已驳回',withdrawn:'已撤回',confirmed:'已确认',cancelled:'已取消',completed:'已拍摄',sent:'已发送',failed:'失败',connected:'已连接',disabled:'未启用',connecting:'连接中',reconnecting:'重连中'}[status]||status||'等待启动');
 const deliveryTime=value=>value?new Intl.DateTimeFormat('zh-CN',{timeZone:'Asia/Shanghai',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false}).format(new Date(value*1000)):'时间未记录';
 const tabs=()=>[['work','工作任务'],...(admin()?[['people','人员绑定']]:[]),...(manager()?[['records','通知与记录']]:[])];
 function selectTab(value){
  hubTab=tabs().some(([key])=>key===value)?value:'work';
  document.querySelectorAll?.('#dialog-body [data-staff-panel]').forEach(panel=>{panel.hidden=panel.dataset.staffPanel!==hubTab;});
  document.querySelectorAll?.('#dialog-body [data-staff-tab]').forEach(button=>{const selected=button.dataset.staffTab===hubTab;button.setAttribute('aria-pressed',String(selected));});
 }
 const members=()=>getState().members.filter(m=>m.active&&!m.mergedInto);
 const roles=workRoles;
 const managers=()=>members().filter(m=>['admin','coordinator'].includes(m.role)||m.id===getState().user.memberId&&canRunBusiness(m));
 const owns=b=>manager()||canRunBusiness(getState().user)&&b?.photographerId===getState().user.memberId;
 const summary=b=>`${esc(b.title)} · ${esc((b.start||'').replace('T',' '))}—${esc((b.end||'').replace('T',' '))}`;
 const options=rows=>[['','请选择'],...rows.map(m=>[m.id,m.name])];
 const call=async payload=>{const r=await api('staff','POST',payload);return r.staff||{};};
 async function center(offset=0,section=''){
  const active=captureEditor(),request=++centerLoad;
  await reload(true);
  if(!active()||request!==centerLoad)return;
  const result=await api('staff?offset='+offset+'&jobOffset='+jobOffset+'&jobStatus='+encodeURIComponent(jobStatus));
  if(!active()||request!==centerLoad)return;
  view=result;
  const bookings=getState().bookings.filter(b=>b.editable||b.assigned);
  openEditor('工作人员协作中心',`<div class="staff-hub"><section class="staff-hub-status"><div class="staff-section-heading"><div><span class="staff-overline">协作概览</span><h3>飞书协作状态</h3></div><span class="staff-state ${view.enabled?'is-on':''}">${view.enabled?esc(label(view.runtime?.status)):'未启用'}</span></div><div class="staff-status-summary"><span>协作服务<strong>${view.enabled?'已开启':'未开启'}</strong></span><span>我的飞书<strong>${view.bound?'已绑定':'未绑定'}</strong></span><span>预约申请<strong>${view.total||0} 项</strong></span></div>${view.runtime?.message?`<p class="hint">${esc(view.runtime.message)}</p>`:''}<div class="card-actions">${!view.bound?'<button type="button" class="button" data-staff="binding-code">生成本人绑定码</button>':'<button type="button" class="button" data-staff="unbind">解除本人绑定</button>'}<button type="button" class="button" data-staff="refresh">刷新</button></div>${manager()&&view.unbound?.length?`<p class="banner info">尚未绑定：${view.unbound.map(m=>esc(m.name)).join('、')}。这些人员不会收到个人任务卡，请线下联系或先完成本人绑定。</p>`:''}</section><nav class="staff-hub-tabs" aria-label="协作中心栏目">${tabs().map(([key,title])=>`<button type="button" class="button" data-staff="tab" data-staff-tab="${key}" aria-pressed="false">${title}</button>`).join('')}</nav><section class="staff-hub-work" data-staff-panel="work"><div class="staff-section-heading"><div><span class="staff-overline">日常工作</span><h3>申请与任务</h3></div><div class="card-actions">${canRunBusiness(getState().user)?'<button type="button" class="button primary" data-staff="new">新建预约申请</button>':''}<button type="button" class="button" data-staff="query">查询档期</button></div></div><div class="staff-hub-columns"><section class="staff-hub-panel"><h4>预约申请 <span class="staff-count">${view.total||0}</span></h4>${view.requests.map(r=>`<article class="banner info"><strong>${summary(r.booking)}</strong><p>${esc(label(r.status))} · 申请人 ${esc(name(r.ownerId))} · 审批人 ${esc(name(r.approverId))}</p>${r.reason?`<p>原因：${esc(r.reason)}</p>`:''}<div class="card-actions">${r.status==='draft'&&r.ownerId===getState().user.memberId?`<button class="button" type="button" data-staff="request-submit" data-id="${esc(r.id)}">确认摘要并提交</button>`:''}${r.status==='pending'&&r.approverId===getState().user.memberId&&owns(r.booking)?`<button class="button" type="button" data-staff="request-approve" data-id="${esc(r.id)}">确认预约</button><button class="button" type="button" data-staff="request-deny" data-id="${esc(r.id)}">驳回</button>`:''}${r.status==='pending'&&r.ownerId===getState().user.memberId?`<button class="button" type="button" data-staff="request-withdraw" data-id="${esc(r.id)}">撤回</button>`:''}${['rejected','withdrawn'].includes(r.status)&&r.ownerId===getState().user.memberId?`<button class="button" type="button" data-staff="request-edit" data-id="${esc(r.id)}">调整后重新申请</button>`:''}${r.status==='pending'&&admin()?`<button class="button" type="button" data-staff="transfer" data-id="${esc(r.id)}">转交审批</button>`:''}</div></article>`).join('')||'<p class="staff-empty">暂无预约申请</p>'}<div class="card-actions">${offset>0?`<button type="button" class="button" data-staff="page" data-offset="${Math.max(offset-30,0)}">上一页</button>`:''}${offset+30<view.total?`<button type="button" class="button" data-staff="page" data-offset="${offset+30}">下一页</button>`:''}</div></section><section class="staff-hub-panel"><h4>人员任务与预约</h4>${bookings.filter(b=>b.kind==='shoot'&&b.status!=='completed'&&b.status!=='cancelled').map(b=>`<article class="banner info"><strong>${summary(b)}</strong><p>${b.staffManaged?'已启用协作':'旧预约，未启用自动改派规则'} · ${esc(label(b.status))}</p>${b.staffManaged&&!person(b.responsibleId)?.active?'<p>负责人已失效，请管理人员接管。</p>':''}<p>${[b.photographerId,b.makeupArtistId,...(b.assistantIds||[])].filter((v,i,ids)=>v&&ids.indexOf(v)===i).map(id=>`${esc(name(id))}：${b.confirmations?.[id]?'已接单':'待确认'}${b.specifiedMemberIds?.includes(id)?'（客户指定）':''}${view.executions?.find(w=>w.bookingId===b.id&&w.memberId===id)?.done?' · 岗位已完成':''}`).join('；')}</p><div class="card-actions">${b.staffManaged&&b.awaitingIds?.includes(getState().user.memberId)?`<button type="button" class="button" data-staff="accept" data-id="${esc(b.id)}">确认接单</button><button type="button" class="button" data-staff="reject" data-id="${esc(b.id)}">无法接单</button>`:''}${b.staffManaged&&b.awaitingIds&&!b.awaitingIds.length&&[b.photographerId,b.makeupArtistId,...(b.assistantIds||[])].includes(getState().user.memberId)?`<button type="button" class="button" data-staff="work-complete" data-id="${esc(b.id)}">回填岗位完成</button>`:''}${owns(b)?`${!b.staffManaged?`<button class="button" type="button" data-staff="activate" data-id="${esc(b.id)}">核对并启用人员确认</button>`:`<button class="button" type="button" data-staff="resend" data-id="${esc(b.id)}">重发当前通知</button><button class="button" type="button" data-staff="restart-confirmation" data-id="${esc(b.id)}">重新发起确认</button><button class="button" type="button" data-staff="responsible" data-id="${esc(b.id)}">负责人</button><button class="button" type="button" data-staff="specified" data-id="${esc(b.id)}">客户指定人员</button>`}<button class="button" type="button" data-staff="reschedule" data-id="${esc(b.id)}">改期</button><button class="button" type="button" data-staff="cancel" data-id="${esc(b.id)}">取消预约</button>`:''}</div></article>`).join('')||'<p class="staff-empty">暂无进行中的拍摄任务</p>'}</section></div></section>${admin()?`<section class="staff-hub-panel" data-staff-section="bindings" data-staff-panel="people"><div class="staff-section-heading"><div><span class="staff-overline">人员与身份</span><h3>绑定管理</h3></div><button type="button" class="button small" data-staff="invite-code">邀请工作人员</button></div>${!(view.bindings||[]).length?'<p class="staff-empty">暂无已绑定人员，请邀请工作人员关联飞书。</p>':''}${(view.bindings||[]).map(m=>`<p>${esc(m.name)}（${m.mode==='member'?'飞书独立':'关联系统账号'}） <button type="button" class="link-button" data-staff="admin-unbind" data-id="${esc(m.id)}">解除绑定</button></p>`).join('')}</section><details class="staff-hub-fold" data-staff-panel="records" open><summary>卡片投递记录 <span class="staff-count">${view.jobTotal||0}</span></summary><div class="staff-fold-body"><p class="hint">记录机器人卡片的投递情况。“已发送”表示飞书接口已接受，不代表员工已读、接单或完成；同一通知更新时显示最新状态，接单和岗位结果在“工作任务”查看。时间均为北京时间。</p>${view.skipped?`<p class="banner info">${view.skipped} 条通知未能入队，请人工联系或重发当前预约。</p>`:''}<div class="card-actions">${[['','全部'],['pending','待发送'],['sending','发送中'],['sent','已发送'],['failed','失败'],['cancelled','已取消']].map(([status,title])=>`<button type="button" class="button small" aria-pressed="${jobStatus===status}" data-staff="job-filter" data-status="${status}">${title}</button>`).join('')}</div>${(view.jobs||[]).map(j=>`<article class="staff-delivery-row"><div class="staff-section-heading"><strong>${esc(j.title||'协作通知')}</strong><span class="pill">${esc(j.status==='pending'?'待发送':label(j.status))}</span></div><p class="hint">收件人 ${esc(name(j.memberId))} · 更新于 ${esc(deliveryTime(j.updatedAt))} · 已尝试 ${Number(j.attempts)||0} 次</p>${j.error?`<p class="staff-delivery-error">${esc(j.error)}</p>`:''}${j.status==='failed'?`<button type="button" class="button small" data-staff="retry-job" data-id="${esc(j.id)}">重试发送</button>`:''}</article>`).join('')||'<p class="staff-empty">当前筛选下暂无投递记录</p>'}<div class="card-actions">${view.jobOffset>0?`<button type="button" class="button" data-staff="job-page" data-offset="${Math.max(0,view.jobOffset-50)}">上一页通知</button>`:''}${view.jobOffset+50<view.jobTotal?`<button type="button" class="button" data-staff="job-page" data-offset="${view.jobOffset+50}">下一页通知</button>`:''}</div></div></details>`:''}${staffIntegrationsHTML(view,getState(),esc,admin())}${manager()&&(view.audit||[]).length?`<details class="staff-hub-fold" data-staff-panel="records"><summary>最近协作记录</summary><div class="staff-fold-body">${view.audit.map(r=>`<p>${esc(r.createdAt)} · ${esc(r.actorName)} · ${esc(r.action)} · ${esc(r.reason||'')}</p>`).join('')}</div></details>`:''}</div>`,null,'',true);
  selectTab(section==='bindings'?'people':hubTab);
 }
 function draftForm(previous){
  const b=previous?.booking||{};const requestId=createAuthorizationState();
  const canPhoto=members().filter(m=>canRunBusiness(m)&&(manager()||m.id===getState().user.memberId));
  const staffPick=(role,label)=>field(label,select(role==='makeup'?'makeupArtistId':'photographerId',b[role==='makeup'?'makeupArtistId':'photographerId']||'',options(role==='photographer'?canPhoto:members().filter(m=>roles(m).includes(role)))));
  openEditor('新建预约申请 · 先预览再提交',`<p class="hint">草稿和待审批申请不占档，通过审批时再次检查冲突。所有时间为北京时间。</p><div class="form-grid">${field('工作主题',input('title',b.title||'','text','required maxlength="100"'),true)}${field('开始时间',input('start',b.start||'','datetime-local','required'))}${field('结束时间',input('end',b.end||'','datetime-local','required'))}${staffPick('photographer','业务主导人')}${staffPick('makeup','化妆师（可选）')}${field('关联已有客户',select('customerId',b.customerId||'',[['','暂不关联'],...getState().customers.map(c=>[c.id,c.name])]))}${field('负责人',select('responsibleId',b.responsibleId||getState().user.memberId,options(managers())))}${field('审批人',select('approverId',previous?.approverId||getState().user.memberId,options(managers())))}${field('工作地点',input('location',b.location||'','text','maxlength="200"'),true)}${field('协作工作要求',textarea('crewNotes',b.crewNotes||'',500),true)}<div class="field full"><span>协作人员</span>${members().map(m=>`<label class="staff-choice"><input type="checkbox" name="assistantIds" value="${esc(m.id)}" ${(b.assistantIds||[]).includes(m.id)?'checked':''}>${esc(m.name)}</label>`).join('')}</div><div class="field full"><span>客户指定人员（仅勾选本次已安排人员）</span>${members().map(m=>`<label class="staff-choice"><input type="checkbox" name="specifiedMemberIds" value="${esc(m.id)}" ${(b.specifiedMemberIds||[]).includes(m.id)?'checked':''}>${esc(m.name)}</label>`).join('')}</div></div>`,async data=>{
   const booking={...Object.fromEntries(data),assistantIds:data.getAll('assistantIds'),specifiedMemberIds:data.getAll('specifiedMemberIds')};
   await call({action:'request-draft',requestId,previousRequestId:previous?.id||'',booking,approverId:data.get('approverId')});return ()=>center();
  });
 }
 function configureSync(c={},after){
   openEditor('飞书同步设置与调用保护',staffSyncConfigHTML(c,{field,input,esc}),async data=>{await call({action:'sync-config',confirm:'确认',config:{tasks:data.has('tasks'),calendar:data.has('calendar'),bitable:data.has('bitable'),calendarId:data.get('calendarId')||'',baseToken:data.get('baseToken')||'',tableId:data.get('tableId')||'',monthlyBudget:Number(data.get('monthlyBudget')),pollMinutes:Number(data.get('pollMinutes'))}});return after;},'',false,{stayOpen:true});
 }
 function confirmation(title,description,payload,reason=false){
  openEditor(title,`<div class="banner info">${description}</div>${reason?field('原因',textarea('reason','',500),true):''}`,async data=>{await call({...payload,reason:data.get('reason')||'',confirm:'确认'});return ()=>center();});
 }
 async function handle(button){
  const active=captureEditor();
  const action=button.dataset.staff,id=button.dataset.id;
  const request=view?.requests.find(r=>r.id===id),b=getState().bookings.find(r=>r.id===id);
  if(action==='tab'){selectTab(button.dataset.staffTab);return;}
  if(action==='job-filter'){jobStatus=button.dataset.status||'';jobOffset=0;await center(view.offset);return;}
  if(action==='job-page'){jobOffset=Number(button.dataset.offset)||0;await center(view.offset);return;}
  if(action==='refresh'||action==='page'){await center(Number(button.dataset.offset||0));return;}
  if(action==='new'){draftForm();return;}
  if(action==='sync-config'){configureSync(view.external?.config||{});return;}
  if(action==='sync-check'){await call({action});toast('已安排核对当前可回读的关联任务，结果以刷新后的状态为准');return;}
  if(action==='sync-resume-quota'){confirmation('核对官方额度后恢复','只有飞书后台确认额度已恢复或已升级套餐后才继续；本地计数不能代表官方余额。',{action});return;}
  if(action==='sync-confirm-absent'){
   openEditor('人工核实飞书未创建',`<p class="banner error">先在飞书核对：该预约人员确实没有对应资源。若已存在，请返回并关联资源ID；不要再次创建。</p>`,async data=>{await call({action,id,confirm:'已核对未创建'});return ()=>center();});return;
  }
  if(action==='sync-retry'){
   const job=view.external.jobs.find(j=>j.id===id);if(!job)throw Error('联动记录已变化');
   openEditor('核对联动资源',`<p>${esc(job.error||'请核对资源和应用权限后重试')}</p>${(job.status==='uncertain'||job.needsResourceCheck)?field('已在飞书核对的资源 ID',input('remoteId',job.remoteId||'','text','required maxlength="256"'),true,'创建结果未知时禁止盲目再次创建。只关联本应用创建、且与当前预约人员对应的资源。'):''}`,async data=>{await call({action,id,remoteId:data.get('remoteId')||''});return ()=>center();});return;
  }
  if(action==='invite-code'){
   openEditor('邀请员工只用飞书',field('人员档案',select('memberId','',options(members().filter(m=>!(view.bindings||[]).some(b=>b.id===m.id)))),true),async data=>{const r=await call({action,memberId:data.get('memberId')});return ()=>openEditor('把专属邀请私下交给本人',`<p>员工无需登录系统，在十分钟内向同企业应用机器人发送以下完整消息。发送后回到协作中心核对身份并批准。</p>${field('发送给机器人',input('command','绑定 '+r.code,'text','readonly'),true)}`,null,'',true);});return;
  }
  if(action==='approve-binding'||action==='reject-binding'){
   const r=view.bindingRequests.find(r=>r.id===id);if(!r)throw Error('绑定申请已变化');confirmation(action==='approve-binding'?'核对并批准飞书身份':'驳回绑定申请',`<p>人员：${esc(r.name)}</p><p>飞书身份：${esc(r.openId)}</p><p>请与员工核对该身份；批准后按此人员的当前岗位和管理权限操作，无需系统登录。</p>`,{action,id});return;
  }

  if(action==='binding-code'){
   const result=await call({action});if(!active())return;await reload(true);if(!active())return;
   openEditor('绑定本人飞书',`<p>十分钟内向企业应用机器人发送下列完整消息。绑定码仅用于本人验证，请勿转发。</p>${field('发送给机器人',input('command','绑定 '+result.code,'text','readonly'),true)}<p class="hint">机器人需在你的应用可用范围内，且已订阅单聊消息事件。绑定成功后在协作中心刷新确认。</p>`,null,'',true);return;
  }
  if(action==='admin-unbind'){confirmation('解除人员绑定','该人员旧卡片失效，需本人重新验证。',{action:'unbind',memberId:id});return;}
  if(action==='unbind'){confirmation('解除本人绑定','旧卡片立即失效，后续如需使用应重新验证绑定。',{action});return;}
  if(action==='request-edit'){draftForm(request);return;}
  if(action==='transfer'){
   openEditor('转交申请审批',field('新审批人',select('approverId','',options(managers())),true),async data=>{await call({action:'request-transfer',id,version:request.version,approverId:data.get('approverId')});return ()=>center();});return;
  }
  if(action.startsWith('request-')){confirmation('核对申请操作',summary(request.booking)+`<p>操作：${esc(action==='request-approve'?'确认预约':action==='request-deny'?'驳回':action==='request-withdraw'?'撤回':'提交审批')}</p>`,{action,id,version:request.version},action==='request-deny');return;}
  if(action==='query'){
   openEditor('查询连续可约时段',`<div class="form-grid">${field('开始日期',input('date',new Date(Date.now()+8*3600000).toISOString().slice(0,10),'date','required'))}${field('天数',input('days',1,'number','required min="1" max="31"'))}${field('所需分钟',input('duration',60,'number','required min="5" max="1440"'))}${field('查询人员',select('memberId',getState().user.memberId,options(manager()?members():members().filter(m=>m.id===getState().user.memberId))))}</div>`,async data=>{const result=await api('staff?kind=availability&'+new URLSearchParams(Object.fromEntries(data)));return ()=>openEditor('查询结果',`<p class="hint">最终以提交时检查为准。</p>${result.rows.map(r=>`<p>${esc(r.date||r.title)} · ${esc(r.start)}—${esc(r.end)}</p>`).join('')||'<p>没有符合条件的安排或可约时段。</p>'}`,null,'',true);});return;
  }
  if(action==='retry-job'){await call({action,id});if(active())await center();return;}
  if(!b)throw Error('预约已变化，请刷新协作中心');
  if(action==='work-complete'){openEditor('回填本人岗位',summary(b)+field('完成说明／异常备注',textarea('notes','',1000),true),async data=>{await call({action,id,round:b.staffRound,notes:data.get('notes')||''});return ()=>center();});return;}

  if(action==='activate'){openEditor('为历史预约启用协作',`<p>${summary(b)}</p><p class="banner info">此操作重新发起人员确认。普通拒单会自动寻找替补，无人可替补则取消；客户指定人员拒单直接取消。不自动退款。</p>${field('负责人',select('responsibleId',getState().user.memberId,options(managers())),true)}`,async data=>{await call({action,id,version:b.updatedAt,responsibleId:data.get('responsibleId')});return ()=>center();});return;}
  if(action==='responsible'){openEditor('更换协作负责人',field('负责人',select('responsibleId',b.responsibleId||'',options(managers())),true),async data=>{await call({action,id,version:b.updatedAt,responsibleId:data.get('responsibleId')});return ()=>center();});return;}
  if(action==='specified'){
   const ids=[b.photographerId,b.makeupArtistId,...(b.assistantIds||[])].filter((v,i,a)=>v&&a.indexOf(v)===i);
   openEditor('客户指定人员',`<p>${summary(b)}</p><p>客户指定人员拒单将直接取消整单，不自动退款。</p>${ids.map(id=>`<label class="staff-choice"><input type="checkbox" name="memberIds" value="${esc(id)}" ${b.specifiedMemberIds?.includes(id)?'checked':''}>${esc(name(id))}</label>`).join('')}`,async data=>{await call({action,id,version:b.updatedAt,memberIds:data.getAll('memberIds')});return ()=>center();});return;
  }
  if(action==='restart-confirmation'){confirmation('重新发起人员确认',summary(b)+'<p>将清除当前人员的接单结果，生成新一轮任务；所有人员均需重新确认。普通拒单仍按规则自动改派或取消，不自动退款。</p>',{action,id,version:b.updatedAt});return;}
  if(action==='reschedule'){
   openEditor('改期 · 填写新安排',`<p>原安排：${summary(b)}</p><div class="form-grid">${field('新开始时间',input('start',b.start,'datetime-local','required'))}${field('新结束时间',input('end',b.end,'datetime-local','required'))}${field('新地点',input('location',b.location||'','text','maxlength="200"'),true)}</div>`,async data=>{const payload={action,id,version:b.updatedAt,...Object.fromEntries(data)};return ()=>confirmation('确认改期',`<p>原安排：${summary(b)}</p><p>新安排：${esc(payload.start)}—${esc(payload.end)} · ${esc(payload.location)}</p><p>保存时重新检查冲突，成功后相关人员重新确认。</p>`,payload);});return;
  }
  confirmation(action==='reject'?'确认无法接单':action==='cancel'?'确认取消预约':action==='accept'?'确认接单':'重发当前通知',summary(b)+(action==='reject'?'<p>将自动改派或取消；客户指定人员拒单会直接取消。均不自动退款。</p>':action==='cancel'?staffCancellationSummary(getState(),b,esc):''),{action,id,version:action==='accept'||action==='reject'?b.staffVersion:b.updatedAt},['reject','cancel'].includes(action));
 }
 document.addEventListener('click',async event=>{const button=event.target.closest('[data-staff],[data-staff-center]');if(!button||waiting)return;waiting=true;button.disabled=true;try{if(button.hasAttribute('data-staff-center'))await center();else await handle(button);}catch(e){toast(e.message);}finally{waiting=false;button.disabled=false;}});
 return {center,configureSync};
}

export function staffCancellationSummary(state,booking,esc){
 const names=new Map(state.members.map(m=>[m.id,m.name]));
 const ids=[booking.photographerId,booking.makeupArtistId,...(booking.assistantIds||[])].filter((id,i,all)=>id&&all.indexOf(id)===i);
 const records=(state.payments||[]).filter(p=>p.bookingId===booking.id);
 const total=type=>records.filter(p=>p.type===type).reduce((sum,p)=>sum+p.amountCents,0);
 const received=total('receipt'),refunded=total('refund');
 return `<p>参与人员：${ids.map(id=>esc(names.get(id)||'人员已移除')).join('、')}</p><p>已登记收款：¥${(received/100).toFixed(2)} · 已退款：¥${(refunded/100).toFixed(2)} · 净收款：¥${((received-refunded)/100).toFixed(2)}</p><p>取消释放占用，收退款记录保留，不自动退款。</p>`;
}
