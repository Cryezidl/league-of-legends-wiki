import { field, node, requestJSON, select, sourceLink } from "./ui.js";

export const characterFactGroups = [
  ["Имена", [["full_name", "Реальное имя"]]],
  ["Характеристики", [["species", "Раса"], ["age", "Возраст"]]],
  ["Личные сведения и регион", [["statuses", "Статус"], ["occupations", "Занятие"]]],
];

export function factValue(value) {
  return Array.isArray(value) ? node("ul", { class: "character-fact-values" }, ...value.map(item => node("li", {}, item))) : value;
}

function publicProfileImageURL(id) { return `/api/media/${id}`; }

export function protectedProfileImageURL(articleID) {
  return id => articleID ? `/api/editorial/articles/${articleID}/media/${id}/file` : "";
}

export function profileImage(id, alt, getURL = publicProfileImageURL) {
  const src = id && getURL(id);
  return src ? [node("img", { class: "character-inline-image", src, alt, loading: "lazy" })] : [];
}

export function legacyCharacterSummary(body) {
  return body.trim().split(/\n\s*\n/, 1)[0];
}

const resourceKinds = [
  ["comic", "Комикс", "Комиксы"],
  ["biography", "Официальная биография", "Официальная биография"],
  ["story", "Рассказ", "Рассказы"],
];

export function readingSections(resources = []) {
  return resourceKinds.flatMap(([kind, , heading]) => {
    const items = resources.filter(item => item.kind === kind).flatMap(item => {
      const anchor = sourceLink(item.url, item.title);
      if (anchor.nodeType !== Node.ELEMENT_NODE) return [];
      return [node("li", {}, anchor, ...(item.description ? [node("p", { class: "card-note" }, item.description)] : []))];
    });
    if (!items.length) return [];
    return [node("section", { class: "character-reading-group" }, node("h3", {}, heading),
      node("ul", {}, ...items))];
  });
}

export function abilityList(abilities = [], imageURL) {
  return node("dl", { class: "character-abilities" }, ...abilities.map(({ name, description, image_id }) =>
    node("div", {}, node("dt", {}, name), node("dd", {}, description, ...profileImage(image_id, name, imageURL)))));
}

function textControl(name, value, attrs = {}) {
  return node("input", { name, value: value || "", ...attrs });
}

function descriptionControl(name, value, attrs = {}) {
  const control = node("textarea", { name, rows: "4", ...attrs });
  control.value = value || "";
  return control;
}

export function imageField(id, initial, getURL, label = "Изображение") {
  let imageID = initial;
  const file = node("input", { name: `${id}-image`, type: "file", accept: "image/png,image/jpeg,image/gif,image/webp" });
  const remove = node("button", { class: "button secondary", type: "button" }, "Убрать изображение");
  const preview = node("div");
  const message = node("p", { class: "editorial-message", role: "status" });
  const element = node("fieldset", { class: "editorial-stack", "data-draft-operation": "" },
    field(label, file), preview, remove, message);
  function draw() {
    preview.replaceChildren(...profileImage(imageID, "Прикреплённое изображение", getURL));
    remove.hidden = !imageID;
  }
  remove.onclick = () => {
    imageID = undefined;
    message.textContent = "";
    draw();
  };
  file.onchange = async () => {
    const selected = file.files[0];
    if (!selected) return;
    element.disabled = true;
    message.textContent = "Загрузка изображения…";
    try {
      const body = new FormData();
      body.set("file", selected);
      body.set("title", selected.name);
      const asset = await requestJSON("/api/editorial/media/images", { method: "POST", body });
      imageID = asset.id;
      preview.replaceChildren(node("span", { class: "card-note" }, selected.name));
      remove.hidden = false;
      message.textContent = "Изображение загружено. Сохраните изменения.";
    } catch (error) {
      message.textContent = error.status === 413 ? "Максимальный размер — 10 МБ." : "Не удалось загрузить изображение. Проверьте формат PNG, JPEG, GIF или WebP.";
    } finally {
      file.value = "";
      element.disabled = false;
    }
  };
  draw();
  return { element, value: () => imageID };
}

