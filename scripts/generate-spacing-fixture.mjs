// Generate offline oracle cases from the fixed deployed main implementation.
import {webReference} from './web-reference.mjs';
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import {createRequire} from 'node:module';
import vm from 'node:vm';
const project=fileURLToPath(new URL('..',import.meta.url)),root=webReference(project);
const require=createRequire(import.meta.url),pangu=require(resolve(root,'pangu.js'));
const context=vm.createContext({});
vm.runInContext(await readFile(resolve(root,'js/services/message-commands.js'),'utf8')+';this.MessageCommands=MessageCommands;',context);
const commands=new context.MessageCommands({spacing:s=>pangu.spacingText(s),typeSource:'[A-Za-z][A-Za-z0-9-]*'});
const cases=new Set(['','plain English A+B','中文ABC','ABC中文','今天25時','日本語ミクAI','韓文한글ABC','你好😀再见AI','全形ＡＢＣ中文','中文\nAI\r\n中文','汉字\u00A0A','汉字\uFEFFA']);
for(const token of ['!','!!',';',',','?',':','~','~~','~=','.','..','…','"','״',"'",'“','”','#','+','-','*','=','&','/','<','>','(',')','[',']','{','}','%','·','•','‧']){
 for(const [left,right]of [['中文','ABC'],['ABC','中文'],['中文','汉字'],['A','B'],['A','b'],['1','2']]) cases.add(left+token+right);
}
for(const text of ['你好ABC世界','今天2026年','[stamp0806]','[STAMP_0042]','[custom_中文ABC]','[file:https://example.org/中文|混音v2.wav|2048]','<$SEKAI:Mention:name=雪:sekai:peer>','<$SEKAI:Format:color=112233:中文ABC>','<$SEKAI:Code:lang=go>\n中文ABC\n<&SEKAI>','<$SEKAI:Code:lang=go>\r\n中文ABC\r\n<&SEKAI>\r\n','__SEKAI_0__中文','___SEKAI_0__中文']) {
 for(const wrap of ['%s','前文%s后文','**%s**','*%s*','~~%s~~','||%s||','`%s`','[%s](https://example.org)'])cases.add(wrap.replace('%s',text));
}
for(const text of ['中文/home/user目录','中文src/index.js文件','中文/path/文件','中文C:\\Users\\Public文件','中文A/B测试','中文a/b/c测试','中文Python3.10函数()','中文foo(bar)函数','中文obj.method(x)方法','中文e-mail地址','中文GPT-4模型','中文A-B汉字','中文A-1汉字',"中文John's名字","中文'汉字'中文",'中文"  ABC  "中文','<span title="中文ABC">中文ABC</span>','中文<div data-name="ABC中文">内容</div>','中文(   ABC  )中文','中文(\nABC\n)中文','中文.a(b)','中文#ABC','https://example.org/中文#Tag','`中文ABC`中文','汉字\r"foo中文"','汉字\u2028"foo中文"','汉字\u2029"foo中文"'])cases.add(text);
for (const space of ['\r','\n','\r\n','\u00A0','\u1680','\u2003','\u2028','\u2029','\u202F','\uFEFF']) {
 for(const text of ['汉字"ABC'+space+'中文"','汉字<div'+space+'title="中文ABC">正文</div>','汉字*'+space+'ABC*中文','汉字[ABC'+space+'中文]','汉字<$SEKAI:Code:lang=go>\nA'+space+'中\n<&SEKAI>'+space])cases.add(text);
}
for(const input of ['中文\uE000HTML_TAG_PLACEHOLDER_0\uE001','中文<\uE000HTML_TAG_PLACEHOLDER_0\uE001','中文\uE004BACKTICK_CONTENT_9\uE005','中文\uE030SINGLE_QUOTE_CJK_PLACEHOLDER_0\uE031'])cases.add(input);
// Deterministic mixed boundaries catch ordered replacement interactions.
let seed=336554;const atoms=['汉','字','日','あ','α','β','A','B','a','1','2',' ','\n',':','/','+','-','(',')','"',"'",'~','#','%','.','😀'];
for(let i=0;i<Number(process.env.NIGHTCORD_SPACING_RANDOM||500);i++){let s='';for(let n=0;n<18;n++){seed=(Math.imul(seed,1664525)+1013904223)>>>0;s+=atoms[seed%atoms.length]}cases.add(s)}
const rows=[...cases].map(input=>({input,spacing:pangu.spacingText(input),formatted:commands.format(input)}));
const target=resolve(project,process.env.NIGHTCORD_SPACING_FIXTURE||'internal/desktop/testdata/message-spacing.json');await mkdir(resolve(target,'..'),{recursive:true});await writeFile(target,JSON.stringify({reference:'main@336554a',pangu:pangu.version,cases:rows},null,2)+'\n');console.log(rows.length+' oracle cases: '+target);
