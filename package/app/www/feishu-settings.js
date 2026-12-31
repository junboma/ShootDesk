import {feishuSetupGuideHTML} from './feishu-help.js';
import {feishuUsageHTML} from './feishu-usage.js';
import {feishuAppConfigHTML} from './feishu-app.js';
const features={
 service:{title:'基础协作总开关',description:'任务卡片、接单拒单、查询安排、预约申请审批与岗位回填。关闭后自动联动暂停，分项配置保留。'},
 tasks:{title:'个人任务',description:'确档后按工作人员创建飞书任务，按设定规则核对完成状态。'},
 calendar:{title:'日历邀请',description:'确档后创建日程并邀请对应人员，改期时更新对应日程。'},
 bitable:{title:'多维表格',description:'将预约和执行摘要同步到指定管理表；不需要时可以单独关闭。'}
};
export function feishuSettingsHTML(state,view,esc){
 if(state.user?.role!=='admin')return `<article class="card feishu-controls-card" id="feishu-controls-card"><h3>我的飞书协作</h3><p>查看本人绑定、任务与预约申请。功能开关和应用配置由管理员管理。</p><button type="button" class="button" data-staff-center>打开我的协作中心</button></article>`;
 const ready=!!view&&!view.error,c=view?.config||{},master=!!view?.enabled;
 const rows=Object.entries(features).map(([key,feature])=>{const enabled=key==='service'?master:!!c[key];const stateText=!ready?'状态未读取':enabled?(key!=='service'&&!master?'已开启 · 总开关暂停':'已开启'):'已关闭';return `<div class="feishu-feature-row"><div><strong>${feature.title}</strong><p>${feature.description}</p><small>${stateText}</small></div><button type="button" class="feishu-feature-switch" role="switch" aria-label="${feature.title}" aria-checked="${enabled}" data-feishu-feature="${key}" ${!ready?'disabled':''}><span aria-hidden="true"></span><b>${enabled?'开':'关'}</b></button></div>`;}).join('');
 const runtime={connected:'已连接',connecting:'连接中',reconnecting:'重连中',disabled:'已停止',failed:'连接异常'};
 return `<article class="card feishu-controls-card" id="feishu-controls-card"><div class="feishu-controls-heading"><div><small>FEISHU WORKSPACE</small><h3>飞书功能与管理</h3></div><span class="pill">${ready?(master?'总开关已开启':'总开关已关闭'):'读取状态中'}</span></div><p>按需开启，每项独立保存。关闭多维表格不影响任务和日历，也不批量删除飞书端已有记录。</p>${view?.error?'<p class="banner error">无法读取当前飞书状态，请重新读取后操作。</p>':''}${ready&&!view.appReady?'<p class="banner info">请先配置企业应用ID、密钥和企业标识，并在飞书后台发布应用，再开启基础协作。</p>':''}<div class="feishu-feature-list">${rows}</div><div class="feishu-settings-summary">${ready?`<span>连接：${esc(runtime[view.runtime?.status]||'等待启动')}</span><span>已保存绑定 ${Number(view.bindings)||0} 人${view.pendingBindings?' · 待核准 '+Number(view.pendingBindings)+' 人':''}</span><span>本系统本月飞书请求 ${Number(view.used)||0} 次 · 保护上限 ${c.monthlyBudget?Number(c.monthlyBudget)+' 次':'未设置'}</span>`:'<span>正在读取实际配置，未读取前不能切换功能。</span>'}</div>${ready&&Number(view.pausedUntil)>Date.now()/1000?'<p class="banner info">飞书月度额度保护已暂停投递，请到协作中心核对处理。</p>':''}<div class="card-actions"><button type="button" class="button primary" data-feishu-app-settings>配置飞书应用</button><button type="button" class="button" data-feishu-controls="bindings">人员绑定与邀请</button><button type="button" class="button" data-feishu-controls="config" ${!ready?'disabled':''}>同步设置与调用保护</button><button type="button" class="button" data-feishu-controls="center">协作任务与记录</button><button type="button" class="button" data-feishu-controls="refresh">重新读取状态</button></div>${feishuUsageHTML()}${feishuSetupGuideHTML(state.feishuApp?.appId||'')}<p class="hint">启用可选同步需要应用权限、资源配置及正数本地预算。已有请求可能继续完成；关闭不会清理远端历史。群Webhook通知在下方“工作群通知（可选）”单独设置。</p></article>`;
}

