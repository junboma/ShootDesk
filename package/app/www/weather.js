export function weatherSummary(value) {
  return `${value.weather || '天气未知'} · ${value.temperature ?? '—'}℃ · ${value.winddirection || '—'}风 ${value.windpower ?? '—'}级 · 湿度 ${value.humidity ?? '—'}%`;
}
export function forecastSummary(value) {
  return `${value.dayweather || '—'} / ${value.nightweather || '—'} · ${value.nighttemp ?? '—'}～${value.daytemp ?? '—'}℃`;
}

export function compactWeatherText(text=''){
 return String(text).replace(/^(?:已记录[：:]\s*)?(?:实况留存[：:]\s*)?/,'').replace(/\s*[（(]\d{4}-\d{2}-\d{2}[^）)]*[）)]\s*$/,'').trim();
}
export function weatherExtraText(data={}){
 const out=[],direction=String(data.winddirection || data.daywind || '').trim(),power=String(data.windpower || data.daypower || '').trim(),humidity=String(data.humidity ?? '').trim();
 if(direction||power)out.push(`${direction?direction==='无风向'?'':direction+'风':''}${power?power+'级':''}`);
 if(/^\d+(\.\d+)?$/.test(humidity)&&Number(humidity)<=100)out.push('湿度 '+humidity+'%');
 return out.filter(Boolean).join(' · ');
}
export function weatherIcon(condition = '') {
  if (/雷/.test(condition)) return '⛈️';
  if (/雪|冰粒/.test(condition)) return '🌨️';
  if (/雨/.test(condition)) return '🌧️';
  if (/雾|霾|沙|尘/.test(condition)) return '🌫️';
  if (/阴/.test(condition)) return '☁️';
  if (/多云|少云/.test(condition)) return '⛅';
  if (/晴/.test(condition)) return '☀️';
  if (/风/.test(condition)) return '🌬️';
  return '';
}

