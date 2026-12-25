const type = data.type;
const labels = data.labels ?? [];
const series = data.series.map((entry, index) => ({ ...entry, name: entry.name || data.yLabel || data.title || "", color: `var(--series-${index + 1})`, shown: true }));
const horizontal = type === "horizontal";
const continuous = type === "line" || type === "area";
const visible = () => series.filter(entry => entry.shown);
const full = value => withUnit(formatNumber(value, 4), data.unit);
const key = color => el("span", { class: "key", style: `--key:${color}` });
const clip = (text, limit) => text.length > limit ? `${text.slice(0, Math.max(1, limit - 1))}…` : text;
const tip = el("div", { class: "tip", hidden: true, role: "status" });
const plot = el("div", { class: "plot" });

function ticks(low, high, count) {
  if (low === high) high = low + (Math.abs(low) || 1);
  const rough = (high - low) / count;
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = [1, 2, 2.5, 5, 10].map(factor => factor * power).find(candidate => candidate >= rough * 0.999);
  const first = Math.floor(low / step + 1e-9);
  const last = Math.ceil(high / step - 1e-9);
  return Array.from({ length: last - first + 1 }, (_, index) => Number(((first + index) * step).toPrecision(12)));
}

function scale(values) {
  const compact = Math.max(...values.map(Math.abs)) >= 10000;
  return values.map(value => formatNumber(value, 6, compact));
}

function showTip(x, y, title, rows) {
  tip.replaceChildren(...[title ? el("b", {}, title) : null, ...rows.map(([color, name, value]) => el("div", {}, color ? key(color) : null, name ? el("span", {}, name) : null, el("strong", {}, value)))].filter(Boolean));
  tip.hidden = false;
  const left = x + 14 + tip.offsetWidth > plot.clientWidth ? x - 14 - tip.offsetWidth : x + 14;
  tip.style.left = `${Math.max(0, Math.min(left, plot.clientWidth - tip.offsetWidth))}px`;
  tip.style.top = `${Math.max(0, y - tip.offsetHeight / 2)}px`;
}

function bar(along, start, end, thickness, color, rounded) {
  const length = Math.abs(end - start);
  const radius = rounded ? Math.min(4, length, thickness / 2) : 0;
  const forward = end >= start ? 1 : -1;
  const tipEdge = end - forward * radius;
  const path = horizontal
    ? `M${start},${along}H${tipEdge}Q${end},${along} ${end},${along + radius}V${along + thickness - radius}Q${end},${along + thickness} ${tipEdge},${along + thickness}H${start}Z`
    : `M${along},${start}V${tipEdge}Q${along},${end} ${along + radius},${end}H${along + thickness - radius}Q${along + thickness},${end} ${along + thickness},${tipEdge}V${start}Z`;
  return length > 0.2 ? svg("path", { d: path, style: `fill:${color}` }) : null;
}

function interactive(root, count, show, hide, locate) {
  let index = -1;
  const select = next => { index = next; if (index >= 0) show(index); };
  const clear = () => { index = -1; tip.hidden = true; hide(); };
  root.setAttribute("tabindex", "0");
  root.addEventListener("pointermove", event => {
    const box = root.getBoundingClientRect();
    const next = locate(event.clientX - box.left, event.clientY - box.top);
    if (next < 0) clear();
    else select(next);
  });
  root.addEventListener("pointerleave", clear);
  root.addEventListener("blur", clear);
  root.addEventListener("keydown", event => {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
    if (!step) return;
    event.preventDefault();
    select((index + step + count) % count);
  });
}

