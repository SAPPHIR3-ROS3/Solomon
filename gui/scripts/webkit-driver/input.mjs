const keyNames = { ArrowLeft: "Left", ArrowRight: "Right", ArrowUp: "Up", ArrowDown: "Down", Backspace: "BackSpace", Enter: "Return", Space: "space" };
const modifierNames = new Set(["Shift", "Control", "Alt"]);

export function createInput({ request, run, waitFor }) {
  async function press(shortcut) {
    const parts = shortcut.length === 1 ? [shortcut] : shortcut.split("+");
    const key = parts.pop();
    const modifiers = parts.filter(part => modifierNames.has(part));
    if (key.length === 1 && key !== key.toLowerCase()) modifiers.push("Shift");
    const before = await run("(window.__driverKeyups ??= (addEventListener('keyup', () => window.__driverKeyups++, true), 0))");
    await request("key", { key: keyNames[key] ?? key, modifiers });
    await waitFor("window.__driverKeyups > " + before);
  }

  function locator(selector) {
    const all = "[...document.querySelectorAll(" + JSON.stringify(selector) + ")]";
    const evaluate = async (fn, arg) => {
      await waitFor(all + ".length > 0");
      return run("(" + fn.toString() + ")(" + all + "[0], " + (JSON.stringify(arg) ?? "undefined") + ")");
    };
    const focus = () => evaluate(element => { element.focus(); });
    const self = {
      evaluate,
      focus,
      first: () => self,
      count: () => run(all + ".length"),
      waitFor: ({ state = "visible" } = {}) => waitFor(state === "detached" ? all + ".length === 0" : all + "[0]?.getClientRects().length > 0"),
      textContent: () => evaluate(element => element.textContent),
      inputValue: () => evaluate(element => element.value),
      getAttribute: name => evaluate((element, name) => element.getAttribute(name), name),
      boundingBox: () => evaluate(element => { const { x, y, width, height } = element.getBoundingClientRect(); return { x, y, width, height }; }),
      click: () => evaluate(element => { element.click(); }),
      dispatchEvent: type => evaluate((element, type) => { element.dispatchEvent(new Event(type, { bubbles: true, cancelable: true })); }, type),
      fill: text => evaluate((element, text) => {
        element.focus();
        Object.getOwnPropertyDescriptor(Object.getPrototypeOf(element), "value").set.call(element, text);
        element.dispatchEvent(new Event("input", { bubbles: true }));
      }, text),
      press: async key => { await focus(); await press(key); },
      pressSequentially: async text => { await focus(); await type(text); },
    };
    return self;
  }

  const type = async text => { for (const character of text) await press(character); };
  const insertText = text => run("document.execCommand('insertText', false, " + JSON.stringify(text) + ")");

  return { keyboard: { press, type, insertText }, locator };
}
