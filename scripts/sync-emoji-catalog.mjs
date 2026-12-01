// Update pinned metadata; run bundle-official-media.py --refresh afterwards.
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import vm from 'node:vm';
import {pathToFileURL, fileURLToPath} from 'node:url';
import {webReference} from './web-reference.mjs';
const project = new URL('../', import.meta.url);
const source = pathToFileURL(webReference(fileURLToPath(project)) + '/');
const context = vm.createContext({window: {}});
for (const name of ['emoji-data.js', 'emoji-unicode-data.js']) {
  vm.runInContext(await readFile(new URL(name, source), 'utf8'), context, {filename: name});
}
const {NightcordEmojiData: data, NightcordEmojiUnicode: unicode} = context.window;
const entries = Object.entries(data.categories).flatMap(([category, names]) => names.map(name => ({name, category, unicode: unicode[name] || ''})));
await mkdir(new URL('internal/desktop/assets/catalog/', project), {recursive: true});
await writeFile(new URL('internal/desktop/assets/catalog/emoji.json', project), JSON.stringify(entries));
console.log(`${entries.length} emoji metadata entries; image base: ${data.baseUrl}`);
