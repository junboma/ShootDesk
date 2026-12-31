export const escapeHTML = value => String(value ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const esc=escapeHTML;
export function empty(title, description, action = '') { return `<div class="empty"><span class="empty-icon">◌</span><h3>${title}</h3><p>${description}</p>${action}</div>`; }
export function button(action, label, style = '') { return `<button type="button" class="button ${style}" data-action="${action}">${label}</button>`; }
export function field(label, control, full = false, hint = '') { return `<label class="field ${full ? 'full' : ''}"><span>${label}</span>${control}${hint ? `<span class="hint">${hint}</span>` : ''}</label>`; }
export function input(key, value = '', type = 'text', extra = '') { return `<input name="${key}" type="${type}" value="${esc(value)}" ${extra}>`; }
export function select(key, value, choices, extra = '') { return `<select name="${key}" ${extra}>${choices.map(([k, v]) => `<option value="${esc(k)}" ${k === value ? 'selected' : ''}>${esc(v)}</option>`).join('')}</select>`; }
export function textarea(key, value = '', max = 2000) { return `<textarea name="${key}" maxlength="${max}">${esc(value)}</textarea>`; }
