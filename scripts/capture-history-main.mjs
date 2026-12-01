import {webReference, browserOptions} from './web-reference.mjs';
// Real main history merge: local pages must not take focus or change the draft selection.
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
 for(const width of [360,1200]) {
 const page=await browser.newPage({viewport:{width,height:780},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});});
 await page.goto(origin);
 await page.evaluate(()=>{
  window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.eventBus.emit('room:synced');
  ui.messages=Array.from({length:100},(_,i)=>({...ui.createMessageData('雪',`保留第 ${i+1} 行文字，正在阅读。`,10001+i),profile:{id:'fixture',displayName:'雪'}}));ui.renderMessages();
 });
 await page.waitForFunction(()=>!ui.messageBuild&&!ui.messageRenderPending&&ui.messageRenderFrame===null);
 await page.locator('[data-timestamp="10031"]').scrollIntoViewIfNeeded();
 const before=await page.evaluate(()=>{
  const log=ui.elements.chatlog,node=ui.messageIndex.get(10031);ui.isAtBottom=false;
  log.scrollTop+=node.getBoundingClientRect().top-log.getBoundingClientRect().top-24;
  const input=ui.elements.chatInput;input.value='😀 待发送';input.focus({preventScroll:true});input.select();
  return {offset:node.getBoundingClientRect().top-log.getBoundingClientRect().top,draft:input.value,start:input.selectionStart,end:input.selectionEnd};
 });
 for(const count of [0,100,1200]) {
  await page.evaluate(count=>{
   const rows=Array.from({length:count},(_,i)=>({name:'雪',message:`更早的历史 ${i}`,timestamp:10000-count+i,user:{id:'fixture',displayName:'雪'}}));
   rows.push({timestamp:10001,message:'duplicate',name:'雪'});ui.publicHistory.merge(rows,true);
  },count);
  await page.waitForFunction(()=>!ui.messageBuild&&!ui.messageRenderPending&&ui.messageRenderFrame===null);
  // Let the main content-visibility pipeline finish before recording geometry.
  await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  const after=await page.evaluate(()=>{
   const input=ui.elements.chatInput;
   return {offset:ui.messageIndex.get(10031).getBoundingClientRect().top-ui.elements.chatlog.getBoundingClientRect().top,draft:input.value,start:input.selectionStart,end:input.selectionEnd,focused:document.activeElement===input,highlighted:!!document.querySelector('.message-highlighted'),unread:ui.alerts.unread};
  });
  if(Math.abs(after.offset-before.offset)>3||!after.focused||after.highlighted||after.draft!==before.draft||after.start!==before.start||after.end!==before.end||after.unread)throw Error('silent history changed editing '+JSON.stringify(after));
  metrics.push({width,count,before,after});
  await page.screenshot({path:resolve(out,`history-preserve-${width}-${count}.png`)});
 }
 const retry=await page.evaluate(()=>{
  let retries=0;ui.eventBus.on('room:history-retry',()=>retries++);
  ui.eventBus.emit('room:history-state',{roomname:ui.currentRoom,available:true,moreBefore:false,syncing:true});
  const control=ui.publicHistory.button,busyBefore=control.disabled;
  // NightcordManager.syncHistory catches failures by clearing state.syncing;
  // historySyncing/cursor are retained so the retry continues the forward gap.
  ui.eventBus.emit('room:history-state',{roomname:ui.currentRoom,available:true,moreBefore:false,syncing:false,error:'历史消息加载失败，请重试。'});
  const disabled=control.disabled,busy=ui.publicHistory.element.getAttribute('aria-busy');control.click();
  return {busyBefore,disabled,busy,retries,label:control.textContent};
 });
 if(!retry.busyBefore||retry.disabled||retry.busy!=='false'||retry.retries!==1||retry.label!=='重试加载')throw Error('history retry blocked '+JSON.stringify(retry));
 metrics[metrics.length-1].retry=retry;
 await page.close();
 }

 await writeFile(resolve(out,'history-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
