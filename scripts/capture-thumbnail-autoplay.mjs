// Exercise actual main rendering with an animated preview, with no production I/O.
import {webReference, browserOptions} from './web-reference.mjs';
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';

const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/thumbnail-autoplay/web');
await mkdir(out, {recursive: true});
const gif = Buffer.from('R0lGODlhGAAQAIEAAP8AAAAAAAAAAAAAACH/C05FVFNDQVBFMi4wAwEAAAAh+QQACgAAACwAAAAAGAAQAAAIIgABCBxIsKDBgwgTKlzIsKHDhxAjSpxIsaLFixgzatxoMCAAIfkEAQoAAQAsAAAAABgAEACBAP8AAAAAAAAAAAAACCIAAQgcSLCgwYMIEypcyLChw4cQI0qcSLGixYsYM2rcaDAgACH5BAEKAAEALAAAAAAYABAAgQAA/wAAAAAAAAAAAAgiAAEIHEiwoMGDCBMqXMiwocOHECNKnEixosWLGDNq3GgwIAA7', 'base64');
const media = 'https://r2.nightcord.de5.net/images/550e8400-e29b-41d4-a716-446655440000';
const server = createServer(async (req, res) => {
  try {
    const path = resolve(root, '.' + decodeURIComponent(new URL(req.url, 'http://local').pathname).replace(/\/$/, '/index.html'));
    if (!path.startsWith(root + sep)) return res.writeHead(403).end();
    res.setHeader('Content-Type', {'.html':'text/html', '.js':'text/javascript', '.css':'text/css', '.svg':'image/svg+xml'}[extname(path)] || 'application/octet-stream');
    res.end(await readFile(path));
  } catch { res.writeHead(404).end(); }
});
await new Promise(done => server.listen(0, '127.0.0.1', done));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
const results = [];
try {
  browser = await chromium.launch(browserOptions());
  for (const width of [360, 760, 1200]) {
    const page = await browser.newPage({viewport:{width,height:640},serviceWorkers:'block',reducedMotion:'no-preference'});
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.route('**/*', route => {
      const url = new URL(route.request().url());
      if (url.href === media) return route.fulfill({contentType:'image/gif',body:gif});
      if (['/boot.js','/pwa.js','/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript',body:''});
      return url.origin === origin ? route.continue() : route.fulfill({contentType:'application/json',body:'{}'});
    });
    await page.goto(origin);
    await page.evaluate(media => {
      window.ui = new UIManager(new EventBus());
      ui.setupChatRoom(() => {}, () => {}); ui.setCurrentRoom('nightcord-default');
      ui.eventBus.emit('session:updated', {user:{id:'fixture',displayName:'K',authenticated:false}});
      ui.eventBus.emit('room:synced');
      ui.stickerService = {getStickers:()=>[{code:'fixture_animated',label:'动态预览',category:'fixture',searchKey:'animated',url:media}]};
      ui.emojiService = {getEmojis:()=>[{shortcode:'animated',category:'smileys_&_emotion',url:media}]};
      const id='a'.repeat(64), self={id:'sekai:self',displayName:'K',authenticated:true};
      const manager={mode:'on',user:self,generation:0,ready:true,status:'',conversations:new Map([[id,{id,ownerId:self.id,peer:{id:'sekai:peer',displayName:'雪'},state:'accepted',lastSeq:0,unread:0}]]),messages:new Map([[id,[]]]),pending:new Map(),drafts:new Map(),moreBefore:new Map(),syncedSeq:new Map([[id,0]]),replies:new Map(),async read(){},async history(){},async flushReads(){},async resume(){}};
      window.dmView = new DirectMessageView(ui,manager);
    }, media);
    for (const destination of ['public','dm']) for (const kind of ['sticker','emoji']) for (const mode of ['grid','search']) {
      await page.evaluate(({destination,kind,mode}) => {
        dmView.close(); ui.autocomplete.hideList();
        if (destination === 'dm') { dmView.open(); dmView.select('a'.repeat(64)); }
        const picker = destination === 'dm' ? dmView.autocomplete : ui.autocomplete;
        window.activePicker = picker;
        picker.input.value = mode === 'grid' ? '保留草稿' : (kind === 'sticker' ? '[animated' : ':animated');
        picker.input.focus(); picker.input.setSelectionRange(picker.input.value.length,picker.input.value.length);
        if (mode === 'grid') picker.openPicker(kind);
        else { picker.autocompleteType=kind; picker.autocompleteStart=0; picker.showList('animated'); }
      },{destination,kind,mode});
      const panel = destination === 'dm' ? '.dm-picker' : '#mention-list';
      const picture = page.locator(panel+' img').first();
      await picture.evaluate(n => n.complete && n.naturalWidth ? undefined : new Promise((resolve,reject)=>{n.addEventListener('load',resolve,{once:true});n.addEventListener('error',reject,{once:true});}));
      const frames=[];
      for (let i=0;i<8;i++) { frames.push(await picture.screenshot()); await page.waitForTimeout(45); }
      if (!frames.some(frame=>!frame.equals(frames[0]))) throw Error('Thumbnail did not animate '+[width,destination,kind,mode]);
      const geometry = await picture.evaluate(n=>({width:n.clientWidth,height:n.clientHeight,src:n.src}));
      await page.screenshot({path:resolve(out,`${destination}-${kind}-${mode}-${width}.png`)});
      await page.locator(panel+(mode==='grid'?' .picker-grid-item':' .mention-item')).first().click();
      const state=await page.evaluate(()=>({draft:activePicker.input.value,focused:document.activeElement===activePicker.input,open:activePicker.isOpen()}));
      const token=kind==='sticker'?'[fixture_animated]':':animated:';
      if(state.draft!==(mode==='grid'?'保留草稿':'')+token || !state.focused || state.open) throw Error('Selection changed '+JSON.stringify(state));
      results.push({width,destination,kind,mode,animated:true,geometry,state});
    }
    if(errors.length) throw Error(errors.join('\n'));
    await page.close();
  }
  await writeFile(resolve(out,'results.json'),JSON.stringify(results,null,2)+'\n');
} finally { await browser?.close(); await new Promise(done=>server.close(done)); }
console.log(out);
