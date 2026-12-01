export const kindNames = {
  region: "Регион",
  location: "Локация",
  character: "Персонаж",
  event: "Событие",
  item: "Предмет",
};

export function node(tag, attrs = {}, ...children) {
  const element = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) element.setAttribute(name, value);
  element.append(...children);
  return element;
}

export async function requestJSON(path, { method = "GET", body } = {}) {
  const headers = { Accept: "application/json" };
  if (body !== undefined && !(body instanceof FormData)) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(body);
  }
  const response = await fetch(path, { method, headers, body });
  if (!response.ok) {
    const data = await response.json().catch(() => null);
    const error = new Error(data?.error || `HTTP ${response.status}`);
    error.status = response.status;
    throw error;
  }
  if (response.status !== 204) return response.json();
}

export function articleURL(slug) {
  return `/articles/${encodeURIComponent(slug)}`;
}

export function link(text, href, className = "") {
  return node("a", { href, class: className }, text);
}

export function sourceLink(source, text) {
  try {
    const url = new URL(source);
    if (url.protocol === "https:" || url.protocol === "http:") {
      return node("a", { href: url.href, target: "_blank", rel: "noopener noreferrer", class: "text-link" }, text);
    }
  } catch {
    // Sources are optional.
  }
  return document.createDocumentFragment();
}

export function loading() {
  return node("p", { class: "notice", role: "status" }, "Загрузка…");
}

export function empty(message) {
  return node("p", { class: "notice" }, message);
}

export function heading(title, description) {
  const head = node("div", { class: "page-heading" }, node("h1", {}, title));
  if (description) head.append(node("p", {}, description));
  return head;
}

export function field(label, control) {
  control.id = `filter-${control.name}`;
  return node("div", { class: control.tagName === "SELECT" ? "field select-field" : "field" },
    node("label", { for: control.id }, label), control);
}

export function select(name, selected, prompt, choices = []) {
  const control = node("select", { name }, new Option(prompt, ""));
  for (const [value, title] of choices) control.add(new Option(title, value));
  if (selected && !choices.some(([value]) => value === selected)) control.add(new Option(selected, selected));
  control.value = selected;
  return control;
}
