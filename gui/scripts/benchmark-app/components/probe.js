(() => {
  const totals = new Map();
  let commits = 0;
  const name = fiber => {
    const type = fiber.type?.render ?? fiber.type?.type ?? fiber.type;
    return typeof type === "function" ? type.displayName || type.name || "Anonymous" : undefined;
  };
  const isComponent = tag => tag === 0 || tag === 1 || tag === 11 || tag === 14 || tag === 15;
  const visit = (fiber, owner) => {
    const previous = fiber.alternate;
    const label = isComponent(fiber.tag) ? name(fiber) : undefined;
    const next = label ?? owner;
    let nested = 0;
    if (!previous || fiber.child !== previous.child) {
      for (let child = fiber.child; child; child = child.sibling) {
        nested += child.actualDuration ?? 0;
        visit(child, next);
      }
    }
    if (!previous || fiber.child !== previous.child || (fiber.flags & 1)) {
      const entry = totals.get(next) ?? { renders: 0, self: 0 };
      entry.self += Math.max(0, (fiber.actualDuration ?? 0) - nested);
      if (label && (!previous || (fiber.flags & 1))) entry.renders++;
      totals.set(next, entry);
    }
  };
  let root;
  window.__REACT_DEVTOOLS_GLOBAL_HOOK__ = {
    supportsFiber: true, renderers: new Map(), inject: () => 1, checkDCE() {}, onScheduleFiberRoot() {}, onCommitFiberUnmount() {}, onPostCommitFiberRoot() {},
    onCommitFiberRoot(_, current) { root = current; commits++; visit(current.current, "(root)"); },
  };
  const countNodes = () => {
    const nodes = new Map();
    const walk = (fiber, owner) => {
      const label = isComponent(fiber.tag) ? name(fiber) ?? owner : owner;
      if (fiber.tag === 5 || fiber.tag === 27 || fiber.tag === 26) {
        const raw = fiber.memoizedProps?.dangerouslySetInnerHTML ? fiber.stateNode.getElementsByTagName("*").length : 0;
        nodes.set(label, (nodes.get(label) ?? 0) + 1 + raw);
      }
      for (let child = fiber.child; child; child = child.sibling) walk(child, label);
    };
    if (root) walk(root.current, "(root)");
    return nodes;
  };
  window.__components = {
    reset() { totals.clear(); commits = 0; },
    read() {
      const nodes = countNodes();
      const result = {};
      for (const key of new Set([...totals.keys(), ...nodes.keys()])) {
        const entry = totals.get(key) ?? { renders: 0, self: 0 };
        result[key] = { ...entry, nodes: nodes.get(key) ?? 0 };
      }
      return { commits, elements: document.getElementsByTagName("*").length, components: result };
    },
  };
  let seed = 1;
  Math.random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
})();
