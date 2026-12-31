// Scope is limited to the map picker. Rewrite the SDK's required root path
// into the authenticated application gateway without exposing a public proxy.
const APP='/app/lumotionflow';
self.addEventListener('install',event=>event.waitUntil(self.skipWaiting()));
self.addEventListener('activate',event=>event.waitUntil(self.clients.claim()));
self.addEventListener('fetch',event=>{
 const url=new URL(event.request.url);
 if(url.origin!==self.location.origin || !url.pathname.startsWith(APP+'/_AMapService/'))return;
 const target=new URL(APP+'/api/maps'+url.pathname.slice(APP.length)+url.search,self.location.origin);
 event.respondWith(fetch(target,{method:event.request.method,credentials:'same-origin',cache:'no-store',redirect:'error',headers:{Accept:event.request.headers.get('Accept') || '*/*'}}));
});
