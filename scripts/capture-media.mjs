import {createServer} from 'node:http';
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {resolve,extname,sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';

const project=fileURLToPath(new URL('..',import.meta.url));
const root=resolve(process.env.NIGHTCORD_WEB_SOURCE || resolve(project,'../nightcord')),out=resolve(project,'.qa/web'),fixtures=resolve(project,'.qa/fixtures');
await mkdir(out,{recursive:true});await mkdir(fixtures,{recursive:true});
const resources={
 'https://emojis.nightcord.de5.net/smileys_%26_emotion/joy.png':'joy.png',
 'https://emojis.nightcord.de5.net/smileys_%26_emotion/heart.png':'heart.png',
 'https://sticker.nightcord.de5.net/stickers/stamp0042.png':'stamp.png',
};
await Promise.all(Object.entries(resources).map(async([url,file])=>{
 try{await readFile(resolve(fixtures,file));}catch{
  const response=await fetch(url,{signal:AbortSignal.timeout(20000)});if(!response.ok)throw new Error(`${url}: ${response.status}`);
  await writeFile(resolve(fixtures,file),Buffer.from(await response.arrayBuffer()));
 }
}));
resources['https://sticker.nightcord.de5.net/stickers/miku/Hello.png']='stamp.png';
resources['https://native-fixture.invalid/wide.png']='wide.png';
await writeFile(resolve(fixtures,'resources.json'),JSON.stringify(resources,null,2));
const server=createServer(async(req,res)=>{
 try{const path=resolve(root,'.'+decodeURIComponent(new URL(req.url,'http://local').pathname).replace(/\/$/,'/index.html'));
 if(!path.startsWith(root+sep))return res.writeHead(403).end();
 res.setHeader('Content-Type',{'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.png':'image/png'}[extname(path)]||'application/octet-stream');res.end(await readFile(path));
 }catch{res.writeHead(404).end();}
});
await new Promise(done=>server.listen(0,'127.0.0.1',done));
const origin=`http://127.0.0.1:${server.address().port}`, browser=await chromium.launch(process.env.NIGHTCORD_BROWSER_CHANNEL ? {channel:process.env.NIGHTCORD_BROWSER_CHANNEL} : {});
try{
 for(const width of [1200,900,760]){
  const page=await browser.newPage({viewport:{width,height:width===760?540:780},serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',async route=>{
   const url=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});
   const file=Object.entries(resources).find(([key])=>decodeURI(key)===decodeURI(url.href))?.[1];
   if(file)return route.fulfill({contentType:'image/png',body:await readFile(resolve(fixtures,file))});
   if(url.pathname.endsWith('/autocomplete.json'))return route.fulfill({contentType:'application/json',body:'{"miku":{"Hello":"hello"}}'});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('native-parity');
   window.features=new SidebarFeatures(ui);ui.sidebarFeatures=features;ui.elements.roomName.textContent='作业';
   window.fixtureMembers=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));
   ui.eventBus.emit('session:updated',{user:fixtureMembers[0]});for(const user of fixtureMembers)ui.addUserToRoster(user.displayName,user);ui.eventBus.emit('room:synced');
   const samples=[[0,'15:51','もう少しでアップできそう'],[3,'15:54','お〜、楽しみ♪'],[3,'16:13','ありがと！'],[1,'16:15','@K 聴いとくね'],[2,'20:36','じゃ、一旦落ちる'],[0,'20:38','うん、また25時に'],[2,'20:39','はーい'],[3,'23:45','@everyone 誰がいる〜？'],[0,'23:46','いるよ']];
   for(const [i,time,message]of samples)ui.eventBus.emit('message:received',{name:fixtureMembers[i].displayName,user:fixtureMembers[i],message,timestamp:new Date(`2026-11-18T${time}:00+08:00`).getTime()});
   fixtureMembers[1]={...fixtureMembers[1],authenticated:true,username:'yuki'};ui.addUserToRoster('雪',fixtureMembers[1]);
   document.querySelector('#current-channel-name').textContent='作业';
  });
  await page.locator('.mention-notice button').last().evaluateAll(nodes=>nodes.forEach(n=>n.click()));
  await page.evaluate(()=>ui.openMentionPicker());
  await page.mouse.move(width-2,2);await page.evaluate(()=>document.activeElement?.blur());
  await page.waitForFunction(()=>[...document.querySelectorAll('.mention-picker > *')].every(n=>getComputedStyle(n).opacity==='1'));
  await page.waitForTimeout(400);
  await page.screenshot({path:resolve(out,`mention-picker-${width}.png`)});
  const metrics=await page.evaluate(()=>[...document.querySelectorAll('.mention-picker *')].filter(n=>n.getBoundingClientRect().width&&!n.closest('svg')).map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,text:n.children.length?'':n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,gap:s.gap,padding:s.padding,margin:s.margin,background:s.backgroundColor}}));
  await writeFile(resolve(out,`mention-picker-${width}.json`),JSON.stringify(metrics,null,2));
  await page.evaluate(()=>{
   ui.closeMentionPicker();ui.closeNavigationDrawer();ui.messages=[];document.querySelector('#messages').innerHTML='';
   window.mediaBodies=['表情 :joy: :heart: 😂 ❤️','[stamp0042]','开始 [stamp0042] 中间 [sticker:https://native-fixture.invalid/wide.png] 结束','[miku_Hello]','粗体 **表情 :joy:** 结束'];
   mediaBodies.forEach((message,i)=>ui.eventBus.emit('message:received',{name:fixtureMembers[1].displayName,user:fixtureMembers[1],message,timestamp:new Date(`2026-11-18T15:0${i}:00+08:00`).getTime()}));
  });
  await page.waitForFunction(()=>[...document.querySelectorAll('#messages img')].every(img=>img.complete));
  await page.evaluate(()=>{ui.elements.chatlog.scrollTop=ui.elements.chatlog.scrollHeight;document.activeElement?.blur()});
  await page.screenshot({path:resolve(out,`media-badges-${width}.png`)});
  const mediaMetrics=await page.evaluate(()=>[...document.querySelectorAll('.message-header,.identity-badge--verified,.message-text,.nightcord-emoji,.sekai-sticker,.sticker')].filter(n=>n.getBoundingClientRect().width).map(n=>{const r=n.getBoundingClientRect();return {class:n.className,x:r.x,y:r.y,w:r.width,h:r.height,text:n.textContent}}));
  await writeFile(resolve(out,`media-badges-${width}.json`),JSON.stringify(mediaMetrics,null,2));
  await page.locator('#stickerBtn').click();await page.waitForTimeout(250);
  await page.waitForFunction(()=>[...document.querySelectorAll('.picker-grid img')].every(img=>img.complete));
  await page.mouse.move(width-2,2);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`sticker-picker-${width}.png`)});
  await page.keyboard.press('Escape');
  await page.close();
 }
}finally{await browser.close();server.close();}
console.log(`Media and mention reference captures: ${out}`);
