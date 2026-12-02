import {webReference,webReferenceCommit} from './web-reference.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import vm from 'node:vm';
const root=webReference(process.cwd());
const inputs=[
 ...['image/jpeg','image/png','image/webp','image/gif','image/heic','image/heif','image/avif','image/svg+xml','image/bmp','image/tiff','image/HEIC; charset=binary','application/octet-stream',''].flatMap(type=>['照片','预览.JPEG','image.webp','archive.zip'].map(display=>({display,type,disposition:''}))),
 ...['inline; filename="original.heic"',"attachment; filename*=UTF-8''%E5%8E%9F%E5%9B%BE.heic; filename=preview.png",'attachment; filename= plain.png ; other=1',"attachment; filename*=UTF-8''bad%ZZ; filename=plain.png", "attachment; filename*=UTF-8''bad%FF; filename=plain.png",'inline; filename="a/b\\c.png"','inline; filename="CON"','inline; filename="one:two?.png"','inline; filename=""','inline; filename=   ',"inline; filename*=UTF-8''a+b.heic",'inline; FILENAME="case.TIFF"'].map(disposition=>({display:'预览.png',type:'image/heic',disposition}))
];
const cases=[];
for(const input of inputs){let captured;const viewer={isOpen:true,filenameText:{textContent:input.display},downloadBtn:{},statusText:{},resetIdle(){}};
 const context=vm.createContext({viewer,URL:{createObjectURL:()=> 'blob:local',revokeObjectURL(){}},fetch:async()=>({ok:true,blob:async()=>({type:input.type.toLowerCase()}),headers:{get:()=>input.disposition}}),document:{body:{appendChild(){}},createElement:()=>({click(){captured=this.download},remove(){}})},setTimeout:()=>0,window:{open(){throw new Error('unexpected fallback')}}});
 vm.runInContext(await readFile(root+'/js/ui/image-viewer-media.js','utf8')+'\nglobalThis.media = new SekaiImageViewerMedia(viewer);media.original="http://127.0.0.1/fixture";media.preview=media.original;',context);
 await vm.runInContext('media.download()',context);if(captured===undefined)throw new Error('No download filename');cases.push({...input,expected:captured});
}
await writeFile('internal/desktop/testdata/image-download-names.json',JSON.stringify({reference:webReferenceCommit,cases},null,2)+'\n');console.log(cases.length+' main filename cases');
