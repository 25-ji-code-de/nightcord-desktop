import {webReference, browserOptions} from './web-reference.mjs';
// Focused chat fixtures and computed layout metrics for native parity review.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/cards/web');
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
 for(const [width,height] of [[320,640],[360,640],[760,640],[1200,640],[760,320]]) {
  const page=await browser.newPage({viewport:{width,height},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.addInitScript(()=>{
   Object.defineProperty(HTMLMediaElement.prototype,'src',{configurable:true,get(){return this.dataset.fixtureSource||'';},set(value){this.dataset.fixtureSource=value;}});
  });
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   const user={id:'guest:fixture',displayName:'K',authenticated:false};
   ui.eventBus.emit('session:updated',{user});ui.addUserToRoster('K',user);ui.eventBus.emit('room:synced');
   const name='混音记录非常长的文件名'.repeat(6)+'.zip';
   const message='<$SEKAI:Files:name='+encodeURIComponent(name)+';size=1024;type=application/zip:https://fixture.invalid/test.zip>';
   ui.eventBus.emit('message:received',{name:'K',user,message,timestamp:1795003200000});
  });
  await page.locator('.sekai-file-card').waitFor();
  await page.evaluate(()=>document.activeElement?.blur());
  await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`file-message-${width}x${height}.png`)});
  metrics.push(await page.locator('.sekai-file-card').evaluate((el,{width,height})=>{const b=el.getBoundingClientRect(),s=getComputedStyle(el);return {width,height,bounds:{x:b.x,y:b.y,w:b.width,h:b.height},font:s.font,children:[...el.children].map(x=>{const r=x.getBoundingClientRect();return {x:r.x,y:r.y,w:r.width,h:r.height}})};},{width,height}));
  for(const kind of ['simple','music']){
   await page.evaluate(kind=>{
    // Prevent metadata downloads and playback; render the actual main component.
    ui.messages=[];ui.messageIndex.clear();ui.messageMeta.clear();ui.elements.chatlog.replaceChildren();
    const extra=kind==='music'?';title=深夜作业配乐;artist=25时的录音':'';
    const message='<$SEKAI:Files:name=record.wav;type=audio/wav;duration=120'+extra+':https://fixture.invalid/record.wav>';
    const user={id:'guest:fixture',displayName:'K',authenticated:false};
    ui.eventBus.emit('message:received',{name:'K',user,message,timestamp:1795003200000});
   },kind);
   await page.locator(kind==='music'?'.sekai-audio-player':'.sekai-audio-player-simple').waitFor();
   await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`audio-${kind}-${width}x${height}.png`)});
   metrics.push(await page.locator(kind==='music'?'.sekai-audio-player':'.sekai-audio-player-simple').evaluate((el,{width,height,kind})=>{const r=el.getBoundingClientRect();return {width,height,kind,bounds:{x:r.x,y:r.y,w:r.width,h:r.height},children:[...el.children].map(n=>{const r=n.getBoundingClientRect();return {class:n.className,x:r.x,y:r.y,w:r.width,h:r.height}})};},{width,height,kind}));
  }
  await page.close();
 }
 await writeFile(resolve(out,'cards-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
