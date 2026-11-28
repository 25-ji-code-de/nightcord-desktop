import {webReference, browserOptions} from './web-reference.mjs';
// Focused chat fixtures and computed layout metrics for native parity review.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/tasks/web');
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
 for(const width of [320,360,600,760,1200]) {
  const height=780;
  const page=await browser.newPage({viewport:{width,height},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('native-parity');
   window.features=new SidebarFeatures(ui);ui.sidebarFeatures=features;
   ui.elements.roomName.textContent='作业';
   ['K','雪','えななん','Amia'].forEach((displayName,i)=>{const user={id:['k','yuki','ena','amia'][i],displayName,authenticated:false};if(!i)ui.eventBus.emit('session:updated',{user});ui.addUserToRoster(displayName,user)});
   ui.eventBus.emit('room:synced');document.querySelector('#current-channel-name').textContent='作业';features.open('tasks');
  });
  for(const state of ['empty','filled','printed','clock','red']) {
   await page.evaluate(state=>{
    const at=new Date('2026-11-18T15:30:00+08:00').getTime();
    const task={id:'fixture-001',number:1,title:'检查新曲',operator:'K',createdAt:at,due:'2026-11-25',done:false,archived:false,station:null,items:[{text:'试听',checked:true},{text:'导出',checked:false}],sessions:[{start:at,end:at+900000}],startedAt:at+1800000,notes:[]};
    if(state==='printed'){task.station='printer';task.sessions=[];task.startedAt=null;}
    if(state==='clock'){task.station='clock';task.done=true;task.sessions.push({start:task.startedAt,end:at+2100000});task.startedAt=null;task.completedAt=at+2100000;}
    features.renderTasks({...features.read(),tasks:state==='empty'?[]:[task],slips:state==='red'?[{id:'red-001',text:'补充说明',at,station:'printer'}]:[]});
    document.activeElement?.blur();document.querySelector('.tools-content').scrollTop=0;
   },state);
   await page.mouse.move(width-1,0);
   await page.screenshot({path:resolve(out,`tasks-main-${state}-${width}.png`)});
   metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.task-station-head,.task-bench,.printer-cover,.recorder-body,.pocket-action,.pocket-sheet,.task-sheet,.kitchen-ticket,.ticket-item,.task-rack-heading,.task-toolbar,.rail-drive')].filter(n=>n.getBoundingClientRect().width).map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {selector:n.className,text:n.textContent.trim().slice(0,45),x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,gap:s.gap,padding:s.padding}}))});
  }
  for(const state of ['new','filled','red','edit']) {
   await page.evaluate(state=>{
    const at=new Date('2026-11-18T15:30:00+08:00').getTime();
    const data={...features.read(),tasks:[],slips:[],sequence:0};
    if(state==='edit')data.tasks=[{id:'edit-001',number:7,title:'修改任务',operator:'原操作人',items:[],sessions:[],notes:[],done:false}];
    features.read=()=>data;features.renderTasks(data);features.resetTaskForm();
    features.taskTitle.value=state==='new'?'':state==='red'?'下一版补充封面与歌词。':'检查新曲的混音与导出';
    features.taskDue.value='';features.operator.value='K';features.items.value='';
    if(state==='filled'||state==='edit'){features.taskDue.value='2026-12-01';features.operator.value='雪';features.items.value='试听混音\n核对歌词\n导出最终版本';features.orderOptions.open=true;}
    features.setPaperMode(state==='red'?'red':'black');
    if(state==='edit'){features.editingTask='edit-001';features.paperSelector.hidden=true;features.padTitle.textContent='修改任务';features.issueLabel.textContent='保存修改';}
    features.setTaskFormOpen(true);features.renderOrderPreview(data);
    document.activeElement?.blur();const content=document.querySelector('.tools-body');content.scrollTop+=features.taskForm.getBoundingClientRect().y-48;
   },state);
   await page.mouse.move(width-1,0);
   await page.screenshot({path:resolve(out,`task-editor-${state}-${width}.png`)});
   metrics.push({width,state:'editor-'+state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.order-pad,.order-terminal-head,.order-terminal-screen,.order-display,.order-entry,.order-keyboard,.order-pad input,.order-pad textarea,.task-fields,.task-options,.paper-selector,.task-issue')].filter(n=>n.getBoundingClientRect().width).map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {selector:n.id||n.className,text:n.value||n.textContent.trim().slice(0,40),x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,padding:s.padding,gap:s.gap}}))});
  }
  // Inspect the actual CSS animation while paused at reproducible timestamps.
  await page.emulateMedia({reducedMotion:'no-preference'});
  await page.evaluate(()=>{features.renderTasks({...features.read(),tasks:[{id:'motion',number:2,title:'出纸动效',operator:'K',station:'printer',items:[],sessions:[],notes:[]}],slips:[]});});
  const animation=await page.evaluate(()=>{
   const el=document.querySelector('.printer-mouth .pocket-sheet'),a=el.getAnimations()[0];if(!a)throw Error('main printer animation missing');a.pause();
   return [0,120,240].map(time=>{a.currentTime=time;return {time,clip:getComputedStyle(el).clipPath}});
  });
  metrics.push({width,state:'animation',animation});
  await page.close();
 }
 await writeFile(resolve(out,'tasks-main-metrics.json'),JSON.stringify(metrics,null,2));
} finally {if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
