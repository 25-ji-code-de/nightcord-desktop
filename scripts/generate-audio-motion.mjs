// Exercise the actual main renderers with a deterministic RAF clock and fake
// analyzer. This paints real Canvas/CSS without network or audio hardware.
import {webReference, webReferenceCommit, browserOptions} from './web-reference.mjs';
import {readFile, writeFile} from 'node:fs/promises';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const browser = await chromium.launch(browserOptions());
try {
 const page = await browser.newPage({viewport:{width:760,height:300}});
 for (const name of ['audio-controls','audio','music']) {
  await page.addScriptTag({content:await readFile(resolve(root, `js/renderer/${name}.js`),'utf8')});
 }
 await page.addStyleTag({content:await readFile(resolve(root,'css/renderer/music.css'),'utf8')});
 const result = await page.evaluate(() => {
  let clock=0, id=0, value=192;
  const pending=new Map();
  window.requestAnimationFrame=fn=>{pending.set(++id,fn);return id;};
  window.cancelAnimationFrame=id=>pending.delete(id);
  const tick=()=>{clock+=20;const callbacks=[...pending.values()];pending.clear();callbacks.forEach(fn=>fn(clock));};
  const controls=new SekaiAudioControls({});
  const renderer={_escapeHTML: value=>value};
  for(const key of ['_getAudioIcons','_createOscilloscope','_resetOscilloscope','_createVisualizerBars','_updateVisualizerBars']) renderer[key]=controls[key].bind(controls);
  renderer._bindAudioSlider=()=>()=>{};
  renderer._formatTime=()=> '0:00';
  renderer._createAudioElement=()=>{
   const audio=document.createElement('audio');let paused=true;
   Object.defineProperty(audio,'paused',{get:()=>paused});
   audio.play=()=>{paused=false;audio.onplay?.();return Promise.resolve();};
   audio.pause=()=>{paused=true;audio.onpause?.();};
   return audio;
  };
  renderer._setupAudioAnalysis=()=>({analyser:{getByteTimeDomainData:a=>a.fill(value),getByteFrequencyData:a=>a.fill(128)},dataArray:new Uint8Array(1024)});
  const simple=new SekaiAudioRenderer(renderer).renderAudio('fixture.wav','1:00');
  document.body.append(simple);
  const audio=simple.querySelector('audio'),canvas=simple.querySelector('canvas'),ctx=canvas.getContext('2d');
  const samples=()=>[4,5,9,10,14,15].map(y=>({x:100,y,rgba:[...ctx.getImageData(100,y,1,1).data]}));
  const cases=[{name:'idle',values:[],samples:samples()}];
  audio.play();tick();
  cases.push({name:'first',values:[192],samples:samples()});
  value=64;tick();
  cases.push({name:'second',values:[192,64],samples:samples()});
  value=128;for(let i=0;i<24;i++) tick();
  cases.push({name:'decayed',values:[192,64,...Array(24).fill(128)],samples:samples()});
  audio.pause();cases.push({name:'paused',values:[],samples:samples()});
  const music=new SekaiMusicRenderer(renderer).renderMusic('fixture.wav','track','artist','1:00');
  document.body.append(music);
  const reel=music.querySelector('.sekai-reel'),ma=music.querySelector('audio');
  const states=[];
  const capture=name=>{const s=getComputedStyle(reel);states.push({name,animation:s.animationName,duration:s.animationDuration,transform:s.transform});};
  capture('idle');ma.play();capture('playing');ma.currentTime=50;capture('seek');ma.pause();capture('paused');ma.play();capture('resumed');
  return {cases,reels:states};
 });
 await writeFile(resolve(project,'internal/desktop/testdata/audio-motion.json'),JSON.stringify({reference:webReferenceCommit,...result},null,2)+'\n');
 console.log(`Generated ${result.cases.length} Canvas and ${result.reels.length} reel states`);
} finally {await browser.close();}
