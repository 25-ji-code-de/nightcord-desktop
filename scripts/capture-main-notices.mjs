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
 for(const width of [320,360,760,1200]) for(const state of ['mention','everyone','reply','message','presence','both']) {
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
   const data={name:'雪',message:'一起完成今晚的作品。 ||还未公开的部分||',timestamp:1795890600000,user:users[1]};
   if(state==='mention'||state==='everyone'||state==='both')ui.notifications.showMentionNotice({...data,noticeLabel:state==='everyone'?'全体提及':null});
   if(state==='reply'||state==='both')ui.notifications.showReplyNotice(data);
   if(state==='message'){for(let i=0;i<3;i++)ui.alerts.banner.show('',{user:'雪',text:data.message,timestamp:data.timestamp,profile:users[1]})}
   if(state==='presence'){const now=Date.now;Date.now=()=>data.timestamp;ui.alerts.banner.show('雪 进入了这个聊天室',null,'online');Date.now=now}
   document.activeElement?.blur();document.querySelector('#messages').scrollTop=0;
  },state);
  await page.mouse.move(width-1,0);await page.waitForTimeout(200);
  await page.screenshot({path:resolve(out,`notice-${state}-${width}.png`)});
  metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.notice-card,.notice-card__open,.notice-card__summary,.notice-card__title,.reply-notice,.reply-notice button,.reply-notice .sekai-notice__body,.reply-notice .sekai-notice__preview')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,border:s.border,color:s.color,background:s.backgroundColor}}))});
  await page.close();
 }
 await writeFile(resolve(out,'notice-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
