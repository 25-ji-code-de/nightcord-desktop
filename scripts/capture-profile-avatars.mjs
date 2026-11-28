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
const avatarPNG=await readFile(resolve(out,'../native/avatar-fixture.png'));
try {
 browser=await chromium.launch(browserOptions());
 for(const width of [320,360,760,1200]) for(const state of ['photo','failed','invalid']) {
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if(url.hostname==='profile.fixture.invalid'){if(url.username||url.password)throw new Error('Main fetched credential-bearing avatar');return route.fulfill({status:url.pathname.endsWith('current.png')?200:404,contentType:'image/png',body:url.pathname.endsWith('current.png')?avatarPNG:Buffer.from('missing')})}
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(state=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));
   users[1]={id:'yuki',displayName:'雪',username:'yuki',avatarUrl:state==='invalid'?'https://person:secret@profile.fixture.invalid/capture/current.png':state==='failed'?'https://profile.fixture.invalid/capture/missing.png':'https://profile.fixture.invalid/capture/current.png',bio:'正在听新曲。\n一起完成今晚的作品。',authenticated:true};
   if(state==='self'){users[0].authenticated=true;users[0].bio='在 25 时，继续把想传达的心情写成曲子。'}
   if(state==='long')users[1]={id:'sekai:'+'identity-'.repeat(8),displayName:'新しい作品'.repeat(8),username:'name'.repeat(12),bio:'签名需要自然换行。'.repeat(20),authenticated:true};
   ui.eventBus.emit('session:updated',{user:users[0]});users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');document.querySelector('#current-channel-name').textContent='作业';
   if(state==='known'){ui.storage.getKnownProfile=id=>id==='yuki'?users[1]:null;ui.roster=ui.roster.filter(m=>m.profile.id!=='yuki');ui.profileUI.open({id:'yuki',displayName:'发送时旧昵称'},{fromMessage:true})}else ui.profileUI.open(users[['self','guest'].includes(state)?0:1]);
   document.activeElement?.blur();
  },state);
  await page.waitForFunction(state=>{const avatar=document.querySelector('.profile-avatar'),img=avatar?.querySelector('img');return state==='photo'?img?.complete&&img.naturalWidth>0:avatar&&!img},state);
  await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`profile-avatar-${state}-${width}.png`)});
  metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.user-profile-dialog,.profile-header,.profile-summary,.profile-avatar,.profile-heading,.profile-body,.profile-actions,.profile-preferences,.profile-meta,.profile-identity,.profile-action')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,border:s.border,color:s.color,background:s.backgroundColor}}))});
  if(state==='peer'){await page.locator('.profile-identity summary').click();await page.screenshot({path:resolve(out,`profile-expanded-${width}.png`)});await page.locator('[data-follow="online"]').check();const checked=await page.locator('[data-follow="online"]').isChecked();if(!checked)throw new Error("Follow control failed"); }
  await page.close();
 }
 await writeFile(resolve(out,'profile-avatar-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
