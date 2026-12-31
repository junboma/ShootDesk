import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {renderCases,galleryRenderFixture} from './gallery-render-fixture.mjs';

// Frozen output from 0.2.72, before changing the URL construction/row reuse.
const baseline=JSON.parse(fs.readFileSync(new URL('./fixtures/gallery-render-072.json',import.meta.url),'utf8'));
test('图库图集、照片墙、目录详情与旧版HTML和请求逐字一致',async()=>{
 for(const item of renderCases){
  const f=galleryRenderFixture(item);try{
   await f.warm();
   const html=f.gallery.html(),heading=f.gallery.headingActions();
   await f.click({galleryOpen:item.manager?'directory:自动 # &':'saved & #'});
   assert.deepEqual({name:item.name,html,heading,detail:f.gallery.html(),calls:f.calls},baseline.find(row=>row.name===item.name));
  }finally{f.cleanup();}
 }
});
test('热摘要图集绘制按输入线性读取，不为每张缩略图重新扫描媒体',async()=>{
 for(const size of [10,1000]){
  const f=galleryRenderFixture({size,track:true});try{
   await f.warm();f.resetVisits();
   const html=f.gallery.html();
   assert.equal((html.match(/<img /g)||[]).length,size*4);
   assert.ok(f.visits<=size*2,`${size} albums visited ${f.visits} times`);
   f.gallery.headingActions();assert.ok(f.visits<=size*3,'heading rebuilt the filtered media repeatedly');
  }finally{f.cleanup();}
 }
});
test('绘制不保留跨状态媒体列表，批量计数排除撤销可见性的图集',async()=>{
 const f=galleryRenderFixture({manager:true});try{
  await f.warm();let html=f.gallery.html();
  assert.match(html,/data-gallery-open="directory:自动 # &amp;"/);
  assert.doesNotMatch(html,/不应重复出现/);
  await f.click({gallery:'batch-start'});
  await f.change({id:'',dataset:{galleryAlbum:'saved & #'},checked:true});
  await f.change({id:'',dataset:{galleryAlbum:'directory:自动 # &'},checked:true});
  assert.match(f.gallery.headingActions(),/已选 2 组/);
  f.state.media=[{id:'new',title:'换号后的客片',kind:'album',url:'https://example.invalid/new'}];f.setManager(false);
  html=f.gallery.html();assert.match(html,/换号后的客片/);
  assert.doesNotMatch(html,/婚礼|自动 #|照片 &amp;/);
  assert.match(f.gallery.headingActions(),/已选 0 组/);
  f.gallery.resetSession();f.state.settings.galleryRoot='/new';f.setAutomatic([]);
  html=f.gallery.html();await f.settle();assert.doesNotMatch(html,/directory:自动|不应重复出现/);
 }finally{f.cleanup();}
});
