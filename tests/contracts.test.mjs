import test from 'node:test';
import assert from 'node:assert/strict';
import { blankContract, contractFromBooking, checkContract, renderContract, inlineContractHTML, promotionScopeText, contractPresets, signatureHTML } from '../package/app/www/contracts.js';

const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

test('合同展开限制最终长度，重复占位符不冻结预览且中文边界可导出',()=>{
 const r=blankContract();r.fields.long='像'.repeat(10000);r.body='{{long}}'.repeat(51);
 assert.throws(()=>renderContract(r),/超过50万字/);
 assert.ok(checkContract(r).some(message=>message.includes('超过50万字')));
 assert.throws(()=>inlineContractHTML(r,esc),/超过50万字/);
 r.body='{{long}}'.repeat(50);assert.equal(renderContract(r).length,500000);
 r.body='{{constructor}}';assert.equal(renderContract(r),'【待填写：constructor】');
});

test('常用方案包含交付付款保管选项，签名与日期进入导出展示且姓名转义',()=>{
 for(const key of ['delivery','acceptance','revisions','rawFiles','payment','extras','cancellation','copyright','backup'])assert.ok(contractPresets[key].length>=2);
 const html=signatureHTML({signatures:{partyA:{name:'<img>',date:'2026-12-28',confirmedAt:'2026-12-28T12:00:00Z',strokes:[[[0.1,0.2],[0.3,0.4]]]},partyB:{name:'乙方',date:'2026-12-28',confirmedAt:'2026-12-28T12:00:00Z',strokes:[[[0.2,0.1],[0.4,0.3]]]}}},esc);
 assert.ok(html.includes('2026-12-28'));
 assert.ok(html.includes('&lt;img&gt;'));
 assert.equal((html.match(/<svg /g)||[]).length,2);
 assert.ok(!html.includes('<img>'));
});

test('合同正文直接显示，字段可点击且防止输入变为HTML，锁定合同不可编辑',()=>{
 const r=blankContract();r.fields.partyA='<img src=x onerror=alert(1)>';
 const html=inlineContractHTML(r,esc);
 assert.ok(html.includes('第一条 服务项目'));
 assert.ok(html.includes('data-contract-field="partyA"'));
 assert.ok(html.includes('data-contract-field="promotionRule"'));
 assert.ok(html.includes('&lt;img'));
 assert.ok(!html.includes('<img'));
 assert.ok(!inlineContractHTML(r,esc,true).includes('data-contract-field'));
});
test('朋友圈小红书授权要求账号、作品、期限、确认方式，并保留权利人单独确认',()=>{
 assert.throws(()=>promotionScopeText({promotionChannels:'微信朋友圈、小红书'}),/填写/);
 const text=promotionScopeText({promotionChannels:'微信朋友圈、小红书',promotionAccounts:'工作室官方账号',promotionWorks:'客户逐张确认的10张精选照片',promotionTerm:'交付后2年',promotionConfirmation:'相关权利人签字并微信逐张确认'});
 assert.ok(text.includes('微信朋友圈、小红书'));
 assert.ok(text.includes('交付后2年'));
 assert.ok(text.includes('未成年人监护人'));
 assert.ok(text.includes('不代表已经获得许可'));
 assert.ok(text.includes('不含付费投放广告'));
});

test('从预约填合同保留模板乙方资料，不将内部备注或已收款当成合同约定',()=>{
 const base=blankContract('video');base.fields.partyB='工作室';base.fields.contactB='联系电话';
 const b={id:'b',title:'婚礼跟拍',kind:'shoot',start:'2026-12-23T09:00',end:'2026-12-23T12:00',customerId:'c',photographerId:'p',category:'婚礼',location:'酒店',notes:'内部秘密',pricing:{mode:'custom',totalCents:500000}};
 const state={customers:[{id:'c',name:'客户',phone:'123',deliveryRequirements:'30天交付'}],members:[{id:'p',name:'摄影师'}],payments:[{bookingId:'b',amountCents:300000}]};
 const r=contractFromBooking(b,state,base);
 assert.equal(r.fields.partyB,'工作室');assert.equal(r.fields.partyA,'客户');assert.equal(r.fields.delivery,'30天交付');assert.equal(r.totalCents,500000);assert.equal(r.advanceCents,0);
 assert.ok(!JSON.stringify(r).includes('内部秘密'));assert.ok(r.body.includes('摄像委托'));
 r.fields.partyB='另一个';assert.equal(base.fields.partyB,'工作室');
 b.pricing={mode:'none'};assert.equal(contractFromBooking(b,state).pricingKnown,false);
});
test('默认不授权展示，检查占位符、定金上限与未知报价，不把零元与未报价混淆',()=>{
 const r=blankContract();assert.equal(r.promotion,'no');
 assert.ok(checkContract(r).some(text=>text.includes('总价')));
 assert.ok(renderContract(r).includes('未经另行取得'));
 assert.ok(renderContract(r).includes('【待填写'));
 r.pricingKnown=true;r.totalCents=100000;r.advanceType='deposit';r.advanceCents=20001;
 assert.ok(checkContract(r).some(text=>text.includes('20%')));
 r.advanceCents=20000;assert.ok(!checkContract(r).some(text=>text.includes('20%')));
 r.body+='{{自定义字段}}';assert.ok(checkContract(r).some(text=>text.includes('自定义字段')));
 r.fields['自定义字段']='约定内容';assert.ok(renderContract(r).endsWith('约定内容'));
 r.advanceCents=0;r.totalCents=0;assert.ok(!checkContract(r).some(text=>text==='请确认合同总价'));
});
