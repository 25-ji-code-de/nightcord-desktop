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
 for(const width of [320,360,760,1200]) for(const palette of ['gray-purple','indigo','plum-orchid']) {
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  const wires=await page.evaluate(palette=>{
   document.documentElement.dataset.palette=palette;
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));
   ui.eventBus.emit('session:updated',{user:users[0]});users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');document.querySelector('#current-channel-name').textContent='作业';
   const inputs=['**短消息**。','<$SEKAI:Reply::1> 接着写正文。','格式 <$SEKAI:Format:color=A78BFA:消息> 与中文长内容，检查预览超出五十个字符时是否正确截断并在窄窗内显示省略号。继续写一小段用于核查。','<$SEKAI:Reply::3> 长引用后继续正文。','[re:1|旧版提供的预览] 兼容已有消息。','<$SEKAI:Reply::999> 尚未载入的引用。'];
   const base=new Date('2026-11-28T15:30:00+08:00').getTime();
   const wires=inputs.map(s=>s.replace(/(Reply::|\[re:)([13])(?=>|\|)/g,(_,prefix,id)=>prefix+(base+(Number(id)-1)*60000)));
   wires.forEach((message,i)=>ui.eventBus.emit('message:received',{name:'K',user:users[0],message,timestamp:base+i*60000}));document.activeElement?.blur();return wires;
  },palette);
  await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`replies-${palette}-${width}.png`)});metrics.push({width,palette,wires,nodes:await page.evaluate(()=>[...document.querySelectorAll('.message-header,.sekai-reply-chip,.sekai-reply-content')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,color:s.color,background:s.backgroundColor,opacity:s.opacity}}))});await page.close();
 }
 await writeFile(resolve(out,'replies-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