function drawCategories(width) {
  const shown = visible();
  const stacked = type === "stacked";
  const totals = labels.map((_, index) => shown.reduce((sum, entry) => sum + entry.values[index], 0));
  const values = stacked ? totals : shown.flatMap(entry => entry.values);
  const high = Math.max(...values);
  const least = Math.min(...values);
  const low = !continuous && least < 0 ? least - (Math.max(high, 0) - least) * 0.08 : least;
  const fromZero = !continuous || type === "area" || low <= 0 || low < (high - low) * 2;
  const marks = ticks(fromZero ? Math.min(0, low) : low, fromZero ? Math.max(0, high) : high, 5);
  const texts = scale(marks);
  const longest = Math.max(...labels.map(label => label.length));
  const names = Math.min(longest * 6.6 + 12, width * 0.36);
  const lanes = stacked ? 1 : shown.length;
  const margin = horizontal
    ? { top: 6, right: 46, bottom: data.yLabel || data.unit ? 40 : 24, left: names }
    : { top: data.yLabel || data.unit ? 26 : 12, right: 16, bottom: data.xLabel ? 42 : 26, left: Math.max(...texts.map(text => text.length)) * 6.8 + 12 };
  const height = horizontal ? margin.top + margin.bottom + labels.length * Math.max(26, lanes * 15 + 10) : 300;
  const length = horizontal ? height - margin.top - margin.bottom : width - margin.left - margin.right;
  const slot = length / labels.length;
  const center = index => (horizontal ? margin.top : margin.left) + (continuous && labels.length > 1 ? index * length / (labels.length - 1) : (index + 0.5) * slot);
  const place = value => {
    const ratio = (value - marks[0]) / (marks.at(-1) - marks[0]);
    return horizontal ? margin.left + ratio * (width - margin.left - margin.right) : height - margin.bottom - ratio * (height - margin.top - margin.bottom);
  };
  const root = svg("svg", { viewBox: `0 0 ${width} ${height}`, height, role: "img", "aria-label": data.title || series.map(entry => entry.name).join(", ") });
  marks.forEach((mark, index) => {
    const at = place(mark);
    root.append(horizontal
      ? svg("line", { class: mark === 0 ? "axis" : "grid", x1: at, x2: at, y1: margin.top, y2: height - margin.bottom })
      : svg("line", { class: mark === 0 ? "axis" : "grid", x1: margin.left, x2: width - margin.right, y1: at, y2: at }));
    root.append(horizontal
      ? svg("text", { x: at, y: height - margin.bottom + 16, "text-anchor": "middle" }, texts[index])
      : svg("text", { x: margin.left - 8, y: at + 4, "text-anchor": "end" }, texts[index]));
  });
  const caption = [data.yLabel, data.unit && `(${data.unit})`].filter(Boolean).join(" ");
  if (caption) root.append(horizontal ? svg("text", { x: width - margin.right, y: height - 6, "text-anchor": "end" }, caption) : svg("text", { x: 0, y: 11 }, caption));
  if (data.xLabel && !horizontal) root.append(svg("text", { x: width - margin.right, y: height - 6, "text-anchor": "end" }, data.xLabel));
  const spacing = continuous && labels.length > 1 ? length / (labels.length - 1) : slot;
  const limit = Math.max(4, Math.min(16, Math.floor(spacing / 6.8)));
  const every = horizontal || (!continuous && spacing >= 44) ? 1 : Math.ceil((Math.min(longest, Math.max(limit, 10)) * 6.8 + 12) / spacing);
  labels.forEach((label, index) => {
    if (index % every) return;
    const edge = continuous && labels.length > 1 && every * spacing > 40 ? (index === 0 ? "start" : index === labels.length - 1 ? "end" : "middle") : "middle";
    root.append(horizontal
      ? svg("text", { x: margin.left - 8, y: center(index) + 4, "text-anchor": "end" }, svg("title", {}, label), clip(label, Math.floor((names - 12) / 6.4)))
      : svg("text", { x: center(index), y: height - margin.bottom + 17, "text-anchor": edge }, svg("title", {}, label), clip(label, every > 1 ? Math.max(limit, 10) : limit)));
  });
  const band = svg("rect", { class: "band", visibility: "hidden", ...(horizontal ? { x: 0, width, height: slot } : { y: margin.top, width: slot, height: height - margin.top - margin.bottom }) });
  const cursor = svg("line", { class: "cursor", visibility: "hidden", y1: margin.top, y2: height - margin.bottom });
  const dots = svg("g", { visibility: "hidden" });
  root.append(continuous ? cursor : band);
  if (continuous) {
    shown.forEach(entry => {
      const points = entry.values.map((value, index) => `${center(index)},${place(value)}`);
      if (type === "area") root.append(svg("path", { d: `M${center(0)},${place(0)}L${points.join("L")}L${center(labels.length - 1)},${place(0)}Z`, style: `fill:${entry.color};opacity:.12` }));
      root.append(svg("path", { d: `M${points.join("L")}`, style: `fill:none;stroke:${entry.color};stroke-width:2;stroke-linejoin:round;stroke-linecap:round` }));
      root.append(svg("circle", { class: "dot", r: 4.5, cx: center(labels.length - 1), cy: place(entry.values.at(-1)), style: `fill:${entry.color}` }));
    });
  } else {
    const thickness = Math.max(1, Math.min(24, (slot * 0.76) / lanes - 2));
    labels.forEach((_, index) => {
      let base = 0;
      const start = center(index) - (lanes * (thickness + 2) - 2) / 2;
      const last = stacked ? shown.findLastIndex(entry => entry.values[index] > 0) : -1;
      shown.forEach((entry, lane) => {
        const value = entry.values[index];
        const from = place(base);
        const to = place(base + value);
        const gap = stacked && lane > 0 && base > 0 ? Math.min(2, Math.abs(to - from) / 2) * (horizontal ? 1 : -1) : 0;
        const mark = bar(start + (stacked ? 0 : lane * (thickness + 2)), from + gap, to, thickness, entry.color, !stacked || lane === last);
        if (mark) root.append(mark);
        if (stacked) base += value;
        const text = formatNumber(value, 2, Math.abs(value) >= 10000);
        if (shown.length === 1 && !stacked && (horizontal || text.length * 6.6 < slot)) {
          const outside = value < 0 ? -1 : 1;
          root.append(horizontal
            ? svg("text", { class: "value", x: to + outside * 6, y: center(index) + 4, "text-anchor": outside < 0 ? "end" : "start" }, text)
            : svg("text", { class: "value", x: center(index), y: outside < 0 ? to + 14 : to - 5, "text-anchor": "middle" }, text));
        }
      });
    });
  }
  root.append(dots);
  interactive(root, labels.length, index => {
    const at = center(index);
    if (continuous) {
      cursor.setAttribute("x1", at);
      cursor.setAttribute("x2", at);
      cursor.setAttribute("visibility", "visible");
      dots.replaceChildren(...shown.map(entry => svg("circle", { class: "dot", r: 5, cx: at, cy: place(entry.values[index]), style: `fill:${entry.color}` })));
      dots.setAttribute("visibility", "visible");
    } else {
      band.setAttribute(horizontal ? "y" : "x", at - slot / 2);
      band.setAttribute("visibility", "visible");
    }
    const rows = shown.map(entry => [shown.length > 1 ? entry.color : "", shown.length > 1 ? entry.name : "", full(entry.values[index])]);
    if (stacked && shown.length > 1) rows.push(["", "Σ", full(totals[index])]);
    showTip(horizontal ? width * 0.6 : at, horizontal ? at : margin.top + 50, labels[index], rows);
  }, () => [band, cursor, dots].forEach(node => node.setAttribute("visibility", "hidden")), (x, y) => {
    const offset = (horizontal ? y - margin.top : x - margin.left) / spacing;
    return Math.max(0, Math.min(labels.length - 1, continuous && labels.length > 1 ? Math.round(offset) : Math.floor(offset)));
  });
  plot.replaceChildren(root, tip);
}

