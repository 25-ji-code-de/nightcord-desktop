import {webReference, browserOptions} from './web-reference.mjs';
// Main repeat folding keeps actively selected/focused messages visible.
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
const metrics=[];
try {
 browser=await chromium.launch(browserOptions());
 for(const interaction of ['none','selection','reply']) {
 const width=1200;
 const page=await browser.newPage({viewport:{width,height:780},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});});
 await page.goto(origin);
 await page.evaluate(()=>{
  window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.eventBus.emit('room:synced');
  ui.messages=Array.from({length:7},(_,i)=>({...ui.createMessageData(`作者${i%4}`,'一起完成今天的作品',1000+i*1000),profile:{id:`user-${i%4}`,displayName:`作者${i%4}`}}));ui.renderMessages();
 });
 await page.waitForFunction(()=>!ui.messageBuild&&!ui.messageRenderPending&&ui.messageRenderFrame===null);
 const before=await page.evaluate(interaction=>{
  const row=ui.messageIndex.get(1000);row.scrollIntoView({block:'center'});
  if(interaction==='selection') {
   const text=row.querySelector('.message-text');const range=document.createRange();range.selectNodeContents(text);const selection=getSelection();selection.removeAllRanges();selection.addRange(range);
  } else if(interaction==='reply') {
   const button=row.querySelector('.message-reply-btn');if(!button)throw Error('reply trigger not found');button.focus();
  }
  return getSelection()?.toString();
 },interaction);
 await page.evaluate(()=>ui.eventBus.emit('message:received',{name:'作者3',user:{id:'user-3',displayName:'作者3'},message:'一起完成今天的作品',timestamp:8000}));
 await page.waitForFunction(()=>!ui.messageBuild&&!ui.messageRenderPending&&ui.messageRenderFrame===null);
 const result=await page.evaluate(()=>{
  const summary=document.querySelector('.message-repeat-summary button'),row=ui.messageIndex.get(1000);
  return {expanded:summary?.getAttribute('aria-expanded'),label:summary?.textContent,hidden:row.hidden,selected:getSelection()?.toString(),focused:row.contains(document.activeElement)};
 });
 if(result.expanded!==String(interaction!=='none')||result.hidden!==(interaction==='none')||interaction==='selection'&&result.selected!==before||interaction==='reply'&&!result.focused)throw Error('fold interaction mismatch '+JSON.stringify(result));
 metrics.push({interaction,before,...result});
 await page.screenshot({path:resolve(out,`fold-preserve-${interaction}.png`)});
 await page.close();
 }

 await writeFile(resolve(out,'fold-focus-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
