import test from 'node:test';
import assert from 'node:assert/strict';
import {createMaps} from '../package/app/www/maps.js';
import {createWeather} from '../package/app/www/weather.js';

function fixture(role='admin') {
 const handlers=[],inputs={},dialogs=[],writes=[];
 globalThis.document={addEventListener:(name,fn)=>{if(name==='click')handlers.push(fn);},querySelectorAll:()=>[]};
 globalThis.localStorage={getItem:()=>null};
 const state={user:{role},settings:{amapKey:'map-key-saved-1234567890',amapCity:'厦门'},weatherKey:'weather-saved-1234567890',mapKeyConfigured:true,mapSecretConfigured:true};
 const ctx={getState:()=>state,api:async(...args)=>writes.push(args),esc:String,admin:()=>role==='admin',getBusy:()=>false,canRecord:()=>true,today:()=>'2026-12-30',toast:m=>{throw Error(m);},openEditor:(title,body,save)=>dialogs.push({title,body,save}),field:(label,body)=>label+body,input:(name,value,type,attrs)=>{inputs[name]={value,type,attrs};return `<input name="${name}">`;}};
 createMaps(ctx);createWeather(ctx);
 const click=async attr=>{const button={hasAttribute:key=>key===attr};for(const handler of handlers)await handler({target:{closest:selector=>selector==='button'||selector===`[${attr}]`?button:null}});};
 return {click,inputs,dialogs,writes,state};
}

test('地图配置回填浏览器 Key 与城市，安全密钥仍为空且留空保存不覆盖 Key',async()=>{
 const f=fixture();await f.click('data-map-settings');
 assert.equal(f.inputs.amapKey.value,f.state.settings.amapKey);
 assert.equal(f.inputs.amapKey.type,'text');assert.equal(f.inputs.amapCity.value,'厦门');
 assert.equal(f.inputs.amapSecurityCode.value,'');assert.equal(f.inputs.amapSecurityCode.type,'password');
 await f.dialogs[0].save(new Map([['amapKey',''],['amapCity','厦门'],['amapSecurityCode','']]));
 assert.equal(f.writes.length,1);
});

test('天气配置回填管理员已保存 Key，使用文本输入，只有明确勾选才清除',async()=>{
 const f=fixture();await f.click('data-weather-config');
 assert.equal(f.inputs.weatherKey.value,f.state.weatherKey);assert.equal(f.inputs.weatherKey.type,'text');
 await f.dialogs[0].save(new Map([['weatherKey','']]));
 assert.equal(f.writes[0][2].clearWeatherKey,false);
 await f.dialogs[0].save(new Map([['weatherKey',''],['clearWeatherKey','1']]));
 assert.equal(f.writes[1][2].clearWeatherKey,true);
});

test('普通人员无法通过配置按钮打开地图或天气 Key 编辑器',async()=>{
 const f=fixture('photographer');await f.click('data-map-settings');await f.click('data-weather-config');
 assert.equal(f.dialogs.length,0);
});
