(() => {
  const params = __JOURNEY_PARAMS__;
  performance.setResourceTimingBufferSize(5000);
  const started = performance.timeOrigin;
  const steps = [];
  const gaps = [];
  let lastFrame = performance.now();
  let shellAt = 0;
  const watchFrames = now => { gaps.push([now, now - lastFrame]); lastFrame = now; requestAnimationFrame(watchFrames); };
  requestAnimationFrame(watchFrames);
  const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
  const frame = () => new Promise(resolve => requestAnimationFrame(() => setTimeout(resolve, 0)));
  const all = selector => [...document.querySelectorAll(selector)];
  const byText = (selector, text) => all(selector).find(element => element.textContent.trim().startsWith(text));
  const until = async (check, label, timeout = 6000) => {
    const limit = performance.now() + timeout;
    for (;;) {
      const value = check();
      if (value) return value;
      if (performance.now() > limit) throw new Error(`Timed out: ${label}`);
      await frame();
    }
  };
  const step = async (name, act, check) => {
    await pause(params.settle);
    const from = performance.now();
    act();
    await until(check, name);
    await frame();
    const to = performance.now();
    await pause(params.settle);
    const worst = Math.max(0, ...gaps.filter(([at]) => at >= from).map(([, gap]) => gap));
    steps.push({ name, ms: Math.round((to - from) * 10) / 10, worstFrame: Math.round(worst) });
  };
  new MutationObserver((_, observer) => {
    if (!document.querySelector(".app-shell")) return;
    shellAt = performance.now();
    observer.disconnect();
  }).observe(document, { childList: true, subtree: true });

  const chatRow = title => all(".side-panel-chat").find(element => element.textContent.includes(title));
  const hoverChat = async title => {
    if (!params.hover) return;
    await showPanel();
    chatRow(title)?.dispatchEvent(new PointerEvent("pointerover", { bubbles: true, pointerType: "mouse" }));
    await pause(params.hover);
  };
  const openChat = title => {
    const row = chatRow(title);
    if (!row) throw new Error(`No chat row: ${title}`);
    row.click();
  };
  const visibleChat = () => all(".chat-view").find(view => view.getClientRects().length);
  const chatReady = title => {
    const view = visibleChat();
    return view?.getAttribute("aria-label") === `Chat: ${title}` && view.querySelector(".chat-message");
  };
  const showPanel = async () => {
    if (document.querySelector(".side-panel-chat")) return;
    document.querySelector(".side-panel-toggle").click();
    await until(() => document.querySelector(".side-panel-chat"), "side panel");
  };
  const panelStep = async (name, act, check) => { await showPanel(); await step(name, act, check); };
  const run = async () => {
    await until(() => shellAt, "shell");
    await frame();
    const painted = performance.now();
    const composer = await until(() => all('[contenteditable="true"], textarea').find(element => element.getClientRects().length), "composer");
    const ready = performance.now();
    const boot = {
      shell: Math.round(shellAt), painted: Math.round(painted), ready: Math.round(Math.max(ready, painted)),
      requests: performance.getEntriesByType("resource").length, started,
    };
    if (!composer) throw new Error("No composer");
    if (params.bootOnly) return { boot, steps };
    await pause(1500);
    await step("side panel open", () => document.querySelector(".side-panel-toggle").click(), () => document.querySelector(".side-panel-chat"));
    for (const title of params.chats) {
      await hoverChat(title);
      await panelStep(`chat first: ${title}`, () => openChat(title), () => chatReady(title));
    }
    for (const title of params.chats) await panelStep(`chat again: ${title}`, () => openChat(title), () => chatReady(title));
    await panelStep("side panel close", () => document.querySelector(".side-panel-toggle").click(), () => !document.querySelector(".side-panel"));
    await step("side panel reopen", () => document.querySelector(".side-panel-toggle").click(), () => document.querySelector(".side-panel-chat"));
    await panelStep("active agents open", () => byText(".side-panel-action", "Active agents").click(), () => !visibleChat() && document.querySelector('[class*="active-agents"]'));
    await panelStep("customization open", () => byText(".side-panel-action", "Agents Customization").click(), () => document.querySelector('[class*="customization"]'));
    await panelStep("back to chat", () => openChat(params.chats[0]), () => chatReady(params.chats[0]));
    await step("editor open", () => document.querySelector(".view-switch-editor-icon").closest("button").click(), () => document.querySelector(".editor-page"));
    await step("editor close", () => document.querySelector(".view-switch-agent-icon").closest("button").click(), () => chatReady(params.chats[0]));
    await panelStep("settings open", () => document.querySelector('.side-panel-user [aria-label*="ettings"]').click(), () => document.querySelector(".settings-main")?.childElementCount);
    return { boot, steps };
  };
  const report = result => fetch(`/__benchmark/report?data=${encodeURIComponent(JSON.stringify(result))}`);
  const begin = () => run().then(report, error => report({ error: `${error}`, steps }));
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", begin); else begin();
})();
