import {webReference, browserOptions} from './web-reference.mjs';
// Palette colors and tool status controls from the actual pinned main entry point.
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
 for(const palette of ['gray-purple','indigo','plum-orchid']) {
 const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});});
 await page.goto(origin);
 await page.evaluate(palette=>{
  document.documentElement.dataset.palette=palette;
  window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('native-parity');
  ui.elements.roomName.textContent='作业';
  const users=['K','雪','えななん · 一起完成今晚的新作品'].map((displayName,i)=>({id:['k','yuki','ena'][i],displayName,authenticated:false}));
  ui.eventBus.emit('session:updated',{user:users[0]});users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');
  const texts=['今晚也一起完成新的作品。','第一行文字\n第二行：夜の作業を続けよう。','@K 收到，稍后回复你。','**加粗** 与普通文字，检查基线。'];
  texts.forEach((message,i)=>ui.eventBus.emit('message:received',{name:users[i%3].displayName,user:users[i%3],message,timestamp:1795003200000+i*60000}));
  window.features=new SidebarFeatures(ui);ui.sidebarFeatures=features;
 },palette);
 await page.locator('#messages .message').nth(3).waitFor();
 await page.evaluate(()=>{document.querySelectorAll('.mention-notice button').forEach(el=>el.click());ui.elements.roomName.textContent='作业';features.open('search');});
 await page.locator('.tool-message').first().hover({position:{x:5,y:5}});await page.evaluate(()=>document.activeElement?.blur());
 for(const state of ['search','filters','help','table']) {
  if(state==='filters') {await page.locator('.tools-search-options > summary').click();await page.mouse.move(width-1,639);}
  if(state==='help') await page.evaluate(()=>features.open('help'));
  if(state==='table') {
   await page.getByRole('searchbox',{name:'搜索帮助',exact:true}).fill('内容没有保存');
   await page.locator('.help-article:visible').getByRole('link',{name:'哪些内容可以跨设备同步'}).click();await page.mouse.move(width-1,639);
  }
  await page.screenshot({path:resolve(out,`tool-palette-${state}-${palette}-${width}.png`)});
  metrics.push(await page.evaluate(({width,palette,state})=>({width,palette,state,items:[...document.querySelectorAll('.tools-header,.tools-room,.tools-search-options[open] summary,.tools-filters,.tool-message:hover,.help-topic,.help-article,.help-prose th,.help-prose td')].filter(e=>e.getBoundingClientRect().height).map(e=>{const r=e.getBoundingClientRect(),s=getComputedStyle(e);return {label:e.className||e.tagName,x:r.x,y:r.y,w:r.width,h:r.height,color:s.color,background:s.backgroundColor,border:s.borderBottomColor,pressed:e.getAttribute('aria-pressed')}})}),{width,palette,state}));
 }
 await page.close();
 }
 }

 await writeFile(resolve(out,'tool-palette-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
