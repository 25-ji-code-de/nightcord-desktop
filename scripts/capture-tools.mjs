import {webReference, browserOptions} from './web-reference.mjs';
// Focused tools, metadata wrapping and keyboard focus parity fixtures.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/tools/web');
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
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('native-parity');
   ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん · 一起完成今晚的新作品'].map((displayName,i)=>({id:['k','yuki','ena'][i],displayName,authenticated:false}));
   ui.eventBus.emit('session:updated',{user:users[0]});
   users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');
   const texts=['今晚也一起完成新的作品。','第一行文字\n第二行：夜の作業を続けよう。','@K 收到，稍后回复你。','**加粗** 与普通文字，检查基线。'];
   texts.forEach((message,i)=>ui.eventBus.emit('message:received',{name:users[i%3].displayName,user:users[i%3],message,timestamp:new Date('2026-11-18T20:00:00+08:00').getTime()+i*60000}));
   window.features=new SidebarFeatures(ui);ui.sidebarFeatures=features;
  });
  await page.locator('#messages .message').nth(3).waitFor();
  await page.evaluate(()=>{
   document.querySelectorAll('.mention-notice button').forEach(el=>el.click());
   ui.elements.roomName.textContent='作业';
  });
  for (const panel of ['search','inbox','help']) {
   await page.evaluate(panel=>features.open(panel),panel);
   await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`tools-${panel}-${width}.png`)});
   metrics.push(await page.evaluate(({width,panel})=>({width,panel,items:[...document.querySelectorAll('.tools-header,.tools-content,.tools-count,.tool-message,.tool-message-meta,.tool-message-meta strong,.tool-message-meta time,.tool-message-preview,.tools-help summary')].filter(el=>el.getBoundingClientRect().width).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.className||el.tagName,text:el.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,gap:s.gap};})}),{width,panel}));
  }
  await page.evaluate(()=>features.open('search'));
  await page.locator('#tools-search-query').focus();
  await page.keyboard.press('Tab');
  await page.screenshot({path:resolve(out,`tools-focus-${width}.png`)});
  await page.keyboard.press('Enter');
  await page.screenshot({path:resolve(out,`tools-filters-${width}.png`)});
  if ([360,1200].includes(width)) {
   await page.evaluate(()=>{
    features.close(); ui.messages=[]; ui.messageIndex.clear(); ui.messageMeta.clear(); ui.elements.chatlog.replaceChildren();
    for(let i=1;i<=105;i++) ui.eventBus.emit('message:received',{name:'雪',user:{id:'yuki',displayName:'雪',authenticated:false},message:`@K **作品 ${String(i).padStart(3,'0')}** 完成`,timestamp:new Date('2026-11-18T20:00:00+08:00').getTime()+i*1000});
    document.querySelectorAll('.mention-notice').forEach(el=>el.remove());
   });
   for (const panel of ['search','inbox']) {
    await page.evaluate(panel=>{features.close();features.open(panel)},panel);
    await page.keyboard.press('Tab');
    await page.evaluate(()=>features.more.focus());
    await page.keyboard.press('Shift+Tab');
    await page.keyboard.press('Tab');
    await page.screenshot({path:resolve(out,`tools-page-end-${panel}-${width}.png`)});
    await page.keyboard.press('Enter');
    await page.screenshot({path:resolve(out,`tools-page-more-${panel}-${width}.png`)});
    metrics.push(await page.evaluate(({width,panel})=>({width,panel,loaded:features.list.children.length,focused:document.activeElement?.textContent}),{width,panel}));
   }
  }
  if (width===1200) {
   const capped=await page.evaluate(()=>{
    features.close();
    const base=1795000000000;
    ui.messages=Array.from({length:2010},(_,i)=>({user:'雪',profile:{id:'yuki',displayName:'雪'},text:'@K 提醒 '+(i+1),timestamp:base+i+1}));
    ui.messages.push(ui.messages.at(-1));features.messageTools.mentionsCache=null;
    features.inboxFilter='all';features.inboxKind='all';features.open('inbox');
    const mentions=features.mentions();const before=features.count.textContent;
    features.markAll.click();const read=features.read().read;
    return {count:mentions.length,newest:mentions[0].timestamp-base,oldest:mentions.at(-1).timestamp-base,before,after:features.count.textContent,readCount:Object.keys(read).filter(k=>Number(k.split(':')[0])>base).length,oldMarked:Object.keys(read).some(k=>Number(k.split(':')[0])===base+10)};
   });
   if(capped.count!==2000 || capped.oldest!==11 || capped.newest!==2010 || capped.readCount!==2000 || capped.oldMarked || !capped.after.startsWith('0 条未读'))throw Error('inbox window mismatch '+JSON.stringify(capped));
   metrics.push({width,inboxWindow:capped});
  }
  await page.close();
 }
 await writeFile(resolve(out,'tools-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
