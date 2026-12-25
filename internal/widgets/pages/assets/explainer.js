let current = 0;

function visual(html) {
  const host = el("div", { class: "visual" });
  const root = host.attachShadow({ mode: "open" });
  root.innerHTML = `<style>svg{display:block;max-width:100%;height:auto;margin:auto}</style><style></style>${html}`;
  root.querySelectorAll("style")[1].textContent = data.css ?? "";
  return host;
}

const content = step => [
  el("h2", {}, step.title),
  step.text ? el("p", {}, step.text) : null,
  step.html ? visual(step.html) : null,
  step.code ? el("pre", {}, el("code", {}, step.code)) : null].filter(Boolean);
const steps = data.steps.map(step => el("section", { class: "step", "aria-label": step.title }));
const go = index => { current = Math.max(0, Math.min(steps.length - 1, index)); update(); };
const previous = el("button", { class: "button", type: "button", "aria-label": "Previous step", onclick: () => go(current - 1) }, "←");
const next = el("button", { class: "button", type: "button", "aria-label": "Next step", onclick: () => go(current + 1) }, "→");
const dots = data.steps.map((step, index) => el("button", { type: "button", title: step.title, "aria-label": `${index + 1}. ${step.title}`, onclick: () => go(index) }));
const count = el("span", { class: "count", "aria-live": "polite" });

function update() {
  if (!steps[current].hasChildNodes()) steps[current].append(...content(data.steps[current]));
  steps.forEach((step, index) => { step.hidden = index !== current; });
  dots.forEach((dot, index) => {
    dot.classList.toggle("is-done", index < current);
    if (index === current) dot.setAttribute("aria-current", "step");
    else dot.removeAttribute("aria-current");
  });
  previous.disabled = current === 0;
  next.disabled = current === steps.length - 1;
  count.textContent = `${current + 1} / ${steps.length}`;
}

addEventListener("keydown", event => {
  if (event.key === "ArrowRight") go(current + 1);
  else if (event.key === "ArrowLeft") go(current - 1);
});
app.append(el("nav", { class: "row controls" }, previous, el("div", { class: "dots" }, dots), next, count), ...steps);
update();
