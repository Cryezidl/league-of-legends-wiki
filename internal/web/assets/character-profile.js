import { field, node, select, sourceLink } from "./ui.js";

export const characterFactGroups = [
  ["Имена и титулы", [["full_name", "Реальное имя"], ["aliases", "Другие имена"], ["titles", "Титулы"]]],
  ["Характеристики", [["species", "Раса"], ["age", "Возраст"], ["equipment", "Снаряжение"]]],
  ["Личные сведения", [["status", "Статус"], ["origin", "Происхождение"], ["residence", "Место пребывания"], ["partner", "Партнёр"], ["family", "Семья"]]],
  ["Занятие и регион", [["occupation", "Занятие"], ["faction", "Фракция"]]],
  ["Имена на других языках", [["other_names", "Варианты имени"]]],
];

export const characterRegionFields = [["birth_region", "Регион рождения"], ["current_region", "Текущее положение"]];

function familyLines(value) {
  const separator = value.includes("\n") ? /\r?\n/ : /(?<=\.)\s+(?=\p{Lu})/u;
  return value.split(separator).map(line => line.trim()).filter(Boolean);
}

export function characterFactValue(key, value) {
  if (key !== "family") return value;
  return node("ul", { class: "character-family-list" }, ...familyLines(value).map(line => node("li", {}, line)));
}

const resourceKinds = [
  ["comic", "Комикс", "Комиксы"],
  ["biography", "Официальная биография", "Официальная биография"],
  ["story", "Рассказ", "Рассказы"],
];

export function readingSections(resources = []) {
  return resourceKinds.flatMap(([kind, , heading]) => {
    const links = resources.filter(item => item.kind === kind)
      .map(item => sourceLink(item.url, item.title))
      .filter(anchor => anchor.nodeType === Node.ELEMENT_NODE);
    if (!links.length) return [];
    return [node("section", { class: "character-reading-group" }, node("h3", {}, heading),
      node("ul", {}, ...links.map(anchor => node("li", {}, anchor))))];
  });
}

export function abilityList(abilities = []) {
  return node("dl", { class: "character-abilities" }, ...abilities.map(({ name, description }) =>
    node("div", {}, node("dt", {}, name), node("dd", {}, description))));
}

function textControl(name, value, attrs = {}) {
  return node("input", { name, value: value || "", ...attrs });
}

function repeatableFields(name, label, initial, makeFields) {
  const rows = new Map();
  const list = node("div", { class: "editorial-stack" });
  let next = 0;
  const add = node("button", { class: "button secondary", type: "button" }, label);
  function append(item, focus = false) {
    const prefix = `profile-${name}-${next++}`;
    const fields = makeFields(prefix, item);
    const remove = node("button", { class: "button secondary", type: "button" }, "Удалить");
    const row = node("div", { class: "editorial-stack editorial-profile-row" },
      node("div", { class: "editorial-fields" }, ...fields.map(([, title, control]) => field(title, control))),
      node("div", { class: "editorial-actions" }, remove));
    rows.set(row, fields);
    list.append(row);
    remove.addEventListener("click", () => {
      rows.delete(row);
      row.remove();
      add.focus();
    });
    if (focus) fields[0][2].focus();
  }
  initial.forEach(item => append(item));
  add.addEventListener("click", () => append({}, true));
  return {
    element: node("div", { class: "editorial-stack" }, list, node("div", { class: "editorial-actions" }, add)),
    values: () => Array.from(rows.values(), fields => Object.fromEntries(
      fields.map(([key, , control]) => [key, control.value.trim()]))),
  };
}

