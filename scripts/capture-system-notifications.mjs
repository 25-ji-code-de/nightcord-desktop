import {webReference, browserOptions} from './web-reference.mjs';
// Real main PWA settings, with browser delivery mocked; no registration or notification leaves this process.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/settings/web');
await mkdir(out, {recursive:true});
const server = createServer(async(req,res)=>{
 try {
  const path = resolve(root, '.'+decodeURIComponent(new URL(req.url,'http://local').pathname).replace(/\/$/,'/index.html'));
  if (!path.startsWith(root+sep)) return res.writeHead(403).end();
  res.setHeader('Content-Type', {'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.png':'image/png'}[extname(path)] || 'application/octet-stream');
  res.end(await readFile(path));
 } catch { res.writeHead(404).end(); }
});
await new Promise(done=>server.listen(0,'127.0.0.1',done));
const origin=`http://127.0.0.1:${server.address().port}`;
let browser;
const metrics=[];
try {
 browser=await chromium.launch(browserOptions());
 for (const width of [320,360,760,1200]) for(const state of ['guest','enabled','paused','denied']) {
  const page=await browser.newPage({viewport:{width,height:780},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   if(url.pathname==='/api/push/config')return route.fulfill({contentType:'application/json',body:JSON.stringify({enabled:true,publicKey:'fixture'})});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(async({state,origin})=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   const user=state==='guest'?null:{id:'sekai:self',displayName:'K',authenticated:true};
   ui.eventBus.emit('session:updated',{user:user||{id:'fixture',displayName:'K',authenticated:false}});ui.eventBus.emit('room:synced');
   // Keep the real main PushNotifications and pwa.js execution paths. Only
   // browser registration/delivery and HTTP are replaced by local fixtures.
   window.nightcord={ui,eventBus:ui.eventBus,directMessages:{base:origin+'/api/dm',user,ready:false,conversations:new Map()},identity:{getAccessToken:async()=>null}};
   window.fixtureRegistration={active:{postMessage(_message,ports){ports[0].postMessage({ok:true});}},pushManager:{getSubscription:async()=>null},addEventListener(){}};
   Object.defineProperty(navigator.serviceWorker,'register',{configurable:true,value:async()=>fixtureRegistration});
   Object.defineProperty(navigator.serviceWorker,'ready',{configurable:true,value:Promise.resolve(fixtureRegistration)});
   Object.defineProperty(Notification,'requestPermission',{configurable:true,value:async()=>state==='denied'?'denied':'granted'});
  },{state,origin});
  await page.addScriptTag({content:await readFile(resolve(root,'pwa.js'),'utf8')});
  await page.waitForFunction(()=>!!nightcord.pushNotifications);
  await page.evaluate(async state=>{
   const push=nightcord.pushNotifications;await push.ready;
   if(state==='enabled'||state==='paused')push.state={ownerId:'sekai:self',publicKey:'fixture',pausedUntil:state==='paused'?Date.now()+3600000:0,rooms:{}};
  },state);
  await page.locator('#navigation-settings').evaluate(el=>el.click());
  const back=page.locator('.settings-back');if(await back.isVisible())await back.click();
  await page.locator('[data-settings-page="pwa"]').click();
  if(state==='denied')await page.locator('#pwa-push-enable').click();
  await page.mouse.move(width-1,779);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`system-notifications-${state}-${width}.png`)});
  metrics.push(await page.evaluate(({width,state})=>({width,state,items:[...document.querySelectorAll('.settings-header,.settings-content,.pwa-section,.pwa-section h3,.pwa-actions button,.pwa-section .settings-description,.settings-footer')].filter(el=>el.getBoundingClientRect().width).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.className||el.tagName,text:el.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,gap:s.gap,margin:s.margin,padding:s.padding};})}),{width,state}));
  await page.close();
 }
 await writeFile(resolve(out,'system-notification-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
