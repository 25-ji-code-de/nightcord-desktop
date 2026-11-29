import {webReference, browserOptions} from './web-reference.mjs';
// Focused chat fixtures and computed layout metrics for native parity review.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/spacing/web');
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
 for(const width of [360,760,1200]) {
 const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});});
 await page.goto(origin);
 await page.evaluate(()=>{window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.eventBus.emit('room:synced');ui.eventBus.emit('message:received',{name:'雪',user:{id:'fixture',displayName:'雪'},message:'文字'.repeat(90),timestamp:1795910400000});ui.eventBus.emit('room:history-state',{roomname:'nightcord-default',available:true,moreBefore:true});});
 await page.locator('.message-fold summary').click();await page.evaluate(()=>{if(!document.querySelector('.message-fold').open)throw Error('fold closed');if(document.querySelector('.public-chat-history').parentNode!==ui.elements.chatlog)throw Error('history outside scroller');ui.elements.chatlog.scrollTop=0;});
 await page.screenshot({path:resolve(out,`latest-fold-${width}.png`)});metrics.push({width});await page.close();
 }

 await writeFile(resolve(out,'latest-main-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
