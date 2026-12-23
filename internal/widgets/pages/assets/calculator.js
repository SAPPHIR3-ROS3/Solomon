const values = {};
const inputs = data.inputs.map(input => {
  values[input.name] = input.default;
  const id = `input-${input.name}`;
  const label = el("label", { for: id }, input.label, input.unit ? el("span", { class: "muted" }, input.unit) : null);
  if (input.type === "choice") {
    if (!input.options.some(option => option.value === input.default)) values[input.name] = input.options[0].value;
    const select = el("select", { class: "field", id, onchange: () => { values[input.name] = input.options[select.selectedIndex].value; update(); } },
      input.options.map(option => el("option", { selected: option.value === values[input.name] }, option.label)));
    return el("div", {}, label, select);
  }
  const limits = input.max > input.min ? { min: input.min, max: input.max } : {};
  const number = el("input", { ...limits, class: "field", id, type: "number", step: input.step || "any", value: input.default });
  if (input.type === "number") {
    number.addEventListener("input", () => { values[input.name] = number.valueAsNumber; update(); });
    return el("div", {}, label, number);
  }
  const slider = el("input", { ...limits, type: "range", step: input.step || (input.max - input.min) / 200, value: input.default, "aria-label": input.label });
  values[input.name] = slider.valueAsNumber;
  number.value = slider.value;
  slider.addEventListener("input", () => { number.value = slider.value; values[input.name] = slider.valueAsNumber; update(); });
  number.addEventListener("input", () => { values[input.name] = number.valueAsNumber; if (Number.isFinite(number.valueAsNumber)) slider.value = number.value; update(); });
  return el("div", {}, label, el("div", { class: "pair" }, slider, number));
});

const outputs = data.outputs.map((output, index) => {
  const names = [...data.inputs.map(input => input.name), ...data.outputs.slice(0, index).map(earlier => earlier.name).filter(Boolean)];
  let compute;
  try {
    compute = new Function(...names, ...data.builtins, `"use strict"; return (${output.formula});`);
  } catch (error) {
    compute = () => { throw error; };
  }
  return { output, names, compute, node: el("strong", {}) };
});

function update() {
  const results = {};
  for (const { output, names, compute, node } of outputs) {
    try {
      const raw = Number(compute(...names.map(name => values[name] ?? results[name]), ...data.builtins.map(name => Math[name])));
      if (output.name) results[output.name] = raw;
      node.className = Number.isFinite(raw) ? "" : "failed";
      node.textContent = Number.isFinite(raw) ? withUnit(formatNumber(raw, output.decimals || 2), output.unit) : "—";
    } catch (error) {
      node.className = "failed";
      node.textContent = `${output.formula}: ${error.message}`;
    }
  }
}

function send() {
  const shown = data.inputs.map(input => {
    const option = input.type === "choice" ? input.options.find(candidate => candidate.value === values[input.name])?.label : undefined;
    return `${input.label}: ${option ?? withUnit(String(values[input.name]), input.unit)}`;
  });
  reply([...shown, ...outputs.map(({ output, node }) => `${output.label}: ${node.textContent}`)].join("\n"));
}

app.append(...[lead(), el("div", { class: "panel" },
  el("div", { class: "inputs" }, inputs),
  el("div", { class: "outputs", "aria-live": "polite" },
    outputs.map(({ output, node }) => el("div", {}, el("span", { class: "muted" }, output.label), node)),
    data.submit ? el("div", {}, el("button", { class: "button primary", type: "button", onclick: send }, data.submit)) : null))].filter(Boolean));
update();
