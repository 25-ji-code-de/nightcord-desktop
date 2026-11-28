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
   const wires=['请 <$SEKAI:Mention:type=user;display=雪:yuki> 看看这段。','<$SEKAI:Mention:type=ai;display=Nako:nako> 帮忙整理计划。','<$SEKAI:Mention:type=all:everyone> 一起完成新的作品。','<$SEKAI:Mention:type=role;display=作曲:composer> 和 <$SEKAI:Mention:type=ai;display=未登记:unknown>。','<$SEKAI:Mention:type=user;display=这是很长的显示名称用于检查窄窗标签是否保持单行和完整复制:long-name> 后续文字。'];
   wires.forEach((message,i)=>ui.eventBus.emit('message:received',{name:'K',user:users[0],message,timestamp:new Date('2026-11-28T15:30:00+08:00').getTime()+i*60000}));document.activeElement?.blur();return wires;
  },palette);
  await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`mention-chip-${palette}-${width}.png`)});metrics.push({width,palette,wires,nodes:await page.evaluate(()=>[...document.querySelectorAll('.message-header,.sekai-mention')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,color:s.color,background:s.backgroundColor,opacity:s.opacity}}))});const mention=page.locator('.sekai-mention-user').first();await mention.hover();
  await page.screenshot({path:resolve(out,`mention-chip-hover-${palette}-${width}.png`)});
  const actions=await page.locator('.sekai-mention').evaluateAll(nodes=>nodes.map(n=>({type:n.dataset.mentionType,id:n.dataset.mentionId,role:n.getAttribute('role'),tab:n.tabIndex})));
  if(actions.some(n=>['all','role'].includes(n.type)&&n.role==='button')||actions.find(n=>n.id==='unknown')?.role==='button')throw new Error('Unexpected main mention action');
  await page.locator('.sekai-mention-ai[data-mention-id="nako"]').click();
  const draft=await page.evaluate(()=>ui.elements.chatInput.value);
  if(draft!=='<$SEKAI:Mention:type=ai;display=Nako:nako> ')throw new Error('Main AI insertion mismatch: '+draft);
  metrics.push({width,palette,actions,draft});
  await page.close();
 }
 await writeFile(resolve(out,'mention-chip-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
