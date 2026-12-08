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
 {name:'rolling-sparse-window',messages:messages(100,10000,'一直缓慢发来的同一条消息')},
 {name:'dense-one-sender',messages:messages(150,1,'单个作者不能触发多人折叠').map(m=>({...m,profile:{id:'only'}}))},
 {name:'sender-expires-before-threshold',messages:messages(12,8000,'发送者也必须在窗口以内').map((m,i)=>({...m,profile:{id:i<3?'old'+i:'current'}}))},
 {name:'newest-created-not-updated',messages:[
   ...messages(1,1,'选择创建顺序').map(m=>({...m,timestamp:1060000})),
   ...messages(1,1,'选择创建顺序').map(m=>({...m,timestamp:1000000})),
   ...messages(1,1,'选择创建顺序').map(m=>({...m,timestamp:1060001})),
   ...messages(1,1,'选择创建顺序').map(m=>({...m,timestamp:1059999})),
   ...messages(8,1,'选择创建顺序').map((m,i)=>({...m,timestamp:1060002+i})),
 ]},
 {name:'long-expired-candidates',messages:messages(30,60000,i=>'abcdefghij'.repeat(5)+(i%2?'甲':'乙'))},
];
// Deterministic mixed/reordered histories exercise candidate precedence and
// exact/fuzzy overlap using the real main implementation as the oracle.
let seed=38;
const random=n=>{seed=(Math.imul(seed,1664525)+1013904223)>>>0;return seed%n;};
for(let trial=0;trial<16;trial++) {
 const texts=['短消息','另一条消息','abcdefghij'.repeat(5)+'甲','abcdefghij'.repeat(5)+'乙','abcdefghijklmnop'.repeat(3),'𠮷'.repeat(19)+'甲',''];
 const rows=messages(64,2000,()=>texts[random(texts.length)]);
 for(let i=0;i<rows.length;i++) {
   if(random(3)===0){const j=random(rows.length);[rows[i],rows[j]]=[rows[j],rows[i]];}
 }
 if(trial%2===0)rows.push({...rows[0]});
 cases.push({name:'mixed-reordered-'+trial,messages:rows});
}
for(const row of cases){c.input=row.messages;row.expected=vm.runInContext(`(()=>{const v=new MessageFoldView({currentRoom:'fixture',messages:input});v.prepare();return input.map(m=>{const r=v.records.get(v.key(m));return r?{key:v.key(m),group:r.group.key,active:r.group.active,members:r.group.members.length,actors:new Set(r.group.members.map(m=>m.actor)).size}:null})})()`,c);}
await writeFile('internal/desktop/testdata/fold-groups.json','[\n'+cases.map(row=>`  {"name":${JSON.stringify(row.name)},"messages":[\n${row.messages.map(m=>'    '+JSON.stringify(m)).join(',\n')}\n  ],"expected":[\n${row.expected.map(m=>'    '+JSON.stringify(m)).join(',\n')}\n  ]}`).join(',\n')+'\n]\n');
console.log(cases.length+' actual main fold grouping cases');
