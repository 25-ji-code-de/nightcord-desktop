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
const pickerOnly=process.env.NIGHTCORD_DM_PICKER_ONLY==='1';
try {
 browser=await chromium.launch(browserOptions());
 for (const width of (pickerOnly?[320,360,520,521,760,1200]:[320,360,760,1200])) {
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
   const messages=new Map([[id,[{seq:1,senderId:'sekai:peer',timestamp:1795910400000,kind:'text',text:'一起完成今晚的计划。'},{seq:2,senderId:self.id,timestamp:1795910460000,kind:'text',text:'好，我已经准备好了。'}]],[request,[{seq:1,senderId:'sekai:request',timestamp:1795910400000,kind:'text',text:'你好，可以一起交流吗？'}]]]);
   const manager={mode:'on',user:self,generation:0,ready:true,status:'',conversations,messages,pending:new Map(),drafts:new Map(),moreBefore:new Map(),syncedSeq:new Map([[id,2],[request,1]]),replies:new Map(),async read(){},async history(){},async flushReads(){},async resume(){}};
   window.dmView=new DirectMessageView(ui,manager);window.dmFixture={id,request,hidden};
   dmView.open();
   if(document.querySelector('#navigation-dm').disabled)throw Error('on mode remained disabled');
  });
  if(pickerOnly)await page.emulateMedia({reducedMotion:'no-preference'});
  for(const state of (pickerOnly?['picker']:['list','thread','request','hidden','read-only','menu','off','pending','picker','reply'])) {
   await page.evaluate(state=>{
    const v=dmView,m=v.manager;
    v.settings?.removeAttribute('open');
    if(state==='list')v.showList('all');
    if(state==='thread')v.select(dmFixture.id);
    if(state==='request')v.select(dmFixture.request);
    if(state==='hidden')v.select(dmFixture.hidden);
    if(state==='read-only'){m.mode='read-only';v.select(dmFixture.id);}
    if(state==='menu'){m.mode='on';v.select(dmFixture.id);v.panel.querySelector('.dm-settings').open=true;}
    if(state==='pending'){m.mode='on';m.pending.set(dmFixture.id,[{kind:'text',text:'第一条，正在发送…',clientMessageId:'pending-one',status:'sending'},{kind:'text',text:'第二条等待重试',replyTo:1,clientMessageId:'pending-two',status:'failed',error:'连接中断，发送结果未确认。'}]);v.select(dmFixture.id);}
    if(state==='picker'){m.pending.clear();v.select(dmFixture.id);v.input.value='保留文字';v.autocomplete.openPicker('emoji');}
    if(state==='reply'){v.autocomplete.hideList();v.input.value='';v.log.querySelector('.dm-reply-button').click();}
    if(state==='off'){m.mode='off';v.render();if(!document.querySelector('#navigation-dm').disabled)throw Error('off mode enabled');}
   },state);
   if(state==='picker') {
    const grid=await page.evaluate(()=>{
     const panel=dmView.pickerPanel, style=getComputedStyle(panel), items=[...panel.querySelectorAll('.picker-grid-item')];
     const first=items[0].getBoundingClientRect();
     return {columns:items.filter(el=>Math.abs(el.getBoundingClientRect().top-first.top)<1).length,animation:style.animationName,transition:style.transitionDuration};
    });
    if(grid.columns!==(width<=520?4:5)||grid.animation!=='none'||grid.transition!=='0s')throw Error('main picker changed '+JSON.stringify({width,...grid}));
    metrics.push({width,picker:grid});
   }
   await page.mouse.move(width-1,639);if(state!=='picker')await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`dm-${state}-${width}.png`)});
   metrics.push(await page.evaluate(({state,width})=>({state,width,items:[...document.querySelectorAll('.dm-layout,.dm-sidebar,.dm-thread-header,.dm-conversation,.dm-composer,.dm-input,.dm-message,.dm-picker')].filter(el=>el.getBoundingClientRect().width).map(el=>{const r=el.getBoundingClientRect();return {label:el.className,x:r.x,y:r.y,w:r.width,h:r.height}})}),{state,width}));
  }
  await page.close();
 }
 await writeFile(resolve(out,'metrics.json'),JSON.stringify(metrics,null,2));
 console.log(`DM reference captured from main@21b13ec: ${out}`);
} finally {await browser?.close();server.close();}
