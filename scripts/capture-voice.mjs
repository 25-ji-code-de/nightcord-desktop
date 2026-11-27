// Compare the real VoiceUI with local state fixtures; no microphone or network calls.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = resolve(process.env.NIGHTCORD_WEB_SOURCE || resolve(project, '../nightcord-work'));
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/voice/web');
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
 browser=await chromium.launch(process.env.NIGHTCORD_BROWSER_CHANNEL ? {channel:process.env.NIGHTCORD_BROWSER_CHANNEL} : {});
 for (const width of [320,360,760,1200]) {
  const page=await browser.newPage({viewport:{width,height:540},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.events=new EventBus();
   window.ui=new UIManager(events);ui.setupChatRoom(()=>{},()=>{});
   ui.setCurrentRoom('很长的房间名称：夜の作業を続けよう');
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));
   events.emit('session:updated',{user:users[0]});
   users.forEach(user=>ui.addUserToRoster(user.displayName,user));
   const texts=['今晚也一起完成新的作品。','第一行文字\n第二行：夜の作業を続けよう。','@K 收到，稍后回复你。','**加粗** 与普通文字，检查基线。'];
   texts.forEach((message,i)=>events.emit('message:received',{name:users[i%3].displayName,user:users[i%3],message,timestamp:new Date('2026-11-18T20:00:00+08:00').getTime()+i*60000}));
   window.manager={state:{available:true,members:[],outputVolume:1},chat:{roomname:'很长的房间名称：夜の作業を続けよう'},volumes:new Map()};
   window.voice=new VoiceUI(manager,events);
   document.querySelector('#messageInput').value='保留草稿';
  });
  await page.locator('#messages .message').nth(3).waitFor();
  await page.evaluate(()=>{
   document.querySelectorAll('.mention-notice').forEach(el=>el.remove());
   document.querySelectorAll('.message-highlighted').forEach(el=>el.classList.remove('message-highlighted'));
   document.activeElement?.blur();document.querySelector('#messages').scrollTop=0;
  });
  for(const state of ['idle','busy','listening','microphone','error']) {
   await page.evaluate(state=>{
    const joined=['listening','microphone'].includes(state);
    manager.state={available:true,joined,busy:state==='busy',microphone:state==='microphone',outputVolume:1,
      message:state==='error'?'麦克风连接中断，请重新开启':state==='busy'?'正在加入语音会话……':'',
      members:joined?[{memberId:'yuki',user:{id:'yuki',displayName:'雪'},microphone:true}]:[],joinedAt:Date.now()-65000};
    events.emit('voice:changed',manager.state);
    ui.voiceMembers.clear();
    manager.state.members.forEach(member=>ui.voiceMembers.set(member.user.id,member));
    ui.renderVoiceUsers();
    document.activeElement?.blur();
   },state);
   await page.mouse.move(width-1,539);
   await page.screenshot({path:resolve(out,`voice-${state}-${width}.png`)});
   metrics.push(await page.evaluate(({width,state})=>({width,state,items:[...document.querySelectorAll('.chat-header,.voice-toolbar,.voice-trigger,.voice-quick-mic')].filter(el=>el.getBoundingClientRect().width).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.getAttribute('aria-label')||el.textContent.trim(),x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,gap:s.gap};})}),{width,state}));
   if(state==='listening') {
    await page.locator('[data-voice-toggle]').click();
    await page.screenshot({path:resolve(out,`voice-panel-${width}.png`)});
    await page.keyboard.press('Escape');
   }
  }
  await page.setViewportSize({width,height:640});
  await page.evaluate(()=>{
   manager.state={available:true,joined:true,microphone:true,outputVolume:1,memberId:'k',speaking:['k','yuki'],
    members:[{memberId:'k',user:{id:'k',displayName:'K'}},{memberId:'yuki',user:{id:'yuki',displayName:'雪'},microphone:true,publishing:true}]};
   events.emit('voice:changed',manager.state);
   ui.voiceMembers.clear();manager.state.members.forEach(member=>ui.voiceMembers.set(member.user.id,member));ui.renderVoiceUsers();
  });
  await page.locator('[data-voice-toggle]').click();
  await page.screenshot({path:resolve(out,`voice-speaking-${width}.png`)});
  await page.close();
 }
 await writeFile(resolve(out,'voice-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
