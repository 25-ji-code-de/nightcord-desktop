import {webReference, browserOptions} from './web-reference.mjs';
// Main settings categories and responsive alert controls; no device playback.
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
 for (const width of [320,360,760,1200]) {
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   ui.eventBus.emit('session:updated',{user:{id:'fixture',displayName:'K',authenticated:false}});
   ui.eventBus.emit('room:synced');
  });
  await page.locator('#navigation-settings').evaluate(el=>el.click());
  await page.screenshot({path:resolve(out,`settings-home-${width}.png`)});
  for(const category of ['sound','messages','presence']) {
   const back=page.locator('.settings-back');if(await back.isVisible()) await back.click();
   await page.locator(`[data-settings-page="${category}"]`).click();
   await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`settings-${category}-${width}.png`)});
   metrics.push(await page.evaluate(({width,category})=>({width,category,items:[...document.querySelectorAll('.settings-header,.settings-content,.alert-general,.alert-toggle,.alert-volume,.alert-select,.alert-kind-heading,.alert-segments,.alert-kind-controls,.alert-disclosure,.settings-footer')].filter(el=>el.getBoundingClientRect().width).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.className,text:el.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,gap:s.gap};})}),{width,category}));
  }
  await page.close();
 }
 await writeFile(resolve(out,'settings-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
