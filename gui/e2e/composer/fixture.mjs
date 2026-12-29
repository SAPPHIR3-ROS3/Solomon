import assert from 'node:assert/strict';
import { after, afterEach, test } from 'node:test';
import { existsSync, readFileSync } from 'node:fs';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import { chromium } from 'playwright-core';
import { launchDesktopWebKit } from '../../scripts/webkit-driver.mjs';

const fixture = `
import React from 'react';
import {createRoot} from 'react-dom/client';
import {ChatView} from '/src/chat/ChatView.tsx';
import {ChatComposer} from '/src/chat/ChatComposer.tsx';
import {applyLiveStreamEvent} from '/src/chat/chatClient.ts';
import {saveChat,useChatStore} from '/src/chat/chatStore.ts';
import {watchImageDrops} from '/src/home/imageDrops.ts';
import '/src/styles.css';
import '/src/home/welcome.css';
if (location.hash==='#typing-profile') {
 await Promise.all([import('/src/theme/themes.css'),import('/src/typography.css'),import('/src/responsive.css'),import('/src/emoji.css')]);
}
window.interactionErrors=[];
window.addEventListener('error',event=>window.interactionErrors.push(event.message));
window.addEventListener('unhandledrejection',event=>window.interactionErrors.push(String(event.reason)));
let stopDropWatch=watchImageDrops();
window.restartDropWatch=()=>{stopDropWatch();stopDropWatch=watchImageDrops();};
const initial = {id:'composer-interactions',projectID:'fixture',title:'Interactions',status:'done',messages:[
 {id:'u0',role:'user',content:'Earlier question'},
 {id:'a0',role:'assistant',content:'Earlier response',checkpointSeq:1,workedFor:14,workStartedAt:1000},
]};
function Fixture(){
 const [chat,setChat]=React.useState(initial);
 window.setTranscript=(messages,status='done')=>setChat({...initial,status,messages});
 window.streamReasoning=delta=>setChat(current=>applyLiveStreamEvent(current,{type:'assistant_delta',channel:'reasoning',delta}));
 window.startAssistant=()=>setChat(current=>applyLiveStreamEvent(current,{type:'assistant_start',turn:2,checkpoint_seq:2}));
 window.setComposer=(text,cursor=text.length)=>{
  const input=document.querySelector('textarea[aria-label="Message"]');
  input.focus();
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(input,text);
  input.dispatchEvent(new Event('input',{bubbles:true}));
  input.setSelectionRange(cursor,cursor);
  input.dispatchEvent(new MouseEvent('click',{bubbles:true}));
 };
 window.submitComposer=()=>document.querySelector('textarea[aria-label="Message"]').dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',code:'Enter',bubbles:true,cancelable:true}));
 return <ChatView chat={chat} isStreaming={chat.status==='running'} onSend={(_,message)=>{window.lastSentMessage=message;setChat(current=>({...current,status:'running',runStartedAt:Date.now(),messages:[...current.messages,message]}));}} onDeleteMessage={()=>{}} onStopTool={()=>{}} onStopStreaming={()=>{}}/>;
}
const root=createRoot(document.getElementById('root'));
window.hideComposer=()=>root.render(<div>No active composer</div>);
window.showKeptAliveComposers=()=>root.render(<>
 <div id="inactive-composer" style={{visibility:'hidden'}} aria-hidden="true"><ChatComposer aria-label="Inactive" draftKey={"inactive-drop-test-"+performance.timeOrigin} /></div>
 <div id="active-composer"><ChatComposer aria-label="Active" draftKey={"active-drop-test-"+performance.timeOrigin} /></div>
</>);
function StoredChat({id}){
 const chat=useChatStore().find(item=>item.id===id);
 return <div id="chat-composer-fixture"><ChatView chat={chat} onSend={()=>{}} onDeleteMessage={()=>{}} onStopTool={()=>{}} onStopStreaming={()=>{}}/></div>;
}
window.showStoredChat=(id,model)=>{saveChat({...initial,id,model});root.render(<StoredChat id={id}/>);};
root.render(<Fixture/>);
`;
export const nextPrompt={text:''};
const widgetFrame=readFileSync(new URL('../../../internal/server/widgetframe/frame.html',import.meta.url));
const desktopUI=process.env.SOLOMON_TEST_DESKTOP_UI==='1';
const cacheDir=desktopUI?undefined:await mkdtemp(join(tmpdir(),'solomon-composer-tests-'));
if(cacheDir) after(()=>rm(cacheDir,{recursive:true,force:true}));
const server=desktopUI?undefined:await createServer({root:fileURLToPath(new URL('../..',import.meta.url)),cacheDir,configFile:false,esbuild:{jsx:'automatic'},server:{host:'127.0.0.1',port:0,hmr:false},plugins:[{
 name:'composer-interactions',resolveId:id=>id==='/__interactions.tsx'?id:undefined,load:id=>id==='/__interactions.tsx'?fixture:undefined,
 configureServer(server){server.middlewares.use((req,res,next)=>{
  if(req.url==='/__interactions'){res.setHeader('Content-Type','text/html');res.end('<!doctype html><div id="root" class="app-shell"></div><script type="module" src="/__interactions.tsx"></script>');return;}
  if(req.url==='/__solomon/widget-frame'){res.setHeader('Content-Type','text/html');res.setHeader('Connection-Allowlist','();webrtc=block');res.setHeader('Content-Security-Policy','sandbox allow-scripts allow-forms');res.end(widgetFrame);return;}
  if(req.url?.endsWith('/suggestion')){res.setHeader('Content-Type','application/json');res.end(JSON.stringify({suggestion:nextPrompt.text}));return;}
  if(req.url?.startsWith('/__solomon/')){res.setHeader('Content-Type','application/json');res.end(JSON.stringify({chat:{floatingLetters:false},projects:[],commands:[],suggestions:[],providers:[],recent:[],current:{provider:'',model:''}}));return;}next();
 });}
}]});
if(server){await server.listen();after(()=>server.close());}
const engine=process.env.SOLOMON_TEST_ENGINE || 'chromium';
const webviewEndpoint=process.env.SOLOMON_TEST_WEBVIEW_CDP;
const browser=webviewEndpoint?await chromium.connectOverCDP(webviewEndpoint):
 engine==='webkitgtk'?await launchDesktopWebKit():await chromium.launch({executablePath:process.env.SOLOMON_TEST_BROWSER || ['/usr/bin/chromium','/usr/bin/google-chrome'].find(existsSync),headless:process.env.SOLOMON_TEST_HEADED!=='1',args:['--no-sandbox']});
after(()=>browser.close());
const page=webviewEndpoint?browser.contexts()[0]?.pages()[0]:await browser.newPage();
if(!page) throw new Error('The WebView2 debug endpoint has no app page');
page.setDefaultTimeout(10000);
afterEach(async()=>assert.deepEqual(await page.evaluate(()=>window.interactionErrors??[]),[]));
const load=async()=>{await page.goto(server.resolvedUrls.local[0]+'__interactions');await page.waitForFunction(()=>!!document.querySelector('textarea'));};


export {page, load, engine, cacheDir, desktopUI, webviewEndpoint, server};
