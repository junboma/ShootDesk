// Keep the draft's revision fixed until the write succeeds. A newer page
// snapshot must never silently authorize an older form to overwrite it.
export const editableFields = {
 contracts:['title','kind','body','fields','bookingId','customerId','totalCents','pricingKnown','advanceCents','advanceType','promotion','status','signatureNote'],
 contractTemplates:['title','kind','body','fields','totalCents','pricingKnown','advanceCents','advanceType','promotion'],
  bookings: ['title', 'photographerId', 'customerId', 'start', 'end', 'kind', 'status', 'deliveryStatus', 'deadlines', 'preparation', 'checklist', 'makeupArtistId', 'assistantIds', 'category', 'serviceTypes', 'location', 'locationPoint', 'notes', 'crewNotes', 'pricing', 'costs'],
  customers: ['name', 'wechat', 'phone', 'source', 'tags', 'labelColors', 'shootingPreferences', 'visualStyles', 'shootingRestrictions', 'serviceTags', 'deliveryRequirements', 'notes', 'avatar', 'referenceImages'],
  packages: ['name', 'billing', 'priceCents', 'includedPhotos', 'originalPhotos', 'extraPhotoPriceCents', 'durationMinutes', 'published', 'description', 'serviceNotes', 'notices', 'cover', 'feishuUrl'],
  members: ['name', 'username', 'role', 'workRoles', 'businessAccess', 'active', 'color', 'availability'],
  media: ['title', 'path', 'url', 'category', 'tags', 'purpose', 'bookingId', 'photographerId', 'customerId', 'makeupArtistId', 'assistantIds', 'location', 'locationPoint', 'shotAt', 'notes', 'files', 'kind'],
  settings: ['galleryRoot', 'amapKey', 'amapCity', 'notificationEnabled', 'notificationProvider']
};

function normalized(value) {
  if (Array.isArray(value)) return value.map(normalized);
  if (value && typeof value === 'object') return Object.fromEntries(Object.keys(value).sort().map(key => [key, normalized(value[key])]));
  return value ?? null;
}

export const sameValue = (a, b) => JSON.stringify(normalized(a)) === JSON.stringify(normalized(b));

export function mergeChanges(before, latest, draft, keys) {
  const payload = structuredClone(draft), changes = [];
  const remaining = new Set(keys), units = [];
  // Address/coordinates and start/end describe one decision. Choosing their
  // halves independently could produce navigation to an unrelated location.
  for (const bundle of [['location', 'locationPoint'], ['start', 'end'], ['notificationProvider', 'notificationEnabled'], ['role','workRoles','businessAccess']]) {
    if (bundle.every(key => remaining.has(key))) { units.push(bundle); bundle.forEach(key => remaining.delete(key)); }
  }
  units.push(...[...remaining].map(key => [key]));
  for (const unit of units) {
    const key = unit[0], grouped = unit.length > 1;
    const read = record => grouped ? Object.fromEntries(unit.map(k => [k, record[k]])) : record[key];
    const old = read(before), current = read(latest);
    if (sameValue(old, current)) continue;
    const mine = read({ ...before, ...draft });
    const supplied = unit.some(k => Object.hasOwn(draft, k));
    const overlap = supplied && !sameValue(mine, old) && !sameValue(mine, current);
    changes.push({ key, ...(grouped ? { keys: unit } : {}), before: old, latest: current, mine, overlap });
    // A partial update must stay partial (availability-only member writes have
    // distinct authorization). Full forms preserve remote edits to untouched fields.
    if (!overlap) for (const k of unit) { if (Object.hasOwn(draft, k)) payload[k] = latest[k]; }
  }
  return { payload, changes };
}

export function formSnapshot(form) {
  return JSON.stringify([...form.querySelectorAll('input,select,textarea')].map(el => ({
    key: el.name || el.id || Object.keys(el.dataset || {}).join(','),
    type: el.type,
    value: el.type === 'file' ? [...(el.files || [])].map(f => [f.name, f.size, f.lastModified]) : el.value,
    checked: ['checkbox', 'radio'].includes(el.type) ? el.checked : undefined
  })));
}

export function createDraftGuard({ dialog, form, getBusy }) {
  const prompt = document.querySelector('#discard-dialog');
  let baseline = '', track = false, attachmentsChanged = false, approved = false, pending = null;
  const isDirty = () => dialog.open && track && (attachmentsChanged || baseline !== formSnapshot(form));
  const reset = () => { track = false; attachmentsChanged = false; pending = null; };
  const begin = enabled => {
    reset();
    // Editors synchronously bind image controls and move fields into tabs.
    queueMicrotask(() => { baseline = formSnapshot(form); track = enabled; });
  };
  function request(action, dirty = isDirty()) {
    if (getBusy() || pending) return;
    if (!dirty) { action(); return; }
    pending = action;
    prompt.showModal();
  }
  prompt.querySelector('[data-keep-editing]').addEventListener('click', () => { pending = null; prompt.close(); });
  prompt.querySelector('[data-discard]').addEventListener('click', () => {
    const action = pending; pending = null; prompt.close(); approved = true;
    try { action?.(); } finally { approved = false; }
  });
  prompt.addEventListener('cancel', () => { pending = null; });
  dialog.addEventListener('cancel', event => { event.preventDefault(); request(() => dialog.close()); });
  dialog.addEventListener('close', () => { if (!dialog.open) reset(); });
  document.addEventListener('click', event => {
    const button = event.target.closest('[data-close],[data-delete-group],[data-payment-booking],[data-booking],[data-edit-booking],[data-reuse-booking],[data-template-picker],[data-delivery-booking],[data-plan-booking],[data-checklist-booking],[data-edit-checklist],[data-client-confirmation],[data-confirmation-version],[data-repick-photos],[data-accept-booking],[data-team-default]');
    if (approved || !button || !dialog.contains(button)) return;
    if (getBusy()) { event.preventDefault(); event.stopImmediatePropagation(); return; }
    if (!isDirty()) return;
    event.preventDefault(); event.stopImmediatePropagation();
    request(() => button.click());
  }, true);
  form.addEventListener('change', event => { if (event.target.type === 'file' && event.target.files?.length) attachmentsChanged = true; });
  form.addEventListener('draft-change', () => { attachmentsChanged = true; });
  window.addEventListener('beforeunload', event => {
    if (!isDirty() && !getBusy()) return;
    event.preventDefault(); event.returnValue = '';
  });
  return { begin, reset, isDirty, request };
}
