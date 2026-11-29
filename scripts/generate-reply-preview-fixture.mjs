// Offline oracle for the deployed main ReplyView; never initializes networking.
import {webReference} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import vm from 'node:vm';
const project=fileURLToPath(new URL('..',import.meta.url)),root=webReference(project);
const context=vm.createContext({atob,TextDecoder,Uint8Array,console:{warn(){}}});
vm.runInContext(await readFile(resolve(root,'js/renderer/resources.js'),'utf8')+';this.Resources=SekaiResources;',context);
vm.runInContext('class SekaiRenderer {static V2_TYPE_SOURCE="[A-Za-z][A-Za-z0-9-]*"};'+await readFile(resolve(root,'js/ui/replies.js'),'utf8')+';this.ReplyView=ReplyView;',context);
const resources=new context.Resources({});
const ui={messageMeta:new Map(),sekaiRenderer:resources},replies=new context.ReplyView(ui);
const cases=new Set(['','**太好了** *斜体* ~~删掉~~ ||剧透|| `代码`','> 引用\n下一行','字'.repeat(51),'😀'.repeat(26),'x'.repeat(49)+'😀',' ﻿\n <&SEKAI> ','[re:1|old] [img:file|封面] [link:https://example.org|链接]','[unknown:数据] <$SEKAI:Unknown::内容>','<$SEKAI:123:x> [坏:文字]']);
for(const token of ['<$SEKAI:Format:color=112233:格式>','<$SEKAI:Format:enc=base64:5Lit5paH>','<$SEKAI:Format:enc=base64:5L it 5paH>','<$SEKAI:Format:enc=base64:////>','<$SEKAI:Format:enc=base64:?>','<$SEKAI:Mention:type=user;display=%E9%9B%AA+%E5%90%8D:sekai:peer>','<$SEKAI:Mention:type=user;name=雪:sekai:peer>','<$SEKAI:Mention:type=all:all>','<$SEKAI:Mention:display=%FF:peer>','<$SEKAI:Image:alt=封面:123>','<$SEKAI:Code:lang=go>\n代码\n<&SEKAI>','<$SEKAI:Code:lang=go>\r\n代码\r\n<&SEKAI>\n','<$SEKAI:Unknown::\n多行>','<$SEKAI:Format:color=123:多:冒号>','[color:red|内容]','[truecolor:112233|值]','[file:folder/x|a.zip]','[stamp0010]','[knd_你好]','[code:go|a*b*c]','`<$SEKAI:Reply::1>`','<$SEKAI:Format:enc=base64:Kio8JFNFS0FJOlJlcGx5OjoxPioq>']){
 for(const wrap of ['%s','前文 %s 后文','**%s**','`%s`','> %s','%s\n后一行'])cases.add(wrap.replace('%s',token));
}
const rows=[...cases].map(input=>{ui.messageMeta.set(1,{user:'雪',text:input});return {input,plain:replies.extractPlainTextForReply(input),preview:replies.lookupReplyMeta(1).preview}});
await writeFile(resolve(project,'internal/desktop/testdata/reply-preview.json'),JSON.stringify({reference:'main@b8d90c7',cases:rows},null,2)+'\n');console.log(rows.length+' reply preview cases');
