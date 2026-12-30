type Child = Node | string;

/** Builds an element. Text is always set as text, never as HTML. */
export function h(tag: string, attrs: Record<string, string> = {}, ...children: Child[]): HTMLElement {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) el.setAttribute(name, value);
  el.append(...children);
  return el;
}

export function button(label: string, onClick: () => void): HTMLElement {
  const el = h("button", { type: "button" }, label);
  el.addEventListener("click", onClick);
  return el;
}

/** A two-column list of names and values. */
export function facts(...rows: [name: string, value: string, good?: boolean][]): HTMLElement {
  return h("dl", {}, ...rows.map(([name, value, good]) => h("div", {}, h("dt", {}, name), h("dd", good === undefined ? {} : { class: good ? "good" : "bad" }, value))));
}

export function table(caption: string, headings: string[], rows: string[][]): HTMLElement {
  return h(
    "table",
    {},
    h("caption", {}, caption),
    h("thead", {}, h("tr", {}, ...headings.map((text) => h("th", { scope: "col" }, text)))),
    h("tbody", {}, ...rows.map((cells) => h("tr", {}, ...cells.map((text) => h("td", {}, text))))),
  );
}

export function skeleton(): HTMLElement {
  return h("div", { class: "skeleton", role: "status", "aria-label": "Loading" }, h("i"), h("i"), h("i"), h("i"));
}
