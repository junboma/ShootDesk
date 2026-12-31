// Text remains readable for user-defined colors, including white and pastels.
export function colorLuminance(color){
 if(!/^#[0-9a-f]{6}$/i.test(color))return 0;
 const [r,g,b]=color.slice(1).match(/../g).map(value=>{const channel=parseInt(value,16)/255;return channel<=.04045?channel/12.92:((channel+.055)/1.055)**2.4;});
 return .2126*r+.7152*g+.0722*b;
}
export function readableColor(color){
 if(!/^#[0-9a-f]{6}$/i.test(color))return '#253036';
 let rgb=color.slice(1).match(/../g).map(value=>parseInt(value,16));
 while(colorLuminance('#'+rgb.map(value=>value.toString(16).padStart(2,'0')).join(''))>.16)rgb=rgb.map(value=>Math.floor(value*.9));
 return '#'+rgb.map(value=>value.toString(16).padStart(2,'0')).join('');
}
export function colorVariables(color,name){
 const safe=/^#[0-9a-f]{6}$/i.test(color)?color:'#7e8992';
 return `${name}:${safe};--color-text:${readableColor(safe)};--color-on:${colorLuminance(safe)>.179?'#000000':'#ffffff'}`;
}
export const rainbowColors = [
 ['浅红','#f2b8bd'], ['浅橙','#f5c99f'], ['浅黄','#f1e2a0'], ['浅绿','#b7d9b8'],
 ['浅青','#afe0de'], ['浅蓝','#b9d2f1'], ['浅紫','#d4c3eb'], ['浅粉','#efc1d8'],
 ['珊瑚红','#e77b83'], ['杏橙','#eaaa68'], ['金黄','#dfbd56'], ['草绿','#83b889'],
 ['湖青','#73bab8'], ['晴蓝','#84a9dc'], ['薰衣草','#b095d2'], ['玫瑰粉','#db8eb4'],
 ['红色','#c6535c'], ['橙色','#cf853d'], ['黄色','#bda044'], ['绿色','#4b9368'],
 ['青色','#3c9595'], ['蓝色','#527fbd'], ['紫色','#8c6aad'], ['莓粉','#b9608d'],
 ['酒红','#8f3540'], ['焦橙','#9c592b'], ['深金','#887226'], ['墨绿','#2c6746'],
 ['深青','#246768'], ['藏蓝','#345582'], ['深紫','#61477e'], ['深玫红','#873f63'],
 ['白色','#ffffff'], ['米色','#e8dcc5'], ['驼色','#b99a70'], ['棕色','#856147'],
 ['浅灰','#cbd1d5'], ['灰色','#7e8992'], ['深灰','#4c5963'], ['黑色','#253036']
];

// Enhance native color fields, including fields inserted by secondary dialogs.
export function installColorPresets(root=document){
 const enhanced=new WeakMap();
 const enhance=input=>{
  if(enhanced.has(input))return;
  const doc=input.ownerDocument;
  const host=doc.createElement('div');host.className='color-preset-picker';
  const palette=doc.createElement('div');palette.className='color-preset-swatches';palette.setAttribute('role','group');palette.setAttribute('aria-label','常用彩虹配色');
  const buttons=rainbowColors.map(([name,color])=>{
   const button=doc.createElement('button');button.type='button';button.className='color-preset-swatch';button.style.setProperty('--swatch-color',color);button.style.setProperty('--swatch-check',colorLuminance(color)>.179?'#000000':'#ffffff');button.title=name;button.setAttribute('aria-label',name);button.textContent='✓';
   button.onclick=event=>{event.preventDefault();if(input.matches(':disabled'))return;input.value=color;input.dispatchEvent(new Event('input',{bubbles:true}));input.dispatchEvent(new Event('change',{bubbles:true}));sync();};
   palette.append(button);return button;
  });
  const custom=doc.createElement('div');custom.className='color-preset-custom';
  const caption=doc.createElement('span');caption.textContent='自定义颜色';
  input.before(host);host.append(palette,custom);custom.append(input,caption);
  const sync=()=>buttons.forEach((button,index)=>{button.setAttribute('aria-pressed',String(input.value.toLowerCase()===rainbowColors[index][1]));button.disabled=input.matches(':disabled');});
  enhanced.set(input,sync);input.addEventListener('input',sync);input.addEventListener('change',sync);sync();
 };
 const scan=node=>{if(node.nodeType!==1&&node.nodeType!==9)return;if(node.matches?.('input[type=color]'))enhance(node);node.querySelectorAll('input[type=color]').forEach(enhance);};
 scan(root);
 root.addEventListener('reset',event=>queueMicrotask(()=>event.target.querySelectorAll('input[type=color]').forEach(input=>enhanced.get(input)?.())));
 const observer=new MutationObserver(records=>{for(const record of records){if(record.type==='attributes'){scan(record.target);record.target.querySelectorAll?.('input[type=color]').forEach(input=>enhanced.get(input)?.());enhanced.get(record.target)?.();}else record.addedNodes.forEach(scan);}});
 observer.observe(root,{childList:true,subtree:true,attributes:true,attributeFilter:['disabled']});
 return observer;
}

const paymentRenderers=new WeakMap(),paymentRoots=new WeakSet();
export function paymentMethodCards(root=document){
 if(!paymentRoots.has(root)){paymentRoots.add(root);root.addEventListener('reset',event=>queueMicrotask(()=>event.target.querySelectorAll('select').forEach(select=>paymentRenderers.get(select)?.())));}
 for(const select of root.querySelectorAll('select[name=entryMethod],select[name=quickReceiptMethod],select[name=method]')){
  if(select.dataset.cardPicker)continue;select.dataset.cardPicker='true';select.hidden=true;
  const host=document.createElement('div');host.className='payment-method-cards';host.setAttribute('role','group');host.setAttribute('aria-label','收款方式');select.after(host);
  const buttons=[];
  const choices=[['wechat','微信'],['alipay','支付宝']];
  if([...select.options].some(option=>option.value==='unknown'))choices.push(['unknown','暂不记录']);
  const paint=()=>{for(const [button,value,label] of buttons){const active=select.value===value;button.disabled=select.matches(':disabled');button.setAttribute('aria-pressed',String(active));button.classList.toggle('active',active);button.textContent=value==='unknown'&&active?'暂未记录方式':label;}};
  for(const [value,label] of choices){const button=document.createElement('button');button.type='button';button.className=value==='unknown'?'payment-method-unknown':'payment-method-card '+value;button.onclick=()=>{if(select.matches(':disabled'))return;select.value=value;select.dispatchEvent(new Event('change',{bubbles:true}));};buttons.push([button,value,label]);host.append(button);}
  paymentRenderers.set(select,paint);new MutationObserver(paint).observe(select,{attributes:true,attributeFilter:['disabled']});select.addEventListener('change',paint);paint();
 }
}
