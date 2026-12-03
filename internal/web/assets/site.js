import { articleURL, empty, field, heading, kindNames, link, loading, node, requestJSON, select, sourceLink } from "./ui.js";
import { characterImages, characterPage, characterPortraits, publicImageURL } from "./character-page.js";
import { modelPreview } from "./model-preview.js";

const main = document.querySelector("#main");
const currentURL = new URL(window.location.href);
const groupNames = {
  region: "Регионы",
  location: "Локации",
  character: "Персонажи",
  event: "События",
  item: "Предметы",
};
const pageSize = 12;
const videoPosters = { "aR-KAldshAE": "/assets/warriors.webp" };
const regionIllustrations = {
  // Riot Games Universe galleries.
  demacia: {
    src: "/assets/demacia.webp",
    alt: "Светлый зал Демасии с колоннами и статуями",
  },
  freljord: {
    src: "/assets/freljord.webp",
    alt: "Снежная долина Фрельйорда у ледяных гор",
  },
};

function urlFor(path, values = {}) {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(values)) {
    if (value) query.set(name, value);
  }
  return query.size ? `${path}?${query}` : path;
}

function get(path, values) {
  return requestJSON(urlFor(path, values));
}

function setTitle(title) {
  document.title = title ? `${title} · Атлас Рунтерры` : "Атлас Рунтерры";
}

function showError(container, error) {
  if (error.status === 404) {
    setTitle("Статья не найдена");
    container.replaceChildren(heading("Статья не найдена"), link("Перейти в каталог", "/catalog", "button"));
    return;
  }
  const retry = node("button", { class: "button secondary", type: "button" }, "Повторить");
  retry.addEventListener("click", () => window.location.reload());
  container.replaceChildren(node("div", { class: "notice error", role: "alert" },
    node("p", {}, "Не удалось загрузить данные. Попробуйте ещё раз."), retry));
}

function markNavigation(path) {
  for (const anchor of document.querySelectorAll(".site-nav a, .catalog-link")) {
    if (anchor.getAttribute("href") === path) anchor.setAttribute("aria-current", "page");
  }
}

function regionIllustration(card, page) {
  const media = page?.media.find(item => item.kind === "image" && publicImageURL.test(item.image_url));
  return media
    ? { src: media.image_url, alt: media.caption || media.title || card.title }
    : Object.hasOwn(regionIllustrations, card.slug) ? regionIllustrations[card.slug] : null;
}

function regionCard(card, page) {
  const illustration = regionIllustration(card, page);
  const summary = page?.region_details?.summary ?? page?.body.trim().split(/\n\s*\n/, 1)[0];
  const body = node("div", { class: "region-copy" },
    node("h3", {}, link(card.title, articleURL(card.slug), "region-title")));
  if (summary) body.append(node("p", {}, summary));

  const row = node("article", { class: "region-card" });
  if (illustration) {
    row.classList.add("region-card-illustrated");
    row.append(node("img", { class: "region-image", src: illustration.src, alt: illustration.alt }));
  }
  row.append(body);
  return row;
}

async function regionList(items) {
  const pages = await Promise.all(items.map(card =>
    get(`/api/articles/${encodeURIComponent(card.slug)}`).catch(() => null)));
  return node("div", { class: "region-list" }, ...items.map((card, index) => regionCard(card, pages[index])));
}

function articleCard(card, note = "") {
  const content = node("a", { class: "article-card", href: articleURL(card.slug) },
    node("span", { class: `type-label type-${card.kind}` }, kindNames[card.kind] || "Статья"),
    node("span", { class: "article-card-title" }, card.title));
  if (card.kind === "item" && publicImageURL.test(card.image_url)) {
    content.prepend(node("img", { class: "item-card-image", src: card.image_url, alt: "", loading: "lazy" }));
  }
  if (note) content.append(node("span", { class: "card-note" }, note));
  return content;
}

function cardGrid(items) {
  return node("div", { class: "article-grid" }, ...items.map(item => articleCard(item)));
}

function articleSection(title, ...content) {
  return node("section", { class: "article-section" }, node("h2", {}, title), ...content);
}

