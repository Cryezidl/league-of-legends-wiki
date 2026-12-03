import { articleURL, empty, field, heading, kindNames, link, loading, node, requestJSON, select } from "./ui.js";
import { profileEditor, profileReview, protectedProfileImageURL } from "./character-profile.js";
import { detailsEditor, detailsReview } from "./article-details.js";
import { modelPreview } from "./model-preview.js";

const articlesPath = "/api/editorial/articles";
const pageSize = 25;
const relationships = {
  character: [
    ["character_region", "Связь с регионом", "region"],
    ["character_relationship", "Связь с персонажем", "character"],
  ],
  event: [
    ["event_region", "Регион события", "region"],
    ["event_location", "Место события", "location"],
    ["event_participation", "Участник события", "character"],
  ],
};
const relationshipNames = Object.fromEntries(Object.values(relationships).flat().map(([kind, label]) => [kind, label]));
Object.assign(relationshipNames, {
  region_representative: "Представитель",
  region_related_character: "Связь",
  region_connection: "Связь",
});

function button(label, type = "button", secondary = false) {
  return node("button", { type, class: secondary ? "button secondary" : "button" }, label);
}

function input(name, attrs = {}, value = "") {
  return node("input", { name, ...attrs, value });
}

function textarea(name, rows, value) {
  const control = node("textarea", { name, rows });
  control.value = value;
  return control;
}

function feedback() {
  return node("p", { class: "editorial-message", role: "status" });
}

function message(element, value, isError = false) {
  element.textContent = value;
  element.dataset.error = String(isError);
}

function errorText(error) {
  switch (error.status) {
    case 400:
      if (error.message === "biography event must be a published event article") {
        return "Проверьте адрес события в биографии. Укажите slug опубликованного события или оставьте поле пустым.";
      }
      return "Проверьте заполненные поля и адрес статьи. Для новой статьи нужен уникальный адрес.";
    case 401: return "Проверьте логин и пароль. Если сеанс завершился, обновите страницу и войдите снова.";
    case 403: return "Действие недоступно для этой роли.";
    case 404: return "Запись недоступна. Обновите список и проверьте её статус.";
    case 409:
      if (error.message === "draft type is used by other articles") {
        return "На черновик ссылаются другие статьи, поэтому его тип изменить нельзя.";
      }
      return "Статья изменилась. Откройте её из обновлённого списка.";
    case 413: return "Файл слишком большой.";
    default: return "Не удалось выполнить запрос. Попробуйте ещё раз.";
  }
}

async function run(lock, status, action, invalidInput) {
  if (lock.hasAttribute("disabled")) return;
  lock.setAttribute("disabled", "");
  message(status, "Выполняется…");
  try {
    await action();
    if (status.textContent === "Выполняется…") message(status, "");
  } catch (error) {
    const invalidImage = error.message === "unsupported or damaged image";
    message(status, invalidImage ? "Файл повреждён или имеет неподдерживаемый формат. Выберите PNG, JPEG, GIF или WebP."
      : error.status === 400 && invalidInput ? invalidInput : errorText(error), true);
  } finally {
    lock.removeAttribute("disabled");
  }
}

function section(title, ...children) {
  return node("section", { class: "editorial-block" }, node("h3", {}, title), ...children);
}

async function publishedOptions(kind) {
  const options = [];
  for (let offset = 0; ; offset += 100) {
    const data = await requestJSON(`/api/articles?type=${kind}&limit=100&offset=${offset}`);
    options.push(...data.items.map((item) => [item.slug, item.title]));
    if (data.items.length < 100) return options;
  }
}

function reference(slug) {
  return requestJSON(`/api/editorial/references/${encodeURIComponent(slug)}`);
}

function displayLinks(items, remove, onlyKind) {
  const list = node("ul", { class: "editorial-list" });
  items.forEach((item, index) => {
    if (onlyKind && item.kind !== onlyKind) return;
    const participant = item.kind === "event_participation";
    const title = item.target_title || (!participant && item.label) || `Статья №${item.target_id}`;
    const content = node("div", { class: "editorial-link-content" },
      node("strong", {}, onlyKind ? title : `${relationshipNames[item.kind] || item.kind} · ${title}`));
    if (participant && remove) {
      const description = textarea(`participant-${item.target_id}`, 3, item.label || "");
      description.oninput = () => { item.label = description.value.trim(); };
      content.append(field(`Действия участника · ${title}`, description));
    } else if (item.label && item.label !== title) {
      content.append(node("p", { class: "card-note editorial-link-note" }, item.label));
    }
    const row = node("li", {}, content);
    if (remove) {
      const deleteLink = button("Удалить", "button", true);
      deleteLink.setAttribute("aria-label", `Удалить связь · ${title}`);
      deleteLink.onclick = () => remove(index);
      row.append(deleteLink);
    }
    list.append(row);
  });
  return list.childElementCount ? list : empty("Связей пока нет.");
}

