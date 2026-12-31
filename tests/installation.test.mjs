import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, mkdtempSync, mkdirSync, writeFileSync, rmSync, existsSync, symlinkSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const read = file => readFileSync(path.join(root, file), 'utf8');

test('Lumotion Flow 注册包名、启动项、网关、授权与程序文件统一',()=>{
 const manifest=read('package/manifest');assert.match(manifest,/^appname=lumotionflow$/m);assert.match(manifest,/^desktop_applaunchname=lumotionflow\.main$/m);
 const ui=JSON.parse(read('package/app/ui/config'))['.url']['lumotionflow.main'];assert.equal(ui.gatewayPrefix,'/app/lumotionflow');assert.equal(ui.url,'/app/lumotionflow');
 const privilege=JSON.parse(read('package/config/privilege'));assert.equal(privilege.username,'lumotionflow');assert.equal(privilege.groupname,'lumotionflow');
 assert.ok(read('package/cmd/main').includes('/bin/lumotionflow"'));assert.ok(read('scripts/build.ps1').includes("'lumotionflow.fpk'"));assert.ok(read('scripts/dev.ps1').includes("'lumotionflow.exe'"));
 assert.ok(read('package/app/www/gallery.js').includes("appName:'lumotionflow'"));assert.ok(read('package/app/www/gallery-callback.js').includes("appName:'lumotionflow'"));
});

test('安装清单、前端显示与开发包版本一致',()=>{
  const version=read('package/manifest').match(/^version=(.+)$/m)[1].trim();
  assert.equal(JSON.parse(read('package.json')).version,version);
  assert.ok(read('package/app/www/index.html').includes(`V${version}</span>`));
});
const bash = process.platform === 'win32' ? path.join(process.env.ProgramFiles || 'C:/Program Files', 'Git/bin/bash.exe') : 'bash';

test('启动判定比较进程已有 API token 与系统新 token，且不输出凭据',t=>{
 const folder=mkdtempSync(path.join(tmpdir(),'lumotionflow-api-token-'));t.after(()=>rmSync(folder,{recursive:true,force:true}));
 const envFile=path.join(folder,'process.env');
 const functions=read('package/cmd/main').split('case "${1:-}" in')[0];
 const harness=functions+`\nrunning_api_token_matches "${envFile.replaceAll('\\','/')}"\n`;
 const probe=(oldToken,currentToken)=>{
  writeFileSync(envFile,Buffer.from('OTHER=value\0TRIM_API_TOKEN='+oldToken+'\0NEXT=value\0'));
  return spawnSync(bash,['-c',harness],{cwd:root,encoding:'utf8',env:{...process.env,MSYS_NO_PATHCONV:'1',TRIM_APPDEST:folder.replaceAll('\\','/'),TRIM_PKGVAR:folder.replaceAll('\\','/'),TRIM_API_TOKEN:currentToken}});
 };
 const same=probe('dummy-a','dummy-a');if(same.error?.code==='ENOENT'){t.skip('Bash unavailable');return;}
 assert.equal(same.status,0,same.stderr);assert.equal(same.stdout,'');assert.equal(same.stderr,'');
 const changed=probe('dummy-a','dummy-b');assert.equal(changed.status,1);assert.equal(changed.stdout,'');assert.equal(changed.stderr,'');
 assert.equal(probe('','dummy-b').status,1);
 assert.equal(probe('dummy-a','').status,0);
});

