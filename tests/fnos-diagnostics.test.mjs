import test from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,writeFileSync,rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawnSync} from 'node:child_process';

const script=fileURLToPath(new URL('../scripts/fnos-api-diagnose.sh',import.meta.url));
const bash=process.platform==='win32'?path.join(process.env.ProgramFiles || 'C:/Program Files','Git/bin/bash.exe'):'bash';
test('NAS 诊断仅报告凭据特征，不输出凭据和其他环境变量',t=>{
 const dir=mkdtempSync(path.join(tmpdir(),'lumotionflow-diagnostic-'));t.after(()=>rmSync(dir,{recursive:true,force:true}));
 const file=path.join(dir,'environ');
 const secret='DO-NOT-OUTPUT-TOKEN-12345';
 writeFileSync(file,Buffer.from(['TRIM_API_TOKEN=Bearer "'+secret+'"','TRIM_APPNAME=lumotionflow','TRIM_APPVER=0.2.22','TRIM_UID=300001','TRIM_RUN_UID=0','TRIM_SYS_VERSION=1.2.1202','TRIM_APP_STATUS=INSTALL','OTHER_SECRET=PRIVATE-OTHER-VALUE',''].join('\0')));
 const result=spawnSync(bash,['-c','. "$1"; report_runtime_environment "$2"','diagnostic-test',script.replaceAll('\\','/'),file.replaceAll('\\','/')],{encoding:'utf8',env:{...process.env,MSYS_NO_PATHCONV:'1'}});
 if(result.error?.code==='ENOENT'){t.skip('Bash unavailable');return;}
 assert.equal(result.status,0,result.stderr);
 assert.match(result.stdout,/api_token_present=yes/);assert.match(result.stdout,/api_token_has_bearer_prefix=yes/);
 assert.match(result.stdout,/api_token_has_whitespace=yes/);assert.match(result.stdout,/api_token_has_outer_quotes=yes/);
 assert.match(result.stdout,/TRIM_RUN_UID=0/);assert.match(result.stdout,/TRIM_SYS_VERSION=1\.2\.1202/);
 assert.ok(!result.stdout.includes(secret));assert.ok(!result.stderr.includes(secret));assert.ok(!result.stdout.includes('PRIVATE-OTHER-VALUE'));
});

test('NAS 诊断识别官方 fnpack 带空格的 manifest 格式',t=>{
 const dir=mkdtempSync(path.join(tmpdir(),'lumotionflow-diagnostic-manifest-'));t.after(()=>rmSync(dir,{recursive:true,force:true}));
 const file=path.join(dir,'manifest');writeFileSync(file,'appname = lumotionflow\r\nversion = 0.2.22\r\nmicro_app = true\r\nos_min_version = 1.2.0401\r\nprivate_key = DO-NOT-PRINT\r\n');
 const result=spawnSync(bash,['-c','. "$1"; report_installed_manifest "$2"','diagnostic-test',script.replaceAll('\\','/'),file.replaceAll('\\','/')],{encoding:'utf8',env:{...process.env,MSYS_NO_PATHCONV:'1'}});
 if(result.error?.code==='ENOENT'){t.skip('Bash unavailable');return;}
 assert.equal(result.status,0,result.stderr);assert.match(result.stdout,/installed_version=0\.2\.22/);assert.match(result.stdout,/installed_micro_app=true/);assert.ok(!result.stdout.includes('DO-NOT-PRINT'));
});
