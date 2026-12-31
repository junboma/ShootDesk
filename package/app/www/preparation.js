export const clientConfirmationNames = { pending: '待与客户确认', recorded: '已沟通确认 · 手工登记', outdated: '安排已更新 · 需重新确认' };
export const commonChecklist = ['确认集合地点与时间', '检查相机、电池与存储卡', '核对服装、妆造与道具', '完成约定镜头与合影', '备份照片并告知交付安排'];
export function detailInfoHTML(label,text,esc){
 return `<details class="detail-info"><summary aria-label="${esc(label)}说明" title="${esc(label)}说明"><span aria-hidden="true">i</span></summary><div class="detail-info-content" role="note">${esc(text)}</div></details>`;
}
const imageURL = (id, ref) => `/app/lumotionflow/api/booking-images/${encodeURIComponent(id)}/${encodeURIComponent(ref.id)}`;

export function parseChecklist(text, previous = []) {
  const lines = text.split(/\r?\n/).map(line => line.trim()).filter(Boolean);
  if (lines.length > 40) throw new Error('执行清单最多 40 项');
  if (lines.some(line => line.length > 200)) throw new Error('每项清单最多 200 字');
  const available = [...previous];
  return lines.map(line => {
    const i = available.findIndex(row => row.text === line);
    if (i >= 0) return { ...available.splice(i, 1)[0] };
    return { id: `task-${globalThis.crypto?.randomUUID?.() || Date.now().toString(36) + '-' + Math.random().toString(36).slice(2)}`, text: line, done: false };
  });
}

function referenceGridHTML(id, refs, esc, version = false) {
  return `<div class="shoot-reference-grid">${refs.map((ref, i) => `<button type="button" data-plan-image="${i}" data-plan-booking="${esc(id)}" ${version ? 'data-plan-version' : ''} aria-label="查看参考图 ${i + 1}${ref.caption ? '：' + esc(ref.caption) : ''}"><img loading="lazy" decoding="async" src="${esc(imageURL(id, ref))}" alt="${esc(ref.caption || '拍摄参考图 ' + (i + 1))}"><span>${esc(ref.caption || '参考图 ' + (i + 1))}</span></button>`).join('')}</div>`;
}

export function preparationHTML(b, esc) {
  if (!b.editable || b.kind !== 'shoot') return '';
  const plan = b.preparation || {}, refs = plan.referenceImages || [], tasks = b.checklist || [];
  const confirmation = b.clientConfirmation || { status: 'pending' }, done = tasks.filter(row => row.done).length;
  return `<section class="booking-detail-section shoot-preparation"><div class="booking-section-title"><div class="booking-title-label"><h3>拍前准备</h3>${detailInfoHTML('拍前准备','由工作人员登记沟通结果，不代表客户在线提交。安排或需求变更后需重新确认。',esc)}</div><button type="button" class="link-button" data-plan-booking="${esc(b.id)}">编辑需求 / 参考图 ›</button></div><p class="preserve">${esc(plan.requirements || '未填写拍前需求')}</p>${refs.length ? referenceGridHTML(b.id, refs, esc) : ''}<div class="client-confirmation ${confirmation.status === 'outdated' ? 'needs-review' : ''}"><strong>${esc(clientConfirmationNames[confirmation.status] || clientConfirmationNames.pending)}</strong><p class="hint">${esc(confirmation.recordedBy || '')}${confirmation.recordedAt ? ' · ' + esc(new Intl.DateTimeFormat('zh-CN', {timeZone:'Asia/Shanghai',dateStyle:'short',timeStyle:'short'}).format(new Date(confirmation.recordedAt))) : ''}${confirmation.note ? '<br>' + esc(confirmation.note) : ''}</p><div class="preparation-actions">${b.status !== 'cancelled' ? `<button type="button" class="button small" data-client-confirmation="${esc(b.id)}">${confirmation.status === 'recorded' ? '调整确认记录' : '登记沟通确认'}</button>` : ''}${confirmation.snapshot ? `<button type="button" class="link-button" data-confirmation-version="${esc(b.id)}">查看上次确认内容 ›</button>` : ''}</div></div></section><section class="booking-detail-section"><div class="booking-section-title"><div class="booking-title-label"><h3>执行清单 <small>${done} / ${tasks.length}</small></h3>${detailInfoHTML('执行清单','器材、流程与必拍镜头按项记录，现场逐项完成。',esc)}</div><button type="button" class="link-button" data-checklist-booking="${esc(b.id)}">${tasks.length ? '打开勾选 ›' : '添加清单 ›'}</button></div>${tasks.length ? `<progress class="checklist-progress" value="${done}" max="${tasks.length}" aria-label="已完成 ${done} 项，共 ${tasks.length} 项"></progress><ul class="checklist-summary">${tasks.slice(0, 5).map(row => `<li class="${row.done ? 'done' : ''}"><span aria-hidden="true">${row.done ? '✓' : '○'}</span>${esc(row.text)}</li>`).join('')}</ul>${tasks.length > 5 ? `<p class="hint">还有 ${tasks.length - 5} 项，打开清单查看。</p>` : ''}` : '<p class="hint">暂无清单</p>'}</section>`;
}

