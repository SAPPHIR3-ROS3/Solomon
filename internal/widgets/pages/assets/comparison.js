let overlay = true;

const side = (name, source) => el("div", { class: `side ${name}` },
  source.image ? el("img", { src: source.image, alt: source.label, draggable: "false" }) : frame(source.html, data.css, source.label));
const before = side("before", data.before);
const after = side("after", data.after);
const slider = el("input", { type: "range", min: 0, max: 100, step: 0.1, value: 50, "aria-label": `${data.before.label} / ${data.after.label}` });
const line = el("div", { class: "line" });
const stage = el("div", { class: `stage is-overlay${data.before.image ? " has-images" : ""}`, style: "--split:50%" }, before, after, slider, line);
const layout = el("button", { class: "button", type: "button", title: "Side by side", "aria-label": "Side by side", onclick: () => { overlay = !overlay; update(); } },
  svg("svg", { viewBox: "0 0 24 24", "aria-hidden": "true" }, svg("rect", { x: 3, y: 4, width: 7, height: 16, rx: 1.5 }), svg("rect", { x: 14, y: 4, width: 7, height: 16, rx: 1.5 })));

function fit() {
  const heights = [...stage.querySelectorAll("iframe")].map(view => parseFloat(view.style.height));
  stage.style.minHeight = overlay && heights.length ? `${Math.max(...heights) + 2}px` : "";
}

function update() {
  stage.classList.toggle("is-overlay", overlay);
  stage.classList.toggle("is-split", !overlay);
  layout.setAttribute("aria-pressed", !overlay);
  slider.hidden = line.hidden = !overlay;
  fit();
}

slider.addEventListener("input", () => stage.style.setProperty("--split", `${slider.value}%`));
stage.querySelectorAll("iframe").forEach(view => view.addEventListener("resized", fit));
app.append(el("div", { class: "row bar" }, el("span", {}, data.before.label), layout, el("span", {}, data.after.label)), stage);
update();
