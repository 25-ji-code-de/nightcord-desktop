// Format popover keyboard and narrow/short-window fixtures; uses upstream UI and CSS unchanged.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = resolve(process.env.NIGHTCORD_WEB_SOURCE || resolve(project, '../nightcord-work'));
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/format-web');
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
  const capture=async state=>{
   await page.mouse.move(width-2,2);
   await page.screenshot({path:resolve(out,`format-detail-${state}-${width}x${height}.png`)});
   metrics.push(await page.evaluate(({width,height,state})=>{
    const describe=el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.name||el.getAttribute('aria-label')||el.className,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,gap:s.gap,color:s.color,background:s.backgroundColor};};
    return {width,height,state,focus:document.activeElement?.outerHTML,layout:[...document.querySelectorAll('#formatPanel,#formatPanel *')].filter(el=>el.getBoundingClientRect().width&&!el.closest('svg')).map(describe)};
   },{width,height,state}));
  };
  await page.locator('#formatBtn').focus();
  await page.keyboard.press('Enter');
  if (!(await page.locator('[data-mark="bold"]').evaluate(el=>el===document.activeElement))) throw Error('home entry focus');
  await capture('home');
  await page.locator('[data-editor="code"]').click();
  await page.locator('#formatPanel [name="content"]').fill('const 夜 = 25;');
  await capture('code');
  await page.locator('.format-options > summary').click();
  await page.keyboard.press('Tab');
  await page.keyboard.type('night.js');
  await page.keyboard.press('Tab');
  if (!(await page.locator('.format-apply').evaluate(el=>el===document.activeElement))) throw Error('apply focus');
  await capture('expanded');
  await page.locator('#formatPanel [data-back]').click();
  if (!(await page.locator('[data-editor="code"]').evaluate(el=>el===document.activeElement))) throw Error('back focus');
  await page.keyboard.press('Escape');
  if (!(await page.locator('#formatBtn').evaluate(el=>el===document.activeElement))) throw Error('escape focus');
  if ([320,1200].includes(width) && height===640) {
   for (const palette of ['gray-purple','indigo','plum-orchid']) {
    await page.evaluate(p=>document.documentElement.dataset.palette=p,palette);
    const snap=async state=>{
     await page.mouse.move(width-2,2);
     await page.screenshot({path:resolve(out,`format-editor-${state}-${palette}-${width}.png`)});
    };
    await page.evaluate(()=>{const input=ui.elements.chatInput;input.focus();input.value='https://example.org/夜';input.dispatchEvent(new Event('input',{bubbles:true}));input.select();});
    await page.locator('#formatBtn').click();await page.locator('[data-editor="link"]').click();
    if (!(await page.locator('[name="caption"]').evaluate(el=>el===document.activeElement))) throw Error('URL selection focus');
    await page.keyboard.insertText('夜の作品');await snap('link');await page.keyboard.press('Escape');
    await page.evaluate(()=>{const input=ui.elements.chatInput;input.focus();input.value='';input.dispatchEvent(new Event('input',{bubbles:true}));input.setSelectionRange(0,0);});
    await page.locator('#formatBtn').click();await page.locator('[data-editor="color"]').click();
    await page.locator('[name="content"]').fill('夜の色彩');
    await page.keyboard.press('Tab');await page.keyboard.press('Tab');
    if (!(await page.locator('[name="preserve"]').evaluate(el=>el===document.activeElement))) throw Error('TrueColor focus');
    await snap('truecolor');await page.keyboard.press('Escape');
    if (await page.locator('#formatPanel').evaluate(el=>el.hidden)) throw Error('TrueColor escape closed parent');
    await page.locator('#formatPanel [data-close]').click();
    await page.locator('#formatBtn').click();await page.locator('[data-editor="media"]').click();
    await page.locator('[name="resource"]').fill('files/demo.mp3');await page.locator('[name="kind"]').selectOption('music');
    await page.locator('[name="track"]').fill('夜の曲');await page.locator('[name="artist"]').fill('K');
    await snap('music');await page.keyboard.press('Escape');
   }
  }
  await page.close();
 }
 await writeFile(resolve(out,'metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
