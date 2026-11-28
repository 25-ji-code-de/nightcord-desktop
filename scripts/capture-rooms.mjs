import {webReference, browserOptions} from './web-reference.mjs';
// Actual main RoomsView with local synthetic manager; no service or account access.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/rooms/web');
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
   ui.eventBus.emit('session:updated',{user:{id:'fixture',displayName:'K',authenticated:false}});
   ui.eventBus.emit('room:synced');
  });
  await page.evaluate(()=>{
   const bus=ui.eventBus;
   const manager={generation:0,roomGeneration:0,mode:'on',config:{create:true,discovery:true,official:[{id:'nightcord-default',name:'作业',description:'Nightcord 官方公共聊天室。'}]},configPromise:Promise.resolve(),status:'',user:null,
    messages:new Map(),pending:new Map(),members:[],online:[],visibilityState:{},transport:{isConnected:()=>false},protocol:{expiresAt:0},disconnect(){this.roomGeneration++;this.room=null;this.role=null;},
    async list(){return {rooms:[{id:'r_11111111111111111111111111111111',name:'深夜作业室',description:'一起完成今晚的计划。',status:'active'},{id:'r_22222222222222222222222222222222',name:'音楽と創作',description:'文字交流与作品分享。',status:'active'}]}}};
   window.roomsView=new RoomsView(ui,manager,{official:()=>{}});
  });
  await page.locator('#navigation-rooms').evaluate(el=>el.click());
  await page.getByRole('button',{name:'深夜作业室',exact:true}).waitFor();
  for(const state of ['public','mine']) {
   if(state==='mine') await page.getByRole('button',{name:'我的房间',exact:true}).click();
   await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
   await page.screenshot({path:resolve(out,`rooms-${state}-${width}.png`)});
   metrics.push(await page.evaluate(({width,state})=>({width,state,items:[...document.querySelectorAll('.rooms-header,.rooms-content,.rooms-intro,.rooms-toolbar,.rooms-card,.rooms-empty,.rooms-button')].filter(el=>el.getBoundingClientRect().width).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.className,text:el.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,gap:s.gap};})}),{width,state}));
  }
  await page.evaluate(()=>{
   const m=roomsView.manager; m.fixtureList=m.list;
   m.list=async()=>({rooms:[{id:'r_11111111111111111111111111111111',name:'深夜作业室',description:'一起完成今晚的计划。',status:'active'}],cursor:'next'});
   return roomsView.lobby(false,'previous');
  });
  await page.getByRole('button',{name:'返回首页',exact:true}).waitFor();
  await page.evaluate(()=>{roomsView.body.scrollTop=roomsView.body.scrollHeight;document.activeElement?.blur();});
  await page.mouse.move(width-1,639);
  await page.screenshot({path:resolve(out,`rooms-pages-${width}.png`)});
  metrics.push(await page.locator('.rooms-pagination').evaluate((el,width)=>{const r=el.getBoundingClientRect();return {width,state:'directory-pages',x:r.x,y:r.y,w:r.width,h:r.height};},width));
  await page.evaluate(()=>{roomsView.manager.list=roomsView.manager.fixtureList;return roomsView.lobby();});
  await page.evaluate(()=>roomsView.enter('r_11111111111111111111111111111111'));
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-entry-login-${width}.png`)});
  metrics.push(await page.locator('.rooms-empty').evaluate((el,width)=>{const r=el.getBoundingClientRect();return {width,state:'entry-login',x:r.x,y:r.y,w:r.width,h:r.height};},width));
  await page.evaluate(()=>roomsView.lobby());
  await page.evaluate(()=>roomsView.create());
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-create-login-${width}.png`)});
  await page.evaluate(()=>roomsView.lobby());
  await page.evaluate(()=>{
   const v=roomsView,m=v.manager,id='r_11111111111111111111111111111111';
   m.user={id:'sekai:self',displayName:'K',authenticated:true};ui.eventBus.emit('session:updated',{user:m.user});
   m.allowedVisibility=()=>['online','offline','hidden'];m.room={id,name:'深夜作业室',ownerId:'sekai:self',status:'active',visibilityPolicy:'hidden'};m.role='owner';m.ready=true;m.loaded=true;m.syncedSeq=1;
   m.visibilityState={visibility:'online',available:true};m.members=[{...m.user,status:'active'},{id:'sekai:peer',displayName:'雪',authenticated:true,status:'active'}];m.online=m.members.map(x=>x.id);
   m.messages=new Map([[1,{seq:1,senderId:'sekai:peer',sender:m.members[1],clientMessageId:'fixture_1234567890',kind:'text',text:'一起完成今晚的计划。',timestamp:Date.parse('2026-11-28T20:00:00+08:00')}] ]);
   v.chat.activate(id);v.renderRoom();
  });
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`main-managed-${width}.png`)});
  await page.evaluate(()=>{
   const m=roomsView.manager,first=m.messages.get(1);
   m.messages=new Map([[1,{...first,text:'<$SEKAI:Mention:type=user;name=K:sekai:self> 一起完成今晚的计划。'}]]);
   roomsView.renderRoom();
   window.inboxFeatures=new SidebarFeatures(ui);ui.sidebarFeatures=inboxFeatures;inboxFeatures.open('inbox');
  });
  for(const state of ['unread','read']) {
   if(state==='read')await page.getByRole('button',{name:'标为已读',exact:true}).click();
   await page.evaluate(()=>document.activeElement?.blur());await page.mouse.move(width-1,639);
   await page.screenshot({path:resolve(out,`managed-inbox-${state}-${width}.png`)});
  }
  await page.evaluate(()=>{inboxFeatures.close();});

  await page.evaluate(()=>{
   const m=roomsView.manager;
   const first=m.messages.get(1);
   m.messages=new Map([[1,{...first,text:'**一起创作** · <$SEKAI:Mention:type=user;name=雪:sekai:peer>\n> 保留引用\n普通文字 ||秘密||\n<$SEKAI:Code:lang=go;collapse=true:fmt.Println(1)>'}]]);
   roomsView.renderRoom();
  });
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`managed-rich-${width}.png`)});
  metrics.push(await page.evaluate(width=>({width,state:'managed-rich',items:[...document.querySelectorAll('.message-header,.message-user,.message-text,blockquote,.sekai-code-wrapper,.sekai-code-header,.sekai-code-lang,.sekai-code-toggle,.sekai-code-block')].map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.className||el.tagName,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,margin:s.margin};})}),width));
  await page.locator('.sekai-spoiler').click();
  await page.getByRole('button',{name:'Expand code',exact:true}).click();
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`managed-rich-expanded-${width}.png`)});
  await page.evaluate(()=>{
   const m=roomsView.manager;
   m.messages=new Map(Array.from({length:100},(_,index)=>{
    const seq=index+1;
    return [seq,{seq,senderId:'sekai:peer',sender:m.members[1],clientMessageId:'fixture_'+seq,kind:'text',text:`只在服务端保留的消息 ${seq}`,timestamp:1795910400000+seq*1000}];
   }));
   m.syncedSeq=100; roomsView.renderRoom();
  });
  await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done))));
  await page.evaluate(()=>{
   const r=ui.readingPosition;
   r.previous={seq:40,timestamp:1795910440000,offset:16};r.current=null;r.engaged=false;
   ui.elements.chatlog.scrollTop=ui.elements.chatlog.scrollHeight;r.render();
  });
  await page.screenshot({path:resolve(out,`managed-reading-${width}.png`)});
  for(const distance of [149,220]) {
   await page.evaluate(()=>{ui.readingPosition.previous=null;ui.alerts.unread=0;ui.elements.chatlog.scrollTop=ui.elements.chatlog.scrollHeight;});
   // Let main's deferred message batches acquire their real heights before
   // positioning near the end. Do not override its scroll listener or styles.
   for(let frame=0;frame<6;frame++) {
    await page.evaluate(distance=>{const log=ui.elements.chatlog;log.scrollTop=log.scrollHeight-log.clientHeight-distance;log.dispatchEvent(new Event('scroll'));},distance);
    await page.evaluate(()=>new Promise(done=>requestAnimationFrame(done)));
   }
   await page.evaluate(()=>{ui.alerts.renderUnread();document.activeElement?.blur();});
   const measured=await page.evaluate(({width,distance})=>{const log=ui.elements.chatlog;return {width,state:'threshold',distance,actual:log.scrollHeight-log.clientHeight-log.scrollTop,atBottom:ui.isAtBottom,latestVisible:!ui.alerts.unreadButton.hidden};},{width,distance});
   metrics.push(measured);
   if(measured.atBottom!==(distance<150)||measured.latestVisible===(distance<150))throw new Error('main threshold mismatch: '+JSON.stringify(measured));
   await page.screenshot({path:resolve(out,`managed-threshold-${distance}-${width}.png`)});
  }
  await page.evaluate(()=>{ui.readingPosition.previous={seq:40,timestamp:1795910440000,offset:16};});
  await page.evaluate(()=>{
   const log=ui.elements.chatlog,row=ui.messageIndex.get(70);
   log.scrollTop+=row.getBoundingClientRect().top-log.getBoundingClientRect().top;
   ui.isAtBottom=false;ui.alerts.unread=0;ui.alerts.renderUnread();
   ui.alerts.preferences.read=()=>({...AlertPreferences.defaults,pausedUntil:Date.now()+3600000});
  });
  await page.screenshot({path:resolve(out,`managed-latest-${width}.png`)});
  await page.evaluate(()=>{
   const m=roomsView.manager;
   for(let seq=101;seq<=120;seq++)m.messages.set(seq,{seq,senderId:'sekai:peer',sender:m.members[1],clientMessageId:'fixture_'+seq,kind:'text',text:`只在服务端保留的消息 ${seq}`,timestamp:1795910400000+seq*1000});
   m.syncedSeq=120;roomsView.renderRoom();
  });
  await page.getByRole('button',{name:'20 条新消息',exact:true}).waitFor();
  await page.waitForFunction(()=>ui.messageIndex.get(101)?.isConnected && !ui.messageRenderPending && !ui.messageBuild);
  await page.screenshot({path:resolve(out,`managed-unread-${width}.png`)});
  await page.getByRole('button',{name:'20 条新消息',exact:true}).click();
  await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done))));
  await page.waitForTimeout(250); // Allow deferred content-visibility layout to settle.
  metrics.push(await page.evaluate(width=>({width,state:'first-unread',first:ui.readingPosition.firstUnread,focused:document.activeElement?.dataset?.seq,scroll:ui.elements.chatlog.scrollTop,targetY:ui.messageIndex.get(101)?.getBoundingClientRect().top,logY:ui.elements.chatlog.getBoundingClientRect().top}),width));
  await page.mouse.move(width-1,0);
  await page.screenshot({path:resolve(out,`managed-first-unread-${width}.png`)});
  await page.getByRole('button',{name:'跳到最新消息',exact:true}).click();
  metrics.push(await page.evaluate(width=>({width,state:'managed-message',items:[...document.querySelectorAll('.message')].slice(-2).flatMap(row=>[row,...row.querySelectorAll('.message-header,.message-user,.message-time,.message-text')]).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {label:el.className,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,gap:s.gap}})}),width));
  await page.evaluate(()=>roomsView.settings.form(true));
  await page.getByRole('textbox',{name:'房间名称',exact:true}).fill('深夜作业室');
  await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-fields-${width}.png`)});
  await page.getByRole('radio',{name:'公开展示',exact:true}).check();
  await page.getByRole('radio',{name:'公开展示',exact:true}).focus();
  await page.screenshot({path:resolve(out,`room-fields-policy-${width}.png`)});
  await page.evaluate(()=>{
   const m=roomsView.manager;
   m.room={...m.room,id:'r_'+ 'b'.repeat(32),discoverability:'unlisted',joinPolicy:'invite',description:'',visibilityPolicy:'hidden'};
   m.call=async path=>path.includes('/members')?{members:[{id:'sekai:self',displayName:'K',status:'active'},{id:'sekai:peer',displayName:'雪',username:'yuki',status:'active'},{id:'sekai:banned',displayName:'禁止成员',status:'banned'}]}:{invites:[]};
   roomsView.settings.details();
  });
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-admin-details-${width}.png`)});
  await page.evaluate(()=>roomsView.settings.form());
  await page.getByRole('textbox',{name:'简介',exact:true}).fill('保留尚未保存的说明');
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-admin-settings-${width}.png`)});
  await page.evaluate(()=>roomsView.backAction());
  await page.screenshot({path:resolve(out,`room-admin-discard-${width}.png`)});
  await page.getByRole('button',{name:'放弃修改',exact:true}).click();
  await page.evaluate(()=>roomsView.settings.members());
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-admin-members-${width}.png`)});
  await page.getByLabel('雪 的成员操作',{exact:true}).click();
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-admin-member-menu-${width}.png`)});
  metrics.push(await page.locator('.room-member-actions').evaluateAll((nodes,width)=>({width,state:'member-menu',items:nodes.filter(el=>el.getBoundingClientRect().width).flatMap(el=>[el,...el.querySelectorAll('button')]).map(el=>{const r=el.getBoundingClientRect(),s=getComputedStyle(el);return {text:el.textContent,x:r.x,y:r.y,w:r.width,h:r.height,color:s.color,background:s.backgroundColor,border:s.borderColor}})}),width));
  await page.getByRole('button',{name:'禁止加入',exact:true}).last().click();
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-admin-ban-confirm-${width}.png`)});
  metrics.push(await page.locator('.room-confirm').evaluate((el,width)=>{const r=el.getBoundingClientRect();return {width,state:'ban-confirm',x:r.x,y:r.y,w:r.width,h:r.height};},width));
  await page.getByRole('button',{name:'取消',exact:true}).click();

  await page.getByRole('button',{name:'禁止加入',exact:true}).click();
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-admin-banned-${width}.png`)});
  await page.evaluate(()=>roomsView.settings.invites());
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`room-admin-invites-${width}.png`)});
  await page.close();
 }
 await writeFile(resolve(out,'rooms-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