function repeatableFields(name, label, initial, makeFields, { ordered, imageURL } = {}) {
  const rows = new Map();
  const orderButtons = new Map();
  const list = node("div", { class: "editorial-stack" });
  let next = 0;
  const add = node("button", { class: "button secondary", type: "button" }, label);
  function updateOrderButtons() {
    for (const [row, [up, down]] of orderButtons) {
      up.disabled = !row.previousElementSibling;
      down.disabled = !row.nextElementSibling;
    }
  }
  function append(item, focus = false) {
    const prefix = `profile-${name}-${next++}`;
    const fields = makeFields(prefix, item);
    const image = imageURL ? imageField(prefix, item.image_id, imageURL) : null;
    const remove = node("button", { class: "button secondary", type: "button" }, "Удалить");
    const actions = node("div", { class: "editorial-actions" }, remove);
    const row = node("div", { class: "editorial-stack editorial-profile-row" },
      node("div", { class: ordered ? "editorial-stack" : "editorial-fields" }, ...fields.map(([, title, control]) => field(title, control))),
      ...(image ? [image.element] : []), actions);
    rows.set(row, { fields, image });
    list.append(row);
    if (ordered) {
      const up = node("button", { class: "button secondary", type: "button" }, "Выше");
      const down = node("button", { class: "button secondary", type: "button" }, "Ниже");
      orderButtons.set(row, [up, down]);
      up.onclick = () => {
        row.previousElementSibling?.before(row);
        updateOrderButtons();
        (up.disabled ? down : up).focus();
      };
      down.onclick = () => {
        row.nextElementSibling?.after(row);
        updateOrderButtons();
        (down.disabled ? up : down).focus();
      };
      actions.prepend(up, down);
      updateOrderButtons();
    }
    remove.addEventListener("click", () => {
      rows.delete(row);
      orderButtons.delete(row);
      row.remove();
      updateOrderButtons();
      add.focus();
    });
    if (focus) fields[0][2].focus();
  }
  initial.forEach(item => append(item));
  add.addEventListener("click", () => append({}, true));
  return {
    element: node("div", { class: "editorial-stack" }, list, node("div", { class: "editorial-actions" }, add)),
    values: () => Array.from(list.children, row => {
      const { fields, image } = rows.get(row);
      const values = Object.fromEntries(fields.map(([key, , control]) => [key, control.value.trim()]));
      if (image?.value()) values.image_id = image.value();
      return values;
    }),
  };
}

const required = { required: "", pattern: ".*\\S.*" };
const slugHint = { placeholder: "slug статьи, если известен" };

const profileLists = {
  statuses: ["Статус", "Добавить статус", (id, value) => [["value", "Статус", textControl(id, typeof value === "string" ? value : "", required)]], item => item.value],
  occupations: ["Занятие", "Добавить занятие", (id, value) => [["value", "Занятие", textControl(id, typeof value === "string" ? value : "", required)]], item => item.value],
  regions: ["Регион", "Добавить регион", (id, item) => [
    ["name", "Название региона", textControl(`${id}-name`, item.name, required)],
    ["label", "Связь с регионом", textControl(`${id}-label`, item.label, { placeholder: "Например, регион рождения" })],
    ["slug", "Адрес статьи региона", textControl(`${id}-slug`, item.slug, slugHint)],
  ]],
  biography: ["Этапы биографии", "Добавить этап", (id, item) => [
    ["title", "Название этапа", textControl(`${id}-title`, item.title, required)],
    ["body", "Описание этапа", descriptionControl(`${id}-body`, item.body, { required: "" })],
    ["event_slug", "Адрес статьи о событии", textControl(`${id}-event`, item.event_slug, { placeholder: "Необязательно, например sylas-escape" })],
  ]],
  nicknames: ["Другие имена", "Добавить другое имя", (id, item) => [
    ["name", "Другое имя", textControl(`${id}-name`, item.name, required)],
    ["giverName", "Кто дал имя", textControl(`${id}-giver`, item.giver?.name)],
    ["giverSlug", "Адрес статьи автора имени", textControl(`${id}-slug`, item.giver?.slug, slugHint)],
  ], ({ name, giverName, giverSlug }) => ({
    name, giver: giverName || giverSlug ? { name: giverName || giverSlug, slug: giverSlug } : undefined,
  })],
  connections: ["Отношения", "Добавить связь с персонажем", (id, item) => [
    ["name", "Имя связанного персонажа", textControl(`${id}-name`, item.name, required)],
    ["label", "Связь с персонажем", textControl(`${id}-label`, item.label, required)],
    ["slug", "Адрес статьи связанного персонажа", textControl(`${id}-slug`, item.slug, slugHint)],
  ]],
  abilities: ["Способности", "Добавить способность", (id, item) => [
    ["name", "Название способности", textControl(`${id}-name`, item.name, required)],
    ["description", "Описание способности", textControl(`${id}-description`, item.description, required)],
  ]],
  resources: ["Комиксы, биографии и рассказы", "Добавить ссылку", (id, item) => {
    const kind = select(`${id}-kind`, item.kind || "comic", "Выберите вид материала", resourceKinds.map(([key, title]) => [key, title]));
    kind.required = true;
    return [
      ["kind", "Вид материала", kind],
      ["title", "Название материала", textControl(`${id}-title`, item.title, required)],
      ["url", "Адрес материала", textControl(`${id}-url`, item.url, {
        type: "url", required: "", pattern: "https?://.+", placeholder: "https://…",
        title: "Укажите адрес, который начинается с https:// или http://",
      })],
      ["description", "Описание материала", descriptionControl(`${id}-description`, item.description, { rows: "3" })],
    ];
  }],
};

