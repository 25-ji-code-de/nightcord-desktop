// Metadata only. Emoji images are fetched from the reference CDN at runtime.
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import vm from 'node:vm';
import {resolve} from 'node:path';
import {pathToFileURL} from 'node:url';
const project = new URL('../', import.meta.url);
const source = process.env.NIGHTCORD_WEB_SOURCE
  ? pathToFileURL(resolve(process.env.NIGHTCORD_WEB_SOURCE) + '/')
  : new URL('../nightcord/', project);
const context = vm.createContext({window: {}});
for (const name of ['emoji-data.js', 'emoji-unicode-data.js']) {
  vm.runInContext(await readFile(new URL(name, source), 'utf8'), context, {filename: name});
}
const {NightcordEmojiData: data, NightcordEmojiUnicode: unicode} = context.window;
const entries = Object.entries(data.categories).flatMap(([category, names]) => names.map(name => ({name, category, unicode: unicode[name] || ''})));
await mkdir(new URL('internal/desktop/assets/catalog/', project), {recursive: true});
await writeFile(new URL('internal/desktop/assets/catalog/emoji.json', project), JSON.stringify(entries));
console.log(`${entries.length} emoji metadata entries; image base: ${data.baseUrl}`);
