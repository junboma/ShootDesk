import { editableFields, mergeChanges, sameValue } from './editing.js';
import { deliveryNames } from './booking-view.js';
import {workRoleNames,roleLabel,canRunBusiness} from './people.js';

const labels = { businessAccess:'独立业务权限', workRoles:'工作身份', body:'合同正文',fields:'合同填写字段',totalCents:'合同总价',pricingKnown:'是否已确认总价',advanceCents:'约定预付款 / 定金',advanceType:'款项性质',promotion:'作品展示授权',signatureNote:'签署记录',
  notificationProvider: '通知服务商与启用状态', notificationEnabled: '启用通知', deadlines:'交付与收款提醒', deliveryStatus: '交付阶段', preparation: '拍前需求与参考图', checklist: '执行清单', source: '客户来源',
  title: '名称 / 主题', name: '姓名 / 名称', photographerId: '业务主导人', customerId: '客户', start: '开始时间', end: '结束时间', kind: '类型', status: '状态', makeupArtistId: '化妆师', assistantIds: '协作人员', category: '分类', location: '地点', locationPoint: '地图位置', notes: '备注', crewNotes: '协作工作备注', costs: '其他成本', pricing: '报价', wechat: '微信', phone: '手机号', avatar: '头像', referenceImages: '备注图片', billing: '计费方式', priceCents: '价格', includedPhotos: '精修张数', originalPhotos: '底片张数', extraPhotoPriceCents: '加片单价', durationMinutes: '拍摄时长', published: '上架状态', description: '介绍', serviceNotes: '补充说明', notices: '注意事项', cover: '封面', username: '人员标识', role: '管理权限与工作身份', active: '启用状态', color: '日程颜色', availability: '可约排班', path: '文件夹', url: '相册链接', tags: '标签', purpose: '可见范围', bookingId: '关联预约', shotAt: '拍摄时间', files: '精选照片', feishuUrl: '飞书文档链接', galleryRoot: '客片根目录', amapKey: '地图 Key', amapCity: '默认城市'
};
const collections = { contracts:'合同',contractTemplates:'合同模板', bookings: '预约', customers: '客户', packages: '套餐', members: '人员', media: '客片', payments: '收退款', shares: '分享链接' };

export function planWrite({ route, method, payload, baseline, latest }) {
  const [group, id] = route.split('?')[0].split('/');
  // Collaboration business commands validate their own task/request version;
  // draft creation has a stable idempotency key. Unrelated global writes may retry.
  if(group==='staff' && method==='POST' && (payload.version || (payload.action==='request-draft'&&payload.requestId)))return {payload:structuredClone(payload),changes:[]};
  if(group==='settings' && method==='PATCH' && Object.keys(payload).length===1 && Object.hasOwn(payload,'feishuAppConfig')) {
    const before=baseline.feishuApp?.configRevision, current=latest.feishuApp?.configRevision;
    if(typeof before==='string' && before && before===current)return {payload:structuredClone(payload),changes:[]};
    const error=new Error('飞书应用配置已变化或无法核对版本，当前输入已保留。请关闭后重新打开配置，核对后再保存。');
    error.feishuConfigChanged=true;
    throw error;
  }
  const notificationKeys=['notificationProvider','notificationEnabled','notificationWebhook','notificationSecret','clearNotification','feishuWebhook','feishuSecret','clearFeishuWebhook'];
  if(group==='settings' && method==='PATCH' && Object.keys(payload).every(key=>notificationKeys.includes(key)) && Object.keys(payload).some(key=>!['notificationProvider','notificationEnabled'].includes(key))) {
    const before=baseline.notification?.configRevision,current=latest.notification?.configRevision;
    if(typeof before==='string' && before && before===current &&
       sameValue(baseline.settings?.notificationProvider,latest.settings?.notificationProvider) &&
       sameValue(baseline.settings?.notificationEnabled,latest.settings?.notificationEnabled))return {payload:structuredClone(payload),changes:[]};
    const error=new Error('通知机器人配置已变化或无法核对版本，当前输入已保留。请关闭后重新打开配置，核对后再保存。');
    error.notificationConfigChanged=true;
    throw error;
  }
  // This endpoint also checks the day's exact version and request id. It can
  // retry an unrelated revision without adding the same income twice.
  if(group==='daily-income' && method==='POST' && !id && payload.requestId)return {payload:structuredClone(payload),changes:[]};
  // Retrying a Blob is safe only while its chosen destination stays unchanged.
  if(group==='gallery-files' && method==='POST' && payload.action==='upload') {
    const before=payload.media?baseline.media?.find(row=>row.id===payload.media):null;
    const current=payload.media?latest.media?.find(row=>row.id===payload.media):null;
    if(!baseline.settings?.galleryRoot || baseline.settings.galleryRoot!==latest.settings?.galleryRoot ||
       (payload.media && (!before || !current || before.kind!==current.kind || before.path!==current.path || !sameValue(before.files,current.files)))) {
      throw new Error('客片目录或照片范围已变更，请重新选择上传位置；已上传照片保留在原目录');
    }
    return {payload:structuredClone(payload),changes:[]};
  }
  if (group==='bookings' && payload.quickReceipt) return null;
  if (method === 'PATCH' && editableFields[group]) {
	// Secrets are deliberately absent from snapshots, so overlap cannot be compared safely.
	if (group === 'settings' && Object.keys(payload).some(key => !editableFields.settings.includes(key))) return null;
    const before = group === 'settings' ? baseline.settings : baseline[group]?.find(row => row.id === id);
    const current = group === 'settings' ? latest.settings : latest[group]?.find(row => row.id === id);
    if (!before || !current) throw new Error('这条记录已删除或当前账号已无权查看。当前表单仍保留，请关闭后检查最新数据。');
    if (Object.hasOwn(payload, 'action')) return null;
    return mergeChanges(before, current, payload, editableFields[group]);
  }
  if (method === 'POST' && !id && collections[group]) return { payload: structuredClone(payload), changes: [] };
  return null;
}

