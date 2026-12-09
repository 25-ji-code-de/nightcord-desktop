import {webReference, browserOptions} from './web-reference.mjs';
// Run main's actual upload entrypoints and CSS without uploading to production.
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/attachment-web');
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
 for (const width of [320,760,1200]) {
  const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',serviceWorkers:'block'});
  await page.route('**/*',route=>{
   const url=new URL(route.request().url());
   if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
   return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
  });
  await page.goto(origin);
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('native-parity');
   window.uploads=[];
   ui.handleFileUpload=(file,type)=>uploads.push({name:file.name,type,size:file.size});
  });
  const result=await page.evaluate(async()=>{
   const files=new DataTransfer();
   files.items.add(new File(['first'],'first.png',{type:'image/png'}));
   files.items.add(new File(['second'],'ignored.txt',{type:'text/plain'}));
   const fire=(name,dt=files)=>document.body.dispatchEvent(new DragEvent(name,{bubbles:true,cancelable:true,dataTransfer:dt}));
   const overlay=document.querySelector('.drag-overlay');
   const text=new DataTransfer();text.setData('text/plain','https://example.org');
   fire('dragenter',text);
   if(!overlay.classList.contains('hidden')) throw Error('text activated drop overlay');
   fire('dragenter');
   await new Promise(r=>setTimeout(r,250));
   const style=getComputedStyle(overlay), message=overlay.querySelector('.drag-message');
   const motion=message.getAnimations()[0];motion.pause();
   const offsets=[];
   for (const time of [0,250,500,750,1000]) {
    motion.currentTime=time;
    offsets.push({time,y:new DOMMatrix(getComputedStyle(message).transform).m42});
   }
   motion.currentTime=750;
   return {opacity:style.opacity,background:style.backgroundColor,transition:style.transitionDuration,
    font:getComputedStyle(message).fontSize,gap:getComputedStyle(message).gap,offsets};
  });
  await page.screenshot({path:resolve(out,`attachment-drop-${width}.png`)});
  const events=await page.evaluate(async()=>{
   const dt=(name,type)=>{const data=new DataTransfer();data.items.add(new File(['bytes'],name,{type}));data.items.add(new File(['ignored'],'ignored.txt'));return data;};
   for(const [name,type] of [['first.png','image/png'],['song.mp3','audio/mpeg'],['file.txt','text/plain']]) {
    document.body.dispatchEvent(new DragEvent('drop',{bubbles:true,cancelable:true,dataTransfer:dt(name,type)}));
   }
   const input=ui.elements.chatInput;input.value='前😀选中后';input.setSelectionRange(3,5);
   const paste=new ClipboardEvent('paste',{bubbles:true,cancelable:true,clipboardData:dt('pasted.png','image/png')});
   input.dispatchEvent(paste);
   const text=new DataTransfer();text.setData('text/plain','https://example.org');
   const plain=new ClipboardEvent('paste',{bubbles:true,cancelable:true,clipboardData:text});input.dispatchEvent(plain);
   await new Promise(r=>setTimeout(r,250));
   return {uploads,prevented:paste.defaultPrevented,textPrevented:plain.defaultPrevented,draft:input.value,selection:[input.selectionStart,input.selectionEnd],hidden:document.querySelector('.drag-overlay').classList.contains('hidden')};
  });
  if(JSON.stringify(events.uploads.map(x=>x.type))!==JSON.stringify(['image','music','file','image']) || !events.prevented || events.textPrevented || !events.hidden) throw Error(JSON.stringify(events));
  metrics.push({width,...result,...events});
  await page.close();
 }
 await writeFile(resolve(out,'metrics.json'),JSON.stringify(metrics,null,2)+'\n');
} finally {await browser?.close();await new Promise(done=>server.close(done));}
console.log(out);
