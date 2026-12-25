import asciiBanner from "../../../internal/logo/logo.txt?raw";
import asciiColors from "../../../internal/logo/colors.txt?raw";

const asciiColorRows = asciiColors.trim().split(/\r?\n/).map((row) => row.trim().split(/\s+/));

const escaped: Record<string, string> = { " ": "&nbsp;", "&": "&amp;", "<": "&lt;", ">": "&gt;" };

function bannerMarkup() {
  return asciiBanner.trimEnd().split(/\r?\n/).map((line, rowIndex) => {
    const colors = asciiColorRows[rowIndex] ?? [];
    const cells = line.padEnd(Math.max(line.length, colors.length), " ").matchAll(/([ \u2800]+)|[^]/gu);
    const markup = Array.from(cells, ({ 0: character, 1: blank, index }) => blank
      ? `<span class="welcome-ascii-cell" style="width:${blank.length}em">&nbsp;</span>`
      : `<span class="welcome-ascii-cell" style="color:${logoColor(colors[index] ?? "000000")}">${escaped[character] ?? character}</span>`);
    return `<span class="welcome-ascii-row">${markup.join("")}</span>`;
  }).join("");
}

// The artwork never changes, so its hundreds of cells are parsed as one string.
let markup: { __html: string } | undefined;

// Its rows have a fixed height, so measuring it does not need the artwork.
export function AsciiBannerSpace() {
  return <pre className="welcome-ascii-banner">{asciiColorRows.map((_, row) => <span className="welcome-ascii-row" key={row} />)}</pre>;
}

export function AsciiBanner() {
  return <pre className="welcome-ascii-banner" aria-hidden="true" dangerouslySetInnerHTML={markup ??= { __html: bannerMarkup() }} />;
}

function logoColor(hex: string) {
  const channels = [0, 2, 4].map((offset) => Number.parseInt(hex.slice(offset, offset + 2), 16) / 255);
  const [red, green, blue] = channels;
  const max = Math.max(red, green, blue);
  const min = Math.min(red, green, blue);
  let lightness = (max + min) / 2;
  let hue = 0;
  let saturation = 0;
  if (max !== min) {
    const delta = max - min;
    saturation = delta / (lightness > 0.5 ? 2 - max - min : max + min);
    if (max === red) hue = ((green - blue) / delta + (blue > green ? 6 : 0)) / 6;
    else if (max === green) hue = ((blue - red) / delta + 2) / 6;
    else hue = ((red - green) / delta + 4) / 6;
  }
  saturation = Math.min(1, saturation * 1.38);
  if (saturation >= 0.05 && hue >= 0.065 && hue <= 0.23) {
    saturation = Math.min(1, saturation * 1.48);
    lightness = Math.min(0.94, lightness + (1 - lightness) * 0.11);
  }
  const hueChannel = (p: number, q: number, t: number) => {
    if (t < 0) t += 1;
    if (t > 1) t -= 1;
    if (t < 1 / 6) return p + (q - p) * 6 * t;
    if (t < 1 / 2) return q;
    if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
    return p;
  };
  const q = lightness < 0.5 ? lightness * (1 + saturation) : lightness + saturation - lightness * saturation;
  const p = 2 * lightness - q;
  const rgb = saturation === 0
    ? [lightness, lightness, lightness]
    : [hueChannel(p, q, hue + 1 / 3), hueChannel(p, q, hue), hueChannel(p, q, hue - 1 / 3)];
  const enhanced = rgb.map((channel) => Math.max(0, Math.min(255, Math.round(128 + 1.14 * (Math.round(channel * 255) - 128)))));
  return `rgb(${enhanced.join(" ")})`;
}