test('已有进程的 API 凭据变化后，真实启动流程停止旧进程再启动；相同凭据保持幂等',t=>{
 const folder=mkdtempSync(path.join(tmpdir(),'lumotionflow-token-start-'));t.after(()=>rmSync(folder,{recursive:true,force:true}));
 const target=path.join(folder,'target'),data=path.join(folder,'data');mkdirSync(path.join(target,'bin'),{recursive:true});mkdirSync(data);
 const unix=p=>p.replaceAll('\\','/');
 writeFileSync(path.join(target,'setup.sh'),read('package/app/setup.sh'));
 writeFileSync(path.join(target,'bin/lumotionflow'),'#!/bin/bash\nprintf "launch\\n" >> "$TEST_TRACE"\ntouch "$READY_FILE"\nsleep 0.1\n');
 const envFile=path.join(folder,'environ'),trace=path.join(folder,'trace'),oldReady=path.join(folder,'old-ready');
 writeFileSync(envFile,Buffer.from('TRIM_API_TOKEN=dummy-old\0'));
 const controller=read('package/cmd/main').split('case "${1:-}" in')[0].replace('"/proc/$current_pid/environ"','"$TEST_PROCESS_ENV"')+`
 running(){ [ -f "$TEST_OLD_READY" ] || [ -f "$READY_FILE" ]; }
 process_matches(){ return 1; }
 stop_app(){ printf 'stop\\n' >> "$TEST_TRACE"; rm -f "$TEST_OLD_READY" "$PID_FILE" "$READY_FILE"; }
 start_app
 `;
 const run=token=>{
  writeFileSync(oldReady,'old');writeFileSync(path.join(data,'app.pid'),'99999');writeFileSync(trace,'');
  return spawnSync(bash,['-c',controller],{cwd:root,encoding:'utf8',timeout:5000,env:{...process.env,MSYS_NO_PATHCONV:'1',TRIM_APPDEST:unix(target),TRIM_PKGVAR:unix(data),TRIM_API_TOKEN:token,wizard_public_port:'39271',wizard_gallery_root:'',TEST_PROCESS_ENV:unix(envFile),TEST_TRACE:unix(trace),TEST_OLD_READY:unix(oldReady)}});
 };
 const same=run('dummy-old');if(same.error?.code==='ENOENT'){t.skip('Bash unavailable');return;}
 assert.equal(same.status,0,same.stderr);assert.equal(readFileSync(trace,'utf8'),'');
 const changed=run('dummy-new');assert.equal(changed.status,0,changed.stderr);assert.equal(readFileSync(trace,'utf8'),'stop\nlaunch\n');
 assert.ok(!changed.stdout.includes('dummy-'));assert.ok(!changed.stderr.includes('dummy-'));
});
test('Linux 安装脚本包含正确 shebang 且不携带 CRLF',()=>{
 for(const name of ['main','install_init','install_callback','upgrade_init','upgrade_callback','uninstall_init','uninstall_callback','config_init','config_callback']){
  const script=read(`package/cmd/${name}`);assert.ok(script.startsWith('#!/bin/bash\n'),name);assert.ok(!script.includes('\r'),name);
 }
 assert.ok(!read('package/app/setup.sh').includes('\r'));
});