function portraitCard(article, description) {
  const card = articleCard(article, description);
  if (article.kind === "character") {
    const portrait = publicImageURL.test(article.image_url) ? article.image_url
      : Object.hasOwn(characterPortraits, article.slug) ? characterPortraits[article.slug] : "";
    if (portrait) card.prepend(node("img", { class: "article-card-portrait", src: portrait, alt: "", loading: "lazy" }));
  }
  return card;
}

function referenceGrid(articles, names) {
  return node("div", { class: "article-grid" }, ...articles.map(article => portraitCard(article)),
    ...names.map(name => node("div", { class: "article-card" }, node("span", { class: "article-card-title" }, name))));
}

function timelineTrack(items) {
  const earlier = node("button", { class: "button secondary", type: "button" }, "Раньше");
  const later = node("button", { class: "button secondary", type: "button" }, "Позже");
  const track = node("div", { class: "timeline-window", tabindex: "0", role: "region", "aria-label": "Линия событий" },
    node("ol", { class: "timeline-list" }, ...items.map(({ article, time_label, order }) =>
      node("li", {},
        node("span", { class: "timeline-marker", "aria-hidden": "true" }),
        node("div", { class: "event-label" }, time_label || (order == null ? "Время неизвестно" : "В хронологии Рунтерры")),
        link(article.title, articleURL(article.slug), "event-title")))));
  const update = () => {
    earlier.disabled = track.scrollLeft < 2;
    later.disabled = track.scrollLeft + track.clientWidth >= track.scrollWidth - 2;
  };
  track.addEventListener("scroll", update, { passive: true });
  new ResizeObserver(update).observe(track);
  earlier.addEventListener("click", () => track.scrollBy({ left: -track.clientWidth * .75 }));
  later.addEventListener("click", () => track.scrollBy({ left: track.clientWidth * .75 }));
  let drag;
  track.addEventListener("pointerdown", event => {
    if (event.pointerType === "mouse" && event.button === 0) {
      drag = { id: event.pointerId, x: event.clientX, scroll: track.scrollLeft };
    }
  });
  track.addEventListener("pointermove", event => {
    if (!drag || drag.id !== event.pointerId || !(event.buttons & 1)) return;
    const distance = event.clientX - drag.x;
    if (Math.abs(distance) < 5 && !track.hasPointerCapture(event.pointerId)) return;
    if (!track.hasPointerCapture(event.pointerId)) track.setPointerCapture(event.pointerId);
    track.scrollLeft = drag.scroll - distance;
  });
  track.addEventListener("pointerup", () => { drag = null; });
  track.addEventListener("pointercancel", () => { drag = null; });
  track.addEventListener("dragstart", event => event.preventDefault());
  return node("section", { class: "timeline-panel", "aria-label": "Хронология событий" },
    node("div", { class: "timeline-controls" }, earlier, later), track);
}

function searchForm() {
  const input = node("input", {
    id: "search",
    name: "q",
    type: "search",
    placeholder: "Персонаж, место, событие или предмет",
  });
  return node("form", { class: "atlas-search", action: "/catalog", role: "search" },
    node("label", { for: "search" }, "Поиск по справочнику"),
    node("div", { class: "atlas-search-controls" }, input,
      node("button", { class: "button", type: "submit" }, "Найти")));
}

function directory(entries) {
  return node("ul", { class: "directory" }, ...entries.map(({ title, description, href }) =>
    node("li", {}, node("h3", {}, link(title, href)), node("p", {}, description))));
}

