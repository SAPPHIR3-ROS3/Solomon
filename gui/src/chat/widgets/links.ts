// WebKit connects to the address of a link that it then refuses to open, so the
// default action of every click on a link is cancelled, also outside the document.
export const LINK_GUARD = `  const eventValue = name => describe(Event.prototype, name).get;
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
`;
