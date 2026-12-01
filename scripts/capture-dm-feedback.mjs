import {webReference, browserOptions} from './web-reference.mjs';
// Actual main DirectMessageView with synthetic manager and blocked network.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/round26/web');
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
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   ui.emojiService=new EmojiService();
   ui.eventBus.emit('session:updated',{user:{id:'fixture',displayName:'K',authenticated:false}});
   ui.eventBus.emit('room:synced');
  });

  await page.evaluate(()=>{
   const id='a'.repeat(64), request='b'.repeat(64), hidden='c'.repeat(64);
   const self={id:'sekai:self',displayName:'K',authenticated:true};
   const conversations=new Map([[id,{id,ownerId:self.id,peer:{id:'sekai:peer',displayName:'雪',username:'yuki'},state:'accepted',updatedAt:1795910400000,lastSeq:2,unread:2}],
    [request,{id:request,ownerId:self.id,peer:{id:'sekai:request',displayName:'奏'},initiator:'sekai:request',state:'pending',lastSeq:1,unread:1}],
    [hidden,{id:hidden,ownerId:self.id,peer:{id:'sekai:hidden',displayName:'絵名'},state:'accepted',hidden:true,lastSeq:1,unread:0}]]);
   const messages=new Map([[id,[{seq:1,senderId:'sekai:peer',timestamp:1795910400000,kind:'text',text:'一起完成今晚的计划。'},{seq:2,senderId:self.id,timestamp:1795910460000,kind:'text',text:'好，我已经准备好了。'},{seq:3,senderId:self.id,timestamp:1795910520000,kind:'text',text:'下一句，继续今晚的计划。'}]],[request,[{seq:1,senderId:'sekai:request',timestamp:1795910400000,kind:'text',text:'你好，可以一起交流吗？'}]]]);
   const manager={mode:'on',user:self,generation:0,ready:true,status:'',conversations,messages,pending:new Map(),drafts:new Map(),moreBefore:new Map(),syncedSeq:new Map([[id,2],[request,1]]),replies:new Map(),async read(){},async history(){},async flushReads(){},async resume(){}};
   window.dmView=new DirectMessageView(ui,manager);window.dmFixture={id,request,hidden};
   dmView.open();
   if(document.querySelector('#navigation-dm').disabled)throw Error('on mode remained disabled');
  });
  for(const state of ['status','error','long']) {
   await page.evaluate(state=>{
    dmView.select(dmFixture.id);dmView.manager.status=state==='status'?'私信连接已中断，正在重新连接…':'';dmView.render();
    dmView.error.textContent=state==='error'?'同步未完成，请稍后重试。':state==='long'?'暂时无法连接，请保留草稿。'.repeat(12)+' https://example.invalid/'+'retry'.repeat(16):'';
   },state);
   await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`dm-feedback-${state}-${width}.png`)});
   metrics.push({state,width,nodes:await page.evaluate(()=>[...document.querySelectorAll('.dm-status,.dm-error,.dm-thread-header,.dm-input')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,text:n.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,border:s.border,background:s.backgroundColor}}))});
  }
  await page.close();
 }
 await writeFile(resolve(out,'dm-feedback-metrics.json'),JSON.stringify(metrics,null,2));
 console.log(`DM reference captured from main@acaddf5: ${out}`);
} finally {await browser?.close();server.close();}
