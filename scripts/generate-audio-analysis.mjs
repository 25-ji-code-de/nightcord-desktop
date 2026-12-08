// Browser oracle: actual main analyzer setup with synthetic, offline PCM only.
import {webReference, webReferenceCommit, browserOptions} from './web-reference.mjs';
import {readFile, writeFile} from 'node:fs/promises';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {chromium} from 'playwright';
const project = fileURLToPath(new URL('..', import.meta.url));
const root = webReference(project);
const browser = await chromium.launch(browserOptions());
try {
 const page = await browser.newPage();
 await page.addScriptTag({content: await readFile(resolve(root, 'js/renderer/audio-controls.js'), 'utf8')});
 const cases = await page.evaluate(async () => {
  const results = [];
  for (const [name, bin, amplitude, channels, gain] of [
   ['silence', 0, 0, 1, 1], ['tone', 6, .01, 1, 1],
   ['half-volume', 6, .01, 1, .5], ['muted', 6, .01, 1, 0],
   ['stereo-cancel', 6, .01, 2, 1], ['high-tone', 20, .01, 1, 1],
  ]) {
   const ctx = new OfflineAudioContext(2, 48000, 48000);
   const buffer = ctx.createBuffer(channels, 48000, 48000);
   for (let ch=0; ch<channels; ch++) {
    const data = buffer.getChannelData(ch);
    for (let i=0; i<data.length; i++) data[i]=Math.sin(2*Math.PI*bin*i/64)*amplitude*(ch===1?-1:1)*gain;
   }
   const source = ctx.createBufferSource();source.buffer=buffer;
   // Reuse main's setup method, replacing only the media-element source
   // with an offline source, so CI never plays to an output device.
   ctx.createMediaElementSource=()=>source;
   const helper=new SekaiAudioControls({});helper._getAudioContext=()=>ctx;
   const {analyser,dataArray}=helper._setupAudioAnalysis(null,64);
   const waveAnalyser=ctx.createAnalyser();waveAnalyser.fftSize=2048;
   source.connect(waveAnalyser);waveAnalyser.connect(ctx.destination);
   const wave=new Uint8Array(1024);
   const pause=ctx.suspend(.5);source.start();const rendered=ctx.startRendering();
   await pause;analyser.getByteFrequencyData(dataArray);waveAnalyser.getByteTimeDomainData(wave);
   results.push({name,bin,amplitude,channels,gain,at:ctx.currentTime,bars:[...dataArray],wave:[...wave]});
   await ctx.resume();await rendered;
  }
  return results;
 });
 await writeFile(resolve(project,'internal/desktop/testdata/audio-analysis.json'), JSON.stringify({reference:webReferenceCommit,browser:browser.version(),cases})+'\n');
 console.log(`Generated ${cases.length} offline browser cases`);
} finally {await browser.close();}
