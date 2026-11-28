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
 for(const width of [320,360,760,1200]) for(const state of ['normal','invalid','submit-hover']) {
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{const url=new URL(route.request().url());if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});});
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));ui.eventBus.emit('session:updated',{user:users[0]});users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');
   window.renamed=null;ui.showNameChooser({mode:'change',currentName:'K'},name=>{window.renamed=name},()=>{});document.activeElement?.blur();
  });
  await page.mouse.move(width-1,0);
  if(state==='invalid'){await page.locator('#name-input').fill('   ');await page.locator('#name-submit').click();await page.evaluate(()=>document.activeElement?.blur());await page.mouse.move(width-1,0)}
  if(state==='submit-hover')await page.locator('#name-submit').hover();
  await page.screenshot({path:resolve(out,`guest-name-${state}-${width}.png`)});
  metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.name-chooser-content,.logo-area,.logo-area svg,#chooser-title,.subtitle,.input-wrapper,.name-input,.input-error,.name-submit,.sekai-or,.sekai-pass-login,.chooser-close')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className.baseVal??n.className,text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,margin:s.margin,color:s.color,background:s.backgroundColor,border:s.border}}))});
  await page.locator('#name-input').fill('  新昵称  ');await page.locator('#name-submit').click();if(await page.evaluate(()=>window.renamed)!=='新昵称')throw new Error('Main rename trim failed');
  await page.close();
 }
 await writeFile(resolve(out,'guest-name-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