export function characterLinkEditor(items, getOptions, onlyKind) {
  const list = node("div");
  const status = feedback();
  function draw() {
    list.replaceChildren(displayLinks(items, (index) => {
      items.splice(index, 1);
      draw();
    }, onlyKind));
  }
  draw();
  const kinds = onlyKind ? relationships.character.filter(([value]) => value === onlyKind) : relationships.character;
  const type = select("link-kind", "", "Выберите связь", kinds.map(([value, label]) => [value, label]));
  const target = select(onlyKind ? `link-target-${onlyKind}` : "link-target", "", "Выберите статью");
  const add = button("Добавить связь", "button", true);
  target.disabled = add.disabled = true;
  type.onchange = async () => {
    target.replaceChildren(new Option("Выберите статью", ""));
    target.disabled = add.disabled = true;
    const selection = type.value;
    const kind = kinds.find(([value]) => value === selection)?.[2];
    if (!kind) {
      message(status, "");
      return;
    }
    message(status, "Загрузка статей…");
    try {
      const options = await getOptions(kind);
      if (type.value !== selection) return;
      options.forEach(([slug, title]) => target.add(new Option(title, slug)));
      target.disabled = !options.length;
      message(status, options.length ? "" : "Для этой связи нет опубликованных статей.");
    } catch (error) {
      if (type.value === selection) message(status, errorText(error), true);
    }
  };
  target.onchange = () => { add.disabled = !target.value; };
  if (onlyKind) {
    type.value = onlyKind;
    type.onchange();
  }
  const controls = node("fieldset", { class: "editorial-stack", "data-draft-operation": "" },
    node("div", { class: "editorial-fields" }, ...(onlyKind ? [] : [field("Тип связи", type)]), field("Связанная статья", target)),
    node("div", { class: "editorial-actions" }, add));
  add.onclick = () => run(controls, status, async () => {
    if (!target.value) return;
    const selectedType = type.value;
    const article = await reference(target.value);
    const existing = items.find(item => item.target_id === article.id && item.kind === selectedType);
    if (existing) {
      message(status, "Эта связь уже добавлена.");
      return;
    }
    items.push({ target_id: article.id, target_title: article.title, kind: selectedType, label: article.title });
    draw();
    target.value = "";
    add.disabled = true;
  });
  return node("div", { class: "editorial-stack" }, list, controls, status);
}