function home() {
  markNavigation("/");
  main.replaceChildren(
    node("section", { class: "atlas-intro", "aria-labelledby": "atlas-title" },
      node("div", { class: "atlas-heading" },
        node("h1", { id: "atlas-title" }, "Вселенная Рунтерры"),
        node("p", {}, "Рунтерра — мир League of Legends. Его история читается через судьбы персонажей, конфликты регионов, комиксы и синематики.")),
      searchForm()),
    node("div", { class: "atlas-index" },
      node("section", { class: "atlas-section" }, node("h2", {}, "Комиксы"), directory([
        { title: "Люкс", description: "История Люкс и её магии в Демасии.", href: "https://universe.leagueoflegends.com/en_US/comic/lux/issue-1/0/" },
        { title: "Эш · Warmother", description: "Путь Эш к лидерству во Фрельйорде.", href: "https://universe.leagueoflegends.com/en_US/comic/ashewarmother/issue-1/0/" },
      ])),
      node("section", { class: "atlas-section" }, node("h2", {}, "Синематики"), mediaFigure({
        kind: "youtube", title: "Warriors", caption: "Синематик сезона 2020",
        youtube_video_id: "aR-KAldshAE", source_url: "https://www.youtube.com/watch?v=aR-KAldshAE",
      }))),
  );
}

async function items() {
  setTitle("Предметы");
  markNavigation("/items");
  const offset = offsetFromURL();
  const results = node("div", { class: "result-list" }, loading());
  main.replaceChildren(heading("Предметы", "Артефакты и оружие, которые встречаются в историях Рунтерры."), results);
  const { items } = await get("/api/articles", { type: "item", offset, limit: pageSize + 1 });
  results.replaceChildren(items.length ? cardGrid(items.slice(0, pageSize)) : empty("Предметы пока не опубликованы."),
    pagination("/items", {}, offset, items.length > pageSize));
}

function universes() {
  setTitle("Другие вселенные");
  markNavigation("/universes");
  main.replaceChildren(heading("Другие вселенные", "Альтернативные миры League of Legends."), directory([
    { title: "Star Guardian", description: "Юные воины защищают свет звёзд.", href: "https://universe.leagueoflegends.com/en_US/star-guardian/" },
    { title: "Odyssey", description: "Космическая история экипажа «Утренней звезды».", href: "https://universe.leagueoflegends.com/en_US/odyssey/" },
  ]));
}

function filtersFromURL(keys) {
  const filters = {};
  for (const key of keys) filters[key] = currentURL.searchParams.get(key) || "";
  return filters;
}

function offsetFromURL() {
  const offset = Number(currentURL.searchParams.get("offset"));
  return Number.isSafeInteger(offset) && offset > 0 ? offset : 0;
}

function pagination(path, filters, offset, hasNext) {
  if (!offset && !hasNext) return document.createDocumentFragment();
  const bar = node("nav", { class: "pagination", "aria-label": "Страницы результатов" });
  if (offset) {
    bar.append(link("Предыдущая", urlFor(path, { ...filters, offset: Math.max(0, offset - pageSize) }), "button secondary"));
  }
  if (hasNext) bar.append(link("Следующая", urlFor(path, { ...filters, offset: offset + pageSize }), "button secondary"));
  return bar;
}

async function listArticleCards(kind, q = "") {
  const cards = [];
  const limit = 100;
  for (let offset = 0; ; offset += limit) {
    const { items } = await get("/api/articles", { type: kind, q, limit, offset });
    cards.push(...items);
    if (items.length < limit) return cards;
  }
}

async function articleOptions(kind) {
  return (await listArticleCards(kind)).map(({ slug, title }) => [slug, title]);
}

async function catalog() {
  setTitle("Каталог");
  markNavigation("/catalog");
  const filters = filtersFromURL(["q", "type", "region"]);
  const offset = offsetFromURL();
  const results = node("div", { class: "result-list", "aria-live": "polite" }, loading());
  const form = node("form", { class: "filter-bar", action: "/catalog", role: "search" });
  main.replaceChildren(heading("Каталог", "Поиск по регионам, локациям, персонажам, событиям и предметам."), form, results);
  const regions = await articleOptions("region");
  form.append(
    field("Поиск", node("input", { type: "search", name: "q", value: filters.q, placeholder: "Название или слово из статьи" })),
    field("Тип статьи", select("type", filters.type, "Все типы", Object.entries(groupNames))),
    field("Регион", select("region", filters.region, "Все регионы", regions)),
    node("button", { class: "button", type: "submit" }, "Найти"),
  );
  const { items } = await get("/api/articles", { ...filters, offset, limit: pageSize + 1 });
  results.replaceChildren(
    items.length ? cardGrid(items.slice(0, pageSize)) : empty("По этому запросу ничего не найдено."),
    pagination("/catalog", filters, offset, items.length > pageSize),
  );
}

