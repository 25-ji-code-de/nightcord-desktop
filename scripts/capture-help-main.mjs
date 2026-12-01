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
const metrics=[];
try {
 browser=await chromium.launch(browserOptions());
 for(const width of [375,812,1200]) {
 const page=await browser.newPage({viewport:{width,height:width===812?375:width===375?812:780},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname))return route.fulfill({contentType:'text/javascript',body:''});return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});});
 await page.goto(origin);
 await page.evaluate(()=>{window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');ui.eventBus.emit('room:synced');window.features=new SidebarFeatures(ui);ui.sidebarFeatures=features;features.open('help');});
 if(await page.locator('.help-topic').count()!==9 || await page.locator('.help-article').count()!==50)throw Error('wrong help entry path');
 await page.screenshot({path:resolve(out,`latest-help-${width}.png`)});
 await page.getByRole('searchbox',{name:'搜索帮助',exact:true}).fill('内容没有保存');
 if(await page.locator('.help-article:visible').count()!==1)throw Error('search mismatch');
 await page.locator('.help-article:visible').getByRole('link',{name:'哪些内容可以跨设备同步'}).click();
 if(await page.evaluate(()=>document.activeElement.textContent)!=='哪些内容可以跨设备同步')throw Error('cross-reference focus');
 await page.screenshot({path:resolve(out,`latest-help-answer-${width}.png`)});
 const geometry=await page.evaluate(()=>{const rect=e=>{const r=e.getBoundingClientRect(),s=getComputedStyle(e);return {x:r.x,y:r.y,w:r.width,h:r.height,font:s.fontFamily,size:s.fontSize,line:s.lineHeight,padding:s.padding,weight:s.fontWeight}};return {target:rect(document.activeElement),table:rect(document.querySelector('.help-article[open] table')),rows:[...document.querySelectorAll('.help-article[open] tr')].map(r=>[...r.children].map(rect))}});
 for(const scenario of ['code','list']) {
  const result=await page.evaluate(scenario=>{
   const chapter=NightcordHelpContent.sections.find(ch=>scenario==='code'?ch.entries.some(e=>e.html.includes('<code>')):ch.entries.length===0);
   const article=scenario==='code'?chapter.entries.find(e=>e.html.includes('<code>')):{id:chapter.id+'-about'};
   const help=features.helpView;help.active=chapter.id;help.search.value='';help.filter();help.targets.get(article.id).detail.open=true;
   help.targets.get(article.id).node.focus({preventScroll:true});features.body.scrollTop=features.body.scrollTop+help.targets.get(article.id).node.getBoundingClientRect().top-features.body.getBoundingClientRect().top-24;
   return [...help.targets.get(article.id).detail.querySelectorAll('p,code,ul,li,a')].map(e=>{const r=e.getBoundingClientRect(),s=getComputedStyle(e);return {tag:e.tagName,text:e.textContent,x:r.x,y:r.y,w:r.width,h:r.height,font:s.fontFamily,size:s.fontSize,line:s.lineHeight,underline:s.textUnderlineOffset,padding:s.padding}});
  },scenario);
  metrics.push({width,scenario,result});await page.screenshot({path:resolve(out,`help-${scenario}-${width}.png`)});
 }
 metrics.push({width,topics:9,articles:50,search:1,crossReference:true,...geometry});await page.close();
 }

 await writeFile(resolve(out,'latest-help-metrics.json'),JSON.stringify(metrics,null,2));
}finally{if(browser)await browser.close();await new Promise(done=>server.close(done));}
console.log(out);
