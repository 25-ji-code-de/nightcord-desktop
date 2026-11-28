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
   const commands=new MessageCommands({spacing:s=>pangu.spacingText(s),typeSource:SekaiRenderer.V2_TYPE_SOURCE});
   const inputs=['普通文字、**加粗**、*斜体*、~~删除线~~。','内联 `const count = 25`，检查混排。','> 引用 **加粗**、*斜体* 和 `x+=1`。\n引用后的正文。','`很长的代码LongIdentifierForWrapping1234567890123456789`'];
   const wires=inputs.map(s=>commands.format(s));wires.forEach((message,i)=>ui.eventBus.emit('message:received',{name:'K',user:users[0],message,timestamp:new Date('2026-11-28T15:30:00+08:00').getTime()+i*60000}));document.activeElement?.blur();return wires;
  },palette);
  await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`text-style-${palette}-${width}.png`)});metrics.push({width,palette,wires,nodes:await page.evaluate(()=>[...document.querySelectorAll('.message-header,.sekai-code-inline,.sekai-text-node em,.sekai-text-node del,.sekai-text-node blockquote')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,color:s.color,background:s.backgroundColor,opacity:s.opacity}}))});await page.close();
 }
 await writeFile(resolve(out,'text-style-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
