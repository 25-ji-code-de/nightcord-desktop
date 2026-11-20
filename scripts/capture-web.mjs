import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';

const project = fileURLToPath(new URL('..', import.meta.url));
const root = resolve(process.env.NIGHTCORD_WEB_SOURCE || resolve(project, '../nightcord'));
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/web');
const deviceScaleFactor = Number(process.env.NIGHTCORD_WEB_SCALE || 1);
await mkdir(out, {recursive:true});
const server = createServer(async(req,res)=>{
  try {
    const path = resolve(root, '.'+decodeURIComponent(new URL(req.url,'http://local').pathname).replace(/\/$/,'/index.html'));
    if (!path.startsWith(root+sep)) return res.writeHead(403).end();
    res.setHeader('Content-Type', {'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.png':'image/png'}[extname(path)] || 'application/octet-stream');
    res.end(await readFile(path));
  } catch {res.writeHead(404).end();}
});
await new Promise(done=>server.listen(0,'127.0.0.1',done));
const origin = `http://127.0.0.1:${server.address().port}`;
const browser = await chromium.launch(process.env.NIGHTCORD_BROWSER_CHANNEL ? {channel:process.env.NIGHTCORD_BROWSER_CHANNEL} : {});
try {
 for (const width of [1200, 900, 760]) {
  const page = await browser.newPage({viewport:{width,height:width===760?540:780},deviceScaleFactor,serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*', route=>{
   const url = new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui = new UIManager(new EventBus());
   ui.setupChatRoom(()=>{},()=>{});
   ui.setCurrentRoom('native-parity');
   window.features = new SidebarFeatures(ui); ui.sidebarFeatures=features;
   ui.elements.roomName.textContent='作业';
   window.fixtureMembers = ['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));
   ui.eventBus.emit('session:updated',{user:fixtureMembers[0]});
   for(const user of fixtureMembers) ui.addUserToRoster(user.displayName,user);
   ui.eventBus.emit('room:synced');
   const samples=[[0,'15:51','もう少しでアップできそう'],[3,'15:54','お〜、楽しみ♪'],[3,'16:13','ありがと！'],[1,'16:15','@K 聴いとくね'],[2,'20:36','じゃ、一旦落ちる'],[0,'20:38','うん、また25時に'],[2,'20:39','はーい'],[3,'23:45','@everyone 誰がいる〜？'],[0,'23:46','いるよ']];
   for(const [author,time,message] of samples) ui.eventBus.emit('message:received',{name:fixtureMembers[author].displayName,user:fixtureMembers[author],message,timestamp:new Date(`2026-11-18T${time}:00+08:00`).getTime()});
   document.querySelector('#current-channel-name').textContent='作业';
  });
  await page.locator('#messages .message').first().waitFor();
  await page.locator('.mention-notice button').last().evaluateAll(nodes=>nodes.forEach(n=>n.click()));
  await page.evaluate(()=>document.activeElement?.blur());
  // Format popovers use the same untouched draft and chat fixture as native.
  for (const kind of ['home','link','color','code','media']) {
   await page.locator('#formatBtn').click();
   if(kind!=='home') await page.locator(`#formatPanel [data-editor="${kind}"]`).click();
   await page.mouse.move(width-2,2);
   await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`format-${kind}-${width}.png`)});
   await page.locator('#formatPanel [data-close]').click();
  }
  for(const panel of ['chat','search','inbox','tasks','help','settings','mentions','emoji']) {
   if(panel==='chat') {} else if(panel==='settings') {await page.evaluate(()=>features.close());await page.locator('#navigation-settings').evaluate(n=>n.click());}
   else if(panel==='mentions') {await page.keyboard.press('Escape'); await page.locator('#navigation-mentions').evaluate(n=>n.click());}
   else if(panel==='emoji') {await page.evaluate(()=>{features.close();});await page.locator('#stickerBtn').click({force:true});}
   else await page.evaluate(p=>features.open(p),panel);
   await page.mouse.move(width-2,2);
   await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`${panel}-${width}.png`)});
   const metrics = await page.evaluate(()=>[...document.querySelectorAll('.navigation-item,.server-header,.server-logotype,.sidebar-account,.channel,.section-label,.voice-user,.chat-header,.message,.message .avatar,.message-header,.message-text,.input-area,.input-box,.input-btn,.tools-header,.tools-content,.settings-dialog,.task-station-head,.task-desk-copy,.task-bench,.task-rack-heading,.task-toolbar,.rail-drive,.tools-results,.file-drawer,.task-sheet,.pocket-sheet')].filter(n=>n.getBoundingClientRect().width).map(n=>{
    const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {selector:n.id||n.className,text:n.textContent.trim().slice(0,80),x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,gap:s.gap,background:s.backgroundColor,color:s.color,radius:s.borderRadius};
   }));
   await writeFile(resolve(out,`${panel}-${width}.json`),JSON.stringify(metrics,null,2));
   if(['settings','search','inbox','help'].includes(panel)) {
    const details = await page.evaluate(()=>[...document.querySelectorAll('.settings-dialog *, .sidebar-tools *')].filter(n=>n.getBoundingClientRect().width && !n.closest('svg')).map(n=>{
     const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {selector:n.id||n.className||n.tagName,text:n.children.length?'':n.textContent.trim().slice(0,90),x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,margin:s.margin,gap:s.gap,background:s.backgroundColor,color:s.color,border:s.border,shadow:s.boxShadow,radius:s.borderRadius,letterSpacing:s.letterSpacing};
    }));
    await writeFile(resolve(out,`${panel}-details-${width}.json`),JSON.stringify(details,null,2));
   }
   if(panel==='search') {
    await page.locator('.tools-search-options > summary').click();
    await page.mouse.move(width-2,2); await page.evaluate(()=>document.activeElement?.blur());
    await page.screenshot({path:resolve(out,`search-filters-${width}.png`)});
    await page.locator('#tools-search-author').fill('YU');
    await page.mouse.move(width-2,2); await page.evaluate(()=>document.activeElement?.blur());
    await page.screenshot({path:resolve(out,`search-author-${width}.png`)});
    await page.locator('#tools-search-after').fill('2026-11-19');
    await page.evaluate(()=>document.activeElement?.blur());
    await page.screenshot({path:resolve(out,`search-empty-${width}.png`)});
   }
   if(panel==='help') {
    for(const [name,query] of [['search','搜索聊天记录'],['disclaimer','Disclaimer'],['legal','法律条款']]) {
     await page.locator('#tools-help-query').fill(query);
     await page.evaluate(()=>document.activeElement?.blur());
     await page.screenshot({path:resolve(out,`help-${name}-${width}.png`)});
    }
   }
   if(panel==='settings') {
    for(const [name,selector] of [['indigo','input[name="nightcord-palette"][value="indigo"]'],['square','#rounded-corners-toggle']]) {
     await page.locator(selector).click(); await page.mouse.move(width-2,2); await page.evaluate(()=>{document.activeElement?.blur();document.querySelector('#appearance-settings').scrollTop=0;});
     await page.screenshot({path:resolve(out,`settings-${name}-${width}.png`)});
     if(name==='indigo') await page.locator('input[name="nightcord-palette"][value="gray-purple"]').click();
     else await page.locator(selector).click();
    }
   }
   if(panel==='tasks') {
    for(const variant of ['empty','filled','printed','clock','red']) {
     await page.evaluate(variant=>{
      const at=new Date('2026-11-18T15:30:00+08:00').getTime();
      const task={id:'fixture-001',number:1,title:'检查新曲',operator:'K',createdAt:at,due:'2026-11-25',done:false,archived:false,station:null,items:[{text:'试听',checked:true},{text:'导出',checked:false}],sessions:[{start:at,end:at+900000}],startedAt:at+1800000,notes:[]};
      if(variant==='printed'){task.station='printer';task.sessions=[];task.startedAt=null;}
      if(variant==='clock'){task.station='clock';task.done=true;task.sessions.push({start:task.startedAt,end:at+2100000});task.startedAt=null;task.completedAt=at+2100000;}
      features.renderTasks({...features.read(),tasks:variant==='empty'?[]:[task],slips:variant==='red'?[{id:'red-001',text:'补充说明',at,station:'printer'}]:[]});
     },variant);
     await page.screenshot({path:resolve(out,`tasks-${variant}-${width}.png`)});
    }
   }
  }
  if(width===1200){
   const rich={quote:'> **引用**\n普通文字',color:'<$SEKAI:Format:color=112233:自动提亮> <$SEKAI:Format:color=112233;preserve=true:原色文字>',code:'<$SEKAI:Code:lang=go;name=main.go>\nfunc main() {\n  println("hello")\n}\n<&SEKAI>',link:'<$SEKAI:Embed:title=Nightcord;desc=一起完成新的作品;domain=Nightcord%20Project;color=F5C03B:https://example.org/project>'};
   for(const [kind,body] of Object.entries(rich)){
    await page.evaluate(body=>{document.querySelector('#rich-fixture')?.remove();const box=document.createElement('div');box.id='rich-fixture';box.className='message-text';box.style.cssText='position:fixed;top:0;left:0;z-index:20000;width:560px;height:240px;box-sizing:border-box;padding:16px;background:#50476A;font:15px/1.6 "Segoe UI";color:#fff;';box.append(ui.sekaiRenderer.render(body));document.body.append(box)},body);
    await page.locator('#rich-fixture').screenshot({path:resolve(out,`rich-${kind}.png`)});
   }
  }
  await page.close();
 }
} finally {await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