export function optionalLinksEditor(article, items, getOptions, kind) {
  const event = kind.startsWith("event_");
  const participant = kind === "event_participation";
  const representative = kind === "region_representative";
  const group = event && relationships.event.find(([value]) => value === kind);
  const property = representative ? "representative_names" : "connection_names";
  const pending = event
    ? (article.event_references || []).filter(entry => entry.kind === kind).map(entry => ({ ...entry }))
    : (article.region_details?.[property] || []).map(name => ({ name }));
  const belongs = item => item.kind === kind || (kind === "region_connection" && item.kind === "region_related_character");
  const list = node("div", { class: "editorial-stack" });
  const name = input(`${kind}-name`);
  const addName = button("Добавить без статьи", "button", true);
  const nameStatus = feedback();
  const status = feedback();
  const types = select(`${kind}-type`, group?.[2] || "character", "Выберите тип", Object.entries(kindNames));
  const chooseType = !representative && !event;
  const target = select(`${kind}-target`, "", "Выберите статью");
  const slugInput = event ? input(`${kind}-slug`, { placeholder: "Slug статьи" }) : null;
  const add = button("Добавить связь", "button", true);
  const cancel = button("Отменить прикрепление", "button", true);
  const mode = node("p", { class: "card-note", hidden: "" });
  const controls = node("fieldset", { class: "editorial-stack", "data-draft-operation": "" }, mode,
    node("div", { class: "editorial-fields" }, ...(chooseType ? [field("Тип связанной статьи", types)] : []),
      field("Связанная статья", target), ...(event ? [field("Slug статьи (необязательно)", slugInput)] : [])),
    node("div", { class: "editorial-actions" }, add, cancel), status);
  let attaching = null;
  let loadingOptions = 0;
  function setAttaching(entry) {
    attaching = entry;
    mode.hidden = cancel.hidden = !entry;
    mode.textContent = entry ? `Прикрепить статью к записи «${entry.name}»` : "";
    add.textContent = entry ? "Прикрепить выбранную статью" : "Добавить связь";
    target.value = "";
    if (slugInput) slugInput.value = "";
    add.disabled = true;
    message(status, "");
  }
  function draw() {
    const linked = items.filter(belongs);
    const names = node("ul", { class: "editorial-list" });
    for (const entry of pending) {
      const attach = button("Прикрепить статью", "button", true);
      attach.setAttribute("aria-label", `Прикрепить статью · ${entry.name}`);
      attach.onclick = () => {
        setAttaching(entry);
        if (target.disabled && chooseType) types.focus();
        else if (target.disabled && slugInput) slugInput.focus();
        else if (!target.disabled) target.focus();
      };
      const remove = button("Удалить", "button", true);
      remove.setAttribute("aria-label", `Удалить запись · ${entry.name}`);
      remove.onclick = () => {
        if (attaching === entry) setAttaching(null);
        pending.splice(pending.indexOf(entry), 1);
        draw();
      };
      const content = node("div", { class: "editorial-link-content" },
        node("strong", {}, entry.name), node("span", { class: "card-note" }, "Без статьи"));
      if (participant) {
        const description = textarea(`${kind}-description-${pending.indexOf(entry)}`, 3, entry.description || "");
        description.oninput = () => { entry.description = description.value.trim(); };
        content.append(field(`Действия участника · ${entry.name}`, description));
      }
      names.append(node("li", {}, content,
        node("div", { class: "editorial-actions" }, attach, remove)));
    }
    list.replaceChildren();
    if (pending.length) list.append(names);
    if (linked.length) list.append(displayLinks(linked, index => {
      items.splice(items.indexOf(linked[index]), 1);
      draw();
    }));
    if (!pending.length && !linked.length) list.append(empty(representative ? "Представителей пока нет." : "Связей пока нет."));
  }
  async function loadOptions() {
    const request = ++loadingOptions;
    target.replaceChildren(new Option("Выберите статью", ""));
    target.disabled = true;
    updateAdd();
    if (!types.value) return;
    message(status, "Загрузка статей…");
    try {
      const options = (await getOptions(types.value)).filter(([slug]) => slug !== article.slug);
      if (request !== loadingOptions) return;
      options.forEach(([slug, title]) => target.add(new Option(title, slug)));
      target.disabled = !options.length;
      message(status, options.length ? "" : "Пока нет опубликованных статей этого типа.");
    } catch (error) {
      if (request === loadingOptions) message(status, errorText(error), true);
    }
  }
  function updateAdd() {
    add.disabled = !target.value && !slugInput?.value.trim();
  }
  types.onchange = loadOptions;
  target.onchange = () => {
    if (slugInput) slugInput.value = "";
    updateAdd();
  };
  if (slugInput) slugInput.oninput = () => {
    target.value = "";
    updateAdd();
  };
  if (slugInput) slugInput.onkeydown = event => {
    if (event.key === "Enter" && !event.isComposing) {
      event.preventDefault();
      add.click();
    }
  };
  cancel.onclick = () => setAttaching(null);
  add.onclick = () => run(controls, status, async () => {
    const entry = attaching;
    const slug = slugInput?.value.trim();
    if (slug) {
      try {
        await requestJSON(`/api/articles/${encodeURIComponent(slug)}`);
      } catch (error) {
        if (error.status !== 404) throw error;
        message(status, "Статья с таким slug ещё не опубликована. Запись можно добавить без статьи.", true);
        return;
      }
    }
    const article = await reference(slug || target.value);
    if (attaching !== entry) return;
    if (event && article.kind !== group[2]) {
      message(status, `Выберите статью типа «${kindNames[group[2]]}».`, true);
      return;
    }
    if (items.some(item => item.target_id === article.id && (!event || item.kind === kind))) {
      message(status, "Эта статья уже добавлена.", true);
      return;
    }
    const label = participant ? (entry?.description || "") : (entry?.name || (event && name.value.trim()) || article.title);
    items.push({ target_id: article.id, target_title: article.title, kind, label });
    if (entry) pending.splice(pending.indexOf(entry), 1);
    else if (event) name.value = "";
    setAttaching(null);
    draw();
    if (participant) list.querySelector(`textarea[name="participant-${article.id}"]`)?.focus();
  });
  addName.onclick = () => {
    const value = name.value.trim();
    if (!value) {
      message(nameStatus, "Введите имя или название.", true);
      name.focus();
      return;
    }
    if (pending.some(entry => entry.name.toLowerCase() === value.toLowerCase())) {
      message(nameStatus, "Такая запись уже добавлена.", true);
      return;
    }
    pending.push(event ? { kind, name: value } : { name: value });
    name.value = "";
    message(nameStatus, "");
    draw();
    if (participant) list.querySelector(`textarea[name="${kind}-description-${pending.length - 1}"]`)?.focus();
  };
  name.onkeydown = event => {
    if (event.key === "Enter" && !event.isComposing) {
      event.preventDefault();
      addName.click();
    }
  };
  setAttaching(null);
  draw();
  loadOptions();
  const nameLabel = ({
    event_region: "Название региона", event_location: "Название места", event_participation: "Имя или название участника",
  })[kind] || (representative ? "Имя представителя" : "Название связи");
  const nameControls = node("div", { class: "editorial-stack" }, field(nameLabel, name),
    node("div", { class: "editorial-actions" }, addName), nameStatus);
  return {
    element: node("div", { class: "editorial-stack" }, list, ...(event ? [nameControls, controls] : [controls, nameControls])),
    names: () => pending.map(entry => entry.name),
    references: () => pending,
  };
}

