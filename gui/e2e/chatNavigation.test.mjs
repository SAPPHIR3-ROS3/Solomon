import assert from 'node:assert/strict';
import {after,test} from 'node:test';
import {existsSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {createServer} from '../tests/support/vite.mjs';
import react from '@vitejs/plugin-react';
import {chromium} from 'playwright-core';
const fixture=`import React from 'react'; import {createRoot} from 'react-dom/client';
import {ChatView} from '/src/chat/ChatView.tsx';
import {ChatListButton} from '/src/shell/sidebar/elements.tsx';
import '/src/styles.css';import '/src/home/welcome.css';import '/src/chat/chat.css';
window.sent=[];window.failSend=false;window.holdSend=false;
const messages=Array.from({length:60},(_,index)=>({id:String(index),role:index%2?'assistant':'user',content:'Message '+index+'\\nSecond line\\nThird line'}));
function Fixture(){
 const [visible,setVisible]=React.useState(true),[id,setID]=React.useState('a'),[projectID,setProject]=React.useState('project-a'),[extra,setExtra]=React.useState(0);
 const [subchatRequest,setSubchatRequest]=React.useState(null);
 const [toolCount,setToolCount]=React.useState(0);
 window.openSubchat=()=>setSubchatRequest({chatID:id,subchatID:'scroll-child',status:'done',title:'Scroll child'});
 window.addContent=()=>setExtra(n=>n+1);
 window.addTools=()=>setToolCount(count=>count+6);
 const toolMessage={id:'tools',role:'assistant',content:'',workStartedAt:performance.timeOrigin,toolCalls:Array.from({length:toolCount},(_,index)=>({id:'tool-'+index,name:'shell',intent:'Tool '+index,status:'running'}))};
 const chat={id,projectID,title:id,status:toolCount?'running':undefined,messages:toolCount?[...messages,toolMessage]:extra?[...messages,{id:'extra',role:'assistant',content:'New streaming content '.repeat(extra)}]:messages};
 const send=async(id,text)=>{if(window.failSend)throw new Error('Send unavailable');window.sent.push({id,text});if(window.holdSend)await new Promise(resolve=>window.finishSend=resolve)};
 return React.createElement(React.Fragment,null,
 React.createElement('nav',{style:{position:'fixed',zIndex:100,top:0,right:0}},
 ...['a','b'].map(id=>React.createElement('div',{id:'chat-'+id,key:id},React.createElement(ChatListButton,{chatID:id,projectID,isFocused:visible&&chat.id===id,title:'Chat '+id,timeLabel:'',onClick:()=>{setVisible(true);setID(id)}}))),
 React.createElement('button',{id:'editor',onClick:()=>setVisible(false)},'Editor'),React.createElement('button',{id:'agent',onClick:()=>setVisible(true)},'Agent'),
 React.createElement('button',{id:'project-a',onClick:()=>setProject('project-a')},'Project A'),React.createElement('button',{id:'project-b',onClick:()=>setProject('project-b')},'Project B')),
 visible?React.createElement(ChatView,{key:projectID+id,chat,openSubagentRequest:subchatRequest,onOpenedSubagentRequest:()=>setSubchatRequest(null),loadSubchat:async subchatID=>({id:subchatID,projectID,source:'daemon',title:'Scroll child',subchatStatus:'done',messages}),onSend:send,onDeleteMessage(){},onStopTool(){},onStopStreaming(){}}):null);
}
createRoot(document.getElementById('root')).render(React.createElement(React.StrictMode,null,React.createElement(Fixture)));
`;
const server=await createServer({root:fileURLToPath(new URL('..',import.meta.url)),configFile:false,plugins:[react(),{name:'navigation',resolveId:id=>id==='/__navigation.jsx'?id:null,load:id=>id==='/__navigation.jsx'?fixture:null}],server:{host:'127.0.0.1',port:0,hmr:false}});
await server.listen();after(()=>server.close());
const browser=await chromium.launch({executablePath:['/usr/bin/chromium','/usr/bin/google-chrome'].find(existsSync),headless:true,args:['--no-sandbox']});after(()=>browser.close());
async function openPage(t){
 const context=await browser.newContext({viewport:{width:1200,height:800}});t.after(()=>context.close());
 const page=await context.newPage();page.setDefaultTimeout(7000);
 const errors=[];page.on('pageerror',error=>errors.push(error.message));t.after(()=>assert.deepEqual(errors,[]));
 await page.route('**/__navigation',route=>route.fulfill({contentType:'text/html',body:'<div id="root" class="app-shell"></div><script type="module" src="/__navigation.jsx"></script>'}));
 await page.route('**/__solomon/**',route=>route.fulfill({json:{projects:[],chat:{startToolCallsCollapsed:false,autoCloseToolCalls:false,startReasoningCollapsed:false},current:{provider:'',model:''},providers:[],recent:[]}}));
 await page.goto(server.resolvedUrls.local[0]+'__navigation');await input(page).waitFor();return page;
}
const input=page=>page.getByRole('textbox',{name:'Message',exact:true});
test('the work counter stays above the composer as tool calls are appended',async t=>{
 const page=await openPage(t);
 await page.evaluate(()=>window.addTools());
 await page.getByText('Tool 5',{exact:true}).waitFor();
 await page.evaluate(()=>window.addTools());
 await page.getByText('Tool 11',{exact:true}).waitFor();
 await page.waitForFunction(()=>{
  const shell=document.querySelector('.chat-messages-shell');
  const counter=document.querySelector('.chat-worked-for.is-live');
  const dock=document.querySelector('.chat-composer-dock');
  return shell.scrollHeight-shell.scrollTop-shell.clientHeight<2 &&
   counter?.getBoundingClientRect().bottom<dock.getBoundingClientRect().top;
 });
});
test('drafts survive view/chat/project changes and reload; clear only after successful send',async t=>{
 const page=await openPage(t);await input(page).fill('Draft A\nKeep whitespace  ');
 assert.equal(await page.locator('.has-draft').count(),0);
 await page.locator('#editor').click();await page.locator('#agent').click();assert.equal(await input(page).inputValue(),'Draft A\nKeep whitespace  ');
 await page.locator('#chat-b').click();assert.equal(await input(page).inputValue(),'');await page.locator('#chat-a .has-draft .side-panel-chat-draft-icon').waitFor();await input(page).fill('Draft B');
 assert.equal(await page.locator('#chat-b .has-draft').count(),0);
 await page.locator('#chat-a').click();assert.equal(await input(page).inputValue(),'Draft A\nKeep whitespace  ');
 assert.equal(await page.locator('#chat-a .has-draft').count(),0);
 await page.locator('#chat-b .has-draft .side-panel-chat-draft-icon').waitFor();
 await page.locator('#project-b').click();assert.equal(await input(page).inputValue(),'');await input(page).fill('Other project');
 await page.locator('#project-a').click();assert.equal(await input(page).inputValue(),'Draft A\nKeep whitespace  ');
 await page.reload();await page.locator('#chat-b .has-draft .side-panel-chat-draft-icon').waitFor();assert.equal(await input(page).inputValue(),'Draft A\nKeep whitespace  ');
 await page.evaluate(()=>window.failSend=true);await page.getByRole('button',{name:'Send',exact:true}).click();
 await page.locator('#chat-b').click();assert.equal(await input(page).inputValue(),'Draft B');
 await page.locator('#chat-a').click();assert.equal(await input(page).inputValue(),'Draft A\nKeep whitespace  ');
 await page.evaluate(()=>window.failSend=false);await page.getByRole('button',{name:'Send',exact:true}).click();
 await page.waitForFunction(()=>document.querySelector('textarea')?.value==='');
 assert.equal(await page.locator('#chat-a .has-draft').count(),0);
 await page.locator('#chat-b .has-draft .side-panel-chat-draft-icon').waitFor();
 await page.locator('#chat-b').click();assert.equal(await input(page).inputValue(),'Draft B');
 assert.equal(await page.locator('#chat-a .has-draft').count(),0);
 await page.locator('#chat-a').click();assert.equal(await input(page).inputValue(),'');
});
test('async sends cannot erase another chat or a newer draft',async t=>{
 const page=await openPage(t);await input(page).fill('Message to send');await page.evaluate(()=>window.holdSend=true);
 await page.getByRole('button',{name:'Send',exact:true}).click();await page.waitForFunction(()=>typeof window.finishSend==='function');
 await page.locator('#chat-b').click();await input(page).fill('Keep B');await page.evaluate(()=>window.finishSend());
 assert.equal(await input(page).inputValue(),'Keep B');await page.locator('#chat-a').click();assert.equal(await input(page).inputValue(),'');
 await input(page).fill('Second message');await page.getByRole('button',{name:'Send',exact:true}).click();await page.waitForFunction(()=>window.sent.length===2);
 await input(page).fill('Newer draft');await page.evaluate(()=>window.finishSend());
 await page.locator('#editor').click();await page.locator('#agent').click();assert.equal(await input(page).inputValue(),'Newer draft');
});
test('chat reading positions survive Editor and chat switches without following new messages',async t=>{
 const page=await openPage(t);const shell=page.locator('.chat-messages-shell');
 const bottom=()=>{const el=document.querySelector('.chat-messages-shell');return el&&el.scrollHeight-el.scrollTop-el.clientHeight<2};
 await page.waitForFunction(bottom);await shell.hover({position:{x:300,y:120}});await page.mouse.wheel(0,-1400);
 await page.waitForFunction(()=>document.querySelector('.chat-scroll-to-bottom')?.classList.contains('is-visible'));
 const top=await shell.evaluate(node=>node.scrollTop);assert.ok(top>0);
 await page.locator('#editor').click();await page.locator('#agent').click();
 await page.waitForFunction(top=>Math.abs(document.querySelector('.chat-messages-shell').scrollTop-top)<2,top);
 await page.evaluate(()=>window.addContent());await page.waitForFunction(()=>document.querySelector('.chat-messages')?.textContent.includes('New streaming content'));
 assert.ok(Math.abs(await shell.evaluate(node=>node.scrollTop)-top)<2);
 await page.locator('#chat-b').click();await page.waitForFunction(bottom);await shell.hover({position:{x:300,y:120}});await page.mouse.wheel(0,-600);
 await page.waitForFunction(()=>document.querySelector('.chat-scroll-to-bottom')?.classList.contains('is-visible'));
 const topB=await shell.evaluate(node=>node.scrollTop);await page.locator('#chat-a').click();
 await page.waitForFunction(top=>Math.abs(document.querySelector('.chat-messages-shell').scrollTop-top)<2,top);
 await page.locator('#chat-b').click();await page.waitForFunction(top=>Math.abs(document.querySelector('.chat-messages-shell').scrollTop-top)<2,topB);
 await page.getByRole('button',{name:'Scroll to bottom',exact:true}).click();await page.waitForFunction(bottom);
 await page.locator('#editor').click();await page.locator('#agent').click();await page.waitForFunction(bottom);
});


test('draft image URLs and terminal clips remain usable after navigation',async t=>{
 const page=await openPage(t);
 await page.getByLabel('Choose images').setInputFiles({name:'draft.png',mimeType:'image/png',buffer:Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=','base64')});
 await page.evaluate(()=>window.dispatchEvent(new CustomEvent('solomon-terminal-clip',{detail:{start:1,end:2,tag:'[terminal-L1-L2]',text:'Keep terminal output'}})));
 const text=await input(page).inputValue();
 const imageURL=await page.locator('.composer-image-preview img').first().getAttribute('src');
 assert.ok(imageURL?.startsWith('blob:'));
 await page.locator('#chat-b').click();await page.locator('#chat-a').click();
 await page.locator('#editor').click();await page.locator('#agent').click();
 assert.equal(await input(page).inputValue(),text);
 assert.equal(await page.locator('.composer-image-preview img').first().getAttribute('src'),imageURL);
 assert.ok(await page.evaluate(async url=>(await fetch(url)).ok,imageURL));
 await page.getByLabel('Choose images').setInputFiles({name:'second.png',mimeType:'image/png',buffer:Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=','base64')});
 assert.equal(await page.locator('.composer-image-preview img').count(),2);
 assert.ok((await input(page).inputValue()).includes('[img-1]'));
 await page.getByRole('button',{name:'Send',exact:true}).click();
 await page.waitForFunction(()=>window.sent.length===1);
 const sent=await page.evaluate(()=>window.sent[0].text);
 assert.equal(sent.clips[0].text,'Keep terminal output');
 assert.equal(sent.images[0].name,'draft.png');
 await page.waitForFunction(()=>document.querySelector('textarea')?.value==='');
});


test('bottom buttons stay close to the composer and scroll only the open subchat',async t=>{
 const page=await openPage(t);
 const main=page.locator('.chat-messages-shell');
 await page.waitForFunction(()=>{const node=document.querySelector('.chat-messages-shell');return node.scrollHeight-node.scrollTop-node.clientHeight<2});
 await main.hover({position:{x:300,y:120}});await page.mouse.wheel(0,-1200);
 const button=page.getByRole('button',{name:'Scroll to bottom',exact:true});
 await button.waitFor({state:'visible'});
 await page.waitForFunction(()=>{const button=document.querySelector('.chat-composer-dock > .chat-scroll-to-bottom');const composer=document.querySelector('.chat-composer');return Math.abs(composer.getBoundingClientRect().top-button.getBoundingClientRect().bottom-6)<1});
 const parentTop=await main.evaluate(node=>node.scrollTop);
 await page.evaluate(()=>window.openSubchat());
 const panel=page.getByRole('dialog',{name:'Subagent chat',exact:true});await panel.waitFor();
 assert.equal(await page.locator('.chat-composer-dock > .chat-scroll-to-bottom').count(),0);
 const body=panel.locator('.chat-subchat-body');
 await page.waitForFunction(()=>{const node=document.querySelector('.chat-subchat-body');return node&&node.scrollHeight-node.scrollTop-node.clientHeight<2});
 await body.hover({position:{x:300,y:80}});await page.mouse.wheel(0,-1200);
 const subButton=panel.getByRole('button',{name:'Scroll to bottom',exact:true});await subButton.waitFor({state:'visible'});
 assert.equal(await page.getByRole('button',{name:'Scroll to bottom',exact:true}).count(),1);
 await subButton.click();
 await page.waitForFunction(()=>{const node=document.querySelector('.chat-subchat-body');return node.scrollHeight-node.scrollTop-node.clientHeight<2});
 assert.ok(Math.abs(await main.evaluate(node=>node.scrollTop)-parentTop)<2);
 await panel.getByRole('button',{name:'Collapse subagent chat',exact:true}).click();
 await page.locator('.chat-composer-dock > .chat-scroll-to-bottom.is-visible').waitFor({state:'visible'});
});
