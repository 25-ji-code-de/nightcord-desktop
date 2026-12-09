import {webReference, browserOptions, webReferenceCommit} from './web-reference.mjs';
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {chromium} from 'playwright';
const root = webReference(process.cwd());
const out = resolve(process.env.NIGHTCORD_WEB_OUT || '.qa/upload-placeholders/web');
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
      const input=ui.elements.chatInput;
      const file=new File(['fixture'],'曲目.txt',{type:'text/plain'});
      const token='<$SEKAI:Files:type=text/plain;name=曲目.txt:12345678-1234-4123-8123-123456789abc>';
      const cases=[];
      for(const mode of ['after','before','selection','deleted','failure','room']) {
        input.value='前😀选中后';input.setSelectionRange(3,5);
        input.dispatchEvent(new Event('input',{bubbles:true}));
        let complete,fail;
        ui.fileUploadService.upload=()=>new Promise((resolve,reject)=>{complete=resolve;fail=reject;});
        ui._generateFileMessage=async()=>token;
        const task=ui.handleFileUpload(file,'file');
        const inserted=input.value;
        if(inserted!=='前😀[上传中: 曲目.txt...]后') throw Error('missing upload marker '+inserted);
        if(mode==='after') {input.value+='继续😀';input.setSelectionRange(input.value.length,input.value.length);}
        if(mode==='before') {input.value='新增'+input.value;input.setSelectionRange(2,2);}
        if(mode==='selection') input.setSelectionRange(input.value.length-1,input.value.length);
        if(mode==='deleted') {input.value='替代草稿';input.setSelectionRange(4,4);}
        if(mode==='room') ui.currentRoom='another-room';
        input.dispatchEvent(new Event('input',{bubbles:true}));
        const editing=input.value;
        if(mode==='failure') fail(new Error('fixture failure'));
        else complete({uuid:'12345678-1234-4123-8123-123456789abc'});
        await task;
        const value=input.value,selection=[input.selectionStart,input.selectionEnd];
        let expected=editing.replace('[上传中: 曲目.txt...]',token);
        if(mode==='deleted') expected='替代草稿 '+token;
        if(mode==='failure') expected='前😀后';
        if(mode==='room') expected=editing;
        if(value!==expected) throw Error(mode+': '+value);
        cases.push({mode,inserted,editing,value,selection});
        ui.currentRoom='nightcord-default';
      }
      // Leave the actual main progress widget and composer in the active state.
      input.value='前😀选中后';input.setSelectionRange(3,5);
      ui.fileUploadService.upload=()=>new Promise(resolve=>{window.finishFixture=resolve;});
      window.uploadTask=ui.handleFileUpload(file,'file');
      input.value+='继续😀';input.setSelectionRange(input.value.length,input.value.length);
      input.dispatchEvent(new Event('input',{bubbles:true}));
      return {cases};
    });
    await page.screenshot({path:resolve(out,`upload-placeholder-${width}.png`)});
    await page.evaluate(async()=>{finishFixture({uuid:'12345678-1234-4123-8123-123456789abc'});await uploadTask;});
    await page.screenshot({path:resolve(out,`upload-replaced-${width}.png`)});
    results.push({width,...result});
    await page.close();
  }
  await writeFile(resolve(out,'results.json'),JSON.stringify({reference:webReferenceCommit,results},null,2)+'\n');
} finally { await browser?.close(); await new Promise(done=>server.close(done)); }
