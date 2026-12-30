(() => {
  "use strict";
  const source = document.currentScript.textContent;
  const apply = Reflect.apply;
  const define = Object.defineProperty;
  const describe = Object.getOwnPropertyDescriptor;
  const { indexOf, replace, slice, startsWith, toLowerCase } = String.prototype;
  const blocked = /<(\/?(?:[^\s<>\/:]*:)?)(i?frame|link)(?=[\s\/>]|$)/gi;
  const scriptURL = /^[\x00-\x20]*j[\t\n\r]*a[\t\n\r]*v[\t\n\r]*a[\t\n\r]*s[\t\n\r]*c[\t\n\r]*r[\t\n\r]*i[\t\n\r]*p[\t\n\r]*t[\t\n\r]*:/gi;
  const shadowMode = /shadowrootmode/gi;
  for (const pattern of [blocked, scriptURL, shadowMode]) {
    for (const [name, value] of [["exec", pattern.exec], ["flags", "gi"], ["global", true], ["unicode", false], [Symbol.replace, pattern[Symbol.replace]]]) define(pattern, name, { value });
  }
  const clean = html => apply(replace, apply(replace, "" + html, [blocked, "<$1x-$2"]), [shadowMode, "shadowrootmode=open x-mode"]);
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
  for (const [name, end] of [["write", ""], ["writeln", "\n"]]) {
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

  // WebKit connects to the address of a link that it then refuses to open, so the
  // default action of every click on a link is cancelled, also outside the document.
  const eventValue = name => describe(Event.prototype, name).get;
  const [eventType, bubbles, cancelable, isPrevented] = ["type", "bubbles", "cancelable", "defaultPrevented"].map(eventValue);
  const { composedPath, initEvent, preventDefault } = Event.prototype;
  const elementName = describe(Element.prototype, "localName").get;
  const getRootNode = Node.prototype.getRootNode;
  const listen = EventTarget.prototype.addEventListener;
  const read = (method, self) => { try { return apply(method, self, []); } catch { return null; } };
  const isClick = event => { const type = read(eventType, event); return type === "click" || type === "auxclick"; };
  const hasLink = event => {
    const nodes = apply(composedPath, event, []);
    for (let index = 0; index < nodes.length; index += 1) {
      const name = read(elementName, nodes[index]);
      if (name === "a" || name === "area") return true;
    }
    return false;
  };
  const cancel = event => { apply(preventDefault, event, []); return apply(isPrevented, event, []); };
  const watch = root => {
    const begin = event => { if (!apply(bubbles, event, []) && hasLink(event)) cancel(event); };
    const finish = event => { if (hasLink(event)) cancel(event); };
    for (const type of ["click", "auxclick"]) {
      apply(listen, root, [type, begin, true]);
      apply(listen, root, [type, finish]);
    }
  };
  const watched = new WeakSet();
  const { add, has } = WeakSet.prototype;
  const watchRoot = node => {
    const root = read(getRootNode, node);
    if (!root || root === document || apply(has, watched, [root])) return;
    apply(add, watched, [root]);
    watch(root);
  };
  watch(window);
  const canStop = event => !isClick(event) || !hasLink(event) || cancel(event);
  for (const name of ["stopPropagation", "stopImmediatePropagation"]) wrapCall(Event.prototype, name, (native, self) => { if (canStop(self)) apply(native, self, []); });
  wrapValue(Event.prototype, "cancelBubble", (value, self) => value && canStop(self));
  wrapCall(EventTarget.prototype, "dispatchEvent", (native, self, args) => {
    const event = args[0];
    if (isClick(event)) {
      if (!apply(cancelable, event, [])) apply(initEvent, event, [apply(eventType, event, []), apply(bubbles, event, []), true]);
      watchRoot(self);
    }
    return apply(native, self, args);
  });
  wrapCall(HTMLElement.prototype, "click", (native, self) => { watchRoot(self); return apply(native, self, []); });
  wrapCall(Element.prototype, "attachShadow", (native, self, args) => apply(native, self, [{ ...args[0], mode: "open" }]));
  wrapCall(Document.prototype, "open", (native, self) => self);

  window.trustedTypes?.createPolicy("default", {
    createHTML: (html, type, sink) => apply(indexOf, "" + sink, ["srcdoc"]) >= 0 ? guarded(html) : clean(html),
    createScript: script => script,
    createScriptURL: url => url,
  });
})();
