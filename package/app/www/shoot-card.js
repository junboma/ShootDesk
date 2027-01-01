// Shared information layout; caller supplies the already-authorized customer.
export function shootCrew(booking,name){
 const rows=[];
 if(booking.photographerId)rows.push(['主导',name(booking.photographerId)]);
 if(booking.kind!=='block'){
  if(booking.makeupArtistId)rows.push(['化妆',name(booking.makeupArtistId)]);
  const assistants=[...new Set(booking.assistantIds||[])];
  if(assistants.length)rows.push(['协作',assistants.map(name).join('、')]);
 }
 return rows;
}
export function shootCardHTML(b,{esc,name,customer=()=>null,statusNames={}},{showDate=true}={}){
 const c=b.kind==='shoot'&&b.editable===true?customer(b.customerId):null;
 const date=b.start.slice(0,10),crew=shootCrew(b,name);
 const contact=c?[c.phone?['手机',c.phone]:null,c.wechat?['微信',c.wechat]:null].filter(Boolean):[];
 return `<span class="shoot-summary"><span class="shoot-summary-when">${showDate?`<time class="shoot-summary-date" datetime="${esc(date)}">${esc(date.slice(5).replace('-','.'))}</time>`:''}<strong>${esc(b.start.slice(11,16))}</strong><small>至 ${esc(b.end.slice(11,16))}${b.end.slice(0,10)!==date?' · 次日':''}</small><span class="shoot-summary-place">⌖ ${esc(b.location||'地点待定')}</span></span><span class="shoot-summary-subject"><strong class="shoot-summary-title" title="${esc(b.title||'拍摄安排')}">${esc(b.title||'拍摄安排')}</strong>${c?`<span class="shoot-summary-customer">${esc(c.name)}</span>`:''}${contact.map(([label,value])=>`<small class="shoot-summary-contact"><span>${label}</span> ${esc(value)}</small>`).join('')}<small class="shoot-summary-status ${esc(b.status)}">${b.kind==='block'?'休息 / 不可约':esc(statusNames[b.status]||b.status)}</small></span><span class="shoot-summary-crew">${crew.map(([role,person])=>`<span><small>${role}</small><b>${esc(person)}</b></span>`).join('')}</span></span>`;
}
