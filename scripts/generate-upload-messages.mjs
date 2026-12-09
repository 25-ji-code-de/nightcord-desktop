// Execute the pinned main builder and its real resource encoder, offline.
import {webReference, webReferenceCommit} from './web-reference.mjs';
import {readFile, writeFile} from 'node:fs/promises';
import vm from 'node:vm';
const root = webReference(process.cwd());
const context = vm.createContext({TextEncoder, URL:{createObjectURL:()=> 'blob:fixture', revokeObjectURL(){}}});
vm.runInContext(await readFile(root+'/js/renderer/resources.js','utf8')+'\n'+await readFile(root+'/js/services/attachment-message.js','utf8')+`
globalThis.builder = new AttachmentMessageBuilder({percentEncode: value => new SekaiResources().percentEncode(value)});
globalThis.Audio = class {
  addEventListener(name, fn) { this[name] = fn; }
  set src(value) { this.duration = globalThis.testDuration; this.loadedmetadata(); }
};`, context);
const id='12345678-1234-4123-8123-123456789abc';
const inputs=[];
for(const kind of ['file','image','music']) {
  for(const name of ['曲目.wav','名称😀;:=<>% ?.wav','abc'.repeat(100)+'.zip','長い名前'.repeat(80)+'.png','😀'.repeat(80)+'.mp3',"-._~/@!$&'()*,.txt",'.wav','file.','  .wav']) {
    inputs.push({kind,name,type:kind==='image'?'image/png':kind==='music'?'audio/wav':'application/zip',w:3,h:2,duration:12.34,result:{uuid:id,size:1.25}});
  }
}
inputs.push(
  {kind:'image',name:'local.png',type:'image/png',w:3,h:2,result:{uuid:id,w:500,h:400,name:'服务端图片.png'}},
  {kind:'image',name:'unknown.png',type:'image/png',w:0,h:0,result:{uuid:id}},
  {kind:'file',name:'fallback.txt',type:'',result:{uuid:id}},
  {kind:'file',name:'local.txt',type:'text/plain',result:{uuid:id,name:'保存后的名称.txt',type:'application/octet-stream',size:2048}},
  {kind:'file',name:'短名称.txt',type:'x'.repeat(240),result:{uuid:id,size:123456}},
  ...[0.05,0.15,1.15,1.25,1.75,2.55,10.1].map(size=>({kind:'file',name:'size.txt',type:'text/plain',result:{uuid:id,size}})),
  ...[0,0.04,0.05,10,12.35,600].map(duration=>({kind:'music',name:'本地标题.mp3',type:'audio/mpeg',duration,result:{uuid:id,name:'different.mp3'}}))
);
const cases=[];
for(const input of inputs) {
  context.testDuration = input.duration || 0;
  context.builder._readImageDimensions = async () => input.w>0 ? {w:input.w,h:input.h} : null;
  const expected=await context.builder._generateFileMessage(input.kind,'https://fixture.invalid/'+id,{name:input.name,type:input.type,size:4096},input.result);
  if(expected.length>256) throw new Error('unbounded fixture');
  cases.push({...input,expected});
}
await writeFile('internal/desktop/testdata/upload-messages.json',JSON.stringify({reference:webReferenceCommit,cases},null,2)+'\n');
console.log(cases.length+' actual main upload message cases');
