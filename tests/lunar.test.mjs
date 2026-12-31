import test from 'node:test';
import assert from 'node:assert/strict';
import { lunarDate, lunarSupported } from '../package/app/www/lunar.js';
import { mobileCalendarHTML } from '../package/app/www/mobile.js';
import { weatherSummary, forecastSummary } from '../package/app/www/weather.js';

test('农历显示春节、端午、中秋，除夕兼容二十九日', () => {
  assert.ok(lunarSupported);
  for (const [date, name] of [['2026-02-16','除夕'],['2026-02-17','春节'],['2026-06-19','端午节'],['2026-09-25','中秋节'],['2025-01-07','腊八节']]) assert.equal(lunarDate(date).festival, name);
  assert.equal(lunarDate('2026-02-16').full,'腊月廿九 · 除夕');
  assert.equal(lunarDate('2025-07-25').label,'闰六月');
  assert.equal(lunarDate('2025-08-01').festival,'');
  assert.equal(lunarDate('2026-02-30'),null);
  assert.equal(lunarDate('invalid'),null);
});

test('农历与节日默认显示，并保留日期与右侧单数', () => {
  const props={anchor:'2026-02-17',selected:'2026-02-17',today:'2026-02-17',rows:[{start:'2026-02-17T09:00'}],availability:()=>({kind:'available',label:'可预约'}),agenda:'安排',esc:String,canCreate:true};
  const on=mobileCalendarHTML(props);
  assert.match(on,/is-festival[^>]*>春节/);
  assert.ok(on.includes('phone-order-count has-booking">1单'));
  assert.ok(on.includes('data-mobile-day="2026-02-17" aria-pressed="true"'));
  assert.ok(on.includes('农历正月初一 · 春节'));
});

test('天气摘要明确区分实况与昼夜预报字段，兼容零度',()=>{
 assert.equal(weatherSummary({weather:'阴',temperature:'0',winddirection:'北',windpower:'≤3',humidity:'0'}),'阴 · 0℃ · 北风 ≤3级 · 湿度 0%');
 assert.equal(forecastSummary({dayweather:'晴',nightweather:'阴',daytemp:'8',nighttemp:'0'}),'晴 / 阴 · 0～8℃');
});
