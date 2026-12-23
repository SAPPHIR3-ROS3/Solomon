const quick = data.fields.length === 1 && data.fields[0].type === "choice" && !data.submit;

const optionBody = option => el("span", {}, el("b", {}, option.label), option.description ? el("small", {}, option.description) : null);

function choiceControl(field, name) {
  if (field.options.length > 12 && field.type === "choice") {
    const select = el("select", { class: "field", name, required: field.required, "aria-label": field.label },
      el("option", { value: "" }, field.placeholder || "—"),
      field.options.map(option => el("option", { value: option.label, selected: option.label === field.default }, option.label)));
    return { node: select, read: () => select.value };
  }
  const type = field.type === "multi" ? "checkbox" : "radio";
  const defaults = field.type === "multi" ? (field.default ?? "").split(",").map(value => value.trim()) : [field.default];
  const inputs = field.options.map(option => el("input", { type, name, value: option.label, checked: defaults.includes(option.label), required: type === "radio" && field.required }));
  const node = el("div", { class: "options" }, field.options.map((option, index) => el("label", { class: "option" }, inputs[index], optionBody(option))));
  const read = () => inputs.filter(input => input.checked).map(input => input.value).join(", ");
  if (type === "checkbox" && field.required) {
    const check = () => inputs[0].setCustomValidity(read() ? "" : field.label);
    node.addEventListener("change", check);
    check();
  }
  return { node, read };
}

function control(field, name) {
  const common = { class: "field", name, required: field.required, placeholder: field.placeholder, "aria-label": field.label };
  const limits = { step: field.step || "any", min: field.max > field.min ? field.min : undefined, max: field.max > field.min ? field.max : undefined };
  if (field.type === "choice" || field.type === "multi") return choiceControl(field, name);
  if (field.type === "longtext") {
    const node = el("textarea", common, field.default ?? "");
    return { node, read: () => node.value.trim() };
  }
  if (field.type === "range") {
    const input = el("input", { type: "range", name, min: field.min ?? 0, max: field.max, step: field.step || "any", value: field.default ?? field.min ?? 0, "aria-label": field.label });
    const shown = () => String(Number(Number(input.value).toFixed(4)));
    const output = el("output", {}, shown());
    input.addEventListener("input", () => { output.textContent = shown(); });
    return { node: el("div", { class: "slider" }, input, output), read: shown };
  }
  if (field.type === "toggle") {
    const input = el("input", { type: "checkbox", name, checked: ["true", "on", "yes", "1"].includes((field.default ?? "").toLowerCase()) });
    return { node: el("label", { class: "toggle" }, input, field.label), read: () => input.checked ? "✓" : "✗", labelled: true };
  }
  const node = el("input", { ...common, ...(field.type === "number" ? limits : {}), type: field.type, value: field.default ?? (field.type === "color" ? "#3b8fd1" : undefined) });
  return { node, read: () => node.value.trim() };
}

if (quick) {
  const [field] = data.fields;
  app.append(...[lead(), el("fieldset", {},
    el("legend", { class: "label" }, field.label),
    field.help ? el("p", { class: "help" }, field.help) : null,
    el("div", { class: "options" }, field.options.map(option => el("button", { class: "option", type: "button", onclick: () => reply(`${field.label}: ${option.label}`) }, optionBody(option)))))].filter(Boolean));
} else {
  const controls = data.fields.map((field, index) => ({ field, ...control(field, `field${index}`) }));
  const submit = event => {
    event.preventDefault();
    const lines = controls.map(({ field, read }) => [field.label, read()]).filter(([, value]) => value).map(([label, value]) => `${label}: ${value}`);
    if (lines.length) reply(lines.join("\n"));
  };
  app.append(...[lead(), el("form", { onsubmit: submit },
    controls.map(({ field, node, labelled }) => el("fieldset", {},
      labelled ? null : el("legend", { class: "label" }, field.label, field.required ? el("span", { class: "required" }, " *") : null),
      field.help ? el("p", { class: "help" }, field.help) : null,
      node)),
    el("div", {}, el("button", { class: "button primary", type: "submit" }, data.submit || "OK")))].filter(Boolean));
}
