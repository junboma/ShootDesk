import {workRoleNames} from './people.js';
import {resetDialogSessions} from './dialog-session.js';

export function createAuth({onLogin,onLogout}) {
 const base='/app/lumotionflow',holder=document.createElement('section');holder.className='auth-screen';holder.hidden=true;document.body.append(holder);
 let setup=false,working=false;
 const esc=v=>String(v ?? '').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 async function request(route,payload){const response=await fetch(base+'/api/auth/'+route,{method:payload===undefined?'GET':'POST',headers:{'Content-Type':'application/json','X-LumotionFlow-Request':'1'},credentials:'same-origin',body:payload===undefined?undefined:JSON.stringify(payload)});const data=await response.json();if(!response.ok)throw Error(data.error || '请求失败');return data;}
 async function show(){
  resetDialogSessions(onLogout);document.body.classList.add('is-locked');holder.hidden=false;
  try {const status=await request('status');setup=status.setupRequired;draw(status.existingData,status.canSetup!==false);} catch(e){holder.innerHTML=`<div class="auth-card"><h1>无法连接工作室</h1><p>${esc(e.message)}</p><button class="button" data-auth-retry>重试</button></div>`;holder.querySelector('button').onclick=show;}
 }
 function draw(existing=false,canSetup=true){
  if(setup&&!canSetup){holder.innerHTML='<div class="auth-card"><h1>等待管理员初始化</h1><p>请由 NAS 管理员从飞牛桌面或客户端打开拍摄档期，创建首个工作室管理员账号。</p><button type="button" class="button" data-auth-retry>重新检查</button></div>';holder.querySelector('button').onclick=show;return;}

  holder.innerHTML=`<form class="auth-card"><div class="eyebrow">LUMOTION FLOW</div><h1>${setup?'创建管理员':'登录拍摄档期'}</h1><p>${setup?'创建第一个独立账号，作为工作室管理员。'+(existing?'已有人员和预约会保留。':''):'使用工作室账号登录。'}</p>${setup?'<label>姓名 / 昵称<input name="name" autocomplete="name" maxlength="40" required></label>':''}<label>账号<input name="username" autocomplete="username" minlength="3" maxlength="64" pattern="[a-zA-Z0-9][a-zA-Z0-9_.@-]{2,63}" required placeholder="3–64 位字母、数字等"></label><label>密码<input name="password" type="password" autocomplete="${setup?'new-password':'current-password'}" ${setup?'minlength="8"':''} maxlength="256" required></label>${setup?`<fieldset class="person-work-roles"><legend>我的工作身份（可多选）</legend>${Object.entries(workRoleNames).map(([key,label])=>`<label class="staff-choice"><input type="checkbox" name="workRoles" value="${key}">${label}</label>`).join('')}<small class="hint">仅描述分工，不决定管理员权限；可以稍后在人员设置中修改。</small></fieldset>`:''}${setup?'<label>确认密码<input name="confirm" type="password" autocomplete="new-password" minlength="8" maxlength="256" required></label><small class="hint">密码至少 8 个字符，请妥善保存。</small>':''}<div class="banner error" role="alert" hidden></div><button type="submit" class="button primary">${setup?'创建并进入工作室':'登录'}</button></form>`;
  holder.querySelector('form').onsubmit=async event=>{event.preventDefault();if(working)return;const form=event.target,data=Object.fromEntries(new FormData(form)),error=form.querySelector('[role=alert]');error.hidden=true;if(setup&&data.password!==data.confirm){error.textContent='两次密码不一致';error.hidden=false;return;}working=true;form.querySelector('button').disabled=true;try{if(setup)data.workRoles=new FormData(form).getAll('workRoles');await request(setup?'setup':'login',data);form.reset();holder.hidden=true;document.body.classList.remove('is-locked');await onLogin();}catch(e){error.textContent=e.message;error.hidden=false;}finally{working=false;form.querySelector('button').disabled=false;}};
 }
 async function start(){try{const response=await fetch(base+'/api/state',{credentials:'same-origin'});if(response.ok){await onLogin();return;}}catch{}await show();}
 async function logout(){await request('logout',{});await show();}
 return {start,show,logout};
}
