// Focused chat fixtures and computed layout metrics for native parity review.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = resolve(process.env.NIGHTCORD_WEB_SOURCE || resolve(project, '../nightcord-work'));
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/chat-web');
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
 browser=await chromium.launch(process.env.NIGHTCORD_BROWSER_CHANNEL ? {channel:process.env.NIGHTCORD_BROWSER_CHANNEL} : {});
 for (const width of [360,760,1200]) {
  const page=await browser.newPage({viewport:{width,height:540},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('native-parity');
   ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん'].map((displayName,i)=>({id:['k','yuki','ena'][i],displayName,authenticated:false}));
   ui.eventBus.emit('session:updated',{user:users[0]});
   users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');
   const texts=['今晚也一起完成新的作品。','第一行文字\n第二行：夜の作業を続けよう。','@K 收到，稍后回复你。','**加粗** 与普通文字，检查基线。'];
   texts.forEach((message,i)=>ui.eventBus.emit('message:received',{name:users[i%3].displayName,user:users[i%3],message,timestamp:new Date('2026-11-18T20:00:00+08:00').getTime()+i*60000}));
   document.activeElement?.blur();document.querySelector('#messages').scrollTop=0;
  });
  await page.locator('#messages .message').nth(3).waitFor();
  await page.evaluate(()=>{
   document.querySelectorAll('#messages .message-time').forEach((el,i)=>el.textContent=`20:0${i}`);
   document.querySelectorAll('.mention-notice button').forEach(el=>el.click());
   ui.elements.roomName.textContent='作业';
   document.activeElement?.blur();document.querySelector('#messages').scrollTop=0;
  });
  const cdp=await page.context().newCDPSession(page);
  await cdp.send('DOM.enable');await cdp.send('CSS.enable');
  const {root:documentNode}=await cdp.send('DOM.getDocument');
  const fonts=[];
  for (const selector of ['.message-user','.message-time','.message-text .sekai-text-node']) {
   const {nodeId}=await cdp.send('DOM.querySelector',{nodeId:documentNode.nodeId,selector});
   fonts.push({selector,...await cdp.send('CSS.getPlatformFontsForNode',{nodeId})});
  }
  await writeFile(resolve(out,`fonts-${width}.json`),JSON.stringify(fonts,null,2));
  await page.screenshot({path:resolve(out,`chat-${width}.png`)});
  metrics.push(await page.evaluate(width=>{
   const describe=el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {text:el.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,fontFamily:s.fontFamily,lineHeight:s.lineHeight,padding:s.padding,gap:s.gap,color:s.color,background:s.backgroundColor};};
   return {width,rows:[...document.querySelectorAll('#messages .message')].map(el=>({row:describe(el),avatar:describe(el.querySelector('.avatar')),header:describe(el.querySelector('.message-header')),author:describe(el.querySelector('.message-user')),time:describe(el.querySelector('.message-time')),body:describe(el.querySelector('.message-text'))}))};
  },width));
  await page.locator('#messages .message').nth(2).hover();
  await page.screenshot({path:resolve(out,`chat-hover-${width}.png`)});
  await page.close();
 }
 await writeFile(resolve(out,'metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