export function describeValue(key, value, latest) {
  if(key==='role' && value && typeof value==='object')return roleLabel(value)+' · 独立业务：'+(canRunBusiness(value)?'允许':'仅协作');
  if(key==='workRoles')return (value||[]).map(role=>workRoleNames[role]||role).join('、')||'无工作身份';
  if (key === 'costs') return (value || []).map(row => `${row.category} · ¥${(row.amountCents/100).toFixed(2)} · ${row.status === 'paid' ? '已付' : '待付'}${row.payee ? ' · ' + row.payee : ''}${row.notes ? ' · ' + row.notes : ''}`).join('；') || '尚无成本';
  if (key === 'preparation') return `${value?.requirements || '未填写需求'} · ${value?.referenceImages?.length || 0} 张参考图${value?.referenceImages?.length ? '：' + value.referenceImages.map(ref => ref.caption || '无说明').join('；') : ''}`;
  if (key === 'checklist') return (value || []).map(row => `${row.done ? '✓' : '○'} ${row.text}`).join('；') || '尚无项目';
  if(key==='deadlines')return `交付：${value?.deliveryDate || '未设置'} · 收款：${value?.paymentDate || '未设置'} · ${value?.advanceDays==='off'?'提醒关闭':'提前 '+(value?.advanceDays || '3')+' 天'}`;
  if (key === 'deliveryStatus') return deliveryNames[value || 'untracked'] || value;
  if (value == null || value === '') return '未填写';
  if (key === 'location' && typeof value === 'object') return [value.location || '未填写地址', value.locationPoint ? describeValue('locationPoint', value.locationPoint, latest) : '无地图坐标'].join(' · ');
  if (key === 'start' && typeof value === 'object') return `${value.start} — ${value.end}`;
  if (['avatar', 'cover', 'referenceImages'].includes(key)) return Array.isArray(value) ? `${value.length} 张图片` : '已设置图片';
  if (key === 'files') return `${value.length} 张照片`;
  if (key.endsWith('Cents')) return `¥${(Number(value) / 100).toFixed(2)}`;
  if (key === 'pricing') return value.mode === 'none' ? '暂不计费' : value.mode === 'mutual' ? '互勉' : [value.packageName, value.totalCents == null ? '' : `¥${(value.totalCents / 100).toFixed(2)}`, value.quantity ? `${value.quantity} 张` : '', value.unitPriceCents == null ? '' : `单价 ¥${(value.unitPriceCents / 100).toFixed(2)}`, value.extraPhotos ? `加片 ${value.extraPhotos} 张` : '', value.extraPhotoPriceCents == null ? '' : `加片单价 ¥${(value.extraPhotoPriceCents / 100).toFixed(2)}`].filter(Boolean).join(' · ') || '报价已调整';
  if (key === 'availability') {
    const ranges = slots => slots.map(s => `${s.start}–${s.end}`).join('、') || '休息';
    return [value.mode === 'dates' ? '自由排班' : '每周固定', ...Object.entries(value.weekly || {}).filter(([, s]) => s.length).map(([d, s]) => `周${'日一二三四五六'[d]} ${ranges(s)}`), ...(value.overrides || []).map(o => `${o.date} ${ranges(o.slots)}`)].join('；');
  }
  if (key === 'locationPoint') return [value.name || value.address, `${value.lng}, ${value.lat}`].filter(Boolean).join(' · ');
  if (key.endsWith('Id')) return [...(latest.members || []), ...(latest.customers || []), ...(latest.bookings || [])].find(row => row.id === value)?.name || latest.bookings?.find(row => row.id === value)?.title || String(value);
  if (key === 'assistantIds') return value.map(id => latest.members.find(row => row.id === id)?.name || id).join('、') || '未分配';
  if (typeof value === 'boolean') return value ? '是' : '否';
  const words = { pending: '待确认', confirmed: '已确认', completed: '已完成', cancelled: '已取消', shoot: '拍摄', block: '休息', package: '固定套餐', per_photo: '按张计费', client: '按客片权限', sample: '工作室共享', admin: '管理员', coordinator: '统筹', photographer: '摄影师', makeup: '化妆师', assistant: '助理' };
  return typeof value === 'string' ? words[value] || value : Array.isArray(value) ? value.join('、') : JSON.stringify(value);
}