export function profileEditor(profile = {}) {
  const controls = new Map();
  const groups = characterFactGroups.map(([heading, fields]) => node("section", { class: "editorial-block" },
    node("h4", {}, heading),
    node("div", { class: "editorial-fields" }, ...fields.map(([key, label]) => {
      const control = key === "family"
        ? node("textarea", { name: "profile-family", rows: "4", placeholder: "Каждый родственник с новой строки" })
        : textControl(`profile-${key}`, profile[key]);
      if (key === "family") control.value = familyLines(profile.family || "").join("\n");
      controls.set(key, control);
      return field(label, control);
    }))));
  const traits = node("textarea", { name: "profile-traits", rows: "3" });
  traits.value = profile.traits || "";
  controls.set("traits", traits);

  const required = { required: "", pattern: ".*\\S.*" };
  const slugs = { placeholder: "slug статьи, если известен" };
  const regions = characterRegionFields.map(([key, title]) => {
    const name = textControl(`profile-${key}-name`, profile[key]?.name);
    const slug = textControl(`profile-${key}-slug`, profile[key]?.slug, slugs);
    return { key, name, slug, element: node("section", { class: "editorial-block" },
      node("h4", {}, title), node("div", { class: "editorial-fields" }, field("Название региона", name), field("Адрес статьи региона", slug))) };
  });
  const nicknames = repeatableFields("nickname", "Добавить прозвище", profile.nicknames || [], (id, item) => [
    ["name", "Прозвище", textControl(`${id}-name`, item.name, required)],
    ["giverName", "Кто дал прозвище", textControl(`${id}-giver`, item.giver?.name)],
    ["giverSlug", "Адрес статьи автора прозвища", textControl(`${id}-slug`, item.giver?.slug, slugs)],
  ]);
  const connections = repeatableFields("connection", "Добавить связь с персонажем", profile.connections || [], (id, item) => [
    ["name", "Имя связанного персонажа", textControl(`${id}-name`, item.name, required)],
    ["label", "Связь с персонажем", textControl(`${id}-label`, item.label, required)],
    ["slug", "Адрес статьи связанного персонажа", textControl(`${id}-slug`, item.slug, slugs)],
  ]);
  const abilities = repeatableFields("ability", "Добавить способность", profile.abilities || [], (id, item) => [
    ["name", "Название способности", textControl(`${id}-name`, item.name, required)],
    ["description", "Описание способности", textControl(`${id}-description`, item.description, required)],
  ]);
  const resources = repeatableFields("resource", "Добавить ссылку", profile.resources || [], (id, item) => {
    const kind = select(`${id}-kind`, item.kind || "comic", "Выберите вид материала", resourceKinds.map(([key, title]) => [key, title]));
    kind.required = true;
    return [
      ["kind", "Вид материала", kind],
      ["title", "Название материала", textControl(`${id}-title`, item.title, required)],
      ["url", "Адрес материала", textControl(`${id}-url`, item.url, {
        type: "url", required: "", pattern: "https?://.+", placeholder: "https://…",
        title: "Укажите адрес, который начинается с https:// или http://",
      })],
    ];
  });
  const element = node("div", { class: "editorial-stack" }, ...groups, ...regions.map(region => region.element),
    node("section", { class: "editorial-block" }, node("h4", {}, "Прозвища"), nicknames.element),
    node("section", { class: "editorial-block" }, node("h4", {}, "Отношения"), connections.element),
    field("Характер", traits),
    node("section", { class: "editorial-block" }, node("h4", {}, "Способности"), abilities.element),
    node("section", { class: "editorial-block" }, node("h4", {}, "Комиксы, биографии и рассказы"), resources.element));
  return {
    element,
    value: () => ({
      ...Object.fromEntries(Array.from(controls, ([key, control]) => [key, control.value.trim()])
        .filter(([, value]) => value)),
      ...Object.fromEntries(regions.filter(({ name, slug }) => name.value.trim() || slug.value.trim())
        .map(({ key, name, slug }) => [key, { name: name.value.trim() || slug.value.trim(), slug: slug.value.trim() }])),
      nicknames: nicknames.values().map(({ name, giverName, giverSlug }) => ({
        name, giver: giverName || giverSlug ? { name: giverName || giverSlug, slug: giverSlug } : undefined,
      })),
      connections: connections.values(),
      abilities: abilities.values(),
      resources: resources.values(),
    }),
  };
}

export function profileReview(profile) {
  const fields = characterFactGroups.flatMap(([, group]) => group).concat([["traits", "Характер"]]);
  const rows = fields.filter(([key]) => profile[key]?.trim())
    .map(([key, label]) => node("div", {}, node("dt", {}, label), node("dd", {}, characterFactValue(key, profile[key]))));
  for (const [key, title] of characterRegionFields) {
    if (profile[key]) rows.push(node("div", {}, node("dt", {}, title), node("dd", {}, profile[key].name)));
  }
  const elements = [];
  if (rows.length) elements.push(node("dl", { class: "character-facts-grid" }, ...rows));
  if (profile.nicknames?.length) elements.push(node("h4", {}, "Прозвища"), node("ul", {},
    ...profile.nicknames.map(({ name, giver }) => node("li", {}, giver ? `${name} (от ${giver.name})` : name))));
  if (profile.connections?.length) elements.push(node("h4", {}, "Отношения"), node("ul", {},
    ...profile.connections.map(({ name, label }) => node("li", {}, `${name} — ${label}`))));
  if (profile.abilities?.length) elements.push(node("h4", {}, "Способности"), abilityList(profile.abilities));
  elements.push(...readingSections(profile.resources));
  return elements;
}
