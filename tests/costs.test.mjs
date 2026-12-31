import test from 'node:test';
import assert from 'node:assert/strict';
import { costCategories, costTotals, readCosts, costDetailHTML, costFieldsHTML, costCategoryColor, costTypeChoices } from '../package/app/www/costs.js';
import { reusableBooking } from '../package/app/www/booking-view.js';

const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

test('成本分类颜色与管理入口，删除分类仅隐藏快捷选项，历史明细继续显示',()=>{
 const types={'场地费':{color:'#123456',archived:true},'门票':{color:'#654321',archived:false}};
 assert.deepEqual(costTypeChoices(types),['门票']);
 assert.equal(costCategoryColor('场地费',types),'#123456');
 assert.match(costCategoryColor('恶意',{恶意:{color:'red;bad'}}),/^#[0-9a-f]{6}$/i);
 const html=costFieldsHTML([{category:'场地费',amountCents:12000,status:'paid'}],esc,{types,canManage:true});
 assert.ok(html.includes('data-cost-type-manage'));
 assert.ok(html.includes('--cost-category-color:#123456'));
 assert.ok(!html.includes('data-cost-add="场地费"'));
 assert.ok(html.includes('value="场地费"'));
 assert.ok(!costFieldsHTML([],esc,{types}).includes('data-cost-type-manage'));
});
function form(amount = '12.35') {
  const data = new FormData();
  for (const [key, value] of Object.entries({costCategory:' 场地费 ',costAmount:amount,costStatus:'unpaid',costPayee:' 场地方 ',costNotes:' 两小时 '})) data.append(key, value);
  return data;
}

test('成本以分保存，支持自定义分类，空表单清空成本', () => {
  assert.deepEqual(readCosts(form()), [{category:'场地费',amountCents:1235,status:'unpaid',payee:'场地方',notes:'两小时'}]);
  assert.equal(readCosts(form('0.01'))[0].amountCents, 1);
  assert.equal(readCosts(form('1000000'))[0].amountCents, 100000000);
  assert.deepEqual(readCosts(new FormData()), []);
  for (const amount of ['0','-1','1.001','1e2','NaN','1000000.01','']) assert.throws(() => readCosts(form(amount)), /金额/);
  const incomplete = form(); incomplete.delete('costStatus');
  assert.throws(() => readCosts(incomplete), /不完整/);
});

test('已付与待付均计入成本，未报价和取消预约显示结算提示', () => {
  const costs = [{category:'场地费',amountCents:10000,status:'paid'},{category:'化妆师',amountCents:20000,status:'unpaid'}];
  assert.deepEqual(costTotals(costs), {total:30000,paid:10000,unpaid:20000});
  const b = {id:'b',kind:'shoot',editable:true,status:'confirmed',pricing:{mode:'custom',totalCents:100000},costs};
  const render = value => costDetailHTML(value, {esc,money:cents => `¥${(cents/100).toFixed(2)}`});
  assert.ok(render(b).includes('¥700.00'));
  assert.ok(render({...b,pricing:{mode:'none'}}).includes('报价确定后计算'));
  assert.ok(render({...b,status:'cancelled'}).includes('已取消，请核对结算'));
  assert.equal(render({...b,editable:false}), '');
  assert.equal(render({...b,kind:'block'}), '');
  assert.equal(reusableBooking(b, []).costs, undefined);
});

test('常用支出分类完整，成本明细中的输入经过转义', () => {
  for (const name of ['场地费','门票','饮品餐食','器材租赁','外援摄影师','化妆师','交通停车','助理','道具服装','其他']) assert.ok(costCategories.includes(name));
  const html = costFieldsHTML([{category:'<script>',payee:'" onfocus="x',notes:'<img>',amountCents:1}], esc);
  assert.ok(html.includes('&lt;script&gt;'));
  assert.ok(!html.includes('<img>'));
  assert.ok(html.includes('value="0.01"'));
});