function drawScatter(width) {
  const points = visible().flatMap(entry => entry.points.map(([x, y]) => ({ x, y, entry })));
  const xs = ticks(Math.min(...points.map(point => point.x)), Math.max(...points.map(point => point.x)), Math.max(3, Math.floor(width / 110)));
  const ys = ticks(Math.min(...points.map(point => point.y)), Math.max(...points.map(point => point.y)), 5);
  const [columns, rows] = [scale(xs), scale(ys)];
  const height = 320;
  const margin = { top: data.yLabel || data.unit ? 26 : 12, right: 18, bottom: data.xLabel ? 42 : 26, left: Math.max(...rows.map(text => text.length)) * 6.8 + 12 };
  const across = value => margin.left + (value - xs[0]) / (xs.at(-1) - xs[0]) * (width - margin.left - margin.right);
  const up = value => height - margin.bottom - (value - ys[0]) / (ys.at(-1) - ys[0]) * (height - margin.top - margin.bottom);
  const root = svg("svg", { viewBox: `0 0 ${width} ${height}`, height, role: "img", "aria-label": data.title || "" });
  ys.forEach((mark, index) => root.append(svg("line", { class: "grid", x1: margin.left, x2: width - margin.right, y1: up(mark), y2: up(mark) }), svg("text", { x: margin.left - 8, y: up(mark) + 4, "text-anchor": "end" }, rows[index])));
  xs.forEach((mark, index) => root.append(svg("text", { x: across(mark), y: height - margin.bottom + 17, "text-anchor": "middle" }, columns[index])));
  const caption = [data.yLabel, data.unit && `(${data.unit})`].filter(Boolean).join(" ");
  if (caption) root.append(svg("text", { x: 0, y: 11 }, caption));
  if (data.xLabel) root.append(svg("text", { x: width - margin.right, y: height - 6, "text-anchor": "end" }, data.xLabel));
  const spots = points.map(point => [across(point.x), up(point.y)]);
  const marks = points.map((point, index) => svg("circle", { class: "dot", r: 5, cx: spots[index][0], cy: spots[index][1], style: `fill:${point.entry.color}` }));
  root.append(...marks);
  let raised;
  const reset = () => { raised?.setAttribute("r", 5); raised = undefined; };
  interactive(root, points.length, index => {
    reset();
    raised = marks[index];
    raised.setAttribute("r", 7);
    const { x, y, entry } = points[index];
    showTip(across(x), up(y), entry.name, [["", data.xLabel || "x", formatNumber(x, 4)], ["", data.yLabel || "y", full(y)]]);
  }, reset, (x, y) => {
    let [best, distance] = [-1, 28];
    spots.forEach(([left, top], index) => {
      const away = Math.hypot(left - x, top - y);
      if (away < distance) [best, distance] = [index, away];
    });
    return best;
  });
  plot.replaceChildren(root, tip);
}

