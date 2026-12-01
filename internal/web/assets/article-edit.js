import { characterImages } from "./character-page.js";
import { legacyCharacterSummary, profileFieldEditor, protectedProfileImageURL } from "./character-profile.js";
import { detailsEditor, itemFields, regionFields } from "./article-details.js";
import { attachments, button, characterLinkEditor, input, linkPayload, mediaEditor, optionalLinksEditor, publishedOptions, reference, textarea } from "./editorial.js";
import { articleURL, field, link, loading, node, requestJSON, select } from "./ui.js";

const characterFields = [
  ["title", "Имя"],
  ["profile.titles", "Титул"],
  ["profile.summary", "Краткое описание"],
  ["profile.full_name", "Реальное имя"],
  ["profile.nicknames", "Другие имена"],
  ["profile.species", "Раса"],
  ["profile.age", "Возраст"],
  ["profile.statuses", "Статус"],
  ["profile.occupations", "Занятие"],
  ["character_regions", "Регион"],
  ["character_connections", "Отношения"],
  ["profile.biography", "Биография"],
  ["profile.traits", "Характер"],
  ["profile.abilities", "Способности"],
  ["character_media", "Медиа"],
];

const linkFields = {
  region_representative: "Представители",
  region_connection: "Связи",
  event_region: "Регионы события",
  event_location: "Места события",
  event_participation: "Участники",
};

const regionFieldsInEditor = regionFields.map(([key, label]) => [`region_details.${key}`, label]);
const itemFieldsInEditor = itemFields.map(([key, label]) => [`item_details.${key}`, label]);

function choices(article) {
  if (article.kind === "character") return characterFields;
  if (article.kind === "region") {
    const [symbol, summary, ...biography] = regionFieldsInEditor;
    return [["title", "Название"], symbol, summary,
      ["region_representative", linkFields.region_representative],
      ["region_connection", linkFields.region_connection],
      ...biography, ["marker", "Метка на карте"], ["media", "Медиа"]];
  }
  if (article.kind === "item") {
    return [["title", "Название"], ...itemFieldsInEditor, ["body", "История предмета"], ["media", "Медиа"]];
  }
  if (article.kind === "event") {
    return [["title", "Название"], ["event_region", linkFields.event_region], ["event_location", linkFields.event_location],
      ["event_participation", linkFields.event_participation], ["body", "Описание события"],
      ["event", "Дата и порядок события"], ["media", "Дополнительные медиа"]];
  }
  const fields = [["title", "Заголовок"], ["body", "Текст статьи"]];
  if (article.kind === "location") fields.push(["region_id", "Родительский регион"], ["marker", "Метка на карте"]);
  fields.push(["media", "Вложения"]);
  return fields;
}

function editorSection(title, content) {
  return node("section", { class: "editorial-block" }, node("h3", {}, title), content);
}

async function mediaFieldEditor(current, initialKind) {
  const items = await attachments(current);
  return {
    element: mediaEditor(items, initialKind),
    value: () => items.map(({ media_id, caption }, position) => ({ media_id, caption, position })),
  };
}

