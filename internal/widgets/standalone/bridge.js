(() => {
  "use strict";
  const host = parent;
  document.currentScript.remove();
  addEventListener("click", event => {
    const anchor = event.composedPath().find(node => node instanceof Element && node.matches("a[href],area[href]"));
    if (!anchor || event.defaultPrevented) return;
    event.preventDefault();
    const href = anchor.getAttribute("href");
    if (href.startsWith("#")) document.getElementById(href.slice(1))?.scrollIntoView({ block: "nearest" });
    else host.postMessage({ solomonLink: href }, "*");
  });
  addEventListener("submit", event => event.preventDefault());
  const fetch = () => Promise.reject(new TypeError("A saved page has no network access"));
  Object.defineProperty(window, "solomon", { value: Object.freeze({ reply() {}, fetch }) });
})();
