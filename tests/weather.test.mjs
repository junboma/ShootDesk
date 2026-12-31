import test from 'node:test';
import assert from 'node:assert/strict';
import { weatherExtraText, compactWeatherText, createWeather, weatherSummary, forecastSummary, weatherIcon } from '../package/app/www/weather.js';

function fixture(api, savedCity = null, state = {settings:{}}) {
  const nodes = {}, events = {}, headings = [], dialogs = [];
  globalThis.localStorage = { getItem: () => JSON.stringify(savedCity), setItem: () => {} };
  globalThis.document = {
    querySelector: selector => nodes[selector] || null,
    querySelectorAll: selector => Object.values(nodes).filter(node => node.selector === selector),
    addEventListener: (event, handler) => { events[event] = handler; }
  };
  const weather = createWeather({ api, getState: () => state, esc: value => String(value ?? '').replaceAll('<','&lt;').replaceAll('"','&quot;'), today: () => '2026-12-26',
    openEditor: (heading,body,save) => { headings.push(heading); dialogs.push({body,save}); delete nodes['#weather-city-query']; delete nodes['#weather-city-results']; if (body.includes('weather-city-query')) { nodes['#weather-city-query'] = {value:''}; nodes['#weather-city-results'] = {isConnected:true}; } },
    field: (label,body) => label+body, input: name => `<input name="${name}">`, textarea: name => `<textarea name="${name}"></textarea>`,
    admin: () => !state.user || state.user.role === 'admin', canRecord: () => true, getBusy: () => false, toast: message => { throw Error(message); }
  });
  const click = (name, dataset) => events.click({target:{closest: () => ({dataset, hasAttribute: attr => attr === name})}});
  return {weather, nodes, headings, dialogs, click};
}

test('内联天气异步刷新不打开弹窗，也不覆盖已进入的记录表单', async () => {
  let finish, calls = 0;
  const data = {current:{weather:'晴',temperature:'0',reporttime:'2026-12-26 10:00:00'},days:[]};
  const f = fixture(async route => {
    if (route === 'weather/config') return {configured:true};
    if (++calls === 2) return new Promise(resolve => {finish=resolve;});
    return data;
  }, {adcode:'330100',name:'杭州'});
  await f.weather.refresh();
  const refreshing = f.click('data-weather-refresh', {});
  await new Promise(resolve=>setImmediate(resolve));
  assert.equal(typeof finish,'function');
  await f.click('data-weather-record',{weatherRecord:'2026-12-26'});
  const before=f.headings.length, dialog=f.dialogs.at(-1);
  assert.match(f.headings.at(-1),/记录天气/);
  finish(data); await refreshing;
  assert.equal(f.headings.length,before);
  assert.equal(f.dialogs.at(-1),dialog);
  assert.match(f.weather.inline('2026-12-26'),/杭州 · 晴 · 0℃/);
  assert.equal(f.weather.strip,undefined);
});

test('天气概要保留零度和零湿度', () => {
  assert.match(weatherSummary({temperature:0,humidity:0,windpower:0}), /0℃.*0级.*0%/);
  assert.match(forecastSummary({nighttemp:0,daytemp:0}), /0～0℃/);
});

test('天气记录分页展示，删除使用记录城市并要求日期确认', async () => {
  const records = Object.fromEntries(Array.from({length:21},(_,i) => {
    const date = `2020-01-${String(i+1).padStart(2,'0')}`;
    return [date+'/330100',{date,city:'330100',cityName:'<杭州>',summary:'<script>天气</script>'}];
  }));
  let submitted;
  const f = fixture(async (...args) => { submitted=args; return {ok:true}; },null,{settings:{weatherRecords:records}});
  await f.click('data-weather-manage',{weatherManage:'0'});
  let html=f.dialogs.at(-1).body;
  assert.equal((html.match(/data-weather-delete=/g)||[]).length,20);
  assert.match(html,/data-weather-manage="20"/);
  assert.doesNotMatch(html,/<script>/);
  await f.click('data-weather-manage',{weatherManage:'20'});
  assert.equal((f.dialogs.at(-1).body.match(/data-weather-delete=/g)||[]).length,1);
  await f.click('data-weather-delete',{weatherDelete:'2020-01-01',recordCity:'330100',recordCityName:'杭州'});
  await f.dialogs.at(-1).save(new Map([['confirm','2020-01-01']]));
  assert.deepEqual(submitted,['weather-record/delete','POST',{date:'2020-01-01',city:'330100',confirm:'2020-01-01'}]);
});

test('摄影师界面保留他人天气查看，隐藏他人编辑删除入口', async () => {
  const records = {
    '2020-01-01/330100':{date:'2020-01-01',city:'330100',cityName:'杭州',summary:'他人记录',recordedBy:'alice',recordedAt:'2020-01-01T01:00:00Z'},
    '2020-01-02/330100':{date:'2020-01-02',city:'330100',cityName:'杭州',summary:'本人记录',recordedBy:'bob',recordedAt:'2020-01-02T01:00:00Z'}
  };
  const f = fixture(async () => ({configured:false}),{adcode:'330100',name:'杭州'},{user:{role:'photographer',memberId:'bob'},settings:{weatherRecords:records}});
  await f.click('data-weather-manage',{weatherManage:'0'});
  const html=f.dialogs.at(-1).body;
  assert.match(html,/他人记录/);
  assert.equal((html.match(/data-weather-delete=/g)||[]).length,1);
  assert.match(html,/data-weather-delete="2020-01-02"/);
  assert.match(f.weather.inline('2020-01-01'),/他人记录/);
  assert.doesNotMatch(f.weather.inline('2020-01-01'),/data-weather-delete|data-weather-record=/);
  assert.match(f.weather.inline('2020-01-02'),/data-weather-record=/);
});