async function fieldEditor(current, key, label, page) {
  const profile = current.profile || {};
  if (key === "profile.summary") {
    const control = textarea("published-summary", 4, profile.summary ?? legacyCharacterSummary(current.body));
    return { element: field(label, control), value: () => control.value.trim() };
  }
  if (key.startsWith("profile.")) {
    const name = key.slice("profile.".length);
    return profileFieldEditor(name, label, profile[name], protectedProfileImageURL(current.id));
  }
  const [detailKey, property] = key.split(".");
  if (detailKey === "region_details" || detailKey === "item_details") {
    return { ...detailsEditor(current, current.kind, property), patchField: detailKey };
  }
  if (Object.hasOwn(linkFields, key)) {
    const items = current.links.map(item => ({ ...item }));
    const group = optionalLinksEditor(current, items, publishedOptions, key);
    if (current.kind === "region") {
      if (key === "region_representative") {
        const explicit = new Set(page.related.filter(item => item.kind === key).map(item => item.article.slug));
        const inherited = page.region_details?.representatives.filter(article => !explicit.has(article.slug)) || [];
        if (inherited.length) group.element.append(node("div", { class: "editorial-stack" },
          node("p", { class: "card-note" }, "Эти представители связаны с регионом из статей персонажей:"),
          node("ul", {}, ...inherited.map(article => node("li", {}, link(article.title, articleURL(article.slug), "text-link"))))));
      }
      return {
        element: group.element,
        value: () => ({
          links: linkPayload(items),
          representative_names: key === "region_representative" ? group.names() : current.region_details?.representative_names || [],
          connection_names: key === "region_connection" ? group.names() : current.region_details?.connection_names || [],
        }),
        patchField: "region_links",
      };
    }
    if (key === "event_region") {
      group.element.append(node("p", { class: "card-note" }, "Регионы локаций настраиваются в поле «Места события»."));
    }
    return {
      element: group.element,
      value: () => ({
        links: linkPayload(items),
        event_references: [
          ...(current.event_references || []).filter(entry => entry.kind !== key),
          ...group.references(),
        ],
      }),
      patchField: "event_links",
    };
  }
  switch (key) {
    case "title": {
      const control = input("published-title", { required: "", pattern: ".*\\S.*" }, current.title);
      return { element: field(label, control), value: () => control.value.trim() };
    }
    case "body": {
      const control = textarea("published-body", 8, current.body);
      return { element: field(label, control), value: () => control.value };
    }
    case "region_id": {
      const publicRegion = page.region;
      const options = await publishedOptions("region");
      const currentRegion = publicRegion && current.region_id ? await reference(publicRegion.slug).catch(() => null) : null;
      const known = currentRegion?.id === current.region_id && options.some(([slug]) => slug === publicRegion.slug);
      const saved = current.region_id ? (known ? `slug:${publicRegion.slug}` : "saved-region") : "";
      const regionChoices = options.map(([slug, title]) => [`slug:${slug}`, title]);
      if (saved === "saved-region") regionChoices.unshift([saved, `Сохранённый регион №${current.region_id}`]);
      const control = select("published-region", saved, "Без региона", regionChoices);
      return {
        element: field(label, control),
        value: async () => {
          if (!control.value) return null;
          if (control.value === saved) return current.region_id;
          return (await reference(control.value.slice("slug:".length))).id;
        },
      };
    }
    case "event": {
      const time = input("published-time", {}, current.event?.time_label);
      const order = input("published-order", { type: "number", min: "-2147483648", max: "2147483647" }, current.event?.order ?? "");
      return {
        element: node("div", { class: "editorial-fields" }, field("Дата или эпоха", time), field("Число для сортировки", order)),
        value: () => time.value.trim() || order.value
          ? { time_label: time.value.trim(), order: order.value ? Number(order.value) : null } : null,
      };
    }
    case "marker": {
      const attrs = { type: "number", min: "0", max: "1", step: "any" };
      const x = input("published-x", attrs, current.marker?.x ?? "");
      const y = input("published-y", attrs, current.marker?.y ?? "");
      function syncRequirements() {
        x.required = y.required = Boolean(x.value || y.value);
      }
      x.oninput = y.oninput = syncRequirements;
      syncRequirements();
      return {
        element: node("div", { class: "editorial-stack" },
          node("p", { class: "card-note" }, "Координаты от 0 до 1. Чтобы убрать метку, очистите оба поля."),
          node("div", { class: "editorial-fields" }, field("Координата X", x), field("Координата Y", y))),
        value: () => x.value || y.value ? { x: Number(x.value), y: Number(y.value) } : null,
      };
    }
    case "media":
      return mediaFieldEditor(current);
    case "character_regions": {
      const regions = profileFieldEditor("regions", "Регион", profile.regions);
      const kind = "character_region";
      const links = current.links.filter(item => item.kind === kind);
      return {
        element: node("div", { class: "editorial-stack" },
          regions.element,
          editorSection("Связи с регионами", characterLinkEditor(links, publishedOptions, kind))),
        value: () => ({ regions: regions.value(), links: linkPayload(links) }),
      };
    }
    case "character_connections": {
      const connections = profileFieldEditor("connections", label, profile.connections);
      const kind = "character_relationship";
      const links = current.links.filter(item => item.kind === kind);
      return {
        element: node("div", { class: "editorial-stack" }, connections.element,
          editorSection("Связи со статьями", characterLinkEditor(links, publishedOptions, kind))),
        value: () => ({ connections: connections.value(), links: linkPayload(links) }),
      };
    }
    case "character_media": {
      const media = await mediaFieldEditor(current, "image");
      const resources = profileFieldEditor("resources", "Ссылки на материалы", profile.resources);
      return {
        element: node("div", { class: "editorial-stack" }, editorSection("Вложения", media.element),
          editorSection("Ссылки на материалы", resources.element)),
        value: () => ({ media: media.value(), resources: resources.value() }),
      };
    }
  }
}

