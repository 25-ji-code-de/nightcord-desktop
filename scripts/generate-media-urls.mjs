import {webReference,webReferenceCommit} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import vm from 'node:vm';
const root=webReference(process.cwd()),context=vm.createContext({URL});
vm.runInContext(await readFile(root+'/js/services/media-urls.js','utf8'),context);
const id='11111111-1111-4111-8111-111111111111',base='https://r2.nightcord.de5.net';
const inputs=[...['images','stickers','files'].flatMap(dir=>['','?preview=1&w=480&format=png','?download=1','?download=0&token=a%20b&format=png#frag','?w=480&w=960&preview=0&preview=2','/?x=~*'].map(t=>`${base}/${dir}/${id}${t}`)),`/images/${id}`,`//r2.nightcord.de5.net/images/${id}`,`${base}:443/images/${id}`,`${base.toUpperCase()}/IMAGES/${id}`,`${base}/images/${id}.png`,`${base}/images/%31${id.slice(1)}`,`https://outside.example/images/${id}?token=keep`,`${base}.evil.test/images/${id}`,'data:image/png;base64,aGVsbG8=','blob:https://app.test/id','https://[bad','https://r2.nightcord.de5.net/old/a.png','/images/00000000-0000-0000-0000-000000000000'];
const cases=[];
for(const source of inputs)for(const width of [480,960,1600,777])for(const original of [false,true]){context.source=source;context.options={width,original};cases.push({source,width,original,expected:vm.runInContext('sekaiMediaUrl(source,options)',context)});}
for(const base of ['https://outside.example','http://127.0.0.1:8123','https://media.example/base/']){const source=base.replace(/\/$/,'')+'/images/'+id;for(const original of [false,true]){context.source=source;context.options={resourceBaseUrl:base,original};cases.push({source,base,original,expected:vm.runInContext('sekaiMediaUrl(source,options)',context)});}}
await writeFile('internal/desktop/testdata/media-urls.json',JSON.stringify({reference:webReferenceCommit,cases},null,2)+'\n');console.log(cases.length+' main media URL cases');