function drawPie() {
  const values = series[0].values;
  const total = values.reduce((sum, value) => sum + value, 0);
  const share = value => `${formatNumber(value / total * 100, 1)}%`;
  const colors = values.map((_, index) => `var(--series-${index + 1})`);
  const point = (angle, radius) => `${115 + radius * Math.sin(angle)},${115 - radius * Math.cos(angle)}`;
  let angle = 0;
  const slices = values.map((value, index) => {
    const start = angle;
    const sweep = value / total * Math.PI * 2;
    angle += sweep;
    if (!value) return null;
    if (value === total) return svg("circle", { cx: 115, cy: 115, r: 85, style: `fill:none;stroke:${colors[index]};stroke-width:40` });
    const large = sweep > Math.PI ? 1 : 0;
    return svg("path", { d: `M${point(start, 105)}A105,105 0 ${large} 1 ${point(angle, 105)}L${point(angle, 65)}A65,65 0 ${large} 0 ${point(start, 65)}Z`, style: `fill:${colors[index]};stroke:var(--color-canvas);stroke-width:2` });
  });
  const root = svg("svg", { viewBox: "0 0 230 230", role: "img", "aria-label": data.title || "" }, slices);
  const middle = angle => [115 + 85 * Math.sin(angle), 115 - 85 * Math.cos(angle)];
  interactive(root, values.length, index => {
    slices.forEach((slice, other) => slice && (slice.style.opacity = other === index ? 1 : 0.45));
    const before = values.slice(0, index).reduce((sum, value) => sum + value, 0);
    const [x, y] = middle((before + values[index] / 2) / total * Math.PI * 2);
    const [box, area] = [root.getBoundingClientRect(), plot.getBoundingClientRect()];
    showTip(box.left - area.left + x, box.top - area.top + y, labels[index], [["", share(values[index]), full(values[index])]]);
  }, () => slices.forEach(slice => slice && (slice.style.opacity = 1)), (x, y) => {
    const radius = Math.hypot(x - 115, y - 115);
    if (radius < 55 || radius > 112) return -1;
    let turn = Math.atan2(x - 115, 115 - y);
    if (turn < 0) turn += Math.PI * 2;
    let reached = 0;
    return values.findIndex(value => turn <= (reached += value) / total * Math.PI * 2);
  });
  const legend = el("div", { class: "legend" }, labels.map((label, index) => el("span", { class: "item" }, key(colors[index]), label, el("strong", {}, share(values[index])))));
  plot.replaceChildren(el("div", { class: "pie" }, root, legend), tip);
}

function draw() {
  const width = plot.clientWidth;
  plot.drawnWidth = width;
  tip.hidden = true;
  if (!width) return;
  if (type === "pie") drawPie();
  else if (type === "scatter") drawScatter(width);
  else drawCategories(width);
}

function table() {
  const details = el("details", { ontoggle: () => {
    if (details.open && details.childElementCount === 1) details.append(tableBody());
  } }, el("summary", {}, "Data"));
  return details;
}

function tableBody() {
  const heads = type === "scatter" ? ["", data.xLabel || "x", data.yLabel || "y"] : [data.xLabel || "", ...series.map(entry => entry.name)];
  const rows = type === "scatter"
    ? series.flatMap(entry => entry.points.map(([x, y]) => [entry.name, formatNumber(x, 4), full(y)]))
    : labels.map((label, index) => [label, ...series.map(entry => full(entry.values[index]))]);
  return el("div", { class: "table" }, el("table", {},
    el("thead", {}, el("tr", {}, heads.map(head => el("th", { scope: "col" }, head)))),
    el("tbody", {}, rows.map(cells => el("tr", {}, cells.map(cell => el("td", {}, cell)))))));
}

const legend = series.length > 1 ? el("div", { class: "row legend" }, series.map(entry => {
  const toggle = el("button", { type: "button", "aria-pressed": "true", onclick: () => {
    if (entry.shown && visible().length === 1) return;
    entry.shown = !entry.shown;
    toggle.setAttribute("aria-pressed", entry.shown);
    draw();
  } }, key(entry.color), entry.name);
  return toggle;
})) : null;
app.append(...[lead(), legend, plot, table()].filter(Boolean));
new ResizeObserver(() => { if (plot.clientWidth !== plot.drawnWidth) draw(); }).observe(plot);
draw();