const profileExtras = [
  ["titles", "Титул в шапке"],
  ["regions", profileLists.regions[0]],
  ["nicknames", profileLists.nicknames[0]],
  ["connections", profileLists.connections[0]],
  ["traits", "Характер"],
  ["biography", profileLists.biography[0]],
  ["abilities", profileLists.abilities[0]],
  ["resources", profileLists.resources[0]],
];

const profileEditFields = [...characterFactGroups.flatMap(([, fields]) => fields), ...profileExtras];

export function profileFieldEditor(key, label, initial, imageURL = protectedProfileImageURL()) {
  if (Object.hasOwn(profileLists, key)) {
    const [, add, makeFields, transform] = profileLists[key];
    const { element, values } = repeatableFields(key, add, initial || [], makeFields, {
      ordered: key === "biography", imageURL: key === "biography" || key === "abilities" ? imageURL : undefined,
    });
    return { element, value: () => transform ? values().map(transform) : values() };
  }
  const control = key === "traits" ? descriptionControl(`profile-${key}`, initial) : textControl(`profile-${key}`, initial);
  return { element: field(label, control), value: () => control.value.trim() };
}

export function profileEditor(profile = {}, imageURL) {
  const controls = new Map(profileEditFields.map(([key, label]) =>
    [key, profileFieldEditor(key, label, profile[key], imageURL)]));
  const groups = characterFactGroups.map(([heading, fields]) => node("section", { class: "editorial-block" },
    node("h4", {}, heading), node("div", { class: "editorial-fields" }, ...fields.map(([key]) => controls.get(key).element))));
  const extras = profileExtras.map(([key, label]) => key === "titles" ? controls.get(key).element
    : node("section", { class: "editorial-block" },
      ...(key === "traits" ? [] : [node("h4", {}, label)]), controls.get(key).element));
  controls.get("traits").element.classList.add("editorial-important-field");
  return {
    element: node("div", { class: "editorial-stack" }, ...groups, ...extras),
    value: () => ({
      ...(profile.summary == null ? {} : { summary: profile.summary }),
      ...Object.fromEntries(Array.from(controls, ([key, control]) => [key, control.value()]).filter(([, value]) => value)),
    }),
  };
}

export function profileReview(profile, imageURL) {
  const fields = characterFactGroups.flatMap(([, group]) => group).concat([["titles", "Титул"], ["traits", "Характер"]]);
  const rows = fields.flatMap(([key, label]) => {
    const value = profile[key];
    return value?.length ? [node("div", {}, node("dt", {}, label), node("dd", {}, factValue(value)))] : [];
  });
  for (const { name, label } of profile.regions || []) {
    rows.push(node("div", {}, node("dt", {}, label || "Регион"), node("dd", {}, name)));
  }
  const elements = [];
  if (rows.length) elements.push(node("dl", { class: "character-facts-grid" }, ...rows));
  if (profile.nicknames?.length) elements.push(node("h4", {}, "Другие имена"), node("ul", {},
    ...profile.nicknames.map(({ name, giver }) => node("li", {}, giver ? `${name} (от ${giver.name})` : name))));
  const connections = profile.connections || [];
  if (connections.length) elements.push(node("h4", {}, "Отношения"), node("ul", {},
    ...connections.map(({ name, label }) => node("li", {}, `${name} — ${label}`))));
  if (profile.biography?.length) elements.push(node("h4", {}, "Этапы биографии"), node("ol", {},
    ...profile.biography.map(stage => node("li", {}, node("strong", {}, stage.title), node("p", {}, stage.body),
      ...(stage.event_slug ? [node("small", {}, stage.event_slug)] : []), ...profileImage(stage.image_id, stage.title, imageURL)))));
  if (profile.abilities?.length) elements.push(node("h4", {}, "Способности"), abilityList(profile.abilities, imageURL));
  elements.push(...readingSections(profile.resources));
  return elements;
}
