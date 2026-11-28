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
   const v=roomsView,m=v.manager,id='r_11111111111111111111111111111111';
   m.user={id:'sekai:self',displayName:'K',authenticated:true};ui.eventBus.emit('session:updated',{user:m.user});
   m.allowedVisibility=()=>['online','offline','hidden'];m.room={id,name:'深夜作业室',ownerId:'sekai:self',status:'active',visibilityPolicy:'hidden'};m.role='owner';m.ready=true;m.loaded=true;m.syncedSeq=1;
   m.visibilityState={visibility:'online',available:true};m.members=[{...m.user,status:'active'},{id:'sekai:peer',displayName:'雪',authenticated:true,status:'active'}];m.online=m.members.map(x=>x.id);
   m.messages=new Map([[1,{seq:1,senderId:'sekai:peer',sender:m.members[1],clientMessageId:'fixture_1234567890',kind:'text',text:'一起完成今晚的计划。',timestamp:Date.parse('2026-11-28T20:00:00+08:00')}] ]);
   v.chat.activate(id);v.renderRoom();
  });
  await page.mouse.move(width-1,639);await page.evaluate(()=>document.activeElement?.blur());
  await page.screenshot({path:resolve(out,`main-managed-${width}.png`)});
  await page.close();
 }
 await writeFile(resolve(out,'rooms-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
