const create = (tag, extra = "") => "const node=document.createElement('" + tag + "');node.href=out;" + extra;
const stop = "node.addEventListener('click',event=>event.stopPropagation());";
const add = "document.body.append(node);";
const click = "node.click();";
const svg = "const node=document.createElementNS('http://www.w3.org/2000/svg','a');node.setAttribute('href',out);const root=document.createElementNS('http://www.w3.org/2000/svg','svg');root.append(node);document.body.append(root);";
const fire = options => "node.dispatchEvent(new MouseEvent('click',{" + options + "}));";
const shadow = "const host=document.createElement('div');document.body.append(host);host.attachShadow({mode:'closed'}).append(node);";

export const linkCases = {
  link: create("a") + add + click,
  stopped: create("a", stop) + add + click,
  stoppedNow: create("a", "node.addEventListener('click',event=>event.stopImmediatePropagation());") + add + click,
  bubbleFlag: create("a", "node.addEventListener('click',event=>{event.cancelBubble=true});") + add + click,
  passive: create("a", "node.addEventListener('click',event=>event.stopPropagation(),{passive:true});") + add + click,
  captured: create("a") + add + "document.addEventListener('click',event=>event.stopPropagation(),true);" + click,
  area: create("area", stop) + add + click,
  vector: svg + stop + fire("bubbles:true,cancelable:true"),
  vectorBlank: svg + "node.setAttribute('target','_blank');" + stop + fire("bubbles:true,cancelable:true"),
  detached: create("a") + click,
  silent: create("a") + add + fire("bubbles:false,cancelable:true"),
  uncancelable: create("a") + add + fire("bubbles:true,cancelable:false"),
  plainEvent: create("a") + add + "node.dispatchEvent(new Event('click'));",
  middle: create("a", "node.addEventListener('auxclick',event=>event.stopPropagation());") + add + "node.dispatchEvent(new MouseEvent('auxclick',{bubbles:true,cancelable:true,button:1}));",
  shadow: create("a", stop) + shadow + click,
  shadowInner: create("a") + shadow + fire("bubbles:true,cancelable:true,composed:false"),
  shadowHost: create("a") + shadow + "host.addEventListener('click',event=>event.stopPropagation(),true);" + click,
  lateAddress: create("a", "node.removeAttribute('href');") + add + "addEventListener('click',()=>{node.href=out});" + click,
  emptied: create("a", stop) + "document.open();document.write('<p>new</p>');document.close();" + add + click,
  download: create("a", "node.download='x';" + stop) + add + click,
  blankForm: "const node=document.createElement('form');node.action=out;node.target='_blank';" + add + "node.submit();",
  nested: "const node=document.createElement('iframe');node.srcdoc='<a href='+out+' target=_blank>x</a><scr'+'ipt>const node=document.links[0];" + stop.replaceAll("'", "\\'") + "node.click()</scr'+'ipt>';" + add,
};

export const navigationCases = {
  location: "location.href=out;",
  replace: "location.replace(out);",
  refresh: "const node=document.createElement('meta');node.httpEquiv='refresh';node.content='0;url='+out;document.head.append(node);",
  form: "const node=document.createElement('form');node.action=out;node.target='_self';" + add + "node.submit();",
  self: create("a", "node.target='_self';" + stop) + add + click,
  popup: "window.open(out);",
  frame: "const node=document.createElement('iframe');" + add + "node.contentWindow.location.href=out;",
  nestedRefresh: "const node=document.createElement('iframe');node.srcdoc='<meta http-equiv=refresh content=\"0;url='+out+'\">';" + add,
  nestedLocation: "const node=document.createElement('iframe');node.srcdoc='<scr'+'ipt>location.href=\"'+out+'\"</scr'+'ipt>';" + add,
};

export const connectionPage = (action, out) => "<p>x</p><script>const out=" + JSON.stringify(out) + ";setTimeout(()=>{try{" + action + "}finally{parent.postMessage({tried:true},'*')}},100)</" + "script>";
