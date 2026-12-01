import {webReference} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import vm from 'node:vm';
const root=webReference(process.cwd()),c=vm.createContext({atob,TextDecoder,Uint8Array});
vm.runInContext('this.window=this',c);
for(const file of ['js/renderer/resources.js','js/renderer/parser.js','js/services/message-policy.js','js/ui/message-folds.js'])vm.runInContext(await readFile(root+'/'+file,'utf8'),c);
const messages=(count, step, text)=>Array.from({length:count},(_,i)=>({timestamp:1000000+i*step,text:typeof text==='function'?text(i):text,user:'作者'+i%4,profile:{id:'u'+i%4}}));
const cases=[
 {name:'short-unique',messages:messages(120,1000,i=>'作品'+i)},
 {name:'active-stays-active',messages:messages(100,1000,'今晚一起完成作品')},
 {name:'sparse-never-active',messages:messages(20,10000,'慢慢完成作品')},
 {name:'window-boundary',messages:messages(8,1,'边界消息').map((m,i)=>({...m,timestamp:i===7?1060000:1000000+i}))},
 {name:'long-similar',messages:messages(30,2000,i=>'一段用于验证相似消息分组三元字符匹配行为的长正文'.repeat(3)+(i%2?'完成':'开始'))},
 {name:'out-of-order',messages:[...messages(7,1000,'逆序消息'),...messages(8,1000,'逆序消息').reverse()]},
 {name:'forward-and-system',messages:messages(12,1000,'不误折叠').map((m,i)=>({...m,...(i<3?{sender:{id:'relay'}}:i<6?{user:'系统'}:{})}))},
 {name:'utf16-short',messages:messages(20,1000,i=>'𠮷'.repeat(19)+(i%2?'甲':'乙'))},
];
for(const row of cases){c.input=row.messages;row.expected=vm.runInContext(`(()=>{const v=new MessageFoldView({currentRoom:'fixture',messages:input});v.prepare();return input.map(m=>{const r=v.records.get(v.key(m));return r?{key:v.key(m),group:r.group.key,active:r.group.active}:null})})()`,c);}
await writeFile('internal/desktop/testdata/fold-groups.json',JSON.stringify(cases,null,2)+'\n');
console.log(cases.length+' actual main fold grouping cases');
