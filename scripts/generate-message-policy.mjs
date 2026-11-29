import {webReference} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import vm from 'node:vm';
const root=webReference(process.cwd());const c=vm.createContext({atob,TextDecoder,Uint8Array});
vm.runInContext('this.window=this',c);
for(const file of ['js/renderer/resources.js','js/renderer/parser.js','js/services/message-policy.js'])vm.runInContext(await readFile(root+'/'+file,'utf8'),c);
const cases=['','今天很开心😊','💃🏻👨‍👩‍👧‍👦🇨🇳1️⃣','文'.repeat(72)+'😊'.repeat(8),'文'.repeat(71)+'😊'.repeat(8),'文字'.repeat(90),'一\n二\n三\n四\n五\n六\n七','⣿'.repeat(24),'[emu_Wonderhoi]','<$SEKAI:Files:name=😊:file-id>','<$SEKAI:Format:bold=1:6767>','[re:123|preview] 6767','⑥⑦！','６７','hello','HELLO!','😊','😢','？！'];
const rows=cases.map(input=>{c.input=input;return {input,...vm.runInContext('MessagePolicy.analyze(input)',c),fingerprint:vm.runInContext('MessagePolicy.fingerprint(input)',c)}});
await writeFile('internal/desktop/testdata/message-policy.json',JSON.stringify(rows,null,2)+'\n');
const ranges=[];for(let cp=0;cp<=0x10ffff;cp++){if(!/\p{Extended_Pictographic}|\p{Regional_Indicator}/u.test(String.fromCodePoint(cp)))continue;const last=ranges.at(-1);if(last&&last[1]===cp-1)last[1]=cp;else ranges.push([cp,cp]);}
await writeFile('internal/desktop/message_policy_emoji.go','// Code generated from JavaScript Unicode emoji properties by generate-message-policy.mjs; DO NOT EDIT.\npackage desktop\nvar policyEmojiRanges = [][2]rune{\n'+ranges.map(r=>`{${r[0]},${r[1]}},`).join('\n')+'\n}\n');
console.log(rows.length+' main policy cases');
