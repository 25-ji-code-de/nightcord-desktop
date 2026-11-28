import {webReference,browserOptions} from './web-reference.mjs';
import {createServer} from 'node:http';
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {resolve,extname,sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project=fileURLToPath(new URL('..',import.meta.url)),root=webReference(project),out=resolve(project,process.env.NIGHTCORD_WEB_OUT||'.qa/round29/web');
await mkdir(out,{recursive:true});
const fixture=await readFile(resolve(out,'../native/viewer-fixture.png'));
const server=createServer(async(req,res)=>{try{const u=new URL(req.url,'http://local');if(u.pathname==='/fixture.png'){res.setHeader('Content-Type','image/png');return res.end(fixture)}const path=resolve(root,'.'+decodeURIComponent(u.pathname).replace(/\/$/,'/index.html'));if(!path.startsWith(root+sep))return res.writeHead(403).end();res.setHeader('Content-Type',{'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.png':'image/png'}[extname(path)]||'application/octet-stream');res.end(await readFile(path))}catch{res.writeHead(404).end()}});
await new Promise(done=>server.listen(0,'127.0.0.1',done));const origin=`http://127.0.0.1:${server.address().port}`;let browser;const metrics=[];
try{browser=await chromium.launch(browserOptions());for(const width of [320,360,760,1200])for(const state of ['fit','zoom','rotated','idle','loading']){
 const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
 let heldImage;await page.route('**/*',route=>{const url=new URL(route.request().url());if(url.pathname==='/fixture.png'&&state==='loading'){heldImage=route;return;}if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'})});
 await page.goto(origin);await page.evaluate(()=>{window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.elements.roomName.textContent='作业';const users=['K','雪','えななん','Amia'].map((displayName,i)=>({id:['k','yuki','ena','amia'][i],displayName,authenticated:false}));ui.eventBus.emit('session:updated',{user:users[0]});users.forEach(user=>ui.addUserToRoster(user.displayName,user));ui.eventBus.emit('room:synced');sekaiImageViewer.open(location.origin+'/fixture.png')});
 if(state!=='loading')await page.waitForFunction(()=>sekaiImageViewer.image.complete&&sekaiImageViewer.image.naturalWidth===960);await page.mouse.move(width-1,0);
 if(state==='zoom')await page.evaluate(()=>sekaiImageViewer.setScale(1.8));if(state==='rotated')await page.evaluate(()=>sekaiImageViewer.rotate());
 // Advance the real idle callback, without waiting on a wall-clock timer.
 if(state==='idle'){await page.clock.install();await page.evaluate(()=>sekaiImageViewer.resetIdle({type:'mousemove'}));await page.clock.fastForward(3500);if(!await page.locator('.sekai-image-viewer').evaluate(n=>n.classList.contains('ui-hidden')))throw new Error('Main idle controls stayed visible')}
 await page.waitForTimeout(450);
 await page.screenshot({path:resolve(out,`viewer-${state}-${width}.png`)});
 metrics.push({width,state,nodes:await page.evaluate(()=>[...document.querySelectorAll('.sekai-viewer-image,.sekai-viewer-toolbar,.sekai-viewer-btn,.sekai-viewer-scale,.sekai-viewer-info,.sekai-viewer-close-fixed,.sekai-spinner')].map(n=>{const r=n.getBoundingClientRect(),s=getComputedStyle(n);return {class:n.className,x:r.x,y:r.y,w:r.width,h:r.height,font:s.font,lineHeight:s.lineHeight,padding:s.padding,opacity:s.opacity,transform:s.transform}}))});
 if(heldImage)await heldImage.fulfill({contentType:'image/png',body:fixture});await page.keyboard.press('Tab');await page.evaluate(()=>{if(document.querySelector('.sekai-image-viewer').classList.contains('ui-hidden'))throw new Error('Main keyboard reveal failed')});await page.keyboard.press('Escape');if(await page.evaluate(()=>sekaiImageViewer.isOpen))throw new Error('Main Escape failed');await page.close();
 }await writeFile(resolve(out,'viewer-metrics.json'),JSON.stringify(metrics,null,2));}finally{if(browser)await browser.close();await new Promise(done=>server.close(done))}console.log(out);
