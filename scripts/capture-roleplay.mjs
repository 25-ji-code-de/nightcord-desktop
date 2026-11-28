import {webReference, browserOptions} from './web-reference.mjs';
// Focused chat fixtures and computed layout metrics for native parity review.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/roleplay/web');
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
 for(const [width,height] of [[320,640],[360,640],[760,640],[1200,640],[760,320]]) {
  const page=await browser.newPage({viewport:{width,height},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-roleplay');
   const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));
   ui.eventBus.emit('session:updated',{user:users[0]});users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');
   const values=new Map();window.roleplay=new Roleplay({settings:{getItem:key=>values.get(key),setItem:(key,value)=>values.set(key,value)},getRoom:()=>ui.currentRoom,reserved:()=>['Nako','Asagi','Miku','汤川唯']});
   window.roleplayView=new RoleplayView(ui,roleplay);ui.elements.chatInput.value='保留输入';
  });
  const capture=async state=>{await page.mouse.move(width-1,0);await page.screenshot({path:resolve(out,`roleplay-${state}-${width}x${height}.png`)});};
  await capture('self');
  await page.getByRole('button',{name:'发言身份：本人，切换角色',exact:true}).click();await capture('picker');
  const panel=page.locator('#roleplay-picker');
  const bounds=await panel.boundingBox();if(bounds.x<0||bounds.y<0||bounds.x+bounds.width>width+1||bounds.y+bounds.height>height+1) throw Error('role panel overflow');
  await panel.getByRole('button',{name:'K',exact:true}).click();
  await page.getByRole('button',{name:'发言身份：K，切换角色',exact:true}).click();
  await panel.getByRole('button',{name:'添加角色',exact:true}).click();
  await page.locator('#roleplay-name').fill('Nako');await panel.getByRole('button',{name:'添加并使用',exact:true}).click();await capture('invalid');
  await page.keyboard.press('Escape');if(await page.locator('#roleplay-picker').isHidden())throw Error('Escape lost picker');
  await page.keyboard.press('Escape');if(!await page.locator('#roleplay-picker').isHidden())throw Error('Escape failed to close picker');
  await page.evaluate(()=>{
   roleplay.select(null);roleplayView.renderRoles();document.activeElement?.blur();
   ['K','雪','自定义角色'].forEach((name,i)=>ui.eventBus.emit('message:received',{name,user:null,sender:{id:'peer',displayName:'真实发送者',authenticated:false},message:'今晚也一起完成新的作品。',timestamp:1795003200000+i*60000}));
  });
  await capture('messages');
  await page.evaluate(()=>{
   roleplay.add('自定义角色');roleplay.add('第二个角色');roleplay.select('第二个角色');roleplayView.renderRoles();
  });
  await page.getByRole('button',{name:'发言身份：第二个角色，切换角色',exact:true}).click();await capture('custom');
  metrics.push({width,height,bounds,placeholder:await page.evaluate(()=>ui.elements.chatInput.placeholder)});
  await page.close();
 }
 await writeFile(resolve(out,'roleplay-metrics.json'),JSON.stringify(metrics,null,2));
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