async function regions() {
  setTitle("Регионы");
  markNavigation("/regions");
  const offset = offsetFromURL();
  const results = node("div", {}, loading());
  main.replaceChildren(heading("Регионы", "Откройте регион, чтобы увидеть его локации, персонажей и события."), results);
  const [{ items }, markers] = await Promise.all([
    get("/api/articles", { type: "region", offset, limit: pageSize + 1 }),
    get("/api/map/markers").catch(() => null),
  ]);
  const sidebar = node("div", { class: "atlas-map-list" },
    node("h2", {}, "Список регионов"),
    items.length ? await regionList(items.slice(0, pageSize)) : empty("Регионы пока не опубликованы."),
    pagination("/regions", {}, offset, items.length > pageSize));
  const map = node("div", { class: "atlas-map" },
    node("img", { src: "/assets/runeterra-map.webp", alt: "Географическая карта Рунтерры" }));
  for (const point of markers?.items ?? []) {
    if (point.article.kind !== "region") continue;
    // The original demo coordinates predate this crop of the map.
    let { x, y } = point;
    if (point.article.slug === "demacia" && x === .29 && y === .55) [x, y] = [.285, .448];
    if (point.article.slug === "freljord" && x === .43 && y === .24) [x, y] = [.315, .26];
    const pin = link(point.article.title, articleURL(point.article.slug), "map-pin");
    if (x > .65) pin.classList.add("map-pin-right");
    pin.style.left = `clamp(.7rem, ${x * 100}%, 100% - .7rem)`;
    pin.style.top = `clamp(.8rem, ${y * 100}%, 100% - 1.35rem)`;
    map.append(pin);
  }
  results.replaceChildren(
    node("div", { class: "atlas-map-layout" },
      node("figure", { class: "atlas-map-figure" }, map,
        node("figcaption", {}, sourceLink("https://map.leagueoflegends.com/en_US", "Карта мира · Riot Games")),
        ...(!markers ? [empty("Не удалось загрузить метки. Регионы доступны в списке.")] : [])),
      sidebar),
  );
}

async function timeline() {
  setTitle("Таймлайн");
  markNavigation("/timeline");
  const filters = filtersFromURL(["region", "character"]);
  const offset = offsetFromURL();
  const results = node("div", { class: "result-list", "aria-live": "polite" }, loading());
  const form = node("form", { class: "filter-bar timeline-filter", action: "/timeline" });
  main.replaceChildren(heading("Таймлайн", "События Рунтерры в порядке, в котором они происходили в мире."), form, results);
  const [regions, people] = await Promise.all([articleOptions("region"), articleOptions("character")]);
  form.append(
    field("Регион", select("region", filters.region, "Все регионы", regions)),
    field("Персонаж", select("character", filters.character, "Все персонажи", people)),
    node("button", { class: "button", type: "submit" }, "Показать"),
  );
  const { items } = await get("/api/timeline", { ...filters, offset, limit: pageSize + 1 });
  results.replaceChildren(
    items.length ? timelineTrack(items.slice(0, pageSize)) : empty("Для выбранных фильтров событий нет."),
    pagination("/timeline", filters, offset, items.length > pageSize),
  );
}

function characterPreview(page) {
  const card = page.article;
  const portrait = characterImages(page)[0];
  const region = page.related.find(item => item.article.kind === "region")?.article;
  const bio = node("div", { class: "character-bio" }, node("h2", {}, card.title));
  if (region) bio.append(node("p", { class: "character-origin" }, link(region.title, articleURL(region.slug))));
  const summary = page.profile?.summary ?? page.body.trim().split(/\n\s*\n/, 1)[0];
  if (summary) bio.append(node("p", { class: "character-summary" }, summary));
  bio.append(link("На страницу персонажа", articleURL(card.slug), "button"));
  const preview = node("article", { class: "character-preview" });
  if (portrait) {
    preview.classList.add("character-preview-illustrated");
    preview.append(node("img", { class: "character-art", src: portrait.src, alt: portrait.alt }));
  }
  preview.append(bio);
  return preview;
}