async function attachments(article) {
  return Promise.all((article.media || []).map(async (item) => {
    const asset = await requestJSON(`${articlesPath}/${article.id}/media/${item.media_id}`).catch(() => null);
    return { ...item, asset };
  }));
}

function attachmentCards(items, remove) {
  if (!items.length) return empty("Вложений пока нет.");
  return node("ul", { class: "editorial-list editorial-attachments" }, ...items.map((item, index) => {
    const asset = item.asset;
    const title = asset?.title || `Вложение №${item.media_id}`;
    const preview = node("div", { class: "editorial-attachment" }, node("strong", {}, title));
    if (!asset) preview.append(node("span", { class: "card-note" }, "Предпросмотр недоступен."));
    if (asset?.image_url) preview.append(node("img", { src: asset.image_url, alt: item.caption || title, loading: "lazy" }));
    if (asset?.model_url) preview.append(modelPreview(asset.model_url, title));
    if (item.caption) preview.append(node("span", {}, item.caption));
    if (asset?.source_url && /^https?:\/\//i.test(asset.source_url)) {
      const source = link(asset.kind === "youtube" ? "Смотреть на YouTube" : "Источник", asset.source_url, "text-link");
      source.target = "_blank";
      source.rel = "noopener noreferrer";
      preview.append(source);
    }
    const row = node("li", {}, preview);
    if (remove) {
      const deleteMedia = button("Удалить", "button", true);
      deleteMedia.setAttribute("aria-label", `Удалить вложение ${title}`);
      deleteMedia.onclick = () => remove(index);
      row.append(deleteMedia);
    }
    return row;
  }));
}

function mediaEditor(items, initialKind = "youtube") {
  let kind = initialKind;
  const entries = new Map();
  const fileTypes = {
    image: {
      path: "images", accept: "image/png,image/jpeg,image/gif,image/webp", maxMiB: 10,
      label: "Файл изображения (PNG, JPEG, GIF или WebP)", action: "Загрузить иллюстрацию",
      error: "Проверьте формат изображения и ссылку на источник.",
    },
    model: {
      path: "models", accept: ".glb,model/gltf-binary", maxMiB: 25,
      label: "Файл GLB со встроенными текстурами", action: "Загрузить 3D-модель",
      error: "Выберите корректный GLB 2.0 со встроенными текстурами и проверьте ссылку на источник.",
    },
  };
  const imageChoice = button("Иллюстрация", "button", true);
  const videoChoice = button("Видео YouTube", "button", true);
  const modelChoice = button("3D-модель", "button", true);
  const title = input("media-title");
  const url = input("media-url", { inputmode: "url", placeholder: "https://…" });
  const file = input("media-file", { type: "file" });
  const caption = input("media-caption");
  const list = node("div");
  const status = feedback();
  const urlField = field("Ссылка на YouTube", url);
  const fileField = field("Файл", file);
  const add = button("Добавить вложение", "button", true);
  const upload = node("fieldset", { class: "editorial-stack", "data-draft-operation": "" },
    node("div", { class: "editorial-actions", role: "group", "aria-label": "Вид вложения" }, imageChoice, videoChoice, modelChoice),
    node("div", { class: "editorial-fields" }, field("Название вложения", title),
      urlField, fileField, field("Подпись к вложению", caption)), node("div", { class: "editorial-actions" }, add));
  function draw() {
    list.replaceChildren(attachmentCards(items, (index) => {
      items.splice(index, 1);
      draw();
    }));
  }
  function updateType(next) {
    if (kind !== next) {
      entries.set(kind, [title.value, url.value, caption.value]);
      [title.value, url.value, caption.value] = entries.get(next) || ["", "", ""];
      file.value = "";
      message(status, "");
    }
    kind = next;
    const fileType = fileTypes[kind];
    fileField.hidden = !fileType;
    file.accept = fileType?.accept || "";
    fileField.querySelector("label").textContent = fileType?.label || "Файл";
    urlField.querySelector("label").textContent = fileType ? "Источник (необязательно)" : "Ссылка на YouTube";
    title.placeholder = fileType ? "По умолчанию — имя файла" : "";
    imageChoice.setAttribute("aria-pressed", String(kind === "image"));
    videoChoice.setAttribute("aria-pressed", String(kind === "youtube"));
    modelChoice.setAttribute("aria-pressed", String(kind === "model"));
    add.textContent = fileType?.action || "Добавить видео";
  }
  imageChoice.onclick = () => updateType("image");
  videoChoice.onclick = () => updateType("youtube");
  modelChoice.onclick = () => updateType("model");
  updateType(kind);
  draw();

  add.onclick = () => {
    const fileType = fileTypes[kind];
    const source = url.value.trim();
    const validURL = /^https?:\/\//i.test(source);
    if (fileType ? (!file.files.length || (source && !validURL)) : (!title.value.trim() || !validURL)) {
      message(status, fileType ? "Выберите файл. Если указан источник, он должен начинаться с https:// или http://." : "Укажите название и ссылку на видео.", true);
      return;
    }
    if (fileType && file.files[0].size > fileType.maxMiB * 1024 * 1024) {
      message(status, `Максимальный размер файла — ${fileType.maxMiB} МиБ.`, true);
      return;
    }
    run(upload, status, async () => {
      let payload = { url: url.value.trim(), title: title.value.trim() };
      if (fileType) {
        payload = new FormData();
        payload.set("file", file.files[0]);
        payload.set("title", title.value.trim() || file.files[0].name);
        payload.set("source_url", source);
      }
      const asset = await requestJSON(`/api/editorial/media/${fileType?.path || "youtube"}`, { method: "POST", body: payload });
      items.push({ media_id: asset.id, caption: caption.value.trim(), asset });
      title.value = url.value = caption.value = "";
      if (fileType) file.value = "";
      draw();
      message(status, "Вложение добавлено. Сохраните изменения, чтобы прикрепить его к статье.");
    }, fileType?.error || "Проверьте ссылку на YouTube.");
  };
  return node("div", { class: "editorial-stack" }, list, upload, status);
}