test('启动或安装无法加载 setup.sh 时写入用户可见错误',t=>{
 const folder=mkdtempSync(path.join(tmpdir(),'lumotionflow-bootstrap-'));t.after(()=>rmSync(folder,{recursive:true,force:true}));
 const target=path.join(folder,'target'),data=path.join(folder,'data');mkdirSync(target);mkdirSync(data);
 for(const file of ['install_callback','main']){
  const log=path.join(folder,file+'.log');
  const result=spawnSync(bash,[path.join(root,'package/cmd',file),...(file==='main'?['start']:[])],{cwd:root,encoding:'utf8',env:{...process.env,MSYS_NO_PATHCONV:'1',TRIM_APPDEST:target.replaceAll('\\','/'),TRIM_PKGVAR:data.replaceAll('\\','/'),TRIM_TEMP_LOGFILE:log.replaceAll('\\','/')}});
  if(result.error?.code==='ENOENT'){t.skip('Bash unavailable');return;}
  assert.notEqual(result.status,0,file);assert.match(readFileSync(log,'utf8'),/setup\.sh/);
 }
});
test('安装回调与 0.2.11 一致只准备环境，不提前启动服务',t=>{
 const folder=mkdtempSync(path.join(tmpdir(),'lumotionflow install '));t.after(()=>rmSync(folder,{recursive:true,force:true}));
 const target=path.join(folder,'target'),cmd=path.join(folder,'cmd');mkdirSync(path.join(target,'bin'),{recursive:true});mkdirSync(cmd);
 writeFileSync(path.join(target,'setup.sh'),read('package/app/setup.sh'));writeFileSync(path.join(target,'bin/lumotionflow'),'program');
 writeFileSync(path.join(cmd,'install_callback'),read('package/cmd/install_callback'));
 writeFileSync(path.join(cmd,'main'),'#!/bin/bash\n[ "$1" = start ] || exit 9\nprintf "controller-start"\nexit "${INSTALL_TEST_EXIT:-0}"\n');
 const run=code=>spawnSync(bash,[path.join(cmd,'install_callback')],{cwd:root,encoding:'utf8',env:{...process.env,MSYS_NO_PATHCONV:'1',TRIM_APPDEST:target.replaceAll('\\','/'),wizard_public_port:'39271',INSTALL_TEST_EXIT:code,TRIM_TEMP_LOGFILE:''}});
 const success=run('0');if(success.error?.code==='ENOENT'){t.skip('Bash unavailable');return;}assert.equal(success.status,0,success.stderr);assert.equal(success.stdout,'');
 const ignoredStart=run('7');assert.equal(ignoredStart.status,0,ignoredStart.stderr);assert.equal(ignoredStart.stdout,'');
});
test('安装权限初始化只处理随包程序，缺失拒绝并校验链接保护',t=>{
 const folder=mkdtempSync(path.join(tmpdir(),'lumotionflow-permissions-'));t.after(()=>rmSync(folder,{recursive:true,force:true}));mkdirSync(path.join(folder,'bin'));writeFileSync(path.join(folder,'bin/lumotionflow'),'binary');
 const result=spawnSync(bash,['-c','. package/app/setup.sh; prepare_runtime_permissions'],{cwd:root,encoding:'utf8',env:{...process.env,TRIM_APPDEST:folder.replaceAll('\\','/'),MSYS_NO_PATHCONV:'1'}});
 if(result.error?.code==='ENOENT'){t.skip('Bash unavailable');return;}assert.equal(result.status,0,result.stderr);
 const missing=spawnSync(bash,['-c','. package/app/setup.sh; prepare_runtime_permissions'],{cwd:root,encoding:'utf8',env:{...process.env,TRIM_APPDEST:folder.replaceAll('\\','/')+'/missing',MSYS_NO_PATHCONV:'1'}});assert.notEqual(missing.status,0);
 for(const file of ['package/cmd/install_callback','package/cmd/upgrade_callback','package/cmd/main'])assert.ok(read(file).includes('prepare_runtime_permissions ||'));
 assert.ok(read('package/app/setup.sh').includes('[ -L "$program" ]'));assert.ok(!read('package/app/setup.sh').includes('chmod -R'));
});
test('安装、升级和配置向导均不收集路径或套餐端口', () => {
 for (const name of ['install','upgrade','config']) {
  const steps = JSON.parse(read(`package/wizard/${name}`));
  const items = steps.flatMap(step => step.items);
  assert.ok(items.length > 0);
  assert.ok(items.every(item => ['tips','select','text'].includes(item.type)));
  assert.deepEqual(items.filter(item=>item.field).map(item=>item.field),['wizard_data_action','wizard_data_confirm']);
  assert.equal(items.find(item=>item.field==='wizard_data_action').initValue,'keep');
  assert.ok(items.some(item => item.helpText?.includes('设置与备份')));
 }
 assert.ok(/^checkport=false$/m.test(read('package/manifest')));
 assert.ok(/^disable_authorization_path=false$/m.test(read('package/manifest')));
 assert.equal(JSON.parse(read('package/config/resource'))['data-share'].shares[0].name,'lumotionflow/photos');
 const main=read('package/cmd/main');
 assert.ok(!main.includes('--public-port'));
 assert.ok(!main.includes('INSTALL_GALLERY_ROOT'));
 assert.ok(main.includes('if ! kill -0 "$pid" 2>/dev/null; then break; fi'));
});

function resetFixture(t){
 const folder=mkdtempSync(path.join(tmpdir(),'lumotionflow data reset '));t.after(()=>rmSync(folder,{recursive:true,force:true}));
 const target=path.join(folder,'target'),variable=path.join(folder,'var'),data=path.join(variable,'data'),outside=path.join(folder,'photos');
 mkdirSync(path.join(target,'bin'),{recursive:true});mkdirSync(data,{recursive:true});mkdirSync(outside);
 writeFileSync(path.join(target,'setup.sh'),read('package/app/setup.sh'));writeFileSync(path.join(target,'bin/lumotionflow'),'program');
 writeFileSync(path.join(data,'studio.db'),'previous database');writeFileSync(path.join(outside,'original.jpg'),'original photo');writeFileSync(path.join(variable,'app.log'),'preserve log');
 const unix=p=>p.replaceAll('\\','/');
 function run(hook='install_callback',extra={},active=false){
  const result=spawnSync(bash,['-c',(active?'printf "%s" $$ > "$TRIM_PKGVAR/app.pid"; ':'')+'exec bash "$TEST_HOOK"'],{cwd:root,encoding:'utf8',timeout:5000,env:{...process.env,MSYS_NO_PATHCONV:'1',TRIM_APPDEST:unix(target),TRIM_PKGVAR:unix(variable),TRIM_TEMP_LOGFILE:'',TEST_HOOK:unix(path.join(root,'package/cmd',hook)),...extra}});
  assert.ifError(result.error);return result;
 }
 return {folder,target,variable,data,outside,run,reset:{wizard_data_action:'reset',wizard_data_confirm:'清空应用数据'}};
}