function otherUpdates(baseline, latest, esc) {
  const updates = [];
  for (const [key, label] of Object.entries(collections)) {
    const old = new Map((baseline[key] || []).map(row => [row.id, row]));
    for (const row of latest[key] || []) {
      const previous = old.get(row.id); old.delete(row.id);
      if (!sameValue(previous, row)) updates.push(`${label}「${row.title || row.name || row.date || '记录'}」${previous ? '已更新' : '已新增'}`);
    }
    for (const row of old.values()) updates.push(`${label}「${row.title || row.name || row.date || '记录'}」已移除或不再可见`);
  }
  if (!sameValue(baseline.settings, latest.settings)) updates.push('工作室设置已更新');
  return updates.length ? `<details class="conflict-summary"><summary>查看本次团队更新（${updates.length} 项）</summary><ul>${updates.slice(0, 30).map(text => `<li>${esc(text)}</li>`).join('')}</ul>${updates.length > 30 ? '<p>仅列出前 30 项。</p>' : ''}</details>` : '';
}

export async function resolveConflict(request, esc) {
  const plan = planWrite(request);
  if (!plan) throw new Error('尚未保存：其他操作更新了相关数据。填写内容已保留，请关闭窗口后重新打开，核对最新设置再保存。');
  // Retry with the latest global revision when no field needs a decision.
  // The server still validates record versions, permissions and all amounts.
  if (!plan.changes.some(change => change.overlap)) return structuredClone(plan.payload);
  const { baseline, latest } = request;
  const dialog = document.querySelector('#write-conflict'), form = document.querySelector('#conflict-form');
  const value = (key, v) => esc(String(describeValue(key, v, latest)).slice(0, 1600));
  document.querySelector('#conflict-body').innerHTML = `${plan.changes.length ? '<p>未修改的字段会沿用最新值。双方都修改过的字段，请选择要保留的内容。</p>' : '<div class="banner info">你的表单内容已保留。请核对团队更新，确认后继续提交；系统会再次检查权限、档期和金额。</div>'}${plan.changes.map((c, i) => `<section class="conflict-field"><h3>${esc(labels[c.key] || c.key)}</h3><div class="conflict-values"><div><small>打开时</small><p>${value(c.key, c.before)}</p></div><div><small>团队最新</small><p>${value(c.key, c.latest)}</p></div><div><small>我的填写</small><p>${value(c.key, c.mine)}</p></div></div>${c.overlap ? `<label class="field">保留哪一版<select name="choice-${i}" required><option value="">请选择…</option><option value="latest">使用团队最新内容</option><option value="mine">保留我的填写</option></select></label>` : '<p class="conflict-preserved">保存时沿用团队最新内容</p>'}</section>`).join('')}${otherUpdates(baseline, latest, esc)}`;
  return new Promise(resolve => {
    let finished=false;
    const finish = result => {
      if(finished)return;finished=true;
      form.removeEventListener('submit', submit); dialog.removeEventListener('cancel', cancel);
      dialog.removeEventListener('close', closed);
      document.querySelector('#conflict-cancel').removeEventListener('click', cancel);
      dialog.close(); resolve(result);
    };
    const cancel = event => { event.preventDefault(); finish(null); };
    const closed = () => {if(!dialog.open)finish(null);};
    const submit = event => {
      event.preventDefault();
      const data = new FormData(form), payload = structuredClone(plan.payload);
      plan.changes.forEach((change, i) => {
        if (change.overlap) {
          const chosen = data.get(`choice-${i}`) === 'mine' ? change.mine : change.latest;
          if (change.keys) { for (const key of change.keys) if (Object.hasOwn(payload, key)) payload[key] = chosen[key]; }
          else payload[change.key] = chosen;
        }
      });
      finish(payload);
    };
    form.addEventListener('submit', submit); dialog.addEventListener('cancel', cancel);dialog.addEventListener('close',closed);
    document.querySelector('#conflict-cancel').addEventListener('click', cancel);
    dialog.showModal();
  });
}