export function createPreparation(ctx) {
  const { api, openEditor, field, select, textarea, esc, imageControls, name, customer, money } = ctx;
  const back = b => `<button type="button" class="button small" data-booking="${esc(b.id)}">返回详情</button>`;
  const allowed = b => b?.editable && b.kind === 'shoot';
  function planSummary(b, version = false, bookingId = b.id) {
    const plan = b.preparation || {}, refs = plan.referenceImages || [];
    return `<section class="booking-detail-section confirmation-review"><dl><div><dt>日期</dt><dd>${esc(b.start.replace('T', ' '))} – ${esc(b.end.slice(11))}</dd></div><div><dt>地点</dt><dd>${esc(b.location || '未填写')}</dd></div><div><dt>摄影师</dt><dd>${esc(name(b.photographerId))}</dd></div><div><dt>约定金额</dt><dd>${!b.pricing || b.pricing.mode === 'none' ? '未报价' : b.pricing.mode === 'mutual' ? '互勉 · 无费用' : esc(money(b.pricing.totalCents))}</dd></div></dl><details ${version ? 'open' : ''}><summary>拍前需求与参考图 · ${refs.length} 张</summary><p class="preserve">${esc(plan.requirements || '未填写拍前需求')}</p>${referenceGridHTML(bookingId, refs, esc, version)}</details></section>`;
  }

  function planEditor(b) {
    if (!allowed(b)) return;
    let readImages;
    openEditor('拍前需求与参考图', `<p class="hint">${esc(b.title)} · 仅本预约摄影师与管理人员可见</p><div class="shoot-plan-editor">${field('拍摄需求与准备说明', textarea('requirements', b.preparation?.requirements || '', 4000), true, '记录风格、服装道具、集合要求和需要特别留意的事项。')}<div class="field full"><span>拍摄参考图</span><div id="image-controls"></div></div></div><p class="hint">需求或参考图修改后，已登记的客户确认会提示重新核对。</p>`, async data => {
      await api('bookings/' + b.id, 'PATCH', { ...b, preparation: { requirements: data.get('requirements'), referenceImages: readImages().referenceImages } });
    }, back(b));
    readImages = imageControls({ booking: b, refs: b.preparation?.referenceImages || [] });
  }

  function checklistEditor(b, edit = !b?.checklist?.length) {
    if (!allowed(b)) return;
    const tasks = b.checklist || [];
    const rows = edit ? `<div class="checklist-text-editor">${field('执行项目 · 每行一项', textarea('tasks', tasks.map(row => row.text).join('\n'), 8400), true, '最多 40 项，每项 200 字。可调整行顺序；文字未变的项目保留勾选，新增或改写的项目重新待办。')}<button type="button" class="button small" id="add-common-checklist">＋ 添加常用拍摄清单</button></div>` : `<p class="hint">勾选后点击底部“保存”，统一记录本次进度。</p><div class="shoot-checklist">${tasks.map(row => `<label><input type="checkbox" name="done" value="${esc(row.id)}" ${row.done ? 'checked' : ''}><span>${esc(row.text)}</span></label>`).join('')}</div>`;
    openEditor(edit ? '编辑执行清单' : '现场执行清单', `<p>${esc(b.title)}</p>${rows}`, async data => {
      const done = new Set(data.getAll('done'));
      const checklist = edit ? parseChecklist(data.get('tasks'), tasks) : tasks.map(row => ({ ...row, done: done.has(row.id) }));
      await api('bookings/' + b.id, 'PATCH', { ...b, checklist });
    }, `${back(b)} ${!edit ? `<button type="button" class="button small" data-edit-checklist="${esc(b.id)}">修改项目 / 顺序</button>` : ''}`);
    document.querySelector('#add-common-checklist')?.addEventListener('click', () => {
      const area = document.querySelector('[name=tasks]'), lines = area.value.split(/\r?\n/).map(line => line.trim()).filter(Boolean);
      area.value = [...lines, ...commonChecklist.filter(line => !lines.includes(line))].join('\n');
      area.dispatchEvent(new Event('input', { bubbles: true }));
    });
  }

  function confirmationEditor(b) {
    if (!allowed(b) || b.status === 'cancelled') return;
    if (!b.customerId) {
      openEditor('请先关联客户', '<p>登记拍前确认前，请先在“编辑预约”中关联本次拍摄的客户。</p>', null, `<button type="button" class="button primary" data-edit-booking="${esc(b.id)}">编辑预约</button>`, true);
      return;
    }
    openEditor('登记拍前沟通结果', `<p>${esc(b.title)} · ${esc(customer(b.customerId)?.name || '关联客户')}</p><div class="banner info">请先与客户核对以下安排，再手工登记。本操作不发送消息，也不表示客户本人在线签署。</div><div class="booking-detail">${planSummary(b)}</div>${field('沟通结果', select('confirmed', 'true', [['true','已与客户沟通确认（手工登记）'],['false','恢复为待确认']]), true)}${field('沟通备注', textarea('note', '', 500), true, '例如：通过微信确认，客户同意当前风格与服装安排。')}`, async data => {
      await api('bookings/' + b.id, 'PATCH', { action: 'client-confirmation', confirmed: data.get('confirmed') === 'true', note: data.get('note') });
    }, back(b));
  }

  function confirmationVersion(b) {
    if (!allowed(b) || !b.clientConfirmation?.snapshot) return;
    const s = b.clientConfirmation.snapshot;
    openEditor('上次确认的拍前内容', `<div class="booking-detail"><div class="banner info">这是最近一次手工登记时保存的内容。当前安排请以预约详情为准。</div><h3>${esc(s.title)}</h3><p>客户：${esc(customer(s.customerId)?.name || '原关联客户')}</p>${planSummary(s, true, b.id)}</div>`, null, back(b), true);
  }

  function imagePreview(b, index, version) {
    if (!allowed(b)) return;
    const refs = (version ? b.clientConfirmation?.snapshot?.preparation : b.preparation)?.referenceImages || [], ref = refs[index];
    if (!ref) return;
    openEditor('拍摄参考图', `<figure class="shoot-reference-preview"><img src="${esc(imageURL(b.id, ref))}" alt="${esc(ref.caption || '拍摄参考图')}"><figcaption>${esc(ref.caption || '拍摄参考图')}</figcaption></figure>`, null, version ? `<button type="button" class="button small" data-confirmation-version="${esc(b.id)}">返回确认版本</button>` : back(b), true);
  }
  return { planEditor, checklistEditor, confirmationEditor, confirmationVersion, imagePreview };
}