export function createWeather({ api, getState, esc, today, openEditor, field, input, textarea, admin, canRecord, getBusy, toast }) {
  let city = null, configured = null, configRequest = null, configAt = 0, cityEpoch = 0;
  const cache = new Map(), requests = new Map();
  try {
    const saved = JSON.parse(localStorage.getItem('lumotionflow-weather-city') || 'null');
    if (/^\d{6}$/.test(saved?.adcode) && typeof saved?.name === 'string' && saved.name.length <= 60) city = saved;
  } catch {}
  const record = day => city && getState()?.settings?.weatherRecords?.[`${day}/${city.adcode}`];
  const canEditRecord = saved => canRecord() && (!saved || admin() || getState()?.user?.role === 'coordinator' || (saved.recordedBy && saved.recordedBy === getState()?.user?.memberId));
  async function config() {
    if (configured !== null && Date.now() - configAt < 30000) return configured;
    if (!configRequest) configRequest = api('weather/config').then(v => {
      configured = v.configured; configAt = Date.now();
      if (!configured) cache.clear();
      return configured;
    }).finally(() => configRequest = null);
    return configRequest;
  }
  async function forecast(code, force = false) {
    const cached = cache.get(code);
    if (!force && cached && Date.now() - cached.at < 600000) return cached.data;
    if (!requests.has(code)) requests.set(code, api(`weather/forecast?city=${code}`).then(data => {
      if (cache.size >= 32) cache.clear();
      cache.set(code, { at: Date.now(), data }); return data;
    }).finally(() => requests.delete(code)));
    return requests.get(code);
  }
  function dayWeather(day) {
    const cached = city && cache.get(city.adcode),saved = record(day) || cached?.data?.historyRecords?.[`${day}/${city.adcode}`];
    if (saved) return {condition:saved.summary, text:saved.summary, source:'已记录',details:weatherExtraText(saved) || weatherExtraText(cached?.data?.historyRecords?.[day+'/'+city.adcode]) || (day===today() && cached?.data?.current?.reporttime?.slice(0,10)===day?weatherExtraText(cached.data.current):'')};
    const data = configured !== false && cached && Date.now() - cached.at < 600000 ? cached.data : null;
    if (!data) return null;
    const current = data.current;
    if (day === today() && current?.reporttime?.slice(0,10) === day) {
      return {condition:current.weather, text:`${current.weather} · ${current.temperature ?? '—'}℃`, source:'当前',details:weatherExtraText(current)};
    }
    // Historical dates never borrow today's live report or an old forecast.
    const cast = day >= today() && data.days?.find(v => v.date === day);
    return cast ? {condition:cast.dayweather, text:`${cast.dayweather} · ${cast.nighttemp ?? '—'}～${cast.daytemp ?? '—'}℃`, source:'预报',details:weatherExtraText(cast)} : null;
  }
  function iconBody(day) {
    const value = dayWeather(day), icon = value && weatherIcon(value.condition);
    return icon ? `<span role="img" aria-label="${esc(`${city.name} · ${value.source}：${value.text}`)}" title="${esc(`${city.name} · ${value.source}：${value.text}`)}">${icon}</span>` : '';
  }
  function icon(day) {
    return `<span class="calendar-weather" data-weather-icon="${esc(day)}">${iconBody(day)}</span>`;
  }
  function inlineBody(day, error = '') {
    const value = dayWeather(day), saved = record(day);
    const message = value ? `${city.name} · ${compactWeatherText(value.text)}` : error || (!city ? '选择拍摄城市，留意当天的天气' : configured === false ? `${city.name} · 在线天气未配置` : `${city.name} · 暂无当天气象信息`);
    return `<div class="day-weather-summary"><span aria-hidden="true">${value ? weatherIcon(value.condition) || '☁️' : '☁️'}</span><span class="day-weather-text" title="${esc(message)}">${esc(message)}${value?.details?` · ${esc(value.details)}`:''}</span><details class="day-weather-tools"><summary aria-label="天气操作" title="天气操作">⋯</summary><div class="day-weather-actions"><button type="button" class="link-button" data-weather-location aria-label="选择拍摄天气城市">${city ? '换城市' : '选城市'}</button>${city && configured !== false ? '<button type="button" class="link-button" data-weather-refresh aria-label="刷新行程天气">刷新</button>' : ''}${city && day <= today() && canEditRecord(saved) ? `<button type="button" class="link-button" data-weather-record="${esc(day)}">${saved ? '编辑记录' : '记天气'}</button>` : ''}</div></details></div>${value?.source === '预报' ? '<small class="day-weather-hint">预报可能变化，出发前再留意天气。</small>' : ''}`;
  }
  function inline(day) {
    return `<aside class="day-weather" data-weather-inline="${esc(day)}" aria-label="当天拍摄天气">${inlineBody(day)}</aside>`;
  }
  function paint(error = '') {
    document.querySelectorAll('[data-weather-icon]').forEach(el => el.innerHTML = iconBody(el.dataset.weatherIcon));
    document.querySelectorAll('[data-weather-inline]').forEach(el => el.innerHTML = inlineBody(el.dataset.weatherInline, error));
  }
  // Update only weather fragments; never reopen dialogs or replace forms.
  async function refresh(force = false) {
    try { if (await config() && city) await forecast(city.adcode, force); paint(); }
    catch { paint('天气暂不可用，出发前请留意天气'); }
  }
  function settingsHTML() {
    return `<article class="card"><h3>拍摄天气</h3><p>日历只显示天气图标，在当天行程中查看简短天气。城市按本设备保存。</p><div class="card-actions"><button type="button" class="button" data-weather-location>${city ? esc(city.name) + ' · 更换城市' : '选择拍摄城市'}</button>${admin() ? '<button type="button" class="button" data-weather-config>配置天气与地点搜索</button><a class="button" href="https://console.amap.com/dev/key/app" target="_blank" rel="noopener noreferrer">申请 Web服务 Key ↗</a>' : ''}${canRecord() ? '<button type="button" class="button" data-weather-manage="0">整理天气记录</button>' : ''}</div></article>`;
  }
  function chooseCity() {
    ++cityEpoch;
    openEditor('选择拍摄城市', '<p class="hint">用于日历图标与当日行程提醒，不会申请手机定位。</p><div class="weather-city-search"><input id="weather-city-query" aria-label="城市或区县名称" placeholder="输入城市、区县或六位城市编码" maxlength="40"><button type="button" class="button" data-weather-search>查找城市</button></div><div id="weather-city-results" aria-live="polite"></div>', null, '', true);
  }
  function manageRecords(offset = 0) {
    const records = Object.values(getState()?.settings?.weatherRecords || {}).sort((a,b) => b.date.localeCompare(a.date) || a.city.localeCompare(b.city));
    offset = Math.max(0, Math.min(offset, Math.max(0, Math.floor((records.length - 1) / 20) * 20)));
    openEditor('天气记录', `<p class="hint">共 ${records.length} 条；按日期从新到旧。摄影师仅可删除本人记录。</p>${records.slice(offset,offset+20).map(r => `<article class="card"><strong>${esc(r.date)} · ${esc(r.cityName || r.city)}</strong><p class="preserve">${esc(r.summary)}</p>${canEditRecord(r) ? `<button type="button" class="button small" data-weather-delete="${esc(r.date)}" data-record-city="${esc(r.city)}" data-record-city-name="${esc(r.cityName || r.city)}">删除记录</button>` : ''}</article>`).join('') || '<p>暂无天气记录。</p>'}<div class="card-actions">${offset > 0 ? `<button type="button" class="button" data-weather-manage="${offset-20}">上一页</button>` : ''}${offset+20 < records.length ? `<button type="button" class="button" data-weather-manage="${offset+20}">下一页</button>` : ''}</div>`, null, '', true);
  }
  function configure() {
    openEditor('配置天气与地点搜索', `<p class="hint">使用高德开放平台的 Web 服务 Key，按需开通天气查询、行政区域查询和地点搜索权限。天气与地点搜索共用此服务端Key，与地图显示的Web端JS Key分开。数据来自城市气象报告，不是拍摄点实测。</p><p><a href="https://console.amap.com/dev/key/app" target="_blank" rel="noopener noreferrer">前往高德控制台申请 Web 服务 Key ↗</a></p><div class="form-grid">${field('Web 服务 Key', input('weatherKey', getState()?.weatherKey || '', 'text', 'autocomplete="off" maxlength="128"'), true, '显示已保存原值，仅管理员可查看；留空保留现有 Key，不进入通知和业务备份。')}<label class="staff-choice full"><input type="checkbox" name="clearWeatherKey" value="1">清除Web服务Key（在线天气和地点搜索均停用）</label></div>`, async data => {
      await api('settings', 'PATCH', { weatherKey: data.get('weatherKey'), clearWeatherKey: data.has('clearWeatherKey') });
      configured = null; cache.clear();
    });
  }
  function editRecord(day, data) {
    if (!city || !canEditRecord(record(day)) || day > today()) return;
    const selectedCity = { ...city }, existing = record(day);
    // Never fill a historical day with today's weather or save a forecast as an observation.
    const current = data?.current, fresh = current?.reporttime?.slice(0, 10) === day && day === today();
    const initial = existing?.summary || (fresh ? weatherSummary(current) + '（高德报告 ' + current.reporttime + '）' : '');
    openEditor(`记录天气 · ${day} · ${selectedCity.name}`, `<p class="hint">${fresh ? '已带入当天实况，请按拍摄现场核对后保存。' : '请填写这一天的实际天气；预报不会作为实况自动保存。'} 保存后独立于在线预报保留，可再次编辑。</p>${field('当天天气情况', textarea('summary', initial, 500), true)}`, async form => {
      await api('weather-record', 'POST', { date: day, city: selectedCity.adcode, cityName: selectedCity.name, summary: form.get('summary') });
    });
  }
  document.addEventListener('click', async event => {
    const el = event.target.closest('button'); if (!el || getBusy()) return;
    try {
      if (el.hasAttribute('data-weather-config') && admin()) { configure(); return; }
      if (el.hasAttribute('data-weather-manage') && canRecord()) { manageRecords(Number(el.dataset.weatherManage) || 0); return; }
      if (el.hasAttribute('data-weather-location')) { chooseCity(); return; }
      if (el.hasAttribute('data-weather-search')) {
        const query = document.querySelector('#weather-city-query')?.value.trim(), results = document.querySelector('#weather-city-results');
        if (!query || !results) return;
        const epoch = cityEpoch;
        el.disabled = true;
        try {
          const cities = /^\d{6}$/.test(query) ? [{ adcode: query, name: query }] : (await api('weather/cities?q=' + encodeURIComponent(query))).cities;
          if (epoch !== cityEpoch || !results.isConnected) return;
          results.innerHTML = cities.length ? cities.map(v => `<button type="button" class="button small" data-weather-city="${esc(v.adcode)}" data-city-name="${esc(v.name)}">${esc(v.name)} · ${esc(v.adcode)}</button>`).join(' ') : '<p class="hint">未找到城市，请输入完整城市或区县名称。</p>';
        } finally { el.disabled = false; }
        return;
      }
      if (el.hasAttribute('data-weather-city')) {
        if (!/^\d{6}$/.test(el.dataset.weatherCity)) return;
        city = { adcode: el.dataset.weatherCity, name: el.dataset.cityName };
        try { localStorage.setItem('lumotionflow-weather-city', JSON.stringify(city)); } catch {}
        ++cityEpoch;
        const results = document.querySelector('#weather-city-results');
        if (results) results.innerHTML = `<p class="hint">已选择 ${esc(city.name)}。关闭后可在当天行程查看。</p>`;
        const query = document.querySelector('#weather-city-query');
        if (query) query.value = city.name;
        await refresh(); return;
      }
      if (el.hasAttribute('data-weather-delete') && (city || el.dataset.recordCity) && canRecord()) {
        const day = el.dataset.weatherDelete, selectedCity = el.dataset.recordCity ? {adcode:el.dataset.recordCity, name:el.dataset.recordCityName} : {...city};
        openEditor('删除天气记录', `<p>将删除 ${esc(day)} · ${esc(selectedCity.name)} 的手动天气记录。请先确认已备份；摄影师仅可删除本人记录。</p>${field('输入日期确认删除', input('confirm', '', 'text', 'required'), true)}`, async form => {
          await api('weather-record/delete', 'POST', {date:day, city:selectedCity.adcode, confirm:form.get('confirm')});
        }); return;
      }
      if (el.hasAttribute('data-weather-record')) { editRecord(el.dataset.weatherRecord, city && cache.get(city.adcode)?.data); return; }
      if (el.hasAttribute('data-weather-refresh') && city) {
        el.disabled = true;
        try { await refresh(true); }
        finally { el.disabled = false; }
      }
    } catch (e) { toast(e.message); }
  });
  return { icon, inline, refresh, settingsHTML };
}