export function createFeishuSettings({api,getState,active,openEditor,field,input,esc,reload,toast,openCenter,configureSync}){
 let status=null,key='',flight='',generation=0;
 const stateKey=()=>getState()?`${getState().user?.memberId}:${getState().revision}`:'';
 function html(){return feishuSettingsHTML(getState(),key===stateKey()?status:null,esc);}
 function paint(){const card=document.querySelector('#feishu-controls-card');if(card&&active())card.outerHTML=html();}
 async function refresh(force=false){
  if(!active()||getState()?.user?.role!=='admin')return;
  const requested=stateKey();if(!force&&(flight===requested||key===requested))return;
  const token=++generation;flight=requested;
  try{const view=await api('staff?kind=settings');if(token!==generation||!active()||requested!==stateKey())return;const changed=key!==requested||JSON.stringify(status)!==JSON.stringify(view);status=view;key=requested;if(changed)paint();}
  catch{if(token===generation&&active()){status={error:true};key=requested;paint();}}
  finally{if(token===generation)flight='';}
 }
 async function afterSave(revision=0){await reload(true);if(Number(getState()?.revision)<Number(revision))await reload(true);await refresh(true);}
 function confirm(title,message,action){
  openEditor(title,`<p class="banner info">${message}</p>${field('输入“确认”保存',input('confirm','','text','required pattern="确认"'),true)}`,async data=>{if(data.get('confirm')!=='确认')throw Error('请输入确认');await action();return afterSave;});
 }
 async function toggle(feature,enabled){
  if(getState()?.user?.role!=='admin')throw Error('仅管理员可配置飞书功能');
  await reload(true);await refresh(true);if(!active()||key!==stateKey()||!status||status.error)throw Error('请先读取当前配置');
  const before=feature==='service'?!!status.enabled:!!status.config?.[feature];
  if(before===enabled)throw Error('开关状态已变化，请核对当前状态后再操作');
  if(feature==='service'){
   if(enabled&&!status.appReady)throw Error('请先配置飞书应用与企业标识');
   confirm(enabled?'开启飞书基础协作':'关闭飞书基础协作',enabled?'将恢复基础协作，并按已开启的分项设置处理当前协作预约；历史未启用协作的预约仍需逐单启用。':'将停止基础协作和自动联动；分项设置及远端已有记录保留。',async()=>{await api('staff','POST',{action:'enable-service',enabled});});return;
  }
  if(!Object.hasOwn(features,feature))return;
  if(enabled){
   const c=status.config||{};
   if(!status.appReady)throw Error('请先配置飞书应用与企业标识');
   if(!(c.monthlyBudget>0)||(feature==='calendar'&&!c.calendarId)||(feature==='bitable'&&(!c.baseToken||!c.tableId))){configureSync({...c,[feature]:true},afterSave);return;}
   confirm('开启'+features[feature].title,`仅开启${features[feature].title}。需要对应飞书权限和资源授权，并会按当前业务规划同步。${!status.enabled?'总开关当前关闭，需再开启基础协作才会实际运行。':''}`,async()=>{await api('staff','POST',{action:'sync-toggle',feature,enabled:true,expectedEnabled:before,confirm:'确认'});});return;
  }
  const result=await api('staff','POST',{action:'sync-toggle',feature,enabled:false,expectedEnabled:before});toast('已关闭'+features[feature].title+'，其他开关及配置保留');await afterSave(result.revision);
 }
 let waiting=false;
 document.addEventListener('click',async event=>{
  const button=event.target.closest('[data-feishu-feature],[data-feishu-controls],[data-feishu-app-settings]');if(!button||waiting||getState()?.user?.role!=='admin')return;
  waiting=true;button.disabled=true;
  try{
   if(Object.hasOwn(button.dataset,'feishuAppSettings')){
    const memberId=getState().user.memberId;
    openEditor('飞书企业应用配置',feishuAppConfigHTML(getState().feishuApp||{},{field,input}),async data=>{
     if(getState()?.user?.role!=='admin'||getState().user.memberId!==memberId)throw Error('当前账号已变化，请重新打开配置');
     await api('settings','PATCH',{feishuAppConfig:{appId:data.get('appId'),appSecret:data.get('appSecret'),tenantKey:data.get('tenantKey'),detailBaseUrl:data.get('detailBaseUrl')||'',clear:data.get('clear')==='on'}});
     return ()=>refresh(true);
    });
   }
   else if(button.dataset.feishuFeature)await toggle(button.dataset.feishuFeature,button.getAttribute('aria-checked')!=='true');
   else if(button.dataset.feishuControls==='refresh')await refresh(true);
   else if(button.dataset.feishuControls==='bindings')await openCenter(0,'bindings');
   else if(button.dataset.feishuControls==='center')await openCenter();
   else if(button.dataset.feishuControls==='config'){await refresh(true);if(key===stateKey()&&status&&!status.error)configureSync(status.config,afterSave);}
  }catch(error){toast(error.message);await refresh(true);}finally{waiting=false;if(button.isConnected)button.disabled=false;}
 });
 return {html,refresh};
}
