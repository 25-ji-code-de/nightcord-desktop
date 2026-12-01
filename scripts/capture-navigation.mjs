import {webReference, browserOptions} from './web-reference.mjs';
// Deployed main navigation and system notices; synthetic local state only.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
import assert from 'node:assert/strict';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/navigation/web');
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
 for (const width of [320,360,760,1200]) {
 for (const classic of [true,false]) {
  const page=await browser.newPage({viewport:{width,height:540},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.abort();
  });
  await page.goto(origin);
  // Check the real initial configuration before exercising the other supported
  // layout; "modern" is not an appearance preference in main@acaddf5.
  assert.equal(await page.evaluate(()=>document.documentElement.dataset.memberList), 'classic');
  await page.evaluate(classic=>{
   document.documentElement.dataset.memberList=classic?'classic':'current';
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false,isMobile:i===1}));
   ui.eventBus.emit('session:updated',{user:users[0]});
   users.slice(0,3).forEach(user=>ui.addUserToRoster(user.displayName,user));
   users.forEach(user=>ui.roomMembers.set(user.id,user));
   ui.voiceMembers.set("ena",{memberId:"voice-ena",user:users[2],publishing:true,microphone:true});ui.renderVoiceUsers();ui.eventBus.emit('room:synced');
   const texts=['今晚也一起完成新的作品。','第一行文字\n第二行：夜の作業を続けよう。','@K 收到，稍后回复你。','**加粗** 与普通文字，检查基线。'];
   texts.forEach((message,i)=>ui.eventBus.emit('message:received',{name:users[i%3].displayName,user:users[i%3],message,timestamp:new Date('2026-11-18T20:00:00+08:00').getTime()+i*60000}));
   document.activeElement?.blur();document.querySelector('#messages').scrollTop=0;
  },classic);
  await page.locator('#messages .message').nth(3).waitFor();
  await page.evaluate(()=>{
   document.querySelectorAll('.mention-notice').forEach(el=>el.remove());
   document.querySelectorAll('.message-highlighted').forEach(el=>el.classList.remove('message-highlighted'));
   ui.elements.roomName.textContent='作业';
   document.activeElement?.blur();document.querySelector('#messages').scrollTop=0;
  });
  if(width<=768) await page.locator('.sidebar-toggle').click();
  await page.mouse.move(width-1,539);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`navigation-${classic}-${width}.png`)});
  metrics.push(await page.evaluate(({width,classic})=>({width,classic,items:[...document.querySelectorAll('.server-header,.sidebar-content,.channel,.text-channels,.section-label,.voice-user,.sidebar-account,.chat-header,.sidebar-toggle,.channel-icon,.navigation-item')].filter(el=>el.getBoundingClientRect().width).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.getAttribute('aria-label')||el.textContent.trim(),x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,gap:s.gap};})}),{width,classic}));
  assert.equal(await page.locator('#navigation-messages,#navigation-activity').count(),0);
  assert.equal(await page.getByRole('button',{name:'房间大厅',exact:true}).isVisible(),true);
  assert.equal(await page.getByRole('button',{name:'私信（暂未开放）',exact:true}).isDisabled(),true);
  const before=await page.locator('#messages .message').count();
  await page.evaluate(()=>{
   ui.showWelcomeMessages({roomname:'nightcord-default'});ui.renderMessages();
  });
  await page.waitForFunction(count=>document.querySelectorAll('#messages .message').length===count,before+3);
  assert.equal(await page.locator('#messages .message').count(),before+3);
  assert.equal(await page.locator('#messages').innerText().then(text=>text.includes('欢迎来到聊天室: nightcord-default')),true);
  await page.evaluate(()=>{document.querySelector('#messages').scrollTop=1e6;});
  await page.screenshot({path:resolve(out,`main-welcome-${classic}-${width}.png`)});
  metrics.push({width,classic,contracts:['main-default-classic','no-message-activity-tabs','room-lobby-in-navigation','disabled-dm','system-notices-in-chat']});
  await page.close();
 }
 }
 await writeFile(resolve(out,'metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
