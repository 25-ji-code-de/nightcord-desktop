// Run both real Workers locally. Only the browser's pre-existing login session
// and application registration are fixtures; OAuth/token/userinfo/chat are real.
import { resolve, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { spawn, spawnSync } from 'node:child_process';

const root = fileURLToPath(new URL('../', import.meta.url));
const chat = resolve(process.argv[2] || '/workspace/nightcord-work/backend');
if (!process.argv[3]) throw new Error('Usage: node scripts/account-backend-smoke.mjs CHAT_BACKEND_DIR PASS_CHECKOUT [--dm | --rooms | --room-chat | --room-admin]');
const pass = resolve(process.argv[3]);
const dm = process.argv.includes('--dm');
const roomChat = process.argv.includes('--room-chat');
const roomAdmin = process.argv.includes('--room-admin');
const rooms = process.argv.includes('--rooms') || roomChat || roomAdmin;
if (dm && rooms) throw new Error('Choose one integration suite: --dm or --rooms');
if (!dm && !rooms) throw new Error('Choose --dm, --rooms, --room-chat or --room-admin');
const testName = roomAdmin ? '^TestMainRoomAdminMiniflare$' : roomChat ? '^TestManagedChatMiniflare$' : rooms ? '^TestRoomsMiniflare$' : '^Test(DM|Visibility)Miniflare$';
const requireChat = createRequire(join(chat, 'package.json'));
const requirePass = createRequire(join(pass, 'package.json'));
const { Miniflare, convertV4MiniflareOptions } = requireChat('miniflare');
const { build } = requirePass('esbuild');
const built = spawnSync('npm', ['run', 'pretest'], { cwd: chat, stdio: 'inherit' });
if (built.status !== 0) process.exit(built.status || 1);
const tmp = await mkdtemp(join(tmpdir(), 'nightcord-pass-test-'));
process.chdir(tmp); // Keep Miniflare metadata out of the application checkout.
let auth, backend;
try {
  await build({ entryPoints: [join(pass, 'src/index.ts')], outfile: join(tmp, 'pass.js'), bundle: true, format: 'esm', platform: 'neutral', mainFields: ['module', 'main'], conditions: ['workerd', 'browser'], external: ['node:*', 'cloudflare:*'] });
  auth = new Miniflare(convertV4MiniflareOptions({ workers: [{
    name: 'sekai-pass', modules: true, modulesRoot: tmp, scriptPath: join(tmp, 'pass.js'),
    compatibilityDate: '2026-11-04', compatibilityFlags: ['nodejs_compat'],
    d1Databases: { DB: 'pass-test' }, kvNamespaces: ['KV'],
    serviceBindings: { ASSETS: () => new Response('Not needed for OAuth test', { status: 404 }) },
  }] }));
  const issuer = String(await auth.ready).replace(/\/$/, '');
  const db = await auth.getD1Database('DB');
  const schema = (await readFile(join(pass, 'schema.sql'), 'utf8')).replace(/--[^\n]*/g, '');
  await db.batch(schema.split(';').map(s => s.trim()).filter(Boolean).map(s => db.prepare(s)));
  const now = Date.now();
  await db.batch([
    db.prepare('INSERT INTO users (id,username,email,hashed_password,display_name,created_at,updated_at) VALUES (?,?,?,?,?,?,?)').bind('native-user', 'native-user', 'local@example.invalid', 'unused', 'Native Pass User', now, now),
    db.prepare('INSERT INTO sessions (id,user_id,expires_at) VALUES (?,?,?)').bind('native-test-session', 'native-user', now + 30 * 86400000),
    db.prepare('INSERT INTO applications (id,name,client_id,client_secret,redirect_uris,created_at) VALUES (?,?,?,?,?,?)').bind('native-app', 'Nightcord Desktop local test', 'nightcord_desktop', '', JSON.stringify(['net.de5.nightcord.desktop:/oauth/callback']), now),
  ]);
  if (dm || rooms) {
    for (const who of ['peer', 'other']) await db.batch([
      db.prepare('INSERT INTO users (id,username,email,hashed_password,display_name,created_at,updated_at) VALUES (?,?,?,?,?,?,?)').bind('native-'+who, 'native-'+who, who+'@example.invalid', 'unused', 'Native '+who, now, now),
      db.prepare('INSERT INTO sessions (id,user_id,expires_at) VALUES (?,?,?)').bind('native-'+who+'-session', 'native-'+who, now + 30 * 86400000),
    ]);
  }
  backend = new Miniflare(convertV4MiniflareOptions({ workers: [{
    name: 'nightcord-chat', modules: true, modulesRoot: join(chat, 'dist'), scriptPath: join(chat, 'dist/chat.js'),
    compatibilityDate: '2026-11-04', compatibilityFlags: ['nodejs_compat'],
    bindings: { ROOMS_MODE: rooms ? 'on' : 'off', DM_MODE: dm ? 'on' : 'off', GUEST_SIGNING_KEY: 'ab'.repeat(32), CHAT_ALLOWED_ORIGINS: 'https://nightcord.de5.net' },
    d1Databases: { ROOM_DIRECTORY: 'rooms' },
    durableObjects: Object.fromEntries(Object.entries({ MANAGED_ROOMS: 'ManagedRoom', ROOMS: 'ChatRoom', DM_ROOMS: 'DirectRoom', DM_INBOXES: 'UserInbox', LIMITERS: 'RateLimiter', VOICE_ROOMS: 'VoiceRoom', VOICE_QUOTAS: 'VoiceQuota' }).map(([k, className]) => [k, { className, useSQLite: true }])),
    serviceBindings: { SEKAI_PASS: request => {
      if (new URL(request.url).pathname !== '/oauth/userinfo') throw new Error('Unexpected Pass request');
      return fetch(issuer + '/oauth/userinfo', { headers: request.headers });
    } },
  }] }));
  const base = String(await backend.ready).replace(/\/$/, '');
  if (rooms) {
    const directory = await backend.getD1Database('ROOM_DIRECTORY');
    await directory.exec((await readFile(join(chat, 'migrations/0001_rooms.sql'), 'utf8')).replace(/\n/g, ' '));
  }
  process.exitCode = await new Promise((done, reject) => {
    const child = spawn('go', ['test', './internal/desktop', '-run', testName, '-count=1', '-v', '-timeout=120s'], {
      cwd: root, stdio: 'inherit',
      env: { ...process.env, NIGHTCORD_MANAGED_CHAT_TEST: roomChat ? '1' : '', NIGHTCORD_BACKEND_TEST_URL: base, NIGHTCORD_PASS_TEST_URL: issuer },
    });
    child.once('error', reject); child.once('exit', code => done(code === 0 ? 0 : 1));
  });
} finally {
  await backend?.dispose(); await auth?.dispose(); await rm(tmp, { recursive: true, force: true });
}
