import {webReference, browserOptions, webReferenceCommit} from './web-reference.mjs';
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {chromium} from 'playwright';
const root = webReference(process.cwd());
const out = resolve(process.env.NIGHTCORD_WEB_OUT || '.qa/upload-messages/web');
await mkdir(out,{recursive:true});
const server=createServer(async(req,res)=>{
  try {
    const path=resolve(root,'.'+decodeURIComponent(new URL(req.url,'http://local').pathname).replace(/\/$/,'/index.html'));
    if(!path.startsWith(root+sep)) return res.writeHead(403).end();
    res.setHeader('Content-Type',{'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.png':'image/png'}[extname(path)]||'application/octet-stream');
    res.end(await readFile(path));
  } catch { res.writeHead(404).end(); }
});
await new Promise(done=>server.listen(0,'127.0.0.1',done));
const origin=`http://127.0.0.1:${server.address().port}`;
let browser;
try {
  browser=await chromium.launch(browserOptions());
  const results=[];
  for(const width of [320,760]) {
    const page=await browser.newPage({viewport:{width,height:640},locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
    await page.route('**/*',route=>{
      const url=new URL(route.request().url());
      if(['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
      return url.origin===origin?route.continue():route.fulfill({contentType:'application/json',body:'{}'});
    });
    await page.goto(origin);
    const result=await page.evaluate(async()=>{
      window.ui=new UIManager(new EventBus());ui.setupChatRoom(()=>{},()=>{});ui.setCurrentRoom('nightcord-default');
      const user={id:'guest:fixture',displayName:'K',authenticated:false};
      ui.eventBus.emit('session:updated',{user});ui.addUserToRoster('K',user);ui.eventBus.emit('room:synced');
      // One second of silent PCM; loading metadata never calls play().
      const bytes=new Uint8Array(16044),v=new DataView(bytes.buffer),text=(at,s)=>bytes.set(new TextEncoder().encode(s),at);
      text(0,'RIFF');v.setUint32(4,16036,true);text(8,'WAVEfmt ');v.setUint32(16,16,true);v.setUint16(20,1,true);v.setUint16(22,1,true);v.setUint32(24,8000,true);v.setUint32(28,16000,true);v.setUint16(32,2,true);v.setUint16(34,16,true);text(36,'data');v.setUint32(40,16000,true);
      const file=new File([bytes],'深夜曲目.WAV',{type:'audio/wav'}),result={uuid:'12345678-1234-4123-8123-123456789abc'};
      const message=await ui._generateFileMessage('music','',file,result);
      if(!message.includes('duration=1;title=')||message.includes(';name=')||message.includes(';artist=')) throw new Error('unexpected music metadata '+message);
      // The generated UUID has no remote media. Keep the renderer idle after
      // exercising real local metadata; don't turn a blocked request into an error card.
      Object.defineProperty(HTMLMediaElement.prototype,'src',{configurable:true,get(){return this.dataset.fixtureSource||'';},set(value){this.dataset.fixtureSource=value;}});
      ui.eventBus.emit('message:received',{name:'K',user,message,timestamp:1795003200000});
      return {message};
    });
    await page.locator('.sekai-audio-player').waitFor();
    await page.evaluate(()=>document.activeElement?.blur());
    await page.screenshot({path:resolve(out,`upload-music-${width}x640.png`)});
    results.push({width,...result});
    await page.close();
  }
  await writeFile(resolve(out,'results.json'),JSON.stringify({reference:webReferenceCommit,results},null,2)+'\n');
} finally { await browser?.close(); await new Promise(done=>server.close(done)); }
