// Exercise real input events before comparing composer layout and scrolling.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = resolve(process.env.NIGHTCORD_WEB_SOURCE || resolve(project, '../nightcord-work'));
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/composer-web');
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
 for (const [width,height] of [[320,640],[360,640],[760,640],[1200,640],[760,320]]) {
  const page=await browser.newPage({viewport:{width,height},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('native-parity');
   ui.elements.roomName.textContent='作业';
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));
   ui.eventBus.emit('session:updated',{user:users[0]});
   users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');
   const texts=['今晚也一起完成新的作品。','第一行文字\n第二行：夜の作業を続けよう。','@K 收到，稍后回复你。','**加粗** 与普通文字，检查基线。'];
   texts.forEach((message,i)=>ui.eventBus.emit('message:received',{name:users[i%3].displayName,user:users[i%3],message,timestamp:new Date('2026-11-18T20:00:00+08:00').getTime()+i*60000}));
  });
  await page.locator('#messages .message').nth(3).waitFor();
  await page.evaluate(()=>{
   document.querySelectorAll('.mention-notice button').forEach(el=>el.click());
   ui.elements.roomName.textContent='作业';document.querySelector('#current-channel-name').textContent='作业';const messages=document.querySelector('#messages');messages.scrollTop=messages.scrollHeight;
  });
  const samples={url:'https://example.org/夜',long:'https://example.org/'+ 'long-path-'.repeat(12)+'夜',mixed:'今晚一起完成 Nightcord の作品 😀。'.repeat(6),multiline:Array.from({length:10},(_,i)=>`第${i+1}行 夜の作品`).join('\n')};
  const input=page.locator('#messageInput');
  const capture=async state=>{
   await page.mouse.move(width-2,2);
   await page.screenshot({path:resolve(out,`composer-${state}-${width}x${height}.png`)});
   metrics.push(await page.evaluate(({state,width,height})=>{
    const input=ui.elements.chatInput;
    const describe=el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {x:r.x,y:r.y,w:r.width,h:r.height,lineHeight:s.lineHeight,whiteSpace:s.whiteSpace,overflowWrap:s.overflowWrap,overflowX:s.overflowX,overflowY:s.overflowY};};
    return {state,width,height,box:describe(input.parentElement),input:describe(input),scrollWidth:input.scrollWidth,scrollHeight:input.scrollHeight,scrollLeft:input.scrollLeft,scrollTop:input.scrollTop,selection:[input.selectionStart,input.selectionEnd]};
   },{state,width,height}));
  };
  for(const [state,text] of Object.entries(samples)) {
   await input.fill(text);await page.keyboard.press('Control+End');
   await capture(state+'-end');
   await page.keyboard.press('Control+Home');await capture(state+'-start');
  }
  await input.fill(samples.url);await page.keyboard.press('Control+a');
  await page.locator('#formatBtn').click();await page.locator('[data-editor="link"]').click();
  await page.locator('[name="caption"]').fill('夜の作品');await capture('link');
  await page.keyboard.press('Escape');
  await input.fill('');
  await page.locator('#formatBtn').click();await page.locator('[data-editor="link"]').click();
  const url=page.locator('[name="url"]');
  for(const text of ['', 'Latin', '夜の作品', '😀']) {
   await url.fill(text);
   metrics.push(await url.evaluate((el,{width,height,text})=>({state:'field-height',width,height,text,h:el.getBoundingClientRect().height,lineHeight:getComputedStyle(el).lineHeight}),{width,height,text}));
  }
  await page.close();
 }
 await writeFile(resolve(out,'metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
