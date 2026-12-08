import {webReference,browserOptions} from './web-reference.mjs';
import {chromium} from 'playwright';
import {createServer} from 'node:http';
import {readFile,mkdir,writeFile} from 'node:fs/promises';
import {resolve,extname,sep} from 'node:path';
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';
const project=fileURLToPath(new URL('..',import.meta.url));
const root=webReference(project),out=resolve(project,process.env.NIGHTCORD_WEB_OUT||'.qa/shared-profile/web');
await mkdir(out,{recursive:true});
const server=createServer(async(req,res)=>{try{
 const path=resolve(root,'.'+decodeURIComponent(new URL(req.url,'http://local').pathname).replace(/\/$/,'/index.html'));
 if(!path.startsWith(root+sep))return res.writeHead(403).end();
 res.setHeader('Content-Type',{'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml'}[extname(path)]||'application/octet-stream');res.end(await readFile(path));
}catch{res.writeHead(404).end();}});
await new Promise(r=>server.listen(0,'127.0.0.1',r));
const origin='http://127.0.0.1:'+server.address().port;
let browser;const checks=[];
try{
 browser=await chromium.launch(browserOptions());
 for(const width of [360,760,1200]){
  const page=await browser.newPage({viewport:{width,height:640},serviceWorkers:'block',reducedMotion:'reduce'});
  await page.route('**/*',route=>{
   const u=new URL(route.request().url());
   if(['/boot.js','/pwa.js','/version-checker.js'].includes(u.pathname))return route.fulfill({contentType:'text/javascript',body:''});
   return u.origin===origin?route.continue():route.abort();
  });
  await page.goto(origin+'/?profile=sekai%3Abob');
  await page.evaluate(()=>{
   window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
   window.manager=new FriendsManager({eventBus:ui.eventBus,getAccessToken:async()=>null});
   manager.user=null;manager.registration=Promise.resolve(true);
   window.lookups=[];manager.profile=async id=>{lookups.push(id);return {profile:{id,displayName:'遥',username:'haru',bio:'慢慢认识，也很好。',authenticated:true}};};
   ui.currentUser={id:'guest:fixture',displayName:'K',authenticated:false};ui.directMessages={mode:'on'};
   ui.friendsView=new FriendsView(ui,manager);
  });
  await page.locator('dialog[open]').waitFor();
  assert.deepEqual(await page.evaluate(()=>lookups),['sekai:bob']);
  assert.equal(await page.evaluate(()=>sessionStorage.getItem('nightcord-shared-profile')),null);
  assert.match(await page.locator('dialog[open]').innerText(),/遥/);
  assert.equal(await page.evaluate(()=>ui.friendsView.panel.hidden),true);
  assert.equal(await page.evaluate(()=>ui.elements.main.classList.contains('friends-view')),false);
  await page.evaluate(()=>document.activeElement?.blur());
  await page.mouse.move(width-1,0);
  await page.screenshot({path:resolve(out,`shared-profile-${width}.png`)});
  checks.push({width,profile:['anonymous automatic lookup','native main profile dialog','consumed session destination','kept original chat page']});
  await page.locator('[aria-label="关闭资料"]').click();
  assert.equal(await page.locator('dialog[open]').count(),0);
  assert.equal(await page.evaluate(()=>ui.friendsView.panel.hidden),true);
  checks.at(-1).profile.push('closed without navigating to friends');
  await page.close();
 }
 await writeFile(resolve(out,'checks.json'),JSON.stringify(checks,null,2)+'\n');
 console.log(JSON.stringify(checks));
}finally{if(browser)await browser.close();await new Promise(r=>server.close(r));}
