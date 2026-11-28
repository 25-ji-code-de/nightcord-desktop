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
   const wires=['<$SEKAI:Files:name=project.zip;size=2048;type=application/zip:https://fixture.invalid/project.zip>','<$SEKAI:Files:name=notes.txt;size=25;type=text/plain:https://fixture.invalid/notes.txt>','<$SEKAI:Embed:title=一起完成新的作品;desc=保存本次作业的进度与参考资料，继续完善细节。;color=82D18F:https://example.org/work/session/25>'];
   wires.forEach((message,i)=>ui.eventBus.emit('message:received',{name:'K',user:users[0],message,timestamp:new Date('2026-11-28T15:30:00+08:00').getTime()+i*60000}));document.activeElement?.blur();return wires;
  },palette);
  await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`card-palette-${palette}-${width}.png`)});metrics.push({width,palette,wires,nodes:await page.evaluate(()=>[...document.querySelectorAll('.sekai-file-card,.sekai-file-icon,.sekai-file-name,.sekai-file-meta,.sekai-file-action,.sekai-link-card,.sekai-link-site,.sekai-link-title,.sekai-link-desc,.sekai-link-url,.sekai-link-arrow')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,color:s.color,background:s.backgroundColor,opacity:s.opacity}}))});for(const [state,selector] of [['file-hover','.sekai-file-card'],['link-hover','.sekai-link-card']]) {
   const box=await page.locator(selector).first().boundingBox();await page.mouse.move(box.x+5,box.y+box.height/2);
   await page.screenshot({path:resolve(out,`card-palette-${state}-${palette}-${width}.png`)});
  }
  await page.close();
 }
 await writeFile(resolve(out,'card-palette-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