export function linkPayload(items) {
  return items.map(({ target_id, kind, label }) => ({ target_id, kind, label }));
}

export { attachments, button, input, mediaEditor, publishedOptions, reference, textarea };

async function editorForm(article, getOptions, onChange) {
  const media = await attachments(article);
  let state = article;
  let articleKind = article.kind || "event";
  const connections = new Map([[articleKind, [...(article.links || [])]]]);
  const details = new Map();
  let regionRepresentatives, regionConnections;
  const eventGroups = new Map();
  let profileFields;
  const status = feedback();
  const type = select("draft-type", articleKind, "Выберите тип", Object.entries(kindNames));
  type.options[0].disabled = true;
  const title = input("title", { required: "" }, article.title);
  const titleField = field("Заголовок", title);
  const slug = input("slug", { required: "", placeholder: "demo-event" }, article.slug);
  const body = textarea("body", 8, article.body || "");
  const bodyField = field("Текст статьи", body);
  const time = input("time-label", {}, article.event?.time_label);
  const order = input("time-order", { type: "number", min: "-2147483648", max: "2147483647" }, article.event?.order ?? "");
  const x = input("marker-x", { type: "number", min: "0", max: "1", step: "any" }, article.marker?.x ?? "");
  const y = input("marker-y", { type: "number", min: "0", max: "1", step: "any" }, article.marker?.y ?? "");
  const savedRegion = article.region_id ? `id:${article.region_id}` : "";
  const region = select("parent-region", savedRegion, "Без региона",
    savedRegion ? [[savedRegion, `Сохранённый регион №${article.region_id}`]] : []);
  const regionStatus = feedback();
  let regionsLoaded = false;
  const extras = node("div", { class: "editorial-stack" });
  const detailsSlot = node("div", { class: "editorial-stack", hidden: "" });
  async function drawExtras() {
    articleKind = type.value;
    titleField.querySelector("label").textContent = ["region", "event", "item"].includes(articleKind) ? "Название" : "Заголовок";
    bodyField.querySelector("label").textContent = ({
      character: "Краткое описание", event: "Описание события", item: "История предмета",
    })[articleKind] || "Текст статьи";
    body.rows = articleKind === "character" ? 4 : 8;
    bodyField.hidden = articleKind === "region";
    detailsSlot.hidden = articleKind !== "region" && articleKind !== "item";
    if (detailsSlot.hidden) {
      detailsSlot.replaceChildren();
    } else {
      if (!details.has(articleKind)) details.set(articleKind, detailsEditor(article, articleKind));
      detailsSlot.replaceChildren(details.get(articleKind).element);
    }
    extras.replaceChildren();
    if (articleKind === "character") {
      profileFields ??= profileEditor(article.profile, protectedProfileImageURL(article.id));
      extras.append(section("Профиль персонажа", profileFields.element));
    }
    if (articleKind === "event") extras.append(section("Хронология", node("div", { class: "editorial-fields" },
      field("Дата или эпоха", time), field("Число для сортировки", order))));
    if (articleKind === "location") extras.append(section("Регион", field("Родительский регион", region), regionStatus));
    if (articleKind === "region" || articleKind === "location") extras.append(section("Метка на карте",
      node("p", { class: "card-note" }, "Координаты от 0 до 1. Оставьте оба поля пустыми, если метка не нужна."),
      node("div", { class: "editorial-fields" }, field("Координата X", x), field("Координата Y", y))));
    if (articleKind === "region") {
      if (!connections.has(articleKind)) connections.set(articleKind, []);
      const links = connections.get(articleKind);
      regionRepresentatives ??= optionalLinksEditor(article, links, getOptions, "region_representative");
      regionConnections ??= optionalLinksEditor(article, links, getOptions, "region_connection");
      extras.append(section("Представители", regionRepresentatives.element), section("Связи", regionConnections.element));
    }
    if (relationships[articleKind]) {
      if (!connections.has(articleKind)) connections.set(articleKind, []);
      const links = connections.get(articleKind);
      if (articleKind === "character") {
        extras.append(section("Связи", characterLinkEditor(links, getOptions)));
      } else {
        const titles = ["Регионы события", "Места события", "Участники"];
        relationships[articleKind].forEach(([kind], index) => {
          if (!eventGroups.has(kind)) eventGroups.set(kind, optionalLinksEditor(article, links, getOptions, kind));
          extras.append(section(titles[index], eventGroups.get(kind).element));
        });
      }
    }
    if (articleKind === "location" && !regionsLoaded) {
      message(regionStatus, "Загрузка регионов…");
      try {
        const options = await getOptions("region");
        if (!regionsLoaded) options.forEach(([value, label]) => region.add(new Option(label, `slug:${value}`)));
        regionsLoaded = true;
        message(regionStatus, "");
      } catch (error) {
        message(regionStatus, errorText(error), true);
      }
    }
  }
  type.onchange = drawExtras;
  drawExtras();

  const save = button("Сохранить черновик", "submit", true);
  const submit = button("Отправить на модерацию", "submit");
  const review = article.review_note ? node("p", { class: "notice editorial-note" },
    node("strong", {}, "Замечание модератора"), node("br"), article.review_note) : "";
  const controls = node("fieldset", { class: "editorial-stack" },
    node("div", { class: "editorial-fields" }, field("Тип статьи", type), field("Адрес статьи (slug)", slug)),
    titleField, detailsSlot, bodyField, extras, section("Медиа", mediaEditor(media, "image")),
    node("div", { class: "editorial-actions" }, save, submit));
  const form = node("form", { class: "editorial-stack" }, controls, status);
  form.onsubmit = (event) => {
    event.preventDefault();
    if (controls.querySelector("[data-draft-operation][disabled]")) {
      message(status, "Дождитесь добавления связи или вложения.", true);
      return;
    }
    if (!title.value.trim() || !slug.value.trim() || [".", ".."].includes(slug.value.trim())) {
      message(status, "Укажите название и адрес статьи, например demo-event.", true);
      return;
    }
    const sending = event.submitter === submit;
    const detailsValue = details.get(articleKind)?.value();
    if (sending && !(articleKind === "region" ? detailsValue.summary : body.value.trim())) {
      message(status, articleKind === "region" ? "Перед отправкой заполните краткое описание региона."
        : "Перед отправкой заполните текст статьи.", true);
      return;
    }
    const hasMarker = (articleKind === "region" || articleKind === "location") && (x.value || y.value);
    if (hasMarker && (!x.value || !y.value)) {
      message(status, "Укажите обе координаты метки.", true);
      return;
    }
    run(controls, status, async () => {
      const regionID = articleKind === "location" && region.value
        ? (region.value === savedRegion ? article.region_id : (await reference(region.value.slice("slug:".length))).id) : null;
      const payload = {
        kind: articleKind, title: title.value.trim(), slug: slug.value.trim(), body: body.value,
        region_id: regionID, links: linkPayload(connections.get(articleKind) || []),
        media: media.map(({ media_id, caption }, position) => ({ media_id, caption, position })),
        event: articleKind === "event" && (time.value.trim() || order.value)
          ? { time_label: time.value.trim(), order: order.value ? Number(order.value) : null } : null,
        marker: hasMarker ? { x: Number(x.value), y: Number(y.value) } : null,
      };
      if (articleKind === "character") payload.profile = profileFields.value();
      if (articleKind === "region") payload.region_details = {
        ...detailsValue, representative_names: regionRepresentatives.names(), connection_names: regionConnections.names(),
      };
      if (articleKind === "event") payload.event_references = [...eventGroups.values()].flatMap(group => group.references());
      if (articleKind === "item") payload.item_details = detailsValue;
      if (state.id) payload.revision = state.revision;
      state = await requestJSON(state.id ? `${articlesPath}/${state.id}` : articlesPath,
        { method: state.id ? "PUT" : "POST", body: payload });
      if (!sending) {
        onChange("Черновик сохранён.", state);
        return;
      }
      await requestJSON(`${articlesPath}/${state.id}/submit`, { method: "POST", body: { revision: state.revision } });
      onChange("Статья отправлена на модерацию.");
    });
  };
  return node("div", { class: "editorial-stack" }, node("h2", {}, article.id ? "Редактирование черновика" : "Новый черновик"), review, form);
}

