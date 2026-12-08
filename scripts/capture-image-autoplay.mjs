// Exercise actual main rendering with an animated preview, with no production I/O.
import {webReference, browserOptions} from './web-reference.mjs';
import {createServer} from 'node:http';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {resolve, extname, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';

const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const out = resolve(project, process.env.NIGHTCORD_WEB_OUT || '.qa/image-autoplay/web');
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
    const page = await browser.newPage({viewport:{width, height:540}, serviceWorkers:'block', reducedMotion:'no-preference'});
    const requests = [], errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.route('**/*', route => {
      const url = new URL(route.request().url());
      if (url.origin === new URL(media).origin || url.host === 'sticker.nightcord.de5.net' && url.pathname.endsWith('.png')) {
        requests.push(url.href);
        return route.fulfill({contentType:'image/gif', body:gif});
      }
      if (['/boot.js', '/pwa.js', '/version-checker.js'].includes(url.pathname)) return route.fulfill({contentType:'text/javascript', body:''});
      return url.origin === origin ? route.continue() : route.fulfill({contentType:'application/json', body:'{}'});
    });
    await page.goto(origin);
    await page.evaluate(media => {
      window.ui = new UIManager(new EventBus());
      ui.setupChatRoom(() => {}, () => {});
      ui.setCurrentRoom('nightcord-default');
      const user = {id:'yuki', displayName:'雪', authenticated:false};
      ui.eventBus.emit('session:updated', {user});
      ui.addUserToRoster(user.displayName, user);
      ui.eventBus.emit('room:synced');
      for (const message of [`<$SEKAI:Image:alt=动态图预览:${media}>`, `<$SEKAI:Stamp:custom=true:${media}>`]) {
        ui.eventBus.emit('message:received', {name:user.displayName, user, message, timestamp:Date.now()});
      }
      document.querySelector('#messages').scrollTop = 0;
    }, media);
    await page.waitForFunction(() => [...document.querySelectorAll('.sekai-image-content, .sekai-sticker')].filter(n => n.complete && n.naturalWidth === 24).length === 2);
    const frames = [];
    // Crop the actual image; changing screenshot bytes demonstrate playback
    // without clicking or substituting an animation implementation.
    const picture = page.locator('.sekai-image-content');
    for (let i = 0; i < 6; i++) {
      frames.push(await picture.screenshot());
      await page.waitForTimeout(55);
    }
    if (!frames.some(frame => !frame.equals(frames[0]))) throw new Error('Main preview did not animate');
    if (requests.some(url => new URL(url).searchParams.get('download') === '1')) throw new Error('Autoplay fetched original');
    if (errors.length) throw new Error(errors.join('\n'));
    await page.screenshot({path:resolve(out, `autoplay-${width}.png`)});
    results.push({width, requests, animated:true, nodes:await page.locator('.sekai-image-content, .sekai-sticker').evaluateAll(nodes => nodes.map(n => ({src:n.src, width:n.clientWidth, height:n.clientHeight, loading:n.loading})))});

    // Exercise the actual stock-stamp renderer and DM component with synthetic
    // CDN bytes. The bundled official artwork currently contains static images.
    await page.evaluate(() => {
      ui.eventBus.emit('message:received', {name:'雪', user:{id:'yuki', displayName:'雪'}, message:'<$SEKAI:Stamp::fixture>', timestamp:Date.now()});
    });
    const stamp = page.locator('img[src="https://sticker.nightcord.de5.net/stickers/fixture.png"]');
    await stamp.scrollIntoViewIfNeeded();
    for (const [kind, picture] of [['stock', stamp], ['dm', null]]) {
      if (kind === 'dm') {
        await page.evaluate(() => {
          const id = 'a'.repeat(64), self = {id:'sekai:self', displayName:'K', authenticated:true};
          const conversations = new Map([[id, {id, ownerId:self.id, peer:{id:'sekai:peer', displayName:'雪'}, state:'accepted', lastSeq:1, unread:0}]]);
          const messages = new Map([[id, [{seq:1, senderId:'sekai:peer', timestamp:1795910400000, kind:'sticker', text:'fixture/animated'}]]]);
          const manager = {mode:'on', user:self, generation:0, ready:true, status:'', conversations, messages, pending:new Map(), drafts:new Map(), moreBefore:new Map(), syncedSeq:new Map([[id,1]]), replies:new Map(), async read(){}, async history(){}, async flushReads(){}, async resume(){}};
          window.dmView = new DirectMessageView(ui, manager);
          dmView.open(); dmView.select(id);
        });
      }
      const target = picture || page.locator('.dm-sticker');
      await target.evaluate(n => n.complete && n.naturalWidth ? undefined : new Promise((resolve, reject) => {
        n.addEventListener('load', resolve, {once:true}); n.addEventListener('error', reject, {once:true});
      }));
      const frames = [];
      for (let i = 0; i < 6; i++) {
        frames.push(await target.screenshot());
        await page.waitForTimeout(55);
      }
      if (!frames.some(frame => !frame.equals(frames[0]))) throw new Error(`${kind} sticker did not animate`);
      await page.screenshot({path:resolve(out, `${kind}-autoplay-${width}.png`)});
      results.push({width, kind, animated:true, node:await target.evaluate(n => ({src:n.src, width:n.clientWidth, height:n.clientHeight}))});
    }
    // Text keeps the real main renderer's inline layout and selection.
    for (const kind of ['public-inline', 'custom-inline', 'dm-inline']) {
      await page.evaluate(({kind, media}) => {
        if (kind === 'dm-inline') {
          const id = 'a'.repeat(64);
          dmView.manager.messages.set(id, [{seq:2, senderId:'sekai:peer', timestamp:1795910400000, kind:'text', text:'前文 [fixture_animated] 后文'}]);
          dmView.open(id);
        } else {
          dmView.close();
          const message = kind === 'custom-inline' ? `前文 <$SEKAI:Stamp:custom=true:${media}> 后文` : '前文 [fixture_animated] 后文';
          ui.eventBus.emit('message:received', {name:'雪', user:{id:'yuki', displayName:'雪'}, message, timestamp:Date.now()});
        }
      }, {kind, media});
      const target = kind === 'dm-inline' ? page.locator('.dm-message-content .sticker-inline')
        : kind === 'custom-inline' ? page.locator('.sekai-sticker-inline').last() : page.locator('#messages .sticker-inline').last();
      await target.scrollIntoViewIfNeeded();
      await target.evaluate(n => n.complete && n.naturalWidth ? undefined : new Promise((resolve, reject) => {
        n.addEventListener('load', resolve, {once:true}); n.addEventListener('error', reject, {once:true});
      }));
      const frames = [];
      for (let i = 0; i < 6; i++) {
        frames.push(await target.screenshot());
        await page.waitForTimeout(55);
      }
      if (!frames.some(frame => !frame.equals(frames[0]))) throw new Error(`${kind} sticker did not animate`);
      await page.screenshot({path:resolve(out, `${kind}-${width}.png`)});
      results.push({width, kind, animated:true, node:await target.evaluate(n => ({src:n.src, width:n.clientWidth, height:n.clientHeight}))});
    }
    if (errors.length) throw new Error(errors.join('\n'));
    await page.close();
  }
  await writeFile(resolve(out, 'results.json'), JSON.stringify(results, null, 2) + '\n');
} finally {
  await browser?.close();
  await new Promise(done => server.close(done));
}
console.log(out);
