const single = data.variants.length === 1;
const wanted = data.width || 240;
const cards = data.variants.map(variant => {
  const view = frame(variant.html, data.css, variant.name);
  if (data.width) view.style.width = `${data.width}px`;
  const choose = single && !data.choose ? null : el("button", { class: "button primary", type: "button", onclick: () => reply(data.title ? `${data.title}: ${variant.name}` : variant.name) }, data.choose || "Choose");
  return el("article", { class: "variant" },
    el("header", {}, el("b", {}, variant.name), choose),
    el("div", { class: `screen${data.width ? " is-fixed" : ""}` }, view),
    variant.notes ? el("p", { class: "notes" }, variant.notes) : null);
});
const list = el("div", { class: "variants", style: `--variant-width:${wanted}px` }, cards);

if (single) app.append(list);
else {
  let active = 0;
  let grid = innerWidth >= Math.min(data.variants.length, 2) * (wanted + 16) + 24;
  const tabs = data.variants.map((variant, index) => el("button", { class: "button", type: "button", onclick: () => { active = index; grid = false; update(); } }, variant.name));
  const layout = el("button", { class: "button layout", type: "button", title: "Side by side", "aria-label": "Side by side", onclick: () => { grid = !grid; update(); } },
    svg("svg", { viewBox: "0 0 24 24", "aria-hidden": "true" }, svg("rect", { x: 3, y: 4, width: 7, height: 16, rx: 1.5 }), svg("rect", { x: 14, y: 4, width: 7, height: 16, rx: 1.5 })));
  const update = () => {
    list.classList.toggle("is-grid", grid);
    layout.setAttribute("aria-pressed", grid);
    cards.forEach((card, index) => { card.hidden = !grid && index !== active; });
    tabs.forEach((tab, index) => tab.setAttribute("aria-pressed", !grid && index === active));
  };
  app.append(el("div", { class: "row toolbar" }, tabs, layout), list);
  update();
}
