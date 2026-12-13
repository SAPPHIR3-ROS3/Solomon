import assert from 'node:assert/strict';
import { test } from 'node:test';
import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import {page, desktopUI, webviewEndpoint, server} from './composer/fixture.mjs';

test('profile composer typing', {skip: process.env.SOLOMON_COMPOSER_TRACE_DIR ? false : 'Set SOLOMON_COMPOSER_TRACE_DIR to capture Chromium traces'}, async()=>{
 if(desktopUI && !webviewEndpoint) throw new Error('Desktop UI profiling requires SOLOMON_TEST_WEBVIEW_CDP');
 if(!desktopUI) await page.goto(server.resolvedUrls.local[0]+'__interactions#typing-profile');
 const composer=page.locator('textarea.at-mention-input').first();
 await composer.waitFor({state:'visible'});
 if(desktopUI) assert.equal(await composer.inputValue(),'','Use an isolated desktop profile with an empty composer');
 await page.evaluate(()=>document.fonts.ready.then(()=>{}));
 const cdp=await page.context().newCDPSession(page);
 const categories=[
  'input','latencyInfo','benchmark','blink.user_timing','devtools.timeline','v8.execute',
  'disabled-by-default-devtools.timeline.stack','disabled-by-default-v8.cpu_profiler',
  'disabled-by-default-devtools.screenshot',
 ].join(',');
 const text='TypingPromptlyShouldFeelNaturalRepeatThisSampleToMeasureInputAndPaint';
 for(const name of ['composer','native']){
  if(name==='native') await composer.evaluate(input=>{
   const native=input.cloneNode();
   native.id='native-comparison';
   native.value='';
   input.replaceWith(native);
  });
  const input=composer;
  await input.evaluate(node=>{
   const bounds=node.getBoundingClientRect();
   if(document.elementFromPoint(bounds.x+bounds.width/2,bounds.y+bounds.height/2)!==node) throw new Error('Composer is outside the visible viewport: '+JSON.stringify(bounds));
  });
  await input.fill('');
  await input.focus();
  await input.evaluate(node=>{node.style.caretColor='transparent';});
  await input.evaluate(node=>{
   let index=0;
   node.addEventListener('keydown',()=>performance.mark('typing-key-'+(index+1)));
   node.addEventListener('input',()=>performance.mark('typing-input-'+(++index)));
  });
  const events=[];
  const collect=({value})=>{for(const event of value) events.push(event);};
  cdp.on('Tracing.dataCollected',collect);
  const complete=new Promise(resolve=>cdp.once('Tracing.tracingComplete',resolve));
  await cdp.send('Tracing.start',{categories});
  try {
   await input.pressSequentially(text,{delay:40});
   assert.equal(await input.inputValue(),text);
   await input.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  } finally {
   await cdp.send('Tracing.end');
   await complete;
   cdp.off('Tracing.dataCollected',collect);
  }
  const traceFile=join(process.env.SOLOMON_COMPOSER_TRACE_DIR,name+'.json');
  await writeFile(traceFile,JSON.stringify({traceEvents:events}));
  const keys=events.filter(event=>event.name.startsWith('typing-key-'));
  const inputs=events.filter(event=>event.name.startsWith('typing-input-'));
  assert.equal(keys.length,text.length);
  assert.equal(inputs.length,text.length);
  const paint=events.filter(event=>event.name==='Paint' && event.ph==='X' && event.tid===keys[0].tid && event.pid===keys[0].pid);
  const times=[];
  for(const [index,key] of keys.entries()){
   const frame=paint.find(event=>event.ts>=inputs[index].ts && event.ts<(keys[index+1]?.ts??Infinity));
   if(frame) times.push((frame.ts+frame.dur-key.ts)/1000);
  }
  times.sort((a,b)=>a-b);
  const percentile=value=>times[Math.ceil(times.length*value)-1]?.toFixed(2);
  const dispatch=events.filter(event=>event.name==='EventDispatch' && event.args?.data?.type==='input');
  const inputTimes=inputs.map(mark=>dispatch.find(event=>event.pid===mark.pid && event.tid===mark.tid && event.ts<=mark.ts && event.ts+event.dur>=mark.ts)?.dur)
   .filter(value=>value!==undefined).sort((a,b)=>a-b);
  console.log(JSON.stringify({name,traceFile,samples:times.length,keyToPaintMs:{p50:percentile(.5),p95:percentile(.95),max:times.at(-1)?.toFixed(2)},inputDispatchP50Ms:(inputTimes[Math.ceil(inputTimes.length/2)-1]/1000).toFixed(2)}));
  await input.fill('');
  const capturedFrames=[];
  let firstFrame;
  const ready=new Promise(resolve=>{firstFrame=resolve;});
  const onFrame=frame=>{
   capturedFrames.push(frame);
   void cdp.send('Page.screencastFrameAck',{sessionId:frame.sessionId});
   firstFrame();
  };
  cdp.on('Page.screencastFrame',onFrame);
  await cdp.send('Page.startScreencast',{format:'png'});
  try {
   await ready;
   await input.evaluate(node=>{
    window.typingKeyTimes=[];
    node.addEventListener('keydown',event=>window.typingKeyTimes.push((performance.timeOrigin+event.timeStamp)/1000));
   });
   await input.pressSequentially(text,{delay:70});
  } finally {
   await cdp.send('Page.stopScreencast');
   cdp.off('Page.screencastFrame',onFrame);
  }
  const visual=await input.evaluate(async(node,frames)=>{
   const bounds=node.getBoundingClientRect();
   const canvas=document.createElement('canvas');
   canvas.width=Math.floor(bounds.width)-12;
   canvas.height=Math.floor(bounds.height)-4;
   const ctx=canvas.getContext('2d',{willReadFrequently:true});
   let previous;
   const changes=[];
   for(const frame of frames){
    if(!frame.metadata.timestamp) continue;
    const bitmap=await createImageBitmap(await (await fetch('data:image/png;base64,'+frame.data)).blob());
    const scale=bitmap.width/window.innerWidth;
    ctx.drawImage(bitmap,(bounds.x+2)*scale,(bounds.y+2)*scale,canvas.width*scale,canvas.height*scale,0,0,canvas.width,canvas.height);
    bitmap.close();
    const pixels=ctx.getImageData(0,0,canvas.width,canvas.height).data;
    if(previous && pixels.some((channel,index)=>channel!==previous[index])) changes.push(frame.metadata.timestamp);
    previous=pixels;
   }
   return window.typingKeyTimes.map((key,index)=>{
    const change=changes.find(time=>time>=key && time<(window.typingKeyTimes[index+1]??Infinity));
    return change===undefined?null:(change-key)*1000;
   });
  },capturedFrames);
  const visible=visual.filter(value=>value!==null).sort((a,b)=>a-b);
  assert.ok(visible.length>=visual.length*.9,'the captured textarea pixels must change after nearly every key');
  console.log(JSON.stringify({name,pixelSamples:visible.length,keyToCapturedPixelChangeMs:{
   p50:visible[Math.ceil(visible.length*.5)-1].toFixed(2),
   p95:visible[Math.ceil(visible.length*.95)-1].toFixed(2),
   max:visible.at(-1).toFixed(2),
  }}));
  await input.fill('');
 }
});