async function reviewForm(article, onChange) {
  const media = await attachments(article);
  const title = node("h2", {}, article.title);
  const note = textarea("review-note", 3, "");
  const status = feedback();
  const publish = button("Опубликовать", "submit");
  const sendBack = button("Вернуть на доработку", "submit", true);
  const controls = node("fieldset", { class: "editorial-stack" }, field("Замечание для редактора", note),
    node("div", { class: "editorial-actions" }, publish, sendBack));
  const form = node("form", { class: "editorial-stack" }, controls, status);
  form.onsubmit = (event) => {
    event.preventDefault();
    const returning = event.submitter === sendBack;
    if (returning && !note.value.trim()) {
      message(status, "Укажите, что нужно исправить в статье.", true);
      note.focus();
      return;
    }
    run(controls, status, async () => {
      const body = { revision: article.revision };
      if (returning) body.note = note.value.trim();
      await requestJSON(`${articlesPath}/${article.id}/${returning ? "return" : "publish"}`, { method: "POST", body });
      onChange(returning ? "Статья возвращена редактору." : "Статья опубликована.", null, returning ? "" : article.slug);
    });
  };
  const meta = [kindNames[article.kind], article.slug, article.event?.time_label,
    article.event?.order != null ? `Порядок: ${article.event.order}` : "",
    article.region_id ? `Регион №${article.region_id}` : "",
    article.marker ? `Метка: ${article.marker.x}, ${article.marker.y}` : ""].filter(Boolean).join(" · ");
  const profile = article.profile ? profileReview(article.profile, protectedProfileImageURL(article.id)) : [];
  const details = article.kind === "region" || article.kind === "item" ? detailsReview(article) : [];
  const showBody = article.kind !== "region" || article.region_details?.summary == null;
  return node("div", { class: "editorial-stack" }, title, node("p", { class: "card-note" }, meta),
    ...(details.length ? [section(article.kind === "region" ? "Сведения о регионе" : "Сведения о предмете", ...details)] : []),
    ...(showBody ? [node("div", { class: "editorial-body" }, article.body || "Текст статьи отсутствует.")] : []),
    ...(profile.length ? [section("Профиль персонажа", ...profile)] : []),
    section("Связи", displayLinks(article.links), ...((article.event_references || []).map(({ kind, name, description }) =>
      node("div", { class: "editorial-link-content" },
        node("strong", {}, `${relationshipNames[kind]} · ${name}`),
        ...(description ? [node("p", { class: "card-note editorial-link-note" }, description)] : []))))),
    section("Медиа", attachmentCards(media)), section("Решение модератора", form));
}

