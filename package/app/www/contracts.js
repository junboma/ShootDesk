import {dialogSession} from './dialog-session.js';
export const contractFieldLabels = {
 partyA:'甲方姓名 / 名称',partyAType:'甲方主体类型',addressA:'甲方地址（选填）',contactA:'甲方联系方式',
 partyB:'乙方姓名 / 名称',partyBType:'乙方主体类型',addressB:'乙方地址（选填）',contactB:'乙方联系方式',
 project:'项目名称',start:'开始日期时间',end:'结束日期时间',location:'服务地点',services:'服务内容与人员配置',
 delivery:'交付内容、期限与方式',acceptance:'验收标准与反馈期限',revisions:'修改范围、次数与时限',rawFiles:'原片 / 工程文件交付约定',
 payment:'付款时间与方式',extras:'超时、交通场地等额外费用',cancellation:'取消、改期与退款规则',copyright:'著作权归属与客户使用范围',
 promotionScope:'作品展示范围、期限与单独确认方式',backup:'素材保管与下载期限',supplement:'补充约定（选填）'
};
export const contractPresets={
 partyAType:['个人','企业 / 机构'],partyBType:['个人','个体工商户','公司'],
 services:['摄影服务，1位摄影师','摄像服务，1位摄像师','摄影＋摄像服务，各1位','婚礼跟拍，1位摄影师，重点流程以双方确认清单为准'],
 delivery:['全部可交付JPEG底片＋精修20张；拍摄后15日内通过在线相册交付','全部可交付JPEG底片＋精修30张；拍摄后30日内通过网盘交付','成片MP4，1080P；拍摄后30日内通过网盘交付','成片MP4，4K；拍摄后30日内通过网盘交付'],
 acceptance:['甲方收到交付文件后7日内按已确认的数量、格式及拍摄清单汇总反馈质量问题；逾期不当然放弃法定权利。','甲方收到交付文件后15日内按双方确认的数量、规格及样片标准汇总反馈质量问题；逾期不当然放弃法定权利。'],
 revisions:['包含1轮创意修改，甲方7日内汇总反馈，乙方收到完整反馈后7日内完成；质量补救不占次数。','包含2轮创意修改，每轮甲方7日内汇总反馈，乙方收到完整反馈后7日内完成；质量补救不占次数。','包含3轮创意修改，反馈及完成时限双方逐轮书面确认；质量补救不占次数。'],
 rawFiles:['交付约定的JPEG底片，不交付RAW、原始视频素材或工程文件。','交付JPEG底片及RAW文件；工程文件另行约定。','交付约定成片，不交付原始视频素材及工程文件。','原始素材另行交付，范围、介质及费用以双方确认的附件为准。'],
 payment:['甲方签约后支付全部价款，乙方确认到账后按约提供服务。','甲方签约后支付约定预付款，剩余价款于拍摄完成当日支付；付款渠道由双方确认。','甲方签约后支付约定预付款，剩余价款于最终成片交付前支付；付款渠道由双方确认。'],
 extras:['约定服务范围内费用已包含在总价内；新增服务或超时费用须双方事先书面确认。','交通、停车、门票、场地费用由甲方承担并按事先确认范围据实结算；超时费用另行事先确认。'],
 cancellation:['改期须双方确认新档期；取消时按实际已履行服务、可核实合理支出及依法确定的责任结算，未履行部分价款于结算确认后7日内退还，不重复收取费用。','改期须双方确认新档期；取消时按实际已履行服务、可核实合理支出及依法确定的责任结算，未履行部分价款于结算确认后15日内退还，不重复收取费用。'],
 copyright:['乙方依法享有其原创作品著作权，甲方取得交付作品的个人非商业使用权；公开人物肖像仍须依法取得必要许可。','乙方依法享有原创作品著作权，甲方可用于自身品牌官网、社交账号及宣传物料，不含转售、转授权；涉及第三方权利另行取得许可。'],
 backup:[30,90,180,365].map(days=>`乙方自作品交付之日起保管可交付素材${days}天，甲方应在此期间下载并自行备份；届满前乙方提前7日通知，续存另行协商。`),
 supplement:['无'],promotionWorks:['经相关权利人逐张确认的精选照片，不含私密画面','经相关权利人确认的精选短视频片段，不含私密内容'],promotionTerm:['自作品交付之日起一年','自作品交付之日起两年','自作品交付之日起三年'],promotionConfirmation:['相关权利人对本条单独签字，发布前经微信逐张确认','相关权利人以可留存书面信息逐项明确同意展示范围与期限，发布前确认作品']
};
export function signatureHTML(record,esc){
 const sigs=record.signatures;if(!sigs)return '';
 return `<section class="contract-signature-record"><h3>双方手写签署记录</h3><p>同设备手写确认；未接入第三方实名认证或CA认证。</p><div class="contract-signed-parties">${['partyA','partyB'].map((party,index)=>{const sig=sigs[party];if(!sig)return '';const paths=sig.strokes.map(points=>`<polyline points="${points.map(([x,y])=>`${Number(x)*600},${Number(y)*220}`).join(' ')}" fill="none" stroke="#172b24" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/>`).join('');return `<section><strong>${index===0?'甲方':'乙方'}：${esc(sig.name)}</strong><svg viewBox="0 0 600 220" role="img" aria-label="${index===0?'甲方':'乙方'}手写签名">${paths}</svg><p>签署日期：${esc(sig.date)}<br>系统接收：${esc(sig.confirmedAt)}</p></section>`;}).join('')}</div>${record.promotionConfirmed?'<p>双方另行勾选确认合同中的展示授权；不代替第三方权利人许可。</p>':''}</section>`;
}
const derivedKeys = new Set(['totalAmount','advanceAmount','advanceType','advanceRule','promotionRule']);
export function contractBody(kind='photo') {
 const medium=kind==='video'?'摄像':'摄影';
 return `${medium}委托服务合同

甲方（委托方）：{{partyA}}（{{partyAType}}）
联系地址：{{addressA}}
联系方式：{{contactA}}
乙方（受托方）：{{partyB}}（{{partyBType}}）
联系地址：{{addressB}}
联系方式：{{contactB}}

双方就“{{project}}”${medium}服务协商一致，依据《中华人民共和国民法典》等规定订立本合同。

第一条 服务项目
1. 服务时间：{{start}} 至 {{end}}。
2. 服务地点：{{location}}。
3. 服务内容、人员与设备配置：{{services}}。主要服务人员的更换应提前取得甲方同意。
4. 甲方提前提供流程、重点画面、拍摄要求与必要协助；双方确认的拍摄清单作为附件。甲方提供的资料应合法且不侵害第三方权利。

第二条 合同价款与支付
1. 合同总价人民币 {{totalAmount}} 元。
2. 约定{{advanceType}}人民币 {{advanceAmount}} 元。此处为付款约定，不代表实际到账。
3. {{advanceRule}}
4. 付款时间、方式和尾款安排：{{payment}}。
5. 超时、增项、交通、门票、场地、租赁等费用承担及计算方式：{{extras}}。未约定的额外收费须经双方事先确认。

第三条 交付、验收与修改
1. 交付数量、成品规格、格式、交付期限与方式：{{delivery}}。
2. 原片、RAW、素材及工程文件是否交付：{{rawFiles}}。
3. 验收标准、反馈期限与异议方式：{{acceptance}}。收到文件不等于放弃质量异议；未回复不自动视为无限制认可。
4. 修改范围、轮次、反馈和完成时限：{{revisions}}。不符合约定标准的补救不占用约定的创意修改次数。新增拍摄、重剪和额外费用另行书面确认。
5. 备份、素材保管和下载期限：{{backup}}。

第四条 著作权、肖像、展示与保密
1. 著作权归属及甲方使用范围：{{copyright}}。付款或文件交付不当然转让全部著作权，未明确约定事项另行协商。
2. 作品展示选择：{{promotionRule}}
3. 允许展示时的渠道、范围、期限和权利人单独确认方式：{{promotionScope}}。
4. 甲方无权代替第三方同意肖像、声音、隐私等权利使用。涉及他人或未成年人时应另行取得必要许可，不得歪曲使用。双方对个人信息、商业秘密和未公开资料承担保密义务。

第五条 改期、取消与违约
1. 改期、取消、已发生费用和退款计算、退款期限：{{cancellation}}。
2. 一方违约应及时采取补救措施并依法承担责任。因乙方原因漏拍、无法交付或素材损毁，双方根据影响范围协商补拍、重制、减价或退款；无法补救或仍有损失的，依法承担赔偿责任。不以退还服务费当然免除其他依法应承担的责任。
3. 不可抗力影响履约的，应及时通知、提供合理证明并减轻损失，依法按影响程度处理。普通设备故障、人员安排失误不当然作为不可抗力。

第六条 争议解决
双方先协商或依法申请调解；未解决的，可向有管辖权的人民法院提起诉讼。需要仲裁的，应另行订立有效仲裁协议，不同时混用诉讼与仲裁约定。

第七条 通知、附件与重要条款确认
使用本合同填写的联系方式沟通，重要通知应以可留存、可核实方式确认收悉。报价、拍摄清单、交付清单等经双方确认后可作为附件，单方修改不视为双方同意。双方应重点核对付款性质、取消、责任、著作权和肖像展示等条款。

第八条 生效与签署
本合同由双方签字或盖章后生效，双方另有约定或法律另有规定的除外。电子方式签署应由双方核对身份及代理权限并留存证据。单纯生成、导出或人工登记不代表完成签署；同设备手写确认由双方本人操作并确认最终正文，该功能不包含第三方实名认证、CA认证或可信时间戳。

补充约定：{{supplement}}

甲方签字 / 盖章：________________    乙方签字 / 盖章：________________
代表（适用时）：________________    代表（适用时）：________________
签署日期：______________________    签署日期：______________________`;
}
export function blankContract(kind='photo') {
 return {title:kind==='video'?'摄像委托服务合同':'摄影委托服务合同',kind,body:contractBody(kind),fields:{partyAType:'个人',partyBType:'个人 / 工作室（请核对登记主体）',promotionScope:'不授权公开展示；如需展示另行取得明确许可。',supplement:'无',backup:'请双方约定素材保管与下载期限。'},totalCents:0,pricingKnown:false,advanceCents:0,advanceType:'prepayment',promotion:'no',status:'draft',signatureNote:'',bookingId:'',customerId:''};
}
export function contractFromBooking(b,state,base=blankContract()) {
 const next=structuredClone(base),c=state.customers.find(c=>c.id===b.customerId),member=id=>state.members.find(m=>m.id===id)?.name || '';
 next.title=b.title+' · '+(next.kind==='video'?'摄像':'摄影')+'合同';next.bookingId=b.id;next.customerId=b.customerId || '';next.status='draft';next.signatureNote='';for(const key of ['signatures','signedText','signedAt','signedBy','signingMethod','promotionConfirmed'])delete next[key];delete next.id;
 next.fields={...next.fields,partyA:c?.name || '',contactA:[c?.phone,c?.wechat?'微信 '+c.wechat:''].filter(Boolean).join(' / '),project:b.title,start:b.start,end:b.end,location:b.location || '',services:[b.category,...(b.serviceTypes || []),member(b.photographerId)?'摄影师：'+member(b.photographerId):'',b.makeupArtistId?'化妆师：'+member(b.makeupArtistId):'',...(b.assistantIds || []).map(id=>'助理：'+member(id))].filter(Boolean).join('；'),...(c?.deliveryRequirements?{delivery:c.deliveryRequirements}:{})};
 next.pricingKnown=!!b.pricing && b.pricing.mode!=='none';next.totalCents=next.pricingKnown?b.pricing.totalCents:0;
 return next;
}
export function contractValues(r) {
 const amount=n=>(n/100).toFixed(2),deposit=r.advanceType==='deposit';
 return {...r.fields,addressA:r.fields.addressA || '未填写（选填）',addressB:r.fields.addressB || '未填写（选填）',totalAmount:r.pricingKnown?amount(r.totalCents):'',advanceAmount:amount(r.advanceCents),advanceType:{prepayment:'预付款',deposit:'定金',none:'无预付款'}[r.advanceType],advanceRule:r.advanceType==='none'?'不另收预付款或定金，按本合同约定时间结算。':deposit?'定金合同自实际交付定金时成立。定金不得超过主合同标的额的20%，超过部分不产生定金效力。给付方违约致使合同目的不能实现的，依法无权请求返还定金；收受方发生相应违约的，依法双倍返还。违约金和定金罚则依法择一适用，不重复计算。':'预付款属于合同价款的一部分，不自动适用定金罚则；未履行部分根据实际履约和依法确认的责任结算退还。',promotionRule:r.promotion==='yes'?'甲方在有权授权的范围内同意乙方按本合同约定范围展示精选作品。授权应由相关肖像权人或有权代表单独确认，涉及未成年人应取得监护人同意；不包括第三方转售、无关产品代言或歪曲使用。肖像许可的解除依法处理。':'未经另行取得权利人的明确许可，乙方不得将涉及肖像、隐私或商业秘密的作品用于作品集、社交账号、广告等公开展示。'};
}
export function renderContract(r) {
 const values=contractValues(r),parts=[];let offset=0,length=0;
 const append=value=>{length+=[...value].length;if(length>500000)throw Error('合同展开后超过50万字，请减少重复占位符或字段内容');parts.push(value);};
 for(const match of r.body.matchAll(/\{\{([^{}]{1,64})\}\}/g)) {
   append(r.body.slice(offset,match.index));
   const key=match[1].trim();append(Object.hasOwn(values,key)?values[key] || `【待填写：${key}】`:`【待填写：${key}】`);
   offset=match.index+match[0].length;
 }
 append(r.body.slice(offset));return parts.join('');
}
export function inlineContractHTML(r,esc,locked=false) {
 renderContract(r);
 const values=contractValues(r);
 return r.body.split(/\n\s*\n/).map((block,index)=>{
   let offset=0,html='';
   for(const match of block.matchAll(/\{\{([^{}]{1,64})\}\}/g)) {
     const key=match[1].trim(),value=Object.hasOwn(values,key)?values[key]:'';
     html+=esc(block.slice(offset,match.index));
     html+=locked?esc(value || `【待填写：${contractFieldLabels[key] || key}】`):`<button type="button" class="contract-inline-field ${value?'':'is-empty'}" data-contract-field="${esc(key)}" aria-label="修改${esc(contractFieldLabels[key] || key)}">${esc(value || `【${contractFieldLabels[key] || key}】`)}</button>`;
     offset=match.index+match[0].length;
   }
   html+=esc(block.slice(offset));
   const content=html.replaceAll('\n','<br>').replace(/^(第[一二三四五六七八九十]+条[^<]*)(?=<br>|$)/,'<strong>$1</strong>');
   return `<section class="contract-document-block ${index===0?'is-document-title':''}"><div>${content}</div>${!locked?`<button type="button" class="link-button contract-edit-block" data-contract-block="${index}">修改本段</button>`:''}</section>`;
 }).join('');
}
export function promotionScopeText(values) {
 const required=['promotionChannels','promotionAccounts','promotionWorks','promotionTerm','promotionConfirmation'];
 for(const key of required)if(!String(values[key] || '').trim())throw Error('请填写发布平台、账号、作品范围、授权期限和确认方式');
 return `展示渠道：${values.promotionChannels}；限定发布账号：${values.promotionAccounts}。
作品范围：${values.promotionWorks}。用途限摄影 / 摄像作品集展示及本工作室服务介绍，未经另行明确授权，不含付费投放广告、第三方转售或无关产品代言。
授权期限：${values.promotionTerm}。发布前确认方式：${values.promotionConfirmation}。
本展示许可须由相关肖像权人、依法有权代理人或未成年人监护人对本条单独签名或以可留存的书面方式明确确认后生效，不以委托方代替无权代理的其他人物同意；不公开联系方式、证件信息、私密内容或商业秘密。单纯填写本合同或乙方自行勾选不代表已经获得许可。
许可解除依法处理；涉及撤下作品的，及时核实并依法处理。
授权人单独确认 / 签名：________________  日期：________________`;
}
export function checkContract(r) {
 const required=['partyA','partyB','contactA','contactB','project','start','end','location','services','delivery','acceptance','revisions','rawFiles','payment','extras','cancellation','copyright'];
 const issues=required.filter(key=>!r.fields[key]?.trim()).map(key=>'请完善'+contractFieldLabels[key]);
 if(!r.pricingKnown)issues.push('请确认合同总价');
 if(r.advanceCents>r.totalCents)issues.push('预付款或定金不能超过总价');
 if(r.advanceType==='deposit' && r.advanceCents*5>r.totalCents)issues.push('定金超过总价20%');
 if(r.advanceType==='none' && r.advanceCents)issues.push('无预付款时金额须为0');
 if(r.promotion==='yes' && !r.fields.promotionScope?.trim())issues.push('请明确展示范围、期限与权利人单独确认方式');
 if(r.fields.start && r.fields.end && (!(new Date(r.fields.end)>new Date(r.fields.start))))issues.push('结束时间须晚于开始时间');
 const values=contractValues(r);
 for(const match of r.body.matchAll(/\{\{([^{}]{1,64})\}\}/g))if(!values[match[1].trim()])issues.push('正文占位符未填写：'+match[1].trim());
 try {const text=renderContract(r);if(text.includes('{{') || text.includes('}}'))issues.push('正文存在未识别的占位符');}
 catch(error){issues.push(error.message);}
 return [...new Set(issues)];
}
export function createContracts({api,getState,openEditor,esc,toast,reload,money,render,getBusy,editor}) {
 let tab='contracts',query='',acting=false;
 const captureEditor=()=>{const active=dialogSession(),owner=editor?.token();return ()=>active()&&(!editor||editor.token()===owner&&(!owner||editor.isCurrent(owner)));};
 const state=()=>getState(),rows=()=>state()?.[tab] || [],find=(group,id)=>(state()?.[group] || []).find(r=>r.id===id);
 const button=(label,attr,cls='')=>`<button type="button" class="button small ${cls}" ${attr}>${label}</button>`;
 const statuses={draft:'草稿',signed:'已登记签署',void:'已作废'};
 function html(){
   const visible=rows().filter(r=>[r.title,r.fields?.partyA,r.fields?.project].join(' ').includes(query)).slice().reverse();
   return `<div class="contract-workbench"><section class="panel contract-start"><h2>电子合同</h2><p class="hint">选择预约自动带入资料，或从空白合同开始。支持文档生成和双方同设备手写签名；未接入实名认证电子签约。</p><div class="card-actions">${button('选择档期生成合同','data-contract-action="choose"','primary')}${button('空白摄影合同','data-contract-new="photo"')}${button('空白摄像合同','data-contract-new="video"')}</div></section><div class="toolbar"><div class="segmented">${[['contracts','合同记录'],['contractTemplates','我的模板'],['contractExports','导出版本']].map(([key,label])=>`<button type="button" data-contract-tab="${key}" class="${tab===key?'active':''}">${label}</button>`).join('')}</div><input type="search" id="contract-search" placeholder="搜索合同、项目或甲方" aria-label="搜索合同" value="${esc(query)}"></div><div class="contract-list">${visible.map(r=>`<article class="panel contract-card"><div><h3>${esc(r.title)}</h3><small>${esc(r.fields?.partyA || '甲方待填写')} · ${esc(r.updatedAt?.slice(0,10))} · ${tab==='contractExports'?'导出快照':tab==='contractTemplates'?'模板':r.signingMethod==='in-person-handwriting' && r.status==='signed'?'双方手写已签署':statuses[r.status]}</small></div><div class="card-actions">${tab==='contractTemplates'?button('使用模板',`data-contract-use="${esc(r.id)}"`)+button('编辑',`data-contract-edit-template="${esc(r.id)}"`):tab==='contractExports'?button('查看 / 导出',`data-contract-view-export="${esc(r.id)}"`):button(r.status==='draft'?'编辑':'查看',`data-contract-edit="${esc(r.id)}"`)+button('预览 / 导出',`data-contract-preview="${esc(r.id)}"`)+button('复制新合同',`data-contract-copy="${esc(r.id)}"`)+ (r.status==='draft'?button('在线手写签署',`data-contract-handwrite="${esc(r.id)}"`)+button('登记其他渠道签署',`data-contract-sign="${esc(r.id)}"`):r.status==='signed'?button('登记作废',`data-contract-void="${esc(r.id)}"`):'')}</div></article>`).join('') || '<div class="empty compact"><h3>暂无记录</h3><p>从已有预约或空白合同开始。</p></div>'}</div></div>`;
 }
 function choose(template=null) {
   let base=template || blankContract();
   const bookings=state().bookings.filter(b=>b.editable && b.kind==='shoot');
   openEditor('选择档期生成合同',`<p class="hint">带入客户、时间、地点、人员、报价与客户交付要求；请核对后保存，不自动改变报价和收款。</p>${!template?`<div class="segmented">${button('摄影合同','data-contract-booking-kind="photo"')}${button('摄像合同','data-contract-booking-kind="video"')}</div>`:''}${button('不关联预约，直接填写','data-contract-blank')}<div class="contract-booking-picker">${bookings.map(b=>button(`${esc(b.start.slice(0,10))} · ${esc(b.title)}${b.status==='cancelled'?'（已取消）':''}`,`data-contract-booking="${esc(b.id)}"`)).join('') || '<p class="hint">暂无可用拍摄预约，可从空白合同开始。</p>'}</div>`,null,'',true);
   document.querySelectorAll('[data-contract-booking-kind]').forEach(el=>el.onclick=()=>{base=blankContract(el.dataset.contractBookingKind);document.querySelectorAll('[data-contract-booking-kind]').forEach(button=>button.classList.toggle('active',button===el));});
   document.querySelector('[data-contract-blank]').onclick=()=>{const copy=structuredClone(base);delete copy.id;copy.status='draft';edit(copy);};
   document.querySelectorAll('[data-contract-booking]').forEach(el=>el.onclick=()=>edit(contractFromBooking(bookings.find(b=>b.id===el.dataset.contractBooking),state(),base)));
 }
 const cents=value=>{const text=String(value).trim();if(!/^\d{1,7}(\.\d{1,2})?$/.test(text))throw Error('金额须为非负数，最多两位小数');const [whole,part='']=text.split('.');const n=Number(whole)*100+Number(part.padEnd(2,'0'));if(n>100000000)throw Error('金额不能超过100万元');return n;};
 function read(data,base){
   const fields={};for(const [key,value] of data)if(key.startsWith('cf:'))fields[key.slice(3)]=String(value).trim();
   return {...base,title:String(data.get('title')).trim(),body:String(data.get('body')).trim(),fields,pricingKnown:String(data.get('totalAmount')).trim()!=='',totalCents:String(data.get('totalAmount')).trim()?cents(data.get('totalAmount')):0,advanceCents:cents(data.get('advanceAmount') || '0'),advanceType:data.get('advanceType'),promotion:data.get('promotion'),status:'draft',signatureNote:''};
 }
 function edit(original,asTemplate=false){
   const r=structuredClone(original),locked=!asTemplate && r.status && r.status!=='draft',fields={...r.fields};
   for(const match of r.body.matchAll(/\{\{([^{}]{1,64})\}\}/g)){const key=match[1].trim();if(!derivedKeys.has(key) && !(key in contractFieldLabels) && !(key in fields))fields[key]='';}
   const allKeys=[...new Set([...Object.keys(contractFieldLabels),...Object.keys(fields)])].filter(key=>!derivedKeys.has(key));
   const stored=(name,value)=>`<input type="hidden" name="${esc(name)}" value="${esc(value ?? '')}">`;
   openEditor(locked?'合同快照 · '+r.title:asTemplate?'编辑模板':'编辑合同',`<div class="contract-visual-toolbar"><span>点击蓝色文字直接修改</span>${!locked?button('快捷方案','data-contract-field="__presets"')+button('合同名称','data-contract-field="__title"')+button('朋友圈 / 小红书授权','data-contract-field="promotionRule"'):''}</div><fieldset class="contract-edit-fields" ${locked?'disabled':''}><div hidden data-contract-storage>${stored('title',r.title)}${allKeys.map(key=>stored('cf:'+key,fields[key] || '')).join('')}${stored('totalAmount',r.pricingKnown?(r.totalCents/100).toFixed(2):'')}${stored('advanceType',r.advanceType)}${stored('advanceAmount',(r.advanceCents/100).toFixed(2))}${stored('promotion',r.promotion)}</div><article class="contract-inline-paper" data-contract-inline></article><details class="contract-body-editor"><summary>编辑整份正文 / 模板占位符</summary><p class="hint">使用 {{字段名}} 自动填入对应资料，普通条款也可点击“修改本段”。</p><textarea name="body" maxlength="50000" required>${esc(r.body)}</textarea></details></fieldset><div class="card-actions contract-editor-bottom">${button('检查完整性','data-contract-check')}${button('预览','data-contract-draft-preview')}${!locked&&!asTemplate?button('保存为模板','data-contract-save-template'):''}</div><div data-contract-issues></div>`,locked?null:async data=>{await api((asTemplate?'contractTemplates':'contracts')+(r.id?'/'+r.id:''),r.id?'PATCH':'POST',read(data,r));},'',locked);
   const form=document.querySelector('#editor-form'),get=()=>locked?r:read(new FormData(form),r);
   const control=name=>[...form.elements].find(el=>el.name===name);
   function setValue(name,value){let input=control(name);if(!input){input=document.createElement('input');input.type='hidden';input.name=name;form.querySelector('[data-contract-storage]').append(input);}input.value=value;}
   function repaint(){
     try {form.querySelector('[data-contract-inline]').innerHTML=inlineContractHTML(get(),esc,locked)+(locked?signatureHTML(r,esc):'');}
     catch(error){form.querySelector('[data-contract-inline]').innerHTML=`<p class="banner error">${esc(error.message)}</p>`;}
   }
   function markChanged(){repaint();form.dispatchEvent(new Event('draft-change',{bubbles:true}));}
   function fieldPopup(title,contents,apply){
     const popup=document.createElement('dialog');popup.className='contract-field-dialog';popup.innerHTML=`<form><div class="dialog-heading"><h2>${esc(title)}</h2><button type="button" data-cancel aria-label="关闭">×</button></div>${contents}<p class="hint" data-popup-error></p><div class="dialog-actions"><button type="button" class="button" data-cancel>取消</button><button type="submit" class="button primary">应用修改</button></div></form>`;
     document.body.append(popup);popup.addEventListener('close',()=>popup.remove(),{once:true});popup.querySelectorAll('[data-cancel]').forEach(el=>el.onclick=()=>popup.close());
     popup.querySelector('form').onsubmit=event=>{event.preventDefault();try{apply(new FormData(event.target));markChanged();popup.close();}catch(error){popup.querySelector('[data-popup-error]').textContent=error.message;}};
     popup.querySelectorAll('[data-preset-choice]').forEach(el=>el.onclick=()=>{popup.querySelector('[name=value]').value=contractPresets[el.dataset.presetKey][Number(el.dataset.presetChoice)];});
     popup.showModal();return popup;
   }
   function editPromotion(){
     const current=get(),f=current.fields,platforms=['微信朋友圈','小红书','微信公众号','抖音','视频号','微博','哔哩哔哩','官网 / 作品集'],chosen=String(f.promotionChannels || '').split('、');
     const area=(name,label,value,placeholder)=>`<label class="field">${label}<textarea name="${name}" maxlength="2000" placeholder="${placeholder}">${esc(value || '')}</textarea></label>`;
     const popup=fieldPopup('作品展示 / 肖像授权',`<p class="hint">仅设置拟约定的授权条款，不会自动发布客片。须由有权授权的人明确同意。</p><label class="field">是否拟授权公开展示<select name="promotion"><option value="no" ${current.promotion!=='yes'?'selected':''}>不授权</option><option value="yes" ${current.promotion==='yes'?'selected':''}>按下述范围单独确认授权</option></select></label><div class="contract-promotion-settings"><span class="field">发布平台（可多选）</span><div class="contract-platforms">${platforms.map(value=>`<label><input type="checkbox" name="channel" value="${esc(value)}" ${chosen.includes(value)?'checked':''}>${value}</label>`).join('')}</div><label class="field">其他平台（选填）<input name="otherChannel" value="${esc(chosen.filter(value=>value && !platforms.includes(value)).join('、'))}" maxlength="300"></label>${area('promotionAccounts','发布账号 / 工作室名称',f.promotionAccounts,'例如：本人微信朋友圈、小红书「某某摄影」账号')}${area('promotionWorks','允许发布的作品与内容',f.promotionWorks,'例如：经客户逐张确认的精选照片，不含私密画面')}${area('promotionTerm','授权期限',f.promotionTerm,'例如：自作品交付之日起两年')}${area('promotionConfirmation','发布前及权利人的确认方式',f.promotionConfirmation,'例如：相关人物单独签字，并经微信逐张确认后发布')}<p class="hint">涉及婚礼宾客、儿童等其他人物时，应另核对相应权利人或监护人的许可。当前条款不包含付费广告投放、转售及无关产品代言。</p></div>`,data=>{
       const yes=data.get('promotion')==='yes';
       const values={promotionChannels:[...data.getAll('channel'),String(data.get('otherChannel') || '').trim()].filter(Boolean).join('、')};
       for(const key of ['promotionAccounts','promotionWorks','promotionTerm','promotionConfirmation'])values[key]=String(data.get(key) || '').trim();
       const scope=yes?promotionScopeText(values):'不授权公开展示；如需展示另行取得明确许可。';
       for(const [key,value] of Object.entries(values))setValue('cf:'+key,value);
       setValue('cf:promotionScope',scope);setValue('promotion',yes?'yes':'no');
     });
     const toggle=()=>{const disabled=popup.querySelector('[name=promotion]').value!=='yes';popup.querySelectorAll('.contract-promotion-settings input,.contract-promotion-settings textarea').forEach(el=>el.disabled=disabled);popup.querySelector('.contract-promotion-settings').classList.toggle('is-disabled',disabled);};popup.querySelector('[name=promotion]').onchange=toggle;toggle();
   }
   form.addEventListener('click',event=>{
     if(locked)return;const el=event.target.closest('[data-contract-field],[data-contract-block]');if(!el)return;
     const key=el.dataset.contractField;
     if(key==='__presets'){
       const defaults={delivery:r.kind==='video'?2:0,acceptance:0,revisions:0,rawFiles:r.kind==='video'?2:0,payment:2,extras:0,cancellation:0,copyright:0,backup:1};
       fieldPopup('选择常用合同方案',`<p class="hint">选项会生成完整条款。默认只填空白内容，特殊要求仍可点击正文微调；不会改变展示授权。</p>${Object.entries(defaults).map(([field,index])=>`<label class="field">${contractFieldLabels[field]}<select name="preset:${field}">${contractPresets[field].map((value,i)=>`<option value="${i}" ${i===index?'selected':''}>${esc(value)}</option>`).join('')}</select></label>`).join('')}<label class="contract-consent"><input type="checkbox" name="replace">同时替换这些项目已有的填写内容</label>`,data=>{
         for(const field of Object.keys(defaults))if(!control('cf:'+field)?.value.trim() || data.has('replace'))setValue('cf:'+field,contractPresets[field][Number(data.get('preset:'+field))]);
       });return;
     }
     if(key==='promotionRule' || key==='promotionScope'){editPromotion();return;}
     if(key==='advanceType' || key==='advanceRule'){
       fieldPopup('预付款 / 定金约定',`<label class="field">款项性质<select name="advanceType">${[['prepayment','预付款'],['deposit','定金'],['none','无预付款']].map(([key,label])=>`<option value="${key}" ${get().advanceType===key?'selected':''}>${label}</option>`).join('')}</select></label><p class="hint">预付款与定金不同；定金不得超过合同总价的20%。约定金额不代表实际到账。</p>`,data=>setValue('advanceType',data.get('advanceType')));return;
     }
     if(el.hasAttribute('data-contract-block')){
       const index=Number(el.dataset.contractBlock),blocks=control('body').value.split(/\n\s*\n/);
       fieldPopup('修改合同段落',`<label class="field">条款内容<textarea name="value" maxlength="50000" rows="12">${esc(blocks[index])}</textarea></label><p class="hint">可保留 {{字段名}} 以继续自动填充资料。</p>`,data=>{blocks[index]=String(data.get('value'));setValue('body',blocks.join('\n\n'));syncCustomFields();});return;
     }
     const name=key==='__title'?'title':derivedKeys.has(key)?key:'cf:'+key;
     const title=key==='__title'?'合同名称':{totalAmount:'合同总价（元）',advanceAmount:'约定预付款 / 定金（元）'}[key] || contractFieldLabels[key] || key;
     const value=control(name)?.value || '',type=['start','end'].includes(key)?'datetime-local':['totalAmount','advanceAmount'].includes(key)?'text':'';
     fieldPopup(title,`${contractPresets[key]?`<div class="contract-preset-options">${contractPresets[key].map((value,index)=>`<button type="button" class="button small" data-preset-key="${key}" data-preset-choice="${index}">${esc(value)}</button>`).join('')}</div><p class="hint">点击选择后可继续微调。</p>`:''}<label class="field">${esc(title)}${type?`<input name="value" type="${type}" value="${esc(value)}" ${['totalAmount','advanceAmount'].includes(key)?'inputmode="decimal"':''}>`:`<textarea name="value" maxlength="10000" rows="5">${esc(value)}</textarea>`}</label>`,data=>{const next=String(data.get('value'));if(['totalAmount','advanceAmount'].includes(key) && next.trim())cents(next);setValue(name,next);});
   });
   function syncCustomFields(){for(const match of control('body').value.matchAll(/\{\{([^{}]{1,64})\}\}/g)){const key=match[1].trim();if(!derivedKeys.has(key) && !control('cf:'+key))setValue('cf:'+key,'');}}
   control('body').addEventListener('input',()=>{syncCustomFields();repaint();});repaint();
   form.querySelector('[data-contract-check]').onclick=()=>{try{const issues=checkContract(get());form.querySelector('[data-contract-issues]').innerHTML=`<div class="banner info">${issues.length?issues.map(esc).join('<br>'):'基础项目已填写，请双方继续核对条款。'}<br>此检查不是法律审查或效力认证。</div>`;}catch(error){toast(error.message);}};
   form.querySelector('[data-contract-draft-preview]').onclick=()=>{try{preview(get(),false);}catch(error){toast(error.message);}};
   form.querySelector('[data-contract-save-template]')?.addEventListener('click',()=>{
     try {const draft=get();const popup=document.createElement('dialog'),active=dialogSession(popup);popup.className='contract-small-dialog';popup.innerHTML=`<form><h3>保存为模板</h3><p class="hint">当前内容将保存为可复用模板，包含填写的主体资料；模板仅本人和管理人员可见。</p><label class="field">模板名称<input name="name" value="${esc(draft.title)}" required maxlength="120"></label><p data-contract-template-error class="hint"></p><div class="dialog-actions"><button type="button" class="button" data-cancel>取消</button><button type="submit" class="button primary">保存模板</button></div></form>`;document.body.append(popup);popup.addEventListener('close',()=>popup.remove(),{once:true});popup.querySelector('[data-cancel]').onclick=()=>popup.close();popup.querySelector('form').onsubmit=async event=>{event.preventDefault();if(!active())return;const submit=popup.querySelector('[type=submit]');submit.disabled=true;try{await api('contractTemplates','POST',{...draft,title:popup.querySelector('[name=name]').value,bookingId:'',customerId:'',status:'draft',signatureNote:''});if(!active())return;await reload();if(!active())return;popup.close();}catch(error){if(!active())return;popup.querySelector('[data-contract-template-error]').textContent=error.message;submit.disabled=false;}};popup.showModal();}catch(error){toast(error.message);}
   });
 }
 function preview(r,exported=false){
   const text=exported?r.text:renderContract(r),popup=document.createElement('dialog');popup.className='contract-preview';
   popup.innerHTML=`<div class="contract-preview-actions"><strong>${exported?'已留存导出版本':'合同预览'}</strong>${button('关闭','data-contract-close')}${exported?button('下载文档','data-contract-download')+button('打印 / 存为PDF','data-contract-print'):''}</div><p class="hint contract-preview-hint">${exported?'此版本为导出时内容，后续编辑不追改。':'此为预览；请先保存合同，再在列表中导出并留存版本。'}</p><article class="contract-paper"><pre>${esc(text)}</pre>${signatureHTML(r,esc)}</article>`;
   document.body.append(popup);popup.addEventListener('close',()=>popup.remove(),{once:true});popup.querySelector('[data-contract-close]').onclick=()=>popup.close();
   const documentHTML=()=>`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>${esc(r.title)}</title><style>body{font:15px/1.9 serif;color:#111;max-width:760px;margin:32px auto;padding:24px}.contract-signed-parties{display:flex;gap:24px}.contract-signed-parties section{flex:1}.contract-signed-parties svg{width:100%;max-width:300px;height:auto}pre{white-space:pre-wrap;overflow-wrap:anywhere;font:inherit}@page{size:A4;margin:20mm}h1{font-size:20px} @media print{body{padding:0;margin:0}}</style><body><pre>${esc(text)}</pre>${signatureHTML(r,esc)}</body></html>`;
   popup.querySelector('[data-contract-download]')?.addEventListener('click',()=>{const url=URL.createObjectURL(new Blob([documentHTML()],{type:'text/html;charset=utf-8'})),a=document.createElement('a');a.href=url;a.download=r.title.replace(/[\\/:*?"<>|]/g,'_')+'.html';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);});
   popup.querySelector('[data-contract-print]')?.addEventListener('click',()=>{const frame=document.createElement('iframe');frame.className='contract-print-frame';frame.setAttribute('sandbox','allow-same-origin allow-modals');document.body.append(frame);frame.onload=()=>{frame.contentWindow.focus();frame.contentWindow.print();};frame.srcdoc=documentHTML();setTimeout(()=>frame.remove(),60000);});
   popup.showModal();
 }
 function handwrite(r){
   const issues=checkContract(r);if(issues.length){openEditor('签署前请完善合同',`<div class="banner info">${issues.map(esc).join('<br>')}</div>`,null,'',true);return;}
   const popup=document.createElement('dialog'),active=dialogSession(popup);popup.className='contract-sign-dialog';
   const today=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
   popup.innerHTML=`<form><div class="dialog-heading"><h2>双方手写签署</h2><button type="button" data-sign-close aria-label="关闭签署">×</button></div><p class="hint">请甲乙双方本人阅读并在同一设备依次签名。此处留存手写记录，未核验真实身份，不等同第三方认证电子签约。</p><article class="contract-sign-text"><pre>${esc(renderContract(r))}</pre></article>${['partyA','partyB'].map((party,index)=>`<section class="contract-sign-pad" data-party="${party}"><h3>${index===0?'甲方':'乙方'}签署</h3><label class="field">签署人 / 有权代表姓名<input name="${party}Name" value="${esc(r.fields[party])}" required maxlength="120"></label><label class="field">实际签署日期<input name="${party}Date" type="date" value="${today}" max="${today}" required></label><canvas width="900" height="330" aria-label="${index===0?'甲方':'乙方'}本人手写签名"></canvas><button type="button" class="link-button" data-clear-sign="${party}">清除重签</button></section>`).join('')}<label class="contract-consent"><input type="checkbox" name="confirmed" required>双方已阅读以上最终正文，确认本人或有权代表手写签名，并同意按所选日期留存本合同签署记录。</label>${r.promotion==='yes'?'<label class="contract-consent"><input type="checkbox" name="promotionConfirmed" required>双方单独确认第四条约定的作品展示范围和期限；签署人仅在本人有权范围授权，不代替其他人物或监护人同意。</label>':''}<p class="hint" data-sign-error></p><div class="dialog-actions"><button type="button" class="button" data-sign-close>取消</button><button type="submit" class="button primary">确认双方签署并锁定版本</button></div></form>`;
   document.body.append(popup);const strokes={partyA:[],partyB:[]};
   for(const party of ['partyA','partyB']){
     const canvas=popup.querySelector(`[data-party="${party}"] canvas`),g=canvas.getContext('2d');g.strokeStyle='#172b24';g.lineWidth=3;g.lineCap='round';g.lineJoin='round';let drawing=null,pointer=null;
     const point=event=>{const box=canvas.getBoundingClientRect();return [Math.max(0,Math.min(1,(event.clientX-box.left)/box.width)),Math.max(0,Math.min(1,(event.clientY-box.top)/box.height))];};
     canvas.onpointerdown=event=>{if(pointer!==null)return;event.preventDefault();pointer=event.pointerId;canvas.setPointerCapture(pointer);drawing=[point(event)];};
     canvas.onpointermove=event=>{if(event.pointerId!==pointer || !drawing)return;event.preventDefault();const previous=drawing.at(-1),next=point(event);g.beginPath();g.moveTo(previous[0]*900,previous[1]*330);g.lineTo(next[0]*900,next[1]*330);g.stroke();drawing.push(next);};
     const finish=event=>{if(event.pointerId!==pointer)return;if(drawing?.length>1)strokes[party].push(drawing);drawing=null;pointer=null;};
     canvas.onpointerup=finish;canvas.onpointercancel=finish;canvas.onlostpointercapture=finish;
     popup.querySelector(`[data-clear-sign="${party}"]`).onclick=()=>{strokes[party]=[];g.clearRect(0,0,900,330);};
   }
   popup.querySelectorAll('[data-sign-close]').forEach(el=>el.onclick=()=>popup.close());popup.addEventListener('close',()=>popup.remove(),{once:true});
   popup.querySelector('form').onsubmit=async event=>{
     event.preventDefault();if(!active())return;const data=new FormData(event.target),signatures={};
     for(const party of ['partyA','partyB']){if(!strokes[party].length){popup.querySelector('[data-sign-error]').textContent='需要甲乙双方本人完整手写签名';return;}signatures[party]={name:data.get(party+'Name'),date:data.get(party+'Date'),strokes:strokes[party]};}
     const submit=popup.querySelector('[type=submit]');submit.disabled=true;
     try{const result=await api('contracts/'+r.id,'PATCH',{action:'sign',expectedUpdatedAt:r.updatedAt,expectedText:renderContract(r),signatures,confirmed:data.has('confirmed'),promotionConfirmed:data.has('promotionConfirmed')});if(!active())return;await reload();if(!active())return;popup.close();preview(find('contractExports',result.id),true);}catch(error){if(!active())return;popup.querySelector('[data-sign-error]').textContent=error.message;submit.disabled=false;}
   };
   popup.showModal();
 }
 async function exportContract(r){
   const active=captureEditor();
   if(r.status==='void'){toast('已作废合同请仅查看历史版本');return;}
   const issues=checkContract(r);if(issues.length){openEditor('合同待完善',`<div class="banner info">${issues.map(esc).join('<br>')}</div>`,null,'',true);return;}
   const result=await api('contractExports','POST',{contractId:r.id});if(!active())return;await reload();if(!active())return;preview(find('contractExports',result.id),true);
 }
 document.addEventListener('click',async event=>{
   const el=event.target.closest('button');if(!el || getBusy() || acting || !state())return;
   try{
     if(el.dataset.contractTab){tab=el.dataset.contractTab;render();return;}
     if(el.dataset.contractNew){edit(blankContract(el.dataset.contractNew));return;}
     if(el.dataset.contractAction==='choose'){choose();return;}
     if(el.dataset.contractEdit){edit(find('contracts',el.dataset.contractEdit));return;}
     if(el.dataset.contractEditTemplate){edit(find('contractTemplates',el.dataset.contractEditTemplate),true);return;}
     if(el.dataset.contractUse){const copy=structuredClone(find('contractTemplates',el.dataset.contractUse));delete copy.id;copy.status='draft';choose(copy);return;}
     if(el.dataset.contractCopy){const copy=structuredClone(find('contracts',el.dataset.contractCopy));delete copy.id;copy.status='draft';copy.signatureNote='';for(const key of ['signatures','signedText','signedAt','signedBy','signingMethod','promotionConfirmed'])delete copy[key];copy.title+='（副本）';edit(copy);return;}
     if(el.dataset.contractViewExport){preview(find('contractExports',el.dataset.contractViewExport),true);return;}
     if(el.dataset.contractPreview){acting=true;await exportContract(find('contracts',el.dataset.contractPreview));return;}
     if(el.dataset.contractHandwrite){handwrite(find('contracts',el.dataset.contractHandwrite));return;}
     if(el.dataset.contractSign){const r=find('contracts',el.dataset.contractSign);openEditor('人工登记已签署',`<p class="hint">仅记录线下或其他平台完成的签署，不在此生成签名。登记后合同正文锁定。</p><label class="field">签署日期、方式与凭证保存位置<textarea name="signatureNote" maxlength="1000" required></textarea></label>`,async data=>{await api('contracts/'+r.id,'PATCH',{...r,status:'signed',signatureNote:data.get('signatureNote')});});return;}
     if(el.dataset.contractVoid){const r=find('contracts',el.dataset.contractVoid);openEditor('登记合同作废',`<p>请先与对方依法处理解除或替换事宜；系统登记不代替双方约定。</p><label class="field">输入“确认作废”<input name="confirm" required pattern="确认作废"></label>`,async data=>{if(data.get('confirm')!=='确认作废')throw Error('请输入确认作废');await api('contracts/'+r.id,'PATCH',{action:'void'});});}
   }catch(error){toast(error.message);}finally{acting=false;}
 });
 document.addEventListener('input',event=>{if(event.target.id!=='contract-search')return;query=event.target.value;const pos=event.target.selectionStart;render();const input=document.querySelector('#contract-search');input.focus();input.setSelectionRange(pos,pos);});
 return {html,newContract:kind=>edit(blankContract(kind))};
}
