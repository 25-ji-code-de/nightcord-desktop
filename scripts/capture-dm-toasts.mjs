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
 for(const width of [320,360,760,1200]) for(const state of ['normal','long','hover']) {
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());

   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(state=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false,isMobile:i===1}));
   ui.eventBus.emit('session:updated',{user:users[0]});users.slice(0,3).forEach(user=>ui.addUserToRoster(user.displayName,user));users.forEach(user=>ui.roomMembers.set(user.id,user));ui.voiceMembers.set('ena',{memberId:'voice-ena',user:users[2],publishing:true,microphone:true});ui.renderVoiceUsers();ui.eventBus.emit('room:synced');
   const texts=['今晚也一起完成新的作品。','第一行文字\n第二行：夜の作業を続けよう。','@K 收到，稍后回复你。','**加粗** 与普通文字，检查基线。'];
   texts.forEach((message,i)=>ui.eventBus.emit('message:received',{name:users[i%3].displayName,user:users[i%3],message,timestamp:new Date('2026-11-18T20:00:00+08:00').getTime()+i*60000}));
   ui.renderMessages();ui.notifications.clearNotices();
   document.querySelector('#current-channel-name').textContent='作业';
   const id='a'.repeat(64),self={id:'sekai:self',displayName:'K',authenticated:true};
   const cv={id,ownerId:self.id,peer:{id:'sekai:peer',displayName:state==='long'?'新しい作品'.repeat(12):'雪'},state:'accepted',lastSeq:1,unread:1};
   const manager={mode:'on',user:self,generation:0,ready:true,status:'',conversations:new Map([[id,cv]]),messages:new Map(),pending:new Map(),drafts:new Map(),moreBefore:new Map(),syncedSeq:new Map(),replies:new Map(),async read(){},async history(){},async flushReads(){},async resume(){}};
   window.dmView=new DirectMessageView(ui,manager);dmView.incoming(cv);
   document.activeElement?.blur();document.querySelector('#messages').scrollTop=0;
  },state);
  await page.mouse.move(width-1,0);if(state==='hover')await page.locator('.dm-toast-open').hover();await page.waitForTimeout(200);
  await page.screenshot({path:resolve(out,`dm-toast-${state}-${width}.png`)});
  metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.dm-toast,.dm-toast-open,.dm-toast .dm-icon-button')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,border:s.border,color:s.color,background:s.backgroundColor}}))});
  if(width===1200 && state==='normal') {
   await page.clock.install();await page.evaluate(()=>{const id='a'.repeat(64);dmView.incoming(dmView.manager.conversations.get(id))});
   await page.clock.fastForward(5000);await page.locator('.dm-toast').hover();await page.clock.fastForward(10000);
   if(await page.locator('.dm-toast').count()!==1)throw Error('Hover failed to pause main toast');
   await page.mouse.move(width-1,0);await page.clock.fastForward(6000);
   if(await page.locator('.dm-toast').count()!==1)throw Error('Main did not restart full timeout');
   await page.clock.fastForward(600);if(await page.locator('.dm-toast').count())throw Error('Main toast failed to expire');
   await page.evaluate(()=>{const id='a'.repeat(64);dmView.incoming(dmView.manager.conversations.get(id))});
   await page.getByRole('button',{name:'关闭私信提醒',exact:true}).focus();await page.keyboard.press('Enter');
   if(!await page.locator('#navigation-dm').evaluate(n=>n===document.activeElement))throw Error('Close did not restore main DM nav focus');
  }
  await page.close();
 }
 await writeFile(resolve(out,'dm-toast-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
