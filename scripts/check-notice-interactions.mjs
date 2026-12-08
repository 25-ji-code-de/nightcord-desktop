import {webReference, browserOptions} from './web-reference.mjs';
// Focused chat fixtures and computed layout metrics for native parity review.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/spacing/web');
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
const results=[];
try {
 browser=await chromium.launch(browserOptions());
 for(const width of [360,760,1200]) {
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  const cases=await page.evaluate(()=>{
   const ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   window.noticeUI=ui;
   const banner=ui.alerts.banner, input=ui.elements.chatInput;
   let jumps=0;ui.alerts.jump=()=>jumps++;
   const checks=[];
   for(const [name,dx,dy,pointerType,cancel,expected] of [
    ['right',100,0,'touch',false,true],['left',-100,0,'touch',false,true],
    ['short',70,0,'touch',false,false],['threshold',71,44,'touch',false,true],
    ['vertical-limit',100,45,'touch',false,false],['vertical',0,60,'touch',false,false],
    ['mouse',100,0,'mouse',false,false],['cancel',100,0,'touch',true,false]
   ]) {
    banner.dismiss();input.value='保留我的草稿';input.focus();
    banner.show('',{user:'雪',text:'一起完成今晚的作品。',timestamp:1795890600000});
    const node=banner.node, open=banner.open;
    const fire=(type,x,y)=>open.dispatchEvent(new PointerEvent(type,{bubbles:true,pointerType,pointerId:1,clientX:x,clientY:y}));
    fire('pointerdown',150,100);
    if(cancel)fire('pointercancel',150+dx,100+dy);
    fire('pointerup',150+dx,100+dy);
    const dismissed=!node.isConnected;
    // A compatibility click on the detached action must be consumed.
    if(dismissed)open.dispatchEvent(new MouseEvent('click',{bubbles:true,cancelable:true}));
    if(dismissed!==expected||jumps||input.value!=='保留我的草稿'||document.activeElement!==input)throw Error(name+' gesture/focus mismatch');
    checks.push({name,dismissed,focusPreserved:true,jumps});
   }
   banner.dismiss();banner.show('',{user:'雪',text:'一起完成今晚的作品。',timestamp:1795890600000});
   return checks;
  });
  await page.mouse.move(0,0);
  await page.waitForTimeout(220);
  const card=page.locator('.chat-alert');
  const bounds=await card.boundingBox();
  await page.mouse.move(bounds.x+bounds.width/2,bounds.y+bounds.height/2);
  const motion=await page.evaluate(()=>{
   const node=window.noticeUI.alerts.banner.node;
   const style=getComputedStyle(node);
   const result={duration:style.transitionDuration,ease:style.transitionTimingFunction,property:style.transitionProperty};
   if(result.duration!=='0.15s'||result.ease!=='ease'||result.property!=='background-color')throw Error('main transition changed');
   for(const animation of node.getAnimations()) { animation.pause();animation.currentTime=75; }
   return result;
  });
  await card.screenshot({path:resolve(out,`notice-hover-${width}.png`),animations:'allow'});
  await page.emulateMedia({reducedMotion:'reduce'});
  await page.waitForTimeout(100);
  const reduced=await card.evaluate(node=>({transition:getComputedStyle(node).transitionDuration,animation:getComputedStyle(node).animationDuration}));
  if(reduced.transition!=='0s'||parseFloat(reduced.animation)>0.00001)throw Error('reduced motion still animates '+JSON.stringify(reduced));
  results.push({width,cases,motion,reduced});
  await page.close();
 }
 await writeFile(resolve(out,'notice-interactions.json'),JSON.stringify(results,null,2)+'\n');
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
