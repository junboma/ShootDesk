import {dialogSession} from './dialog-session.js';
import { detailInfoHTML } from './preparation.js';
import { colorVariables, readableColor } from './payment-methods.js';
export const costCategories = ['场地费', '门票', '饮品餐食', '器材租赁', '外援摄影师', '化妆师', '助理', '交通停车', '道具服装', '其他'];

export function costCategoryColor(name,types={}) {
 const color=types[name]?.color;
 if(/^#[0-9a-f]{6}$/i.test(color || ''))return color;
 const colors=['#467f71','#98773b','#906382','#4a799b','#aa624a','#7164a1'];
 return colors[Array.from(name).reduce((sum,c)=>sum+c.codePointAt(0),0)%colors.length];
}

export function costTypeChoices(types) {
 const catalog=types ?? Object.fromEntries(costCategories.map(name=>[name,{}]));
 return Object.keys(catalog).filter(name=>!catalog[name]?.archived);
}

export function costShortcutsHTML(types,esc) {
 return `<datalist id="cost-categories">${costTypeChoices(types).map(name=>`<option value="${esc(name)}"></option>`).join('')}</datalist><div class="cost-shortcuts">${costTypeChoices(types).map(name=>`<button type="button" class="cost-type-chip" data-cost-add="${esc(name)}" style="${colorVariables(costCategoryColor(name,types),'--cost-category-color')}">＋ ${esc(name)}</button>`).join('')}</div>`;
}

export function costTotals(rows = []) {
  const total = rows.reduce((sum, row) => sum + row.amountCents, 0);
  const paid = rows.filter(row => row.status === 'paid').reduce((sum, row) => sum + row.amountCents, 0);
  return { total, paid, unpaid: total - paid };
}

export function readCosts(data) {
  const categories = data.getAll('costCategory'), amounts = data.getAll('costAmount');
  const statuses = data.getAll('costStatus'), payees = data.getAll('costPayee'), notes = data.getAll('costNotes');
  if (categories.length > 100 || [amounts, statuses, payees, notes].some(rows => rows.length !== categories.length)) throw Error('成本项目不完整，请核对后保存');
  return categories.map((category, i) => {
    const amount = String(amounts[i]).trim();
    if (!/^\d{1,7}(\.\d{1,2})?$/.test(amount)) throw Error('成本金额请填写大于 0、最多两位小数的金额');
    const [whole, fraction = ''] = amount.split('.');
    const amountCents = Number(whole) * 100 + Number(fraction.padEnd(2, '0'));
    if (amountCents < 1 || amountCents > 100000000) throw Error('每项成本金额应在 0.01 至 1,000,000 元之间');
    if (!String(category).trim()) throw Error('请填写成本分类');
    return { category:String(category).trim(), amountCents, status:statuses[i], payee:String(payees[i]).trim(), notes:String(notes[i]).trim() };
  });
}

export function costRowHTML(row, esc, types={}) {
  return `<article class="cost-row" style="${colorVariables(costCategoryColor(row.category || '',types),'--cost-category-color')}" data-cost-row><div class="cost-row-heading"><strong>${esc(row.category || '成本项目')}</strong><button type="button" class="link-button" data-cost-remove aria-label="移除此成本项目">移除</button></div><div class="form-grid"><label class="field">分类 / 自定义 *<input name="costCategory" list="cost-categories" value="${esc(row.category || '')}" required maxlength="40" placeholder="如场地费"></label><label class="field">金额（元）*<input name="costAmount" type="number" inputmode="decimal" min="0.01" max="1000000" step="0.01" required value="${row.amountCents ? (row.amountCents / 100).toFixed(2) : ''}" placeholder="0.00"></label><label class="field">结算状态<select name="costStatus"><option value="unpaid" ${row.status !== 'paid' ? 'selected' : ''}>待付</option><option value="paid" ${row.status === 'paid' ? 'selected' : ''}>已付</option></select></label><label class="field">收款人（可选）<input name="costPayee" value="${esc(row.payee || '')}" maxlength="80" placeholder="如合作摄影师姓名"></label><label class="field full">说明（可选）<input name="costNotes" value="${esc(row.notes || '')}" maxlength="300" placeholder="如门票人数、器材型号"></label></div></article>`;
}

export function costFieldsHTML(rows, esc, {types,canManage=false}={}) {
  return `<details class="cost-fields full" data-cost-fields ${rows.length ? 'open' : ''}><summary>其他成本 <span data-cost-total>${rows.length ? `${rows.length} 项` : '选填'}</span></summary><p class="hint">仅记录本次拍摄支出，不改变客户报价和收款。已付与待付均计入成本，按拍摄日期归属。人员排班不会自动生成费用，避免重复记账。</p><div class="cost-type-toolbar"><strong>成本分类</strong><div>${canManage?'<button type="button" class="link-button" data-cost-type-manage>管理</button>':''}<button type="button" class="link-button" data-cost-type-create>＋ 新增分类</button></div></div><div data-cost-shortcuts>${costShortcutsHTML(types,esc)}</div><div data-cost-rows>${rows.map(row => costRowHTML(row, esc,types)).join('')}</div><p class="hint">没有支出时留空即可。取消拍摄后仍保留已发生的费用，未发生的费用请核对后移除。</p></details>`;
}

export function costDetailHTML(b, {esc, money,types={}}) {
  if (!b.editable || b.kind !== 'shoot') return '';
  const rows = b.costs || [], totals = costTotals(rows);
  const priced = b.pricing && b.pricing.mode !== 'none' && b.status !== 'cancelled';
  return `<section class="booking-detail-section"><div class="booking-section-title"><div class="booking-title-label"><h3>其他成本</h3>${detailInfoHTML('其他成本','场地、门票、租赁与合作人员费用均可在此登记。预计利润 = 约定金额 − 已录成本，不代表实际到账利润；未录费用未扣除。',esc)}</div><button type="button" class="link-button" data-cost-booking="${esc(b.id)}">登记 / 管理 ›</button></div><dl class="booking-money"><div><dt>成本合计</dt><dd>${money(totals.total)}</dd></div><div><dt>已付 / 待付</dt><dd>${money(totals.paid)} / ${money(totals.unpaid)}</dd></div><div><dt>预计利润</dt><dd>${priced ? money(b.pricing.totalCents - totals.total) : b.status === 'cancelled' ? '已取消，请核对结算' : '报价确定后计算'}</dd></div></dl>${rows.length ? `<details class="cost-breakdown"><summary>查看 ${rows.length} 项成本明细</summary>${rows.map(row => `<p><strong class="cost-category-badge" style="${colorVariables(costCategoryColor(row.category,types),'--cost-category-color')}">${esc(row.category)}</strong> · ${money(row.amountCents)} · ${row.status === 'paid' ? '已付' : '待付'}${row.payee ? ' · ' + esc(row.payee) : ''}${row.notes ? `<small class="preserve">${esc(row.notes)}</small>` : ''}</p>`).join('')}</details>` : '<p class="hint">尚未登记成本</p>'}</section>`;
}

export function createCosts({api, getState, openEditor, esc, money, getBusy, toast,manager=()=>false,reload}) {
  const types=()=>{
    const saved=getState()?.settings?.costTypes;
    const result={...(saved ?? Object.fromEntries(costCategories.map(name=>[name,{}])))};
    for(const b of getState()?.bookings || [])for(const row of b.costs || [])if(!result[row.category])result[row.category]={};
    return result;
  };
  const options=()=>({types:types(),canManage:manager()});
  function refreshShortcuts(){for(const root of document.querySelectorAll('[data-cost-fields]')){root.querySelector('[data-cost-shortcuts]').innerHTML=costShortcutsHTML(types(),esc);paint(root);root.dispatchEvent(new Event('draft-change',{bubbles:true}));}}
  function manageCostType(action,name='',after){
    const popup=document.createElement('dialog'),active=dialogSession(popup);popup.className='cost-type-dialog';
    const names=costTypeChoices(types()),labels={create:'新增成本分类',update:'修改分类',merge:'合并分类',delete:'删除分类',restore:'恢复分类'};
    const count=(getState().bookings || []).reduce((sum,b)=>sum+(b.costs || []).filter(row=>row.category===name).length,0);
    popup.innerHTML=`<form><div class="dialog-heading"><h2>${labels[action]}</h2><button type="button" data-cancel aria-label="关闭">×</button></div>${action!=='create'?`<p>${esc(name)} · ${count} 项历史成本</p>`:''}${action==='delete'?'<p class="hint">从快捷选项中移除此分类，已有成本记录保留原分类、金额和已付 / 待付状态，可随时恢复分类。</p>':action==='restore'?'<p class="hint">恢复后可再次在成本快捷选项中选择。</p>':action==='merge'?`<p class="hint">只统一分类名称，不合并成本明细或改变金额。</p><label class="field">合并到<select name="target" required>${names.filter(value=>value!==name).map(value=>`<option value="${esc(value)}">${esc(value)}</option>`).join('')}</select></label>`:`<label class="field">分类名称<input name="target" required maxlength="40" value="${esc(name)}"></label><label class="field">颜色<input name="color" type="color" value="${costCategoryColor(name || '自定义',types())}"></label>`}<p class="hint" data-error></p><div class="dialog-actions"><button type="button" class="button" data-cancel>取消</button><button type="submit" class="button primary">${action==='delete'?'确认删除':'保存'}</button></div></form>`;
    document.body.append(popup);popup.addEventListener('close',()=>popup.remove(),{once:true});popup.querySelectorAll('[data-cancel]').forEach(button=>button.onclick=()=>popup.close());
    popup.querySelector('form').onsubmit=async event=>{
      event.preventDefault();if(!active())return;const data=new FormData(event.target),target=String(data.get('target') || '').trim(),button=popup.querySelector('[type=submit]');button.disabled=true;
      try{
        await api('cost-types','POST',{action,name:action==='create'?target:name,target,color:data.get('color') || ''});if(!active())return;await reload();if(!active())return;
        if((action==='update' || action==='merge') && name!==target)for(const input of document.querySelectorAll('[name=costCategory]'))if(input.value===name)input.value=target;
        refreshShortcuts();popup.close();after?.();
      }catch(error){if(!active())return;popup.querySelector('[data-error]').textContent=error.message;button.disabled=false;}
    };popup.showModal();
  }
  function manageCostTypes(){
    const popup=document.createElement('dialog');popup.className='cost-type-dialog';document.body.append(popup);
    function draw(){popup.innerHTML=`<div class="cost-type-manager"><div class="dialog-heading"><h2>成本分类管理</h2><button type="button" data-close>×</button></div><p class="hint">改名和合并同步历史分类，金额和结算状态不变。删除仅停用快捷选项，保留历史记录。</p><div class="taxonomy-list">${Object.entries(types()).map(([name,row])=>`<div class="taxonomy-row"><div><strong style="color:${readableColor(costCategoryColor(name,types()))}">${esc(name)}</strong>${row.archived?'<small>已停用</small>':''}</div><div class="card-actions">${(row.archived?[['restore','恢复']]:[['update','修改'],['merge','合并'],['delete','删除']]).map(([action,label])=>`<button type="button" class="link-button" data-type-action="${action}" data-type-name="${esc(name)}" ${action==='merge'&&costTypeChoices(types()).length<2?'disabled':''}>${label}</button>`).join('')}</div></div>`).join('')}</div></div>`;popup.querySelector('[data-close]').onclick=()=>popup.close();popup.querySelectorAll('[data-type-action]').forEach(button=>button.onclick=()=>manageCostType(button.dataset.typeAction,button.dataset.typeName,draw));}
    popup.addEventListener('close',()=>popup.remove(),{once:true});draw();popup.showModal();
  }
  function paint(root) {
    if (!root) return;
    const values = [...root.querySelectorAll('[data-cost-row]')];
    for(const row of values){const category=row.querySelector('[name=costCategory]').value.trim();row.style.setProperty('--cost-category-color',costCategoryColor(category,types()));row.style.setProperty('--color-text',readableColor(costCategoryColor(category,types())));row.querySelector('.cost-row-heading strong').textContent=category || '成本项目';}
    const amounts = values.map(row => ({ amountCents:Math.round(Number(row.querySelector('[name="costAmount"]').value || 0)*100), status:row.querySelector('[name="costStatus"]').value }));
    const totals = costTotals(amounts), output = root.querySelector('[data-cost-total]');
    if (output) output.textContent = `${values.length} 项 · 合计 ${money(totals.total)} · 待付 ${money(totals.unpaid)}`;
  }
  document.addEventListener('click', event => {
    const el = event.target.closest('button'); if (!el || getBusy()) return;
    const root = el.closest('[data-cost-fields]');
    if(el.hasAttribute('data-cost-type-create')){manageCostType('create');return;}
    if(el.hasAttribute('data-cost-type-manage') && manager()){manageCostTypes();return;}
    if (el.hasAttribute('data-cost-add') && root) {
      if (root.querySelectorAll('[data-cost-row]').length >= 100) { toast('每次拍摄最多 100 项成本'); return; }
      root.querySelector('[data-cost-rows]').insertAdjacentHTML('beforeend', costRowHTML({category:el.dataset.costAdd},esc,types()));
      root.open = true; paint(root);
      root.querySelector('[data-cost-row]:last-child [name="costAmount"]').focus();
    }
    if (el.hasAttribute('data-cost-remove') && root) { el.closest('[data-cost-row]').remove(); paint(root); }
    if (el.hasAttribute('data-cost-booking')) {
      const b = getState()?.bookings?.find(row => row.id === el.dataset.costBooking);
      if (!b?.editable || b.kind !== 'shoot') return;
      openEditor('其他成本 · ' + b.title, costFieldsHTML(b.costs || [],esc,options()), async data => {
        await api('bookings/' + b.id, 'PATCH', {costs:readCosts(data)});
      });
      document.querySelector('[data-cost-fields]').open = true;
      paint(document.querySelector('[data-cost-fields]'));
    }
  });
  for (const type of ['input','change']) document.addEventListener(type, event => paint(event.target.closest('[data-cost-fields]')));
  return {fields: rows => costFieldsHTML(rows || [],esc,options()), read:readCosts};
}
