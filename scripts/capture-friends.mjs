import {webReference, browserOptions} from './web-reference.mjs';
// Focused chat fixtures and computed layout metrics for native parity review.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/round36/web');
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
 for(const width of [320,360,760,1200]) for(const state of ['friends','requests','search','guest','empty']) {
  const page=await browser.newPage({viewport:{width,height:800},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.abort();
  });
  await page.goto(origin);
  await page.evaluate(state=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   const self={id:'sekai:alice',displayName:'小夜',username:'sayo',bio:'在 25 点，分享喜欢的音乐。',authenticated:true};
   const peer={id:'sekai:bob',displayName:'遥',username:'haru',bio:'慢慢认识，也很好。',authenticated:true};
   window.manager=new FriendsManager({eventBus:ui.eventBus,getAccessToken:async()=>null});
   manager.user=state==='guest'?null:self;manager.registration=Promise.resolve(true);
   const person={profile:peer,state:state==='requests'?'incoming':state==='search'?'none':'friends',requestId:'request-1'};
   manager.people=['empty','guest'].includes(state)?[]:[person];manager.refresh=async()=>{};
   manager.search=async()=>({people:[person]});manager.relationship=async()=>({state:person.state});
   ui.currentUser=manager.user;ui.directMessages={mode:'on'};
   ui.friendsView=new FriendsView(ui,manager);ui.friendsView.open(['search','requests'].includes(state)?state:'friends');
   if(state==='search'){ui.friendsView.query='@HARU';ui.friendsView.content.querySelector('input').value='@HARU';void ui.friendsView.search('@HARU');}
   document.activeElement?.blur();
  },state);
  await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`friends-${state}-${width}.png`)});
  metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.friends-content,.friends-intro,.social-tabs,.social-person,.social-person-actions')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding}}))});
  if(state==='friends'){
   await page.evaluate(()=>ui.friendsView.card.open(manager.user));await page.locator('.profile-card-preview img').waitFor();
   await page.screenshot({path:resolve(out,`profile-card-${width}.png`)});
   if(width===760){const data=await page.locator('.profile-card-preview img').evaluate(async img=>Array.from(new Uint8Array(await(await fetch(img.src)).arrayBuffer())));await writeFile(resolve(out,'profile-card.png'),Buffer.from(data));}
  }
  await page.close();
 }
 await writeFile(resolve(out,'friends-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
