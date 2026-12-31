import {performance} from 'node:perf_hooks';
import {galleryRenderFixture} from '../tests/gallery-render-fixture.mjs';

for(const size of [100,1000]){
 const f=galleryRenderFixture({size,track:true});await f.warm();
 const times=[];let html;
 for(let i=0;i<8;i++){f.resetVisits();const start=performance.now();html=f.gallery.html();if(i)times.push(performance.now()-start);}
 times.sort((a,b)=>a-b);
 console.log(JSON.stringify({albums:size,thumbnails:(html.match(/<img /g)||[]).length,mediaVisits:f.visits,medianMs:times[3]}));f.cleanup();
}
