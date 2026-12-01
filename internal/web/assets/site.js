import { articleURL, empty, field, heading, kindNames, link, loading, node, requestJSON, select, sourceLink } from "./ui.js";
import { characterImages, characterPage, characterPortraits, publicImageURL } from "./character-page.js";

const main = document.querySelector("#main");
const currentURL = new URL(window.location.href);
const groupNames = {
  region: "Регионы",
  location: "Локации",
  character: "Персонажи",
  event: "События",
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

function regionCard(card, page) {
  const media = page?.media.find(item => item.kind === "image" && publicImageURL.test(item.image_url));
  const illustration = media
    ? { src: media.image_url, alt: media.caption || media.title || card.title }
    : Object.hasOwn(regionIllustrations, card.slug) ? regionIllustrations[card.slug] : null;
  const summary = page?.body.trim().split(/\n\s*\n/, 1)[0];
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
  if (note) content.append(node("span", { class: "card-note" }, note));
  return content;
}

function cardGrid(items) {
  return node("div", { class: "article-grid" }, ...items.map(item => articleCard(item)));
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
    placeholder: "Имя, место или событие",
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

function items() {
  setTitle("Предметы");
  markNavigation("/items");
  main.replaceChildren(heading("Предметы", "Артефакты и оружие, которые встречаются в историях Рунтерры."), directory([
    { title: "Лук из Истинного льда", description: "Оружие Эш, предводительницы аваросанцев.", href: articleURL("ashe") },
    { title: "Петрицитовые оковы", description: "Оковы, которые носил Сайлас в заключении.", href: articleURL("sylas") },
  ]));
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

async function articleOptions(kind, q = "") {
  const choices = [];
  const limit = 100;
  for (let offset = 0; ; offset += limit) {
    const { items } = await get("/api/articles", { type: kind, q, limit, offset });
    for (const { slug, title } of items) choices.push([slug, title]);
    if (items.length < limit) return choices;
  }
}

async function catalog() {
  setTitle("Каталог");
  markNavigation("/catalog");
  const filters = filtersFromURL(["q", "type", "region"]);
  const offset = offsetFromURL();
  const results = node("div", { class: "result-list", "aria-live": "polite" }, loading());
  const form = node("form", { class: "filter-bar", action: "/catalog", role: "search" });
  main.replaceChildren(heading("Каталог", "Поиск по регионам, локациям, персонажам и событиям."), form, results);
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
  if (page.body.trim()) bio.append(node("p", { class: "character-summary" }, page.body.trim().split(/\n\s*\n/, 1)[0]));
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
    list.replaceChildren(...choices.map(([slug, title]) => {
      const button = node("button", { class: "character-choice", type: "button", "aria-pressed": String(slug === selected) });
      if (Object.hasOwn(characterPortraits, slug)) {
        button.append(node("img", { src: characterPortraits[slug], alt: "", loading: "lazy" }));
      }
      button.append(node("span", {}, title));
      button.addEventListener("click", () => choose(slug, true));
      return button;
    }));
  }

  async function choose(slug, updateURL = false) {
    const request = ++selectionVersion;
    selected = slug;
    for (const [index, button] of [...list.querySelectorAll("button")].entries()) {
      button.setAttribute("aria-pressed", String(choices[index][0] === selected));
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
      const matches = await articleOptions("character", query);
      if (request !== searchVersion) return;
      choices = matches;
      if (!choices.some(([slug]) => slug === selected)) selected = choices[0]?.[0];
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
  } else if (item.kind === "youtube" && /^[A-Za-z0-9_-]{11}$/.test(item.youtube_video_id || "")) {
    const player = node("div", { class: "video-player" });
    const poster = videoPosters[item.youtube_video_id];
    if (poster) player.append(node("img", { class: "video-poster", src: poster, alt: "", loading: "lazy" }));
    const play = node("button", { type: "button", class: "button secondary" }, "Смотреть видео");
    play.addEventListener("click", () => {
      const frame = node("iframe", {
        src: `https://www.youtube-nocookie.com/embed/${item.youtube_video_id}?autoplay=1`,
        title,
        allow: "autoplay; encrypted-media; picture-in-picture; fullscreen",
        allowfullscreen: "",
      });
      player.replaceChildren(frame);
      frame.focus();
    });
    player.append(play);
    figure.append(player);
  }
  figure.append(node("figcaption", {},
    node("strong", {}, title),
    ...(item.caption && item.caption !== title ? [node("p", {}, item.caption)] : []),
    sourceLink(item.source_url, item.kind === "youtube" ? "Открыть на YouTube" : "Источник")),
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

async function article(slug) {
  main.replaceChildren(loading());
  const page = await get(`/api/articles/${encodeURIComponent(slug)}`);
  const card = page.article;
  markNavigation(({ character: "/characters", region: "/regions", location: "/regions", event: "/timeline" })[card.kind] || "/catalog");
  setTitle(card.title);
  if (card.kind === "character") {
    const videos = page.media.filter(item => item.kind === "youtube").map(mediaFigure);
    main.replaceChildren(characterPage(page, videos));
    return;
  }
  const origin = card.kind === "region" || page.region ? link("Регионы", "/regions") : link("Каталог", "/catalog");
  const crumbs = node("nav", { class: "breadcrumbs", "aria-label": "Путь к статье" }, origin);
  if (page.region) crumbs.append(link(page.region.title, articleURL(page.region.slug)));
  const header = node("header", { class: "page-heading article-heading" },
    node("p", { class: `type-label type-${card.kind}` }, kindNames[card.kind] || "Статья"),
    node("h1", {}, card.title));
  const entry = node("article", { class: "article-page" }, crumbs, header);
  if (page.body) entry.append(node("div", { class: "article-body" }, page.body));
  if (card.kind === "region") {
    entry.append(link("Хронология региона", urlFor("/timeline", { region: card.slug }), "button secondary"));
  }
  if (page.media.length) entry.append(node("section", { class: "article-section" },
    node("h2", {}, "Медиа"), node("div", { class: "media-grid" }, ...page.media.map(mediaFigure))));
  if (page.related.length) entry.append(node("section", { class: "article-section" },
    node("h2", {}, "Связанные статьи"), ...relatedSections(page.related)));
  main.replaceChildren(entry);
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
