import {webReference,webReferenceCommit} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import vm from 'node:vm';
const root=webReference(process.cwd());
const source=await readFile(root+'/js/sidebar/help-content.js','utf8');
const doc=vm.runInNewContext(source+';NightcordHelpContent');
await writeFile('internal/desktop/assets/catalog/help.json',JSON.stringify({reference:webReferenceCommit,...doc},null,2)+'\n');
console.log(doc.sections.length+' help chapters, '+doc.sections.reduce((n,s)=>n+Math.max(s.entries.length,1),0)+' articles');