test('切换城市仅更新日历和行程片段，不切换行程日期或打开天气详情', async () => {
  const f=fixture(async () => ({configured:false}));
  f.nodes.agenda={selector:'[data-weather-inline]',dataset:{weatherInline:'2027-01-15'}};
  await f.click('data-weather-location',{});
  const count=f.headings.length;
  await f.click('data-weather-city',{weatherCity:'330100',cityName:'杭州'});
  assert.equal(f.headings.length,count);
  assert.equal(f.nodes.agenda.dataset.weatherInline,'2027-01-15');
  assert.match(f.nodes.agenda.innerHTML,/杭州/);
  assert.match(f.headings.at(-1),/选择拍摄城市/);
});

test('其他管理员停用天气后重新读取配置，并清除旧实况展示', async () => {
  const original = Date.now;
  let now = original(), enabled = true, configs = 0;
  Date.now = () => now;
  try {
    const f = fixture(async route => {
      if (route === 'weather/config') { configs++; return {configured:enabled}; }
      return {current:{weather:'晴',temperature:'8',reporttime:'2026-12-26 10:00:00'}, days:[]};
    }, {adcode:'330100',name:'杭州'});
    await f.weather.refresh();
    assert.match(f.weather.inline('2026-12-26'), /杭州 · 晴/);
    now += 600001;
    assert.doesNotMatch(f.weather.inline('2026-12-26'), /杭州 · 晴/);
    enabled = false;
    await f.weather.refresh();
    assert.equal(configs, 2);
    assert.match(f.weather.inline('2026-12-26'), /在线天气未配置/);
    assert.doesNotMatch(f.weather.inline('2026-12-26'), /杭州 · 晴/);
  } finally { Date.now = original; }
});

test('日历只渲染已知天气图标，历史使用记录、未来使用预报，无数据留空', async () => {
  const f=fixture(async route => route==='weather/config'?{configured:true}:{
    current:{weather:'晴',temperature:0,reporttime:'2026-12-26 10:00:00'},
    days:[{date:'2026-12-27',dayweather:'小雨',nighttemp:0,daytemp:5},{date:'2026-12-25',dayweather:'晴'}]
  },{adcode:'330100',name:'杭州'},{settings:{weatherRecords:{
    '2026-12-24/330100':{summary:'阴，现场微风',recordedBy:'alice'}
  }}});
  await f.weather.refresh();
  const icon=f.weather.icon('2026-12-27');
  assert.match(icon,/🌧️/);
  assert.match(icon,/aria-label="杭州 · 预报：小雨 · 0～5℃"/);
  assert.doesNotMatch(icon,/<button|weather-open|weather-forecast/);
  assert.match(f.weather.icon('2026-12-26'),/☀️/);
  assert.match(f.weather.icon('2026-12-24'),/☁️/);
  assert.doesNotMatch(f.weather.icon('2026-12-25'),/role="img"/);
  assert.doesNotMatch(f.weather.icon('2027-02-01'),/role="img"/);
  assert.match(f.weather.inline('2026-12-27'),/预报可能变化/);
  assert.doesNotMatch(f.weather.inline('2026-12-27'),/data-weather-record/);
});

test('天气类型图标区分晴雨雪雷雾，未知天气不伪造图标', () => {
  for (const [text,icon] of [['晴','☀️'],['多云','⛅'],['阴','☁️'],['雷阵雨','⛈️'],['雨夹雪','🌨️'],['小雨','🌧️'],['雾','🌫️'],['大风','🌬️'],['未知','']]) assert.equal(weatherIcon(text),icon);
});

test('城市查找返回时已离开选择器，不能覆盖其他表单', async () => {
  let finish;
  const f=fixture(() => new Promise(resolve=>finish=resolve));
  await f.click('data-weather-location',{});
  f.nodes['#weather-city-query'].value='杭州';
  const old=f.nodes['#weather-city-results'];
  const searching=f.click('data-weather-search',{});
  old.isConnected=false;
  delete f.nodes['#weather-city-results'];
  finish({cities:[{adcode:'330100',name:'杭州'}]}); await searching;
  assert.equal(old.innerHTML,undefined);
});

test('天气栏隐藏实况来源与时间，只保留天气温度，手工描述不被误删',()=>{
 assert.equal(compactWeatherText('实况留存：雾 · 13℃（2026-12-29 11:34:01）'),'雾 · 13℃');
 assert.equal(compactWeatherText('阴 · 6～13℃'),'阴 · 6～13℃');
 assert.equal(compactWeatherText('现场小雨（有风）'),'现场小雨（有风）');
});
test('附加天气保留零湿度，只显示真实风湿数据并支持预报风力',()=>{
 assert.equal(weatherExtraText({winddirection:'东北',windpower:'≤3',humidity:'0'}),'东北风≤3级 · 湿度 0%');
 assert.equal(weatherExtraText({daywind:'南',daypower:'4'}),'南风4级');assert.equal(weatherExtraText({}), '');assert.equal(weatherExtraText({humidity:'200'}),'');
});