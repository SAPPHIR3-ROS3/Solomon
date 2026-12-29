import { LINK_GUARD } from "./links";

const BLOCKED = /<(\/?(?:[^\s<>\/:]*:)?)(i?frame|link)(?=[\s\/>]|$)/gi;
const SCRIPT_URL = new RegExp(`^[\\x00-\\x20]*${[..."javascript:"].join("[\\t\\n\\r]*")}`, "gi");
const SHADOW_MODE = /shadowrootmode/gi;
const OPEN_SHADOW = "shadowrootmode=open x-mode";

export const GUARD_POLICY = ["require-trusted-types-for 'script'", "trusted-types default"];

export function withoutEscapes(page: string): string {
  return page.replace(BLOCKED, "<$1x-$2").replace(SHADOW_MODE, OPEN_SHADOW);
}

export const GUARD = `(() => {
  "use strict";
  const source = document.currentScript.textContent;
  const apply = Reflect.apply;
  const define = Object.defineProperty;
  const describe = Object.getOwnPropertyDescriptor;
  const { indexOf, replace, slice, startsWith, toLowerCase } = String.prototype;
  const blocked = ${BLOCKED};
  const scriptURL = ${SCRIPT_URL};
  const shadowMode = ${SHADOW_MODE};
  for (const pattern of [blocked, scriptURL, shadowMode]) {
    for (const [name, value] of [["exec", pattern.exec], ["flags", "gi"], ["global", true], ["unicode", false], [Symbol.replace, pattern[Symbol.replace]]]) define(pattern, name, { value });
  }
  const clean = html => apply(replace, apply(replace, "" + html, [blocked, "<$1x-$2"]), [shadowMode, "${OPEN_SHADOW}"]);
  const opening = "<!doctype html><scr" + "ipt>" + source + "</scr" + "ipt>";
  const guarded = html => {
    const text = "" + html;
    return opening + clean(apply(startsWith, text, [opening]) ? apply(slice, text, [opening.length]) : text);
  };
  const address = url => apply(replace, "" + url, [scriptURL, "about:blank#"]);
  const attributeChange = name => name === "srcdoc" ? guarded : name === "src" ? address : null;
  const localName = name => apply(toLowerCase, apply(slice, name, [apply(indexOf, name, [":"]) + 1]), []);
  const wrapCall = (owner, name, run) => {
    const own = owner && describe(owner, name);
    if (typeof own?.value === "function") define(owner, name, { ...own, value(...args) { return run(own.value, this, args); } });
  };
  const wrapValue = (owner, name, change) => {
    const own = owner && describe(owner, name);
    if (own?.set) define(owner, name, { ...own, set(value) { apply(own.set, this, [change(value, this)]); } });
  };

  for (const name of Object.getOwnPropertyNames(window)) if (/^(?:webkit|moz)?RTC|^(?:MediaMetadata|XSLTProcessor)$/.test(name)) delete window[name];

  const insertHTML = Element.prototype.insertAdjacentHTML;
  for (const owner of [Element.prototype, ShadowRoot.prototype, Document]) {
    for (const name of Object.getOwnPropertyNames(owner)) {
      if (/^stream.*HTML/i.test(name)) delete owner[name];
      else if (/^(?!get).*HTML(?:Unsafe)?$/.test(name)) {
        const index = name === "insertAdjacentHTML" ? 1 : 0;
        wrapValue(owner, name, value => value === null ? "" : clean(value));
        wrapCall(owner, name, (native, self, args) => { if (args.length > index) args[index] = clean(args[index]); return apply(native, self, args); });
      }
    }
  }
  wrapCall(Range.prototype, "createContextualFragment", (native, self, args) => apply(native, self, [clean(args[0])]));
  wrapCall(DOMParser.prototype, "parseFromString", (native, self, args) => {
    const text = clean(args[0]);
    const type = "" + args[1];
    if (type !== "text/html" && apply(indexOf, text, ["<!ENTITY"]) >= 0) throw new TypeError("XML entities are not available in widgets");
    return apply(native, self, [text, type]);
  });
  const executing = describe(Document.prototype, "currentScript").get;
  const body = describe(Document.prototype, "body").get;
  for (const [name, end] of [["write", ""], ["writeln", "\\n"]]) {
    wrapCall(Document.prototype, name, (native, self, args) => {
      let text = "";
      for (let index = 0; index < args.length; index += 1) text += args[index];
      const script = apply(executing, self, []);
      const target = script ?? apply(body, self, []);
      if (target) apply(insertHTML, target, [script ? "beforebegin" : "beforeend", clean(text + end)]);
    });
  }
  wrapCall(Document.prototype, "execCommand", (native, self, args) => apply(native, self, args.length > 2 ? [args[0], args[1], clean(args[2])] : args));

  wrapCall(Document.prototype, "createElement", (native, self, args) => {
    if (args.length) args[0] = "" + args[0];
    if (args.length && localName(args[0]) === "link") args[0] = "x-link";
    return apply(native, self, args);
  });
  wrapCall(Document.prototype, "createElementNS", (native, self, args) => {
    if (args.length > 1) args[1] = "" + args[1];
    if (args.length > 1 && localName(args[1]) === "link") args[1] = "x-link";
    return apply(native, self, args);
  });
  wrapCall(CustomElementRegistry.prototype, "define", (native, self, args) => apply(native, self, [args[0], args[1]]));

  const nodeType = describe(Node.prototype, "nodeType").get;
  const attributeName = describe(Attr.prototype, "localName").get;
  const attributeValue = describe(Attr.prototype, "value");
  const changeOf = attribute => attributeChange(localName(apply(attributeName, attribute, [])));
  wrapValue(HTMLIFrameElement.prototype, "srcdoc", guarded);
  for (const owner of [HTMLIFrameElement.prototype, HTMLFrameElement.prototype]) wrapValue(owner, "src", address);
  wrapValue(Attr.prototype, "value", (value, self) => changeOf(self)?.(value) ?? value);
  for (const name of ["nodeValue", "textContent"]) wrapValue(Node.prototype, name, (value, self) => apply(nodeType, self, []) === 2 ? changeOf(self)?.(value) ?? value : value);
  for (const [name, position] of [["setAttribute", 0], ["setAttributeNS", 1]]) {
    wrapCall(Element.prototype, name, (native, self, args) => {
      if (args.length > position + 1) {
        args[position] = "" + args[position];
        const change = attributeChange(localName(args[position]));
        if (change) args[position + 1] = change(args[position + 1]);
      }
      return apply(native, self, args);
    });
  }
  for (const [owner, names] of [[Element.prototype, ["setAttributeNode", "setAttributeNodeNS"]], [NamedNodeMap.prototype, ["setNamedItem", "setNamedItemNS"]]]) {
    for (const name of names) {
      wrapCall(owner, name, (native, self, args) => {
        const attribute = args[0];
        const change = changeOf(attribute);
        if (change) apply(attributeValue.set, attribute, [change(apply(attributeValue.get, attribute, []))]);
        return apply(native, self, [attribute]);
      });
    }
  }

${LINK_GUARD}
  window.trustedTypes?.createPolicy("default", {
    createHTML: (html, type, sink) => apply(indexOf, "" + sink, ["srcdoc"]) >= 0 ? guarded(html) : clean(html),
    createScript: script => script,
    createScriptURL: url => url,
  });
})();`;
