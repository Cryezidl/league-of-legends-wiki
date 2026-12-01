import { articleURL, empty, field, heading, kindNames, link, loading, node, requestJSON, select } from "./ui.js";
import { profileEditor, profileReview } from "./character-profile.js";

const articlesPath = "/api/editorial/articles";
const pageSize = 25;
const relationships = {
  character: [
    ["character_region", "Связь с регионом", "region"],
    ["character_relationship", "Связь с персонажем", "character"],
  ],
  event: [
    ["event_location", "Место события", "location"],
    ["event_participation", "Участник события", "character"],
  ],
};
const relationshipNames = Object.fromEntries(Object.values(relationships).flat().map(([kind, label]) => [kind, label]));

function button(label, type = "button", secondary = false) {
  return node("button", { type, class: secondary ? "button secondary" : "button" }, label);
}

function input(name, attrs = {}, value = "") {
  return node("input", { name, ...attrs, value });
}

function textarea(name, rows, value, attrs = {}) {
  const control = node("textarea", { name, rows, ...attrs });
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
    case 400: return "Проверьте введённые данные. Для возврата нужно замечание, а для публикации у события нужен текст и дата.";
    case 401: return "Проверьте логин и пароль. Если сеанс завершился, обновите страницу и войдите снова.";
    case 403: return "Действие недоступно для этой роли.";
    case 404: return "Запись недоступна. Обновите список и проверьте её статус.";
    case 409: return "Адрес статьи уже занят или статья изменилась. Проверьте адрес либо откройте статью из обновлённого списка.";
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
    message(status, error.status === 400 && invalidInput ? invalidInput : errorText(error), true);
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

function displayLinks(items, remove) {
  const list = node("ul", { class: "editorial-list" });
  items.forEach((item, index) => {
    const row = node("li", {}, node("span", {},
      `${relationshipNames[item.kind] || item.kind} · ${item.label || `статья №${item.target_id}`}`));
    if (remove) {
      const deleteLink = button("Удалить", "button", true);
      deleteLink.setAttribute("aria-label", `Удалить связь ${item.label || item.target_id}`);
      deleteLink.onclick = () => remove(index);
      row.append(deleteLink);
    }
    list.append(row);
  });
  return items.length ? list : empty("Связей пока нет.");
}

function linkEditor(kind, items, getOptions) {
  const list = node("div");
  const status = feedback();
  function draw() {
    list.replaceChildren(displayLinks(items, (index) => {
      items.splice(index, 1);
      draw();
    }));
  }
  draw();
  const kinds = relationships[kind];
  if (!kinds) return list;
  const type = select("link-kind", "", "Выберите связь", kinds.map(([value, label]) => [value, label]));
  const target = select("link-target", "", "Выберите статью");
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
  const controls = node("fieldset", { class: "editorial-stack", "data-draft-operation": "" },
    node("div", { class: "editorial-fields" }, field("Тип связи", type), field("Связанная статья", target)),
    node("div", { class: "editorial-actions" }, add));
  add.onclick = () => run(controls, status, async () => {
    if (!target.value) return;
    const selectedType = type.value;
    const article = await reference(target.value);
    if (items.some((item) => item.target_id === article.id && item.kind === selectedType)) {
      message(status, "Эта связь уже добавлена.");
      return;
    }
    items.push({ target_id: article.id, kind: selectedType, label: article.title });
    draw();
  });
  return node("div", { class: "editorial-stack" }, list, controls, status);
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
    if (item.caption) preview.append(node("span", {}, item.caption));
    if (asset?.source_url && /^https?:\/\//i.test(asset.source_url)) {
      const source = link(asset.kind === "youtube" ? "Смотреть на YouTube" : "Источник иллюстрации", asset.source_url, "text-link");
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

function mediaEditor(items) {
  const type = select("media-type", "youtube", "Выберите тип", [["youtube", "Видео YouTube"], ["image", "Иллюстрация"]]);
  const title = input("media-title");
  const url = input("media-url", { inputmode: "url", placeholder: "https://…" });
  const file = input("media-file", { type: "file", accept: "image/png,image/jpeg,image/gif" });
  const caption = input("media-caption");
  const list = node("div");
  const status = feedback();
  const urlField = field("Ссылка на YouTube", url);
  const fileField = field("Файл изображения (PNG, JPEG или GIF)", file);
  const add = button("Добавить вложение", "button", true);
  const upload = node("fieldset", { class: "editorial-stack", "data-draft-operation": "" },
    node("div", { class: "editorial-fields" }, field("Вид вложения", type), field("Название вложения", title),
      urlField, fileField, field("Подпись к вложению", caption)), node("div", { class: "editorial-actions" }, add));
  function draw() {
    list.replaceChildren(attachmentCards(items, (index) => {
      items.splice(index, 1);
      draw();
    }));
  }
  function updateType() {
    const image = type.value === "image";
    fileField.hidden = !image;
    urlField.querySelector("label").textContent = image ? "Ссылка на источник изображения" : "Ссылка на YouTube";
    add.disabled = !type.value;
  }
  type.onchange = updateType;
  updateType();
  draw();

  add.onclick = () => {
    const image = type.value === "image";
    if (!title.value.trim() || !/^https?:\/\//i.test(url.value.trim()) || (image && !file.files.length)) {
      message(status, image ? "Укажите название, ссылку на источник и выберите изображение." : "Укажите название и ссылку на видео.", true);
      return;
    }
    if (image && file.files[0].size > 10 * 1024 * 1024) {
      message(status, "Максимальный размер изображения — 10 МБ.", true);
      return;
    }
    run(upload, status, async () => {
      let payload = { url: url.value.trim(), title: title.value.trim() };
      if (image) {
        payload = new FormData();
        payload.set("file", file.files[0]);
        payload.set("title", title.value.trim());
        payload.set("source_url", url.value.trim());
      }
      const asset = await requestJSON(`/api/editorial/media/${image ? "images" : "youtube"}`, { method: "POST", body: payload });
      items.push({ media_id: asset.id, caption: caption.value.trim(), asset });
      title.value = url.value = file.value = caption.value = "";
      draw();
      message(status, "Вложение добавлено. Сохраните черновик, чтобы прикрепить его к статье.");
    }, image ? "Проверьте формат изображения и ссылку на источник." : "Проверьте ссылку на YouTube.");
  };
  return node("div", { class: "editorial-stack" }, list, upload, status);
}

async function editorForm(article, getOptions, onChange) {
  const media = await attachments(article);
  let state = article;
  let articleKind = article.kind || "event";
  const connections = new Map([[articleKind, [...(article.links || [])]]]);
  let profileFields;
  const status = feedback();
  const type = select("draft-type", articleKind, "Выберите тип", Object.entries(kindNames));
  type.options[0].disabled = true;
  const title = input("title", { required: "" }, article.title);
  const slug = input("slug", { required: "", placeholder: "demo-event" }, article.slug);
  const body = textarea("body", 8, article.body || "");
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
  async function drawExtras() {
    articleKind = type.value;
    extras.replaceChildren();
    if (articleKind === "character") {
      profileFields ??= profileEditor(article.profile);
      extras.append(section("Профиль персонажа", profileFields.element));
    }
    if (articleKind === "event") extras.append(section("Хронология", node("div", { class: "editorial-fields" },
      field("Дата или эпоха", time), field("Число для сортировки", order))));
    if (articleKind === "location") extras.append(section("Регион", field("Родительский регион", region), regionStatus));
    if (articleKind === "region" || articleKind === "location") extras.append(section("Метка на карте",
      node("p", { class: "card-note" }, "Координаты от 0 до 1. Оставьте оба поля пустыми, если метка не нужна."),
      node("div", { class: "editorial-fields" }, field("Координата X", x), field("Координата Y", y))));
    if (relationships[articleKind]) {
      if (!connections.has(articleKind)) connections.set(articleKind, []);
      extras.append(section("Связи", linkEditor(articleKind, connections.get(articleKind), getOptions)));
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
    field("Заголовок", title), field("Текст статьи", body), extras, section("Медиа", mediaEditor(media)),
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
    if (sending && (!body.value.trim() || (articleKind === "event" && !time.value.trim()))) {
      message(status, "Перед отправкой заполните текст статьи и дату события, если оно выбрано.", true);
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
        region_id: regionID, links: connections.get(articleKind) || [],
        media: media.map(({ media_id, caption }, position) => ({ media_id, caption, position })),
        event: articleKind === "event" ? { time_label: time.value.trim(), order: order.value ? Number(order.value) : null } : null,
        marker: hasMarker ? { x: Number(x.value), y: Number(y.value) } : null,
      };
      if (articleKind === "character") payload.profile = profileFields.value();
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
  const profile = article.profile ? profileReview(article.profile) : [];
  return node("div", { class: "editorial-stack" }, title, node("p", { class: "card-note" }, meta),
    node("div", { class: "editorial-body" }, article.body || "Текст статьи отсутствует."),
    ...(profile.length ? [section("Профиль персонажа", ...profile)] : []),
    section("Связи", displayLinks(article.links)),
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
      openArticle(article.id, text, article);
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

  async function openArticle(id, text = "", saved = null) {
    const version = ++opened;
    selected = id;
    for (const choice of queue.querySelectorAll("[data-id]")) {
      choice.setAttribute("aria-pressed", String(Number(choice.dataset.id) === selected));
    }
    message(status, text);
    detail.replaceChildren(loading());
    try {
      const article = saved || (id ? await requestJSON(`${articlesPath}/${id}`) : {});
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
