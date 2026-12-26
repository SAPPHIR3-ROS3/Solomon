import assert from 'node:assert/strict';
import {after,test} from 'node:test';
import {existsSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {createServer} from '../tests/support/vite.mjs';
import react from '@vitejs/plugin-react';
import {chromium} from 'playwright-core';
const fixture=`import React from 'react';import {createRoot} from 'react-dom/client';
import {ChatView} from '/src/chat/ChatView.tsx';
import '/src/styles.css';import '/src/home/welcome.css';import '/src/chat/chat.css';import '/src/responsive.css';
const all=Array.from({length:Number(new URLSearchParams(location.search).get('n'))},(_,index)=>({id:'m-'+index,role:index%2?'assistant':'user',content:(index%2?'Reply ':'Prompt ')+(index>>1)+'\\n\\n'+'Some longer text that fills the line. '.repeat(index%2?12:3)}));
function Fixture(){
 const [count,setCount]=React.useState(all.length),[extra,setExtra]=React.useState(0);
 window.setCount=setCount;window.stream=()=>setExtra(n=>n+1);
 const messages=extra?[...all.slice(0,count),{id:'live',role:'assistant',content:'Streaming text '.repeat(extra*60)}]:all.slice(0,count);
 return React.createElement(ChatView,{chat:{id:'a',projectID:'p',title:'a',messages},onSend(){},onDeleteMessage(){},onRemoveQueuedMessage(){},onSendQueuedMessageNow(){},onStopTool(){},onStopStreaming(){}});
}
createRoot(document.getElementById('root')).render(React.createElement(Fixture));
`;
const server=await createServer({root:fileURLToPath(new URL('..',import.meta.url)),configFile:false,plugins:[react(),{name:'minimap',resolveId:id=>id==='/__minimap.jsx'?id:null,load:id=>id==='/__minimap.jsx'?fixture:null}],server:{host:'127.0.0.1',port:0,hmr:false}});
await server.listen();after(()=>server.close());
const browser=await chromium.launch({executablePath:['/usr/bin/chromium','/usr/bin/google-chrome'].find(existsSync),headless:true,args:['--no-sandbox']});after(()=>browser.close());
async function openPage(t,n=160){
 const context=await browser.newContext({viewport:{width:1200,height:800}});t.after(()=>context.close());
 const page=await context.newPage();page.setDefaultTimeout(7000);
 const errors=[];page.on('pageerror',error=>errors.push(error.message));t.after(()=>assert.deepEqual(errors,[]));
 await page.route('**/__minimap?n=*',route=>route.fulfill({contentType:'text/html',body:'<div id="root" class="app-shell"></div><script type="module" src="/__minimap.jsx"></script>'}));
 await page.route('**/__solomon/**',route=>route.fulfill({json:{projects:[],chat:{floatingLetters:false},current:{provider:'',model:''},providers:[],recent:[]}}));
 await page.goto(server.resolvedUrls.local[0]+'__minimap?n='+n);await page.getByRole('textbox',{name:'Message',exact:true}).waitFor();
 await page.waitForFunction(()=>{const shell=document.querySelector('.chat-messages-shell');return shell.scrollHeight-shell.scrollTop-shell.clientHeight<2});
 return page;
}
const rail=page=>page.locator('.chat-minimap-rail');
const offset=(page,id)=>page.evaluate(id=>{const node=document.querySelector('.chat-messages [data-message-id="'+id+'"]');return node?node.closest('.chat-turn').getBoundingClientRect().top-document.querySelector('.chat-messages-shell').getBoundingClientRect().top:null},id);
const settled=(page,id)=>page.waitForFunction(id=>{const node=document.querySelector('.chat-messages [data-message-id="'+id+'"]');return node&&Math.abs(node.closest('.chat-turn').getBoundingClientRect().top-document.querySelector('.chat-messages-shell').getBoundingClientRect().top-24)<2},id);
async function pointAt(page,turn,turns){
 const box=await rail(page).boundingBox();
 await page.mouse.move(box.x+10,box.y+8+(box.height-16)*turn/(turns-1));
}
test('hovering previews a prompt and clicking jumps to it without following the stream',async t=>{
 const page=await openPage(t);
 await pointAt(page,70,80);
 await page.locator('.chat-minimap-preview').waitFor();
 assert.match(await page.locator('.chat-minimap-prompt').textContent(),/^Prompt 70 /);
 assert.match(await page.locator('.chat-minimap-reply').textContent(),/^Reply 70 /);
 if(process.env.MINIMAP_SCREENSHOT)await page.screenshot({path:process.env.MINIMAP_SCREENSHOT});
 const column=await page.locator('.chat-messages').boundingBox(),box=await rail(page).boundingBox();
 assert.ok(box.x>=0&&box.x+box.width<=column.x);
 await page.mouse.down();await page.mouse.up();
 await settled(page,'m-140');
 assert.equal(await page.locator('.chat-minimap-preview').count(),0);
 await page.evaluate(()=>window.stream());await page.getByText('Streaming text').first().waitFor({state:'attached'});
 await page.waitForTimeout(400);
 assert.ok(Math.abs(await offset(page,'m-140')-24)<2);
});
test('a prompt outside the rendered history is revealed before the jump',async t=>{
 const page=await openPage(t);
 assert.equal(await offset(page,'m-20'),null);
 await pointAt(page,10,80);await page.mouse.down();await page.mouse.up();
 await settled(page,'m-20');
 await page.waitForTimeout(400);
 assert.ok(Math.abs(await offset(page,'m-20')-24)<2);
});
test('the keyboard selects prompts and visible turns are highlighted',async t=>{
 const page=await openPage(t);
 await page.waitForFunction(()=>[...document.querySelectorAll('.chat-minimap-tick')].at(-1)?.dataset.visible==='true');
 await rail(page).focus();await page.keyboard.press('End');await page.keyboard.press('ArrowUp');await page.keyboard.press('ArrowUp');
 assert.match(await page.locator('.chat-minimap-prompt').textContent(),/^Prompt 77 /);
 await page.keyboard.press('Home');await page.keyboard.press('Enter');
 await settled(page,'m-0');
 await page.waitForFunction(()=>{const ticks=[...document.querySelectorAll('.chat-minimap-tick')];return ticks[0].dataset.visible==='true'&&!ticks.at(-1).dataset.visible});
 await page.keyboard.press('Escape');assert.equal(await page.locator('.chat-minimap-preview').count(),0);
});
test('the rail scrolls the chat and hides for one prompt or a narrow window',async t=>{
 const page=await openPage(t);
 const top=()=>page.locator('.chat-messages-shell').evaluate(node=>node.scrollTop);
 const before=await top();await pointAt(page,40,80);await page.mouse.wheel(0,-600);
 await page.waitForFunction(before=>document.querySelector('.chat-messages-shell').scrollTop<=before-590,before);
 await page.setViewportSize({width:600,height:800});await rail(page).waitFor({state:'hidden'});
 await page.setViewportSize({width:1200,height:800});await rail(page).waitFor();
 await page.evaluate(()=>window.setCount(2));await rail(page).waitFor({state:'detached'});
});
const rendered=page=>page.locator('.chat-messages > .chat-turn').count();
test('a jump in a long chat renders one block, loads the rest while scrolling and returns to the latest message',async t=>{
 const page=await openPage(t,3000);
 await rail(page).focus();await page.keyboard.press('Home');await page.keyboard.press('PageDown');await page.keyboard.press('Enter');
 const target=Number(/Prompt (\d+)/.exec(await page.locator('.chat-minimap-prompt').textContent())[1]);
 await settled(page,'m-'+target*2);await page.waitForTimeout(300);
 assert.ok(Math.abs(await offset(page,'m-'+target*2)-24)<2);
 assert.ok(await rendered(page)<=150);
 assert.equal(await page.getByRole('button',{name:'Resend message'}).count(),0);
 await page.locator('.chat-scroll-to-bottom.is-visible').waitFor();
 const shell=page.locator('.chat-messages-shell');await shell.hover({position:{x:600,y:200}});
 const wanted='m-'+(target*2+160);
 for(let i=0;i<60&&await offset(page,wanted)===null;i++){await page.mouse.wheel(0,1500);await page.waitForTimeout(40)}
 assert.notEqual(await offset(page,wanted),null);
 assert.ok(await rendered(page)<600);
 await page.evaluate(()=>window.stream());await page.waitForTimeout(300);
 assert.equal(await offset(page,'live'),null);
 await page.getByRole('button',{name:'Scroll to bottom',exact:true}).click();
 await page.waitForFunction(()=>{const shell=document.querySelector('.chat-messages-shell');return document.querySelector('[data-message-id="live"]')&&shell.scrollHeight-shell.scrollTop-shell.clientHeight<2});
 assert.ok(await rendered(page)<=70);
 await page.evaluate(()=>{for(let i=0;i<5;i++)window.stream()});await page.waitForTimeout(300);
 assert.ok(await shell.evaluate(node=>node.scrollHeight-node.scrollTop-node.clientHeight<2));
});
test('an overflowing rail keeps one tick per prompt and scrolls under the pointer',async t=>{
 const page=await openPage(t,3000);
 const ticks=await page.locator('.chat-minimap-tick').count();assert.ok(ticks<120);
 const top=()=>page.locator('.chat-messages-shell').evaluate(node=>node.scrollTop);const before=await top();
 await pointAt(page,0,ticks);
 const prompt=async()=>Number(/Prompt (\d+)/.exec(await page.locator('.chat-minimap-prompt').textContent())[1]);
 const first=await prompt();assert.equal(first,1500-ticks);
 const inside=()=>page.evaluate(()=>{const card=document.querySelector('.chat-minimap-preview').getBoundingClientRect(),nav=document.querySelector('.chat-minimap').getBoundingClientRect();return card.top>=nav.top-1&&card.bottom<=nav.bottom+1});
 assert.ok(await inside());await pointAt(page,ticks-1,ticks);assert.ok(await inside());
 await pointAt(page,1,ticks);assert.equal(await prompt(),first+1);
 await page.mouse.wheel(0,-100);
 await page.waitForFunction(first=>Number(/Prompt (\d+)/.exec(document.querySelector('.chat-minimap-prompt').textContent)[1])<first-30,first);
 assert.equal(await top(),before);
 const chosen=await prompt();await page.mouse.down();await page.mouse.up();await settled(page,'m-'+chosen*2);
});