function editError(error) {
  switch (error.status) {
    case 400:
      if (error.message === "biography event must be a published event article") {
        return "Проверьте адрес события. Укажите slug опубликованной статьи о событии или оставьте поле пустым.";
      }
      return "Проверьте значение выбранного поля.";
    case 401: return "Сеанс завершился. Войдите в «Редакцию» снова.";
    case 403: return "Редактирование доступно редактору.";
    case 404: return "Статья недоступна для редактирования.";
    case 409: return "Статью уже изменили. Скопируйте свой текст, если нужно, и откройте редактор заново.";
    default: return "Не удалось выполнить запрос. Попробуйте ещё раз.";
  }
}

export async function mountArticleEdit(toolbar, page, onSaved) {
  const session = await requestJSON("/api/auth/session").catch(() => null);
  if (session?.role !== "editor") return;
  const path = `/api/editorial/published/${encodeURIComponent(page.article.slug)}`;
  const trigger = button("Редактировать", "button", true);
  trigger.setAttribute("aria-haspopup", "dialog");
  toolbar.prepend(trigger);
  const dialog = node("dialog", { class: "article-edit-dialog", "aria-labelledby": "article-edit-heading" });
  toolbar.after(dialog);
  let opening = 0;

  trigger.onclick = () => openEditor();
  if (page.article.kind === "character" && !characterImages(page).length) {
    const image = button("Добавить иллюстрацию", "button", true);
    image.setAttribute("aria-haspopup", "dialog");
    image.onclick = () => openEditor("character_media");
    trigger.after(image);
  }

  async function openEditor(initialField) {
    const request = ++opening;
    dialog.replaceChildren(node("h2", { id: "article-edit-heading" }, "Редактирование статьи"), loading());
    dialog.showModal();
    try {
      const current = await requestJSON(path);
      if (dialog.open && request === opening) fillForm(current, initialField);
    } catch (error) {
      if (!dialog.open || request !== opening) return;
      const close = button("Закрыть", "button", true);
      close.onclick = () => dialog.close();
      dialog.replaceChildren(node("h2", { id: "article-edit-heading" }, "Редактирование статьи"),
        node("p", { role: "status" }, editError(error)), close);
    }
  }

  function fillForm(current, initialField) {
    const fields = choices(current);
    const selection = select("published-field", initialField || fields[0][0], "Выберите поле", fields);
    const content = node("div");
    const notice = node("p", { class: "editorial-message", role: "status" });
    const save = button("Сохранить", "submit");
    const cancel = button("Отмена", "button", true);
    const controls = node("fieldset", { class: "editorial-stack" }, field("Поле статьи", selection), content,
      node("div", { class: "editorial-actions" }, save, cancel));
    const form = node("form", { class: "editorial-stack" }, controls, notice);
    let active;
    let version = 0;
    let saving = false;
    cancel.onclick = () => dialog.close();
    dialog.oncancel = (event) => {
      if (saving) event.preventDefault();
    };

    async function drawField() {
      const request = ++version;
      const key = selection.value;
      active = null;
      save.disabled = true;
      notice.textContent = "";
      content.replaceChildren();
      if (!key) return;
      content.append(loading());
      try {
        const editor = await fieldEditor(current, key, fields.find(([value]) => value === key)[1], page);
        if (request !== version) return;
        active = editor;
        content.replaceChildren(editor.element);
        save.disabled = false;
      } catch (error) {
        if (request !== version) return;
        content.replaceChildren();
        notice.textContent = editError(error);
      }
    }
    selection.onchange = drawField;
    form.onsubmit = async (event) => {
      event.preventDefault();
      if (!active || saving || selection.disabled) return;
      if (content.querySelector("[data-draft-operation][disabled]")) {
        notice.textContent = "Дождитесь добавления связи или вложения.";
        return;
      }
      saving = controls.disabled = true;
      notice.textContent = "Сохранение…";
      try {
        const value = await active.value();
        const key = selection.value;
        await requestJSON(path, { method: "PATCH", body: { revision: current.revision, field: active.patchField || key, value } });
        dialog.close();
        onSaved(key);
      } catch (error) {
        notice.textContent = editError(error);
        if (error.status === 409) selection.disabled = save.disabled = true;
      } finally {
        saving = controls.disabled = false;
      }
    };
    dialog.replaceChildren(node("h2", { id: "article-edit-heading" }, `Редактирование · ${current.title}`), form);
    drawField();
    selection.focus();
  }
}