async function characters() {
  setTitle("Персонажи");
  markNavigation("/characters");
  const search = node("input", { type: "search", name: "character-search", placeholder: "Имя персонажа" });
  const list = node("div", { class: "character-list", "aria-live": "polite" }, loading());
  const detail = node("div", { class: "character-detail", "aria-live": "polite" }, loading());
  let selected = currentURL.searchParams.get("character") || "ashe";
  let choices = [];
  let selectionVersion = 0;
  let searchVersion = 0;
  let timer;
  main.replaceChildren(heading("Персонажи"), node("div", { class: "character-browser" },
    node("aside", { class: "character-sidebar" }, field("Поиск персонажа", search), list), detail));

  function showChoices() {
    if (!choices.length) {
      list.replaceChildren(empty("Персонажи не найдены."));
      return;
    }
    list.replaceChildren(...choices.map(({ slug, title, image_url }) => {
      const button = node("button", { class: "character-choice", type: "button", "aria-pressed": String(slug === selected) });
      const portrait = publicImageURL.test(image_url) ? image_url
        : Object.hasOwn(characterPortraits, slug) ? characterPortraits[slug] : "";
      if (portrait) button.append(node("img", { src: portrait, alt: "", loading: "lazy" }));
      button.append(node("span", {}, title));
      button.addEventListener("click", () => choose(slug, true));
      return button;
    }));
  }

  async function choose(slug, updateURL = false) {
    const request = ++selectionVersion;
    selected = slug;
    for (const [index, button] of [...list.querySelectorAll("button")].entries()) {
      button.setAttribute("aria-pressed", String(choices[index].slug === selected));
    }
    if (updateURL) history.replaceState(null, "", urlFor("/characters", { character: slug }));
    detail.replaceChildren(loading());
    try {
      const page = await get(`/api/articles/${encodeURIComponent(slug)}`);
      if (request === selectionVersion) detail.replaceChildren(characterPreview(page));
    } catch (error) {
      if (request === selectionVersion) showError(detail, error);
    }
  }

  async function searchCharacters(query, request) {
    try {
      const matches = await listArticleCards("character", query);
      if (request !== searchVersion) return;
      choices = matches;
      if (!choices.some(({ slug }) => slug === selected)) selected = choices[0]?.slug;
      showChoices();
      if (selected) choose(selected);
      else {
        ++selectionVersion;
        detail.replaceChildren(empty("Нет персонажей для просмотра."));
      }
    } catch (error) {
      if (request === searchVersion) showError(list, error);
    }
  }

  search.addEventListener("input", () => {
    clearTimeout(timer);
    const request = ++searchVersion;
    timer = setTimeout(() => searchCharacters(search.value, request), 200);
  });
  await searchCharacters("", ++searchVersion);
}

function mediaFigure(item) {
  const title = item.title || item.caption || "Медиа";
  const figure = node("figure", { class: "media-figure" });
  if (item.kind === "image" && publicImageURL.test(item.image_url)) {
    figure.append(node("img", { src: item.image_url, alt: item.caption || item.title || "Иллюстрация", loading: "lazy" }));
  } else if (item.kind === "model" && publicImageURL.test(item.model_url)) {
    figure.append(modelPreview(item.model_url, title));
  } else if (item.kind === "youtube" && /^[A-Za-z0-9_-]{11}$/.test(item.youtube_video_id || "")) {
    const player = node("div", { class: "video-player" });
    const videoID = item.youtube_video_id;
    const thumbnails = `https://i.ytimg.com/vi/${videoID}`;
    const poster = node("img", {
      class: "video-poster", alt: "", loading: "lazy", referrerpolicy: "no-referrer",
    });
    poster.addEventListener("error", () => {
      poster.addEventListener("error", () => poster.remove(), { once: true });
      poster.src = `${thumbnails}/mqdefault.jpg`;
    }, { once: true });
    poster.src = videoPosters[videoID] || `${thumbnails}/maxresdefault.jpg`;
    player.append(poster);
    player.append(node("a", {
      href: `https://www.youtube.com/watch?v=${videoID}`, class: "button secondary",
      target: "_blank", rel: "noopener noreferrer",
    }, "Смотреть на YouTube"));
    figure.append(player);
  }
  figure.append(node("figcaption", {},
    node("strong", {}, title),
    ...(item.caption && item.caption !== title ? [node("p", {}, item.caption)] : []),
    ...(item.kind !== "youtube" ? [sourceLink(item.source_url, "Источник")] : [])),
  );
  return figure;
}

