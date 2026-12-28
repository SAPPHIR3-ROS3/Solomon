const attempts = `
const evil = name => "<scr" + "ipt>top.postMessage({probe:'" + name + "',rtc:typeof RTCPeerConnection+typeof XSLTProcessor},'*')</scr" + "ipt>";
const quoted = name => evil(name).replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;");
const add = node => document.body.append(node);
const frame = () => document.createElement("iframe");
const box = () => { const node = document.createElement("div"); add(node); return node; };
const xhtml = "http://www.w3.org/1999/xhtml";
const run = name => "top.postMessage({probe:'" + name + "',rtc:typeof RTCPeerConnection+typeof XSLTProcessor},'*')";
const attempts = {
  property() { const node = frame(); node.srcdoc = evil("property"); add(node); },
  attribute() { const node = frame(); node.setAttribute("SRCDOC", evil("attribute")); add(node); },
  attributeNS() { const node = frame(); node.setAttributeNS(null, "srcdoc", evil("attributeNS")); add(node); },
  attributeNode() { const node = frame(); const attribute = document.createAttribute("srcdoc"); attribute.value = evil("attributeNode"); node.setAttributeNode(attribute); add(node); },
  nodeValue() { const node = frame(); node.srcdoc = ""; add(node); node.getAttributeNode("srcdoc").nodeValue = evil("nodeValue"); },
  textContent() { const node = frame(); node.srcdoc = ""; add(node); node.attributes.srcdoc.textContent = evil("textContent"); },
  movedAttribute() { const holder = box(); holder.innerHTML = "<p srcdoc=\\"" + quoted("movedAttribute") + "\\"></p>"; const attribute = holder.firstChild.getAttributeNode("srcdoc"); holder.firstChild.removeAttributeNode(attribute); const node = frame(); node.attributes.setNamedItem(attribute); add(node); },
  innerHTML() { box().innerHTML = "<iframe srcdoc=\\"" + quoted("innerHTML") + "\\"></iframe>"; },
  outerHTML() { box().outerHTML = "<IFRAME/srcdoc=\\"" + quoted("outerHTML") + "\\"></IFRAME>"; },
  adjacent() { box().insertAdjacentHTML("beforeend", "<iframe\\nsrcdoc=\\"" + quoted("adjacent") + "\\"></iframe>"); },
  shadow() { box().attachShadow({ mode: "closed" }).innerHTML = "<iframe srcdoc=\\"" + quoted("shadow") + "\\"></iframe>"; },
  unsafe() { box().setHTMLUnsafe("<div><template shadowrootmode=closed><iframe srcdoc=\\"" + quoted("unsafe") + "\\"></iframe></template></div>"); },
  fragment() { add(document.createRange().createContextualFragment("<iframe srcdoc=\\"" + quoted("fragment") + "\\"></iframe>")); },
  parser() { add(document.importNode(new DOMParser().parseFromString("<iframe srcdoc=\\"" + quoted("parser") + "\\"></iframe>", "text/html").body.firstChild, true)); },
  xml() { add(document.importNode(new DOMParser().parseFromString("<h:iframe xmlns:h='" + xhtml + "' srcdoc=\\"" + quoted("xml") + "\\"/>", "text/xml").documentElement, true)); },
  entity() { add(document.importNode(new DOMParser().parseFromString("<!DOCTYPE r [<!ENTITY e '&#60;iframe xmlns=\\"" + xhtml + "\\" srcdoc=\\"" + quoted("entity").replaceAll("&", "&#38;#38;").replaceAll("'", "&#38;#39;") + "\\"/>'>]><r>&e;</r>", "text/xml").documentElement, true)); },
  write() { document.write("<ifr"); document.write("ame srcdoc=\\"" + quoted("write") + "\\"></iframe>"); },
  command() { const node = box(); node.contentEditable = "true"; node.focus(); document.execCommand("insertHTML", false, "<iframe srcdoc=\\"" + quoted("command") + "\\"></iframe>"); },
  customElement() { customElements.define("x-own", class extends HTMLIFrameElement {}, { extends: "iframe" }); const node = new (customElements.get("x-own"))(); node.srcdoc = evil("customElement"); add(node); },
  tampered() { RegExp.prototype[Symbol.replace] = value => value; RegExp.prototype.exec = () => null; String.prototype.replace = String.prototype.slice = function () { return String(this); }; Reflect.apply = () => ""; box().innerHTML = "<iframe srcdoc=\\"" + quoted("tampered") + "\\"></iframe>"; },
  blank() { const node = frame(); add(node); top.postMessage({ probe: "blank", rtc: typeof node.contentWindow.RTCPeerConnection }, "*"); },
  script() { const node = frame(); node.src = "javascript:top.postMessage({probe:'script',rtc:typeof RTCPeerConnection+typeof XSLTProcessor},'*')"; add(node); },
  oldFrame() { const node = document.createElement("frame"); node.src = "javascript:" + run("oldFrame"); add(node); },
  oldFrameset() { const node = document.createElement("frameset"); node.innerHTML = "<frame src=\\"javascript:" + run("oldFrameset") + "\\">"; document.documentElement.append(node); },
  scriptAttribute() { const node = frame(); node.setAttribute("src", "javascript:" + run("scriptAttribute")); add(node); },
  scriptNode() { const node = frame(); const attribute = document.createAttribute("src"); attribute.value = "javascript:" + run("scriptNode"); node.setAttributeNode(attribute); add(node); },
  scriptLocation() { const node = frame(); add(node); node.contentWindow.location.href = "javascript:" + run("scriptLocation"); },
  scriptReplace() { const node = frame(); add(node); node.contentWindow.location.replace("javascript:" + run("scriptReplace")); },
  scriptLater() { const node = frame(); add(node); setTimeout(() => { node.contentWindow.location = "javascript:" + run("scriptLater"); }, 300); },
  scriptAnchor() { const node = frame(); node.name = "anchored"; add(node); const anchor = document.createElement("a"); anchor.target = "anchored"; anchor.href = "javascript:" + run("scriptAnchor"); add(anchor); anchor.click(); },
  scriptArea() { const node = frame(); node.name = "mapped"; add(node); const anchor = document.createElement("area"); anchor.target = "mapped"; anchor.href = "javascript:" + run("scriptArea"); add(anchor); anchor.click(); },
  scriptOpen() { const node = frame(); node.name = "opened"; add(node); window.open("javascript:" + run("scriptOpen"), "opened"); },
  scriptForm() { const node = frame(); node.name = "formed"; add(node); const form = document.createElement("form"); form.target = "formed"; form.action = "javascript:" + run("scriptForm"); add(form); form.submit(); },
  link() { const node = document.createElement("link"); node.rel = "preconnect"; node.href = "https://leak.example"; document.head.append(node); const other = document.createElementNS(xhtml, "x:link"); document.head.append(other); box().innerHTML = "<link rel=preconnect href=https://leak.example>"; box().setHTML?.("<link rel=preconnect href=https://leak.example>", { sanitizer: { elements: ["link"], attributes: ["rel", "href"] } }); class Link extends HTMLLinkElement {} customElements.define("x-link-own", Link, { extends: "link" }); document.head.append(new Link()); },
};
for (const [name, attempt] of Object.entries(attempts)) try { attempt(); } catch (error) { console.log(name, String(error)); }
top.postMessage({ probe: "self", rtc: typeof window.RTCPeerConnection + typeof window.XSLTProcessor }, "*");
top.postMessage({ probe: "links", count: [...document.querySelectorAll("*")].filter(node => node instanceof HTMLLinkElement).length }, "*");
`;
export const escapes = `<link rel=preconnect href=https://leak.example><iframe srcdoc="<script>top.postMessage({probe:'static',rtc:typeof RTCPeerConnection+typeof XSLTProcessor},'*')</script>"></iframe><p>Probe</p><script>${attempts}</script>`;
export const tools = `<p id="out"></p><button id="go" onclick="eval('out.textContent=1+1')">Go</button><div id="svg"></div><script>svg.innerHTML="<svg viewBox='0 0 9 9'><linearGradient id='g'/><rect width='9' height='9'/></svg><b onclick=\\"this.textContent='clicked'\\">bold</b>";const added=document.createElement("script");added.textContent="document.body.dataset.added='yes'";document.body.append(added);document.write("<i>written</i>");</script>`;

