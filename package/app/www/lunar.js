// A Gregorian date key is already a Beijing calendar day; avoid device timezone shifts.
let formatter;
try {
  const candidate = new Intl.DateTimeFormat('zh-CN-u-ca-chinese', { month: 'long', day: 'numeric', timeZone: 'UTC' });
  if (candidate.resolvedOptions().calendar === 'chinese') formatter = candidate;
} catch { /* Older WebViews can still use the Gregorian calendar. */ }
export const lunarSupported = !!formatter;
const festivals = { '正月-1': '春节', '正月-15': '元宵节', '二月-2': '龙抬头', '五月-5': '端午节', '七月-7': '七夕', '七月-15': '中元节', '八月-15': '中秋节', '九月-9': '重阳节', '腊月-8': '腊八节' };
const cache = new Map();
function parts(date) {
  const values = Object.fromEntries(formatter.formatToParts(date).map(p => [p.type, p.value]));
  return { month: values.month, day: Number(values.day) };
}
export function lunarDate(day) {
  if (!formatter || !/^\d{4}-\d{2}-\d{2}$/.test(day)) return null;
  if (cache.has(day)) return cache.get(day);
  const date = new Date(day + 'T00:00:00Z');
  if (!Number.isFinite(date.getTime()) || date.toISOString().slice(0, 10) !== day) return null;
  const { month, day: n } = parts(date);
  if (!month || !Number.isInteger(n) || n < 1 || n > 30) return null;
  const digits = '一二三四五六七八九';
  const label = n < 10 ? '初' + digits[n - 1] : n === 10 ? '初十' : n < 20 ? '十' + digits[n - 11] : n === 20 ? '二十' : n < 30 ? '廿' + digits[n - 21] : '三十';
  let festival = festivals[`${month}-${n}`] || '';
  if (!month.startsWith('闰') && n >= 29) {
    date.setUTCDate(date.getUTCDate() + 1);
    const next = parts(date);
    if (next.month === '正月' && next.day === 1) festival = '除夕';
  }
  const result = { label: festival || (n === 1 ? month : label), full: `${month}${label}${festival ? ' · ' + festival : ''}`, festival };
  if (cache.size >= 512) cache.clear();
  cache.set(day, result);
  return result;
}