test('明确确认后清空应用data，仍在原位置初始化且不保留旧目录',t=>{
 const f=resetFixture(t);const result=f.run('install_callback',f.reset);assert.equal(result.status,0,result.stderr);
 assert.equal(existsSync(path.join(f.data,'studio.db')),false);assert.equal(existsSync(f.data),true);
 assert.equal(readFileSync(path.join(f.outside,'original.jpg'),'utf8'),'original photo');
 assert.equal(readFileSync(path.join(f.variable,'app.log'),'utf8'),'preserve log');
 assert.ok(read('package/cmd/main').includes('DATA_ROOT="${TRIM_PKGVAR}/data"'));
});

test('没有明确确认则不清空，重复安装或配置不再次删除新数据',t=>{
 const f=resetFixture(t);
 assert.equal(f.run().status,0);assert.equal(readFileSync(path.join(f.data,'studio.db'),'utf8'),'previous database');
 assert.notEqual(f.run('install_callback',{wizard_data_action:'reset',wizard_data_confirm:''}).status,0);
 assert.equal(readFileSync(path.join(f.data,'studio.db'),'utf8'),'previous database');
 assert.equal(f.run('upgrade_callback',f.reset).status,0);writeFileSync(path.join(f.data,'studio.db'),'new database');
 assert.equal(f.run('config_callback',f.reset).status,0);assert.equal(readFileSync(path.join(f.data,'studio.db'),'utf8'),'new database');
});

test('清空应用数据拒绝活动进程和目录链接，原片不被触碰',t=>{
 const f=resetFixture(t);assert.notEqual(f.run('config_callback',f.reset,true).status,0);
 assert.equal(readFileSync(path.join(f.data,'studio.db'),'utf8'),'previous database');
 rmSync(path.join(f.variable,'app.pid'));rmSync(f.data,{recursive:true});
 symlinkSync(f.outside,f.data,process.platform==='win32'?'junction':'dir');
 assert.notEqual(f.run('config_callback',f.reset).status,0);
 assert.equal(readFileSync(path.join(f.outside,'original.jpg'),'utf8'),'original photo');
});

test('清空data仅移除内部链接，异常初始化记录会阻止再次清空',t=>{
 const f=resetFixture(t);symlinkSync(f.outside,path.join(f.data,'linked-photos'),process.platform==='win32'?'junction':'dir');
 assert.equal(f.run('install_callback',f.reset).status,0);
 assert.equal(readFileSync(path.join(f.outside,'original.jpg'),'utf8'),'original photo');
 writeFileSync(path.join(f.data,'studio.db'),'current data');
 writeFileSync(path.join(f.variable,'.data-reset-v5.done'),'pending\n');
 assert.notEqual(f.run('config_callback',f.reset).status,0);
 assert.equal(readFileSync(path.join(f.data,'studio.db'),'utf8'),'current data');
 assert.notEqual(f.run('install_callback',{...f.reset,TRIM_PKGVAR:'/'}).status,0);
});

test('初始化未完成时真实启动脚本拒绝启动，原data不再被修改',t=>{
 const f=resetFixture(t);writeFileSync(path.join(f.variable,'.data-reset-v5.done'),'pending\n');
 const result=spawnSync(bash,[path.join(root,'package/cmd/main'),'start'],{cwd:root,encoding:'utf8',timeout:5000,env:{...process.env,MSYS_NO_PATHCONV:'1',TRIM_APPDEST:f.target.replaceAll('\\','/'),TRIM_PKGVAR:f.variable.replaceAll('\\','/'),TRIM_TEMP_LOGFILE:''}});
 assert.ifError(result.error);assert.notEqual(result.status,0);assert.match(result.stderr,/初始化未完成/);
 assert.equal(readFileSync(path.join(f.data,'studio.db'),'utf8'),'previous database');
});