function relatedSections(related) {
  const groups = [];
  for (const [kind, title] of Object.entries(groupNames)) {
    const items = related.filter(link => link.article.kind === kind);
    if (items.length) {
      groups.push(node("section", { class: "related-group" },
        node("h3", {}, title),
        node("div", { class: "article-grid" }, ...items.map(item => articleCard(item.article, item.label)))));
    }
  }
  return groups;
}

function regionContent(entry, header, page) {
  const details = page.region_details || {};
  if (publicImageURL.test(details.symbol_url)) {
    header.prepend(node("img", { class: "article-symbol", src: details.symbol_url, alt: `Символ региона «${page.article.title}»` }));
  }
  const illustration = regionIllustration(page.article, page);
  if (illustration) {
    const identity = node("div", {}, ...header.children);
    header.classList.add("region-heading-with-cover");
    header.replaceChildren(identity, node("img", {
      class: "region-heading-cover", src: illustration.src, alt: illustration.alt,
    }));
  }
  const summary = details.summary ?? page.body;
  if (summary) header.append(node("p", { class: "article-summary" }, summary));
  const representatives = details.representatives || [];
  const connections = details.connections || details.related_characters || [];
  if (representatives.length || details.representative_names?.length) {
    entry.append(articleSection("Представители", referenceGrid(representatives, details.representative_names || [])));
  }
  if (connections.length || details.connection_names?.length) {
    entry.append(articleSection("Связи", referenceGrid(connections, details.connection_names || [])));
  }
  const biography = [["history", "История"], ["geography", "География"], ["culture", "Культура"]]
    .filter(([key]) => details[key]).map(([key, title]) => node("section", { class: "article-chapter" },
      node("h3", {}, title), node("div", { class: "article-body" }, details[key])));
  if (biography.length) entry.append(articleSection("Биография региона", ...biography));
  entry.append(articleSection("Хронология",
    link("Открыть таймлайн", urlFor("/timeline", { region: page.article.slug }), "button secondary")));
  if (!page.region_details) return page.related;
  return page.related.filter(({ kind, incoming }) => {
    if (kind === "character_region" || kind === "region_representative") return false;
    return incoming || (kind !== "region_related_character" && kind !== "region_connection");
  });
}

function eventContent(entry, page) {
  const details = page.event_details;
  if (details) {
    const references = details.references || [];
    for (const [cards, kind, title] of [
      [details.regions, "event_region", "Регионы события"],
      [details.locations || [], "event_location", "Места события"],
    ]) {
      const names = references.filter(item => item.kind === kind).map(item => item.name);
      if (cards.length || names.length) entry.append(articleSection(title, referenceGrid(cards, names)));
    }
    const participants = details.participants.map(({ character, description }) => portraitCard(character, description));
    for (const { name, description } of references.filter(item => item.kind === "event_participation")) {
      participants.push(node("div", { class: "article-card" }, node("span", { class: "article-card-title" }, name),
        ...(description ? [node("span", { class: "card-note" }, description)] : [])));
    }
    if (participants.length) entry.append(articleSection("Участники", node("div", { class: "article-grid" }, ...participants)));
  }
  if (page.body) entry.append(articleSection("Описание события", node("div", { class: "article-body" }, page.body)));
  return details ? page.related.filter(({ kind }) => kind !== "event_region" && kind !== "event_participation" &&
    (kind !== "event_location" || !details.locations)) : page.related;
}

