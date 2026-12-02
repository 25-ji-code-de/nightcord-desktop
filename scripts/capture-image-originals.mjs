import {webReference,browserOptions} from './web-reference.mjs';
import {createServer} from 'node:http';
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {resolve,extname,sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project=fileURLToPath(new URL('..',import.meta.url)),root=webReference(project),out=resolve(project,process.env.NIGHTCORD_WEB_OUT||'.qa/round35/web');
await mkdir(out,{recursive:true});
const id='550e8400-e29b-41d4-a716-446655440000';
const picture=w=>`<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${w*5/8}" viewBox="0 0 ${w} ${w*5/8}"><rect width="100%" height="100%" fill="#a08bcf"/><path d="M0 0L${w} ${w*5/8}" stroke="#585082" stroke-width="20"/></svg>`;
const server=createServer(async(req,res)=>{try{const u=new URL(req.url,'http://local');const path=resolve(root,'.'+decodeURIComponent(u.pathname).replace(/\/$/,'/index.html'));if(!path.startsWith(root+sep))return res.writeHead(403).end();res.setHeader('Content-Type',{'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.png':'image/png'}[extname(path)]||'application/octet-stream');res.end(await readFile(path))}catch{res.writeHead(404).end()}});
await new Promise(done=>server.listen(0,'127.0.0.1',done));const origin=`http://127.0.0.1:${server.address().port}`;let browser;const metrics=[];
try{browser=await chromium.launch(browserOptions());for(const width of [320,375,600,800,1200])for(const state of ['preview','loading','failure','original']){
 const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
 let heldImage;const errors=[];page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(url.origin==='https://r2.nightcord.de5.net'){
  if(url.pathname!==`/images/${id}`)throw new Error('Unexpected image path');const original=url.searchParams.get('download')==='1';if(original&&state==='loading'){heldImage=route;return;}
  return route.fulfill({contentType:original&&state==='failure'?'image/heic':'image/svg+xml',body:original&&state==='failure'?'undecodable HEIC':picture(original?3200:1600)});
 }if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'})});
 await page.goto(origin);await page.evaluate(id=>{window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.elements.roomName.textContent='作业';const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));ui.eventBus.emit('session:updated',{user:users[0]});users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');sekaiImageViewer.open('https://r2.nightcord.de5.net/images/'+id,'测试图片.svg')},id);
 await page.waitForFunction(()=>sekaiImageViewer.media.pending===null&&sekaiImageViewer.image.naturalWidth===1600);
 if(state!=='preview')await page.getByRole('button',{name:'查看原图',exact:true}).click();
 if(state==='original')await page.waitForFunction(()=>sekaiImageViewer.image.naturalWidth===3200);if(state==='failure')await page.waitForFunction(()=>sekaiImageViewer.media.error);
 await page.mouse.move(width-1,0);await page.waitForTimeout(450);
 if(state==='loading'&&!heldImage)throw new Error('Original did not request');
 await page.screenshot({path:resolve(out,`original-${state}-${width}.png`)});
 metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.sekai-viewer-image,.sekai-viewer-toolbar,.sekai-viewer-btn,.sekai-viewer-original,.sekai-viewer-info,.sekai-viewer-status')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,text:n.innerText,label:n.getAttribute('aria-label'),disabled:n.disabled,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,opacity:s.opacity}}))});
 if(errors.length)throw new Error(errors.join('\n'));if(heldImage)await heldImage.abort();await page.close();
 }await writeFile(resolve(out,'original-metrics.json'),JSON.stringify(metrics,null,2));}finally{if(browser)await browser.close();await new Promise(done=>server.close(done))}console.log(out);
