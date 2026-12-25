const button = (page, name, exact = true) => page.getByRole("button", { name, exact }).locator("visible=true").first();
const visibleChat = page => page.locator(".chat-view:visible").first();
// Clicking from the page keeps the locator engine out of the measured script time.
const click = async (page, selector, label = "") => {
  await page.waitForFunction(([selector, label]) => {
    const element = [...document.querySelectorAll(selector)].find(item => item.getClientRects().length && item.textContent.toLowerCase().includes(label));
    element?.click();
    return Boolean(element);
  }, [selector, label], { polling: 100 });
};
const present = (page, selector) => page.waitForFunction(selector => [...document.querySelectorAll(selector)].some(item => item.getClientRects().length), selector, { polling: 100 });

async function sidePanel(page) {
  if (await page.evaluate(() => [...document.querySelectorAll(".side-panel-chat")].some(item => item.getClientRects().length))) return;
  await click(page, ".side-panel-toggle");
  await present(page, ".side-panel-chat");
}

async function searchChat(page, { title }) {
  await sidePanel(page);
  await click(page, ".side-panel button", "search");
  await present(page, ".thread-search input");
  await page.evaluate(() => document.querySelector(".thread-search input").focus());
  await page.keyboard.insertText(title);
  await present(page, ".thread-search .side-panel-action");
}

async function openChat(page, { title }) {
  await click(page, ".thread-search .side-panel-action");
  await page.waitForFunction(title => [...document.querySelectorAll(".chat-view")].some(view => view.getClientRects().length && view.ariaLabel.includes(title) && view.querySelector(".chat-message")), title, { polling: 100 });
}

// Every step ends in a state that can be compared between two builds.
export function steps(chats, files) {
  const list = [
    { name: "side panel", act: sidePanel },
  ];
  for (const chat of chats) {
    const label = chat.title.slice(0, 24);
    list.push(
      { name: `search ${label}`, act: page => searchChat(page, chat) },
      { name: `chat ${label}`, act: page => openChat(page, chat) },
      { name: `tools ${label}`, optional: true, act: async page => {
        await page.evaluate(() => {
          const view = [...document.querySelectorAll(".chat-view")].find(view => view.getClientRects().length);
          for (const toggle of [...view.querySelectorAll('.chat-tool-collapse-all[aria-expanded="false"]')].slice(-4).reverse()) toggle.click();
        });
      } },
      { name: `cards ${label}`, optional: true, act: page => page.evaluate(() => {
        const view = [...document.querySelectorAll(".chat-view")].find(view => view.getClientRects().length);
        for (const summary of [...view.querySelectorAll(".chat-tool-card summary")].filter(element => element.getClientRects().length).slice(-6)) summary.click();
      }) },
      { name: `results ${label}`, optional: true, act: page => page.evaluate(() => {
        const view = [...document.querySelectorAll(".chat-view")].find(view => view.getClientRects().length);
        const toggles = view.querySelectorAll('.chat-tool-card details[open] button[aria-expanded="false"], .chat-reasoning.is-collapsed[role="button"]');
        for (const toggle of [...toggles].filter(element => element.getClientRects().length).slice(-8)) toggle.click();
      }) },
      { name: `typing ${label}`, act: async page => { await page.evaluate(() => [...document.querySelectorAll(".chat-view textarea")].find(input => input.getClientRects().length).focus()); await page.keyboard.type("benchmark typing", { delay: 15 }); } },
      { name: `earlier ${label}`, optional: true, act: page => page.evaluate(() => {
        const view = [...document.querySelectorAll(".chat-view")].find(view => view.getClientRects().length);
        view.querySelector(".chat-load-earlier")?.click(); }) },
    );
  }
  list.push(
    ...(chats.length ? [{ name: "changed files", optional: true, act: async page => {
      const chat = chats.find(chat => chat.files) ?? chats[0];
      await searchChat(page, chat);
      await openChat(page, chat);
      await visibleChat(page).locator(".file-changes-header").last().click({ timeout: 3000 });
    } }] : []),
    { name: "model menu", act: page => button(page, /select model/i, false).click(), after: page => page.keyboard.press("Escape") },
    { name: "files panel", act: page => click(page, ".right-side-panel-toggle") },
    { name: "history panel", act: page => page.getByRole("tab", { name: "Git history" }).click() },
    { name: "research panel", act: page => page.getByRole("tab", { name: "Deep research" }).click(), after: page => click(page, ".right-side-panel-toggle") },
    { name: "editor", act: page => page.locator(".view-switch-editor-icon").click() },
    ...files.map(file => ({ name: `editor ${file}`, act: async page => {
      await page.locator(".editor-page").getByRole("button", { name: file }).first().click();
      await page.waitForFunction(() => document.querySelector(".editor-page .cm-content, .editor-page .markdown-content, .editor-page article"));
    } })),
    { name: "agent view", act: page => page.locator(".view-switch-agent-icon").click() },
    { name: "active agents", before: sidePanel, act: page => page.getByRole("button", { name: /active agents/i }).first().click() },
    { name: "customization", before: sidePanel, act: page => page.getByRole("button", { name: /customiz/i }).first().click() },
  );
  for (const tab of ["Skills", "MCPs", "Subagents", "Prompts"]) list.push({ name: `customization ${tab}`, optional: true, act: page => page.getByRole("tab", { name: new RegExp(tab, "i") }).first().click({ timeout: 2000 }) });
  list.push({ name: "settings", before: sidePanel, act: page => button(page, "User settings").click() });
  for (const section of ["Projects", "Chat", "Models", "Network", "Access", "Programming Languages", "Advanced", "Docs", "Licenses"]) {
    list.push({ name: `settings ${section}`, act: page => page.locator(".settings-navigation, .settings-sidebar").getByRole("button", { name: section, exact: true }).first().click() });
  }
  return list;
}