function loginForm(onLogin) {
  const name = input("username", { required: "", autocomplete: "username" });
  const password = input("password", { type: "password", required: "", autocomplete: "current-password" });
  const controls = node("fieldset", { class: "editorial-stack" }, field("Имя пользователя", name),
    field("Пароль", password), node("div", { class: "editorial-actions" }, button("Войти", "submit")));
  const status = feedback();
  const form = node("form", { class: "editorial-panel editorial-login editorial-stack" }, controls, status);
  form.onsubmit = (event) => {
    event.preventDefault();
    run(controls, status, async () => {
      const account = await requestJSON("/api/auth/login", { method: "POST", body: { username: name.value.trim(), password: password.value } });
      onLogin(account);
    });
  };
  return form;
}

function workspace(account, onLogout) {
  const editor = account.role === "editor";
  const queueTitle = editor ? "Черновики" : "На проверке";
  const queue = node("div", { class: "editorial-queue" });
  const detail = node("div", { class: "editorial-panel editorial-detail" },
    empty(editor ? "Выберите черновик или создайте новый." : "Выберите статью для проверки."));
  const status = feedback();
  const queueStatus = feedback();
  const optionCache = new Map();
  let selected = null;
  let opened = 0;
  let offset = 0;
  let queueVersion = 0;
  const queueControls = node("fieldset", { class: "editorial-stack" }, queue, queueStatus);
  const refresh = button("Обновить список", "button", true);
  const more = button("Загрузить ещё", "button", true);
  more.hidden = true;
  queueControls.append(more, refresh);

  function getOptions(kind) {
    if (!optionCache.has(kind)) {
      optionCache.set(kind, publishedOptions(kind).catch((error) => {
        optionCache.delete(kind);
        throw error;
      }));
    }
    return optionCache.get(kind);
  }

  async function loadQueue(append = false) {
    const version = ++queueVersion;
    if (!append) offset = 0;
    message(queueStatus, "Загрузка списка…");
    try {
      const result = await requestJSON(`${articlesPath}?limit=${pageSize}&offset=${offset}`);
      if (version !== queueVersion) return;
      if (!append) queue.replaceChildren();
      if (!offset && !result.items.length) queue.append(empty(editor ? "Черновиков пока нет." : "Очередь проверки пуста."));
      for (const article of result.items) {
        const choice = node("button", { type: "button", class: "editorial-choice", "data-id": article.id,
          "aria-pressed": String(selected === article.id) }, node("span", {}, article.title),
          node("small", {}, kindNames[article.kind]));
        choice.onclick = () => openArticle(article.id);
        queue.append(choice);
      }
      offset += result.items.length;
      more.hidden = result.items.length < pageSize;
      message(queueStatus, "");
    } catch (error) {
      if (version === queueVersion) message(queueStatus, errorText(error), true);
    }
  }

  function onChange(text, article, publishedSlug) {
    if (article) {
      openArticle(article.id, text);
    } else {
      selected = null;
      detail.replaceChildren(empty(editor ? "Выберите следующий черновик или создайте новый." : "Выберите следующую статью для проверки."));
      status.replaceChildren(text);
      if (publishedSlug) status.append(" ", link("Открыть опубликованную статью", articleURL(publishedSlug), "text-link"));
      status.tabIndex = -1;
      status.focus();
    }
    loadQueue();
  }

  async function openArticle(id, text = "") {
    const version = ++opened;
    selected = id;
    for (const choice of queue.querySelectorAll("[data-id]")) {
      choice.setAttribute("aria-pressed", String(Number(choice.dataset.id) === selected));
    }
    message(status, text);
    detail.replaceChildren(loading());
    try {
      const article = id ? await requestJSON(`${articlesPath}/${id}`) : {};
      const changed = (...result) => {
        if (version === opened) onChange(...result);
        else loadQueue();
      };
      const content = editor ? await editorForm(article, getOptions, changed) : await reviewForm(article, changed);
      if (version === opened) {
        detail.replaceChildren(content);
        const title = content.querySelector("h2");
        title.tabIndex = -1;
        title.focus();
      }
    } catch (error) {
      if (version === opened) detail.replaceChildren(empty(errorText(error)));
    }
  }

  refresh.onclick = () => { optionCache.clear(); loadQueue(); };
  more.onclick = () => loadQueue(true);
  const exit = button("Выйти", "button", true);
  exit.onclick = () => run(exit, status, async () => {
    await requestJSON("/api/auth/logout", { method: "POST" });
    opened++;
    onLogout();
  });
  const sidebar = node("aside", { class: "editorial-panel editorial-stack" }, node("h2", {}, queueTitle));
  if (editor) {
    const create = button("Новый черновик");
    create.onclick = () => openArticle(null);
    sidebar.append(create);
  }
  sidebar.append(queueControls);
  loadQueue();
  return node("div", { class: "editorial-stack" },
    node("div", { class: "editorial-account" }, node("p", {}, `Вход выполнен · ${account.username}`), exit),
    status, node("div", { class: "editorial-layout" }, sidebar, detail));
}

export async function renderEditorial(main) {
  const content = node("div", { class: "editorial-stack" }, loading());
  function showLogin() {
    content.replaceChildren(heading("Редакция", "Войдите под аккаунтом редактора или модератора."), loginForm(showAccount));
  }
  function showAccount(account) {
    content.replaceChildren(heading(account.role === "editor" ? "Кабинет редактора" : "Кабинет модератора"),
      workspace(account, showLogin));
  }
  main.replaceChildren(content);
  try {
    showAccount(await requestJSON("/api/auth/session"));
  } catch (error) {
    if (error.status === 401) showLogin();
    else content.replaceChildren(heading("Редакция"), empty(errorText(error)));
  }
}
