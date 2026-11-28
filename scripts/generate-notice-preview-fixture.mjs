// Execute only pure preview helpers from the fixed main reference.
import {webReference} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import vm from 'node:vm';
const project=fileURLToPath(new URL('..',import.meta.url)),root=webReference(project);
const c=vm.createContext({atob,TextDecoder,Uint8Array,console:{warn(){}}});
vm.runInContext('this.window=this;',c);
for(const file of ['js/renderer/resources.js','js/renderer/parser.js','mention-service.js','js/ui/replies.js','js/ui/notifications.js','js/ui/alert-banner.js'])vm.runInContext(await readFile(resolve(root,file),'utf8'),c);
vm.runInContext('class SekaiRenderer {static V2_TYPE_SOURCE="[A-Za-z][A-Za-z0-9-]*"};this.parser=new SekaiParser();this.resources=new SekaiResources();this.mentions=new NightcordMentions(parser);this.ui={mentions,sekaiRenderer:resources};this.replies=new ReplyView(ui);ui.extractPlainTextForReply=x=>replies.extractPlainTextForReply(x);this.banner=new AlertBanner({ui});this.notices=new ChatNotifications(ui);',c);
const cases=new Set(['','Hello **世界**','||保密|| 公开','||未闭合秘密','||多行\n秘密||','<b>内容</b> https://example.invalid/private','x'.repeat(81),'😀'.repeat(76),'x'.repeat(149)+'😀','[re:12] 回答','[file:secret|文件.zip]','[music:url|歌曲|作者]','`<$SEKAI:Image::hidden>`']);
for(const type of ['Format','Image','Img','Audio','Music','Files','File','Code','Stamp','Reply','Unknown','Mention'])for(const spoiler of ['', 'spoiler=true','spoiler=false','spoiler=yes','spoiler=no','spoiler=other'])cases.add(`前文 <$SEKAI:${type}:${spoiler}:秘密> 后文`);
for(const input of ['<$SEKAI:Format:enc=base64:5Lit5paH>','<$SEKAI:Mention:type=all:all>','<$SEKAI:Mention:type=user;display=雪:sekai:peer>','<$SEKAI:Code:lang=go>\n代码\n<&SEKAI>','前文\n<$SEKAI:Image:spoiler=true:https://example.invalid/hidden>','[knd_你好] [stamp0010]'])cases.add(input);
const rows=[...cases].map(input=>({input,banner:c.banner.preview({text:input}),specific:c.notices._preview(input)}));
await writeFile(resolve(project,'internal/desktop/testdata/notice-preview.json'),JSON.stringify({reference:'main@336554a',cases:rows},null,2)+'\n');console.log(rows.length+' notice preview cases');
