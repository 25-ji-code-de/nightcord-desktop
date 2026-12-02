import {webReference,webReferenceCommit} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import vm from 'node:vm';
const root=webReference(process.cwd()),context=vm.createContext({});
vm.runInContext(await readFile(root+'/js/renderer/resources.js','utf8')+'\nglobalThis.resources=new SekaiResources();',context);
const id='79cf470e-6329-4332-b58f-56977f4979d3';
const inputs=[id,...[' ','\t','\n','\r','\v','\f','\u00a0','\u1680','\u2000','\u200a','\u2028','\u2029','\u202f','\u205f','\u3000','\ufeff','%20'].map(s=>id.slice(0,24)+s+id.slice(24)),id.toUpperCase(),'/'+id,'  '+id+'  ','old/my photo.png','old/my%20photo.png','my photo.png',id.slice(0,25)+' '+id.slice(26),id+' extra','https://external.example/'+id+'?signature=keep%20this','https://r2.nightcord.de5.net/old/a.png?token=keep',id.slice(0,24)+'\u0085'+id.slice(24)];
const cases=[];
for(const source of inputs)for(const kind of ['image','images','stamp','sticker','stickers','files','file','IMAGE']){context.source=source;context.kind=kind;cases.push({source,kind,expected:vm.runInContext('resources.resolveResource(source,kind)',context)});}
await writeFile('internal/desktop/testdata/resource-urls.json',JSON.stringify({reference:webReferenceCommit,cases},null,2)+'\n');console.log(cases.length+' main resource cases');