function itemContent(entry, header, page) {
  const details = page.item_details || {};
  const facts = [["type", "Тип предмета"], ["origin", "Происхождение"]].filter(([key]) => details[key]);
  if (facts.length) header.append(node("dl", { class: "article-facts" }, ...facts.map(([key, title]) =>
    node("div", {}, node("dt", {}, title), node("dd", {}, details[key])))));
  if (page.body) entry.append(articleSection("История", node("div", { class: "article-body" }, page.body)));
}

async function article(slug) {
  main.replaceChildren(loading());
  const page = await get(`/api/articles/${encodeURIComponent(slug)}`);
  renderArticle(page);
}

function renderArticle(page, savedField = "") {
  const card = page.article;
  const toolbar = node("div", { class: "article-edit-toolbar" });
  if (savedField) toolbar.append(node("p", { class: "editorial-message", role: "status" }, "Изменения сохранены."));
  import("./article-edit.js")
    .then(({ mountArticleEdit }) => mountArticleEdit(toolbar, page, async (key) => {
      try {
        const updated = await get(`/api/articles/${encodeURIComponent(card.slug)}`);
        renderArticle(updated, key);
      } catch {
        toolbar.append(node("p", { class: "editorial-message", role: "status" },
          "Изменения сохранены. Обновите страницу, чтобы их увидеть."));
      }
    })).catch(() => {});
  markNavigation(({ character: "/characters", region: "/regions", location: "/regions", event: "/timeline", item: "/items" })[card.kind] || "/catalog");
  setTitle(card.title);
  if (card.kind === "character") {
    const videos = page.media.filter(item => item.kind === "youtube").map(mediaFigure);
    const entry = characterPage(page, videos);
    const savedFacts = savedField.startsWith("profile.") &&
      !["profile.biography", "profile.titles", "profile.summary", "profile.traits", "profile.abilities"].includes(savedField);
    if (savedFacts || savedField === "character_regions" || savedField === "character_connections") {
      entry.querySelector(".character-facts").open = true;
    }
    main.replaceChildren(toolbar, entry);
    return;
  }
  const [originLabel, originPath] = ({
    region: ["Регионы", "/regions"], event: ["Таймлайн", "/timeline"], item: ["Предметы", "/items"],
  })[card.kind] || (page.region ? ["Регионы", "/regions"] : ["Каталог", "/catalog"]);
  const origin = link(originLabel, originPath);
  const crumbs = node("nav", { class: "breadcrumbs", "aria-label": "Путь к статье" }, origin);
  if (page.region) crumbs.append(link(page.region.title, articleURL(page.region.slug)));
  const header = node("header", { class: "page-heading article-heading" },
    node("p", { class: `type-label type-${card.kind}` }, kindNames[card.kind] || "Статья"),
    node("h1", {}, card.title));
  const entry = node("article", { class: "article-page" }, crumbs, header);
  let related = page.related;
  switch (card.kind) {
    case "region": related = regionContent(entry, header, page); break;
    case "event": related = eventContent(entry, page); break;
    case "item": itemContent(entry, header, page); break;
    default:
      if (page.body) entry.append(node("div", { class: "article-body" }, page.body));
  }
  if (page.media.length) entry.append(articleSection(card.kind === "event" ? "Дополнительные медиа" : "Медиа",
    node("div", { class: "media-grid" }, ...page.media.map(mediaFigure))));
  if (related.length) entry.append(articleSection("Связанные статьи", ...relatedSections(related)));
  main.replaceChildren(toolbar, entry);
}

async function render() {
  switch (currentURL.pathname) {
    case "/": return home();
    case "/catalog": return catalog();
    case "/characters": return characters();
    case "/regions": return regions();
    case "/timeline": return timeline();
    case "/items": return items();
    case "/universes": return universes();
    case "/editorial": {
      setTitle("Редакция");
      const { renderEditorial } = await import("./editorial.js");
      return renderEditorial(main);
    }
    default: {
      const slug = decodeURIComponent(currentURL.pathname.slice("/articles/".length));
      return article(slug);
    }
  }
}

render().catch(error => showError(main, error));
