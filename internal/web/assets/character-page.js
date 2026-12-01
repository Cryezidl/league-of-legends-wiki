import { articleURL, empty, link, loading, node, requestJSON, sourceLink } from "./ui.js";
import { abilityList, characterFactGroups, characterFactValue, characterRegionFields, readingSections } from "./character-profile.js";

export const characterPortraits = {
  ashe: "/assets/ashe.webp",
  lux: "/assets/lux.webp",
  sylas: "/assets/sylas.webp",
};

export const publicImageURL = /^\/api\/media\/\d+$/;

export function characterImages({ article, media }) {
  const images = media.filter(item => item.kind === "image" && publicImageURL.test(item.image_url))
    .map(item => ({
      src: item.image_url,
      title: item.title || item.caption || "Иллюстрация",
      alt: item.caption || item.title || article.title,
      source: item.source_url,
    }));
  if (Object.hasOwn(characterPortraits, article.slug)) {
    images.push({ src: characterPortraits[article.slug], title: "Портрет", alt: article.title });
  }
  return images;
}

function gallery(images) {
  const dialog = node("dialog", { class: "character-gallery", "aria-labelledby": "character-gallery-title" });
  const close = node("button", { class: "button secondary", type: "submit", "aria-label": "Закрыть галерею" }, "×");
  const image = node("img", { class: "character-gallery-image" });
  const caption = node("figcaption", { "aria-live": "polite" });
  const options = images.map(({ src, title }) => node("button", { class: "character-gallery-option", type: "button" },
    node("img", { src, alt: "", loading: "lazy" }), node("span", {}, title)));

  function show(index) {
    const { src, title, alt, source } = images[index];
    image.src = src;
    image.alt = alt;
    caption.replaceChildren(node("span", {}, title), sourceLink(source, "Источник иллюстрации"));
    options.forEach((option, position) => option.setAttribute("aria-pressed", String(position === index)));
  }
  options.forEach((option, index) => option.addEventListener("click", () => show(index)));
  dialog.append(node("header", {},
    node("h2", { id: "character-gallery-title" }, "Иллюстрации"), node("form", { method: "dialog" }, close)),
  node("figure", {}, image, caption));
  if (images.length > 1) dialog.append(node("div", { class: "character-gallery-options", role: "group",
    "aria-label": "Выбрать иллюстрацию" }, ...options));

  const trigger = node("button", {
    class: "button secondary character-gallery-trigger", type: "button", "aria-haspopup": "dialog",
  }, "Иллюстрации", node("span", {}, images.length));
  trigger.addEventListener("click", () => {
    if (!image.hasAttribute("src")) show(0);
    dialog.showModal();
  });
  return { dialog, trigger };
}

function profileFacts(page, regions) {
  const profile = page.profile || {};
  const people = page.related.filter(item => item.article.kind === "character");
  const known = new Map([...regions, ...people.map(item => item.article)].map(card => [card.slug, card]));
  const loadingReferences = [];
  const requests = new Map();
  function publishedReference({ name, slug }, kind, nickname) {
    const text = nickname
      ? node("span", { class: "character-nickname-label" }, node("strong", {}, nickname), node("small", {}, `От: ${name}`))
      : name;
    const entry = node("span", { class: "character-reference" }, text);
    if (!slug) return entry;
    function show(card, portrait) {
      const anchor = node("a", { class: "text-link", href: articleURL(card.slug) }, text);
      if (portrait) anchor.prepend(node("img", { src: portrait, alt: "", loading: "lazy" }));
      entry.replaceChildren(anchor);
    }
    const card = known.get(slug);
    const bundledArt = Object.hasOwn(characterPortraits, slug) ? characterPortraits[slug] : "";
    if (card?.kind === kind) show(card, kind === "character" ? bundledArt : "");
    if (!card || (kind === "character" && !bundledArt)) {
      loadingReferences.push(async () => {
        if (!requests.has(slug)) {
          requests.set(slug, requestJSON(`/api/articles/${encodeURIComponent(slug)}`).catch(() => null));
        }
        const target = await requests.get(slug);
        if (target?.article.kind === kind) show(target.article, kind === "character" ? characterImages(target)[0]?.src : "");
      });
    }
    return entry;
  }

  function row(label, ...values) {
    return node("div", {}, node("dt", {}, label), node("dd", {}, ...values));
  }
  const groups = characterFactGroups.flatMap(([heading, fields]) => {
    const rows = fields.filter(([key]) => profile[key]?.trim())
      .map(([key, label]) => row(label, characterFactValue(key, profile[key])));
    if (fields.some(([key]) => key === "full_name") && profile.nicknames?.length) {
      rows.splice(1, 0, row("Прозвища", node("ul", { class: "character-nicknames" }, ...profile.nicknames.map(({ name, giver }) =>
        node("li", {}, giver ? publishedReference(giver, "character", name) : node("strong", {}, name))))));
    }
    if (fields.some(([key]) => key === "occupation")) {
      const positions = characterRegionFields.filter(([key]) => profile[key]?.name);
      for (const [key, title] of positions) rows.push(row(title, publishedReference(profile[key], "region")));
      const assigned = new Set(positions.map(([key]) => profile[key].slug));
      const otherRegions = regions.filter(card => !assigned.has(card.slug));
      if (otherRegions.length) rows.push(row(otherRegions.length === 1 ? "Регион" : "Регионы",
        ...otherRegions.map(card => link(card.title, articleURL(card.slug), "text-link"))));
    }
    return rows.length ? [node("section", {}, node("h2", {}, heading), node("dl", {}, ...rows))] : [];
  });

  const connections = [...(profile.connections || [])];
  for (const { article, label } of people) {
    if (!connections.some(item => item.slug === article.slug || (!item.slug && item.name === article.title))) {
      connections.push({ name: article.title, slug: article.slug, label });
    }
  }
  if (connections.length) {
    groups.push(node("section", { class: "character-connections" }, node("h2", {}, "Отношения"),
      node("ul", {}, ...connections.map(item => {
        const card = people.find(({ article }) => article.title === item.name)?.article;
        const reference = publishedReference({ ...item, slug: item.slug || card?.slug }, "character");
        return node("li", {}, reference, ...(item.label ? [node("span", { class: "card-note" }, item.label)] : []));
      }))));
  }
  const facts = groups.length
    ? node("div", { class: "character-facts-grid" }, ...groups)
    : node("p", { class: "character-facts-empty" }, "Дополнительных сведений пока нет.");
  const details = node("details", { class: "character-facts" },
    node("summary", {}, "Сведения о персонаже"), facts);
  details.addEventListener("toggle", () => {
    if (details.open) loadingReferences.splice(0).forEach(loadReference => loadReference());
  });
  return details;
}

function profileTimeline(slug) {
  const params = new URLSearchParams({ character: slug });
  const timelineURL = `/timeline?${params}`;
  params.set("limit", "12");
  const content = node("div", {}, loading());
  requestJSON(`/api/timeline?${params}`).then(({ items }) => {
    if (!items.length) {
      content.replaceChildren(empty("В хронологии пока нет событий с этим персонажем."));
      return;
    }

    const detail = node("div", { class: "character-event-detail", "aria-live": "polite" });
    const descriptions = new Map();
    let active = null;
    const buttons = items.map(({ article, time_label }) => node("button", {
      class: "character-milestone", type: "button", "aria-pressed": "false",
    }, node("span", {}, time_label || "Время неизвестно"), node("strong", {}, article.title)));

    async function show(index) {
      active = index;
      buttons.forEach((button, position) => button.setAttribute("aria-pressed", String(position === index)));
      const event = items[index].article;
      const heading = node("h3", {}, event.title);
      const copy = node("p", {}, "Загрузка описания…");
      detail.replaceChildren(heading, copy, link("Открыть статью о событии", articleURL(event.slug), "text-link"));
      try {
        if (!descriptions.has(event.slug)) {
          descriptions.set(event.slug, requestJSON(`/api/articles/${encodeURIComponent(event.slug)}`).catch(error => {
            descriptions.delete(event.slug);
            throw error;
          }));
        }
        const { body } = await descriptions.get(event.slug);
        if (active === index) copy.textContent = body.trim().split(/\n\s*\n/, 1)[0] || "Описание события пока не добавлено.";
      } catch {
        if (active === index) copy.textContent = "Не удалось загрузить описание.";
      }
    }

    buttons.forEach((button, index) => button.addEventListener("click", () => show(index)));
    content.replaceChildren(node("div", { class: "character-milestones", role: "group", "aria-label": "События персонажа" },
      ...buttons), detail);
    show(0);
  }).catch(() => content.replaceChildren(empty("Не удалось загрузить хронологию.")));

  return node("section", { class: "character-section", "aria-labelledby": "character-timeline-title" },
    node("div", { class: "character-section-heading" },
      node("h2", { id: "character-timeline-title" }, "Хронология"), link("Открыть таймлайн", timelineURL, "text-link")),
    content);
}

export function characterPage(page, videos) {
  const { article, body } = page;
  const regions = page.related.filter(item => item.kind === "character_region" && item.article.kind === "region")
    .map(item => item.article);
  const [region] = regions;
  const images = characterImages(page);
  const [first, ...rest] = body.trim().split(/\n\s*\n/);
  const longIntro = first.length > 320;
  const excerpt = longIntro ? first.slice(0, 320).replace(/\s+\S*$/, "").trimEnd() + "…" : first;
  const biography = longIntro ? body.trim() : rest.join("\n\n");
  const data = page.profile || {};
  const identity = node("div", { class: "character-identity" }, node("h1", {}, article.title));
  if (region) identity.prepend(link(region.title, articleURL(region.slug), "text-link"));
  if (data.titles?.trim()) identity.append(node("p", { class: "character-epithet" }, data.titles));
  if (excerpt) identity.append(node("p", {}, excerpt));
  const hero = node("header", { class: "character-hero" }, identity);
  let dialog;
  if (images.length) {
    const illustrations = gallery(images);
    hero.classList.add("character-hero-with-art");
    hero.append(node("div", { class: "character-profile-art" },
      node("img", { src: images[0].src, alt: images[0].alt }), illustrations.trigger));
    dialog = illustrations.dialog;
  }

  const profile = node("article", { class: "character-page" },
    node("nav", { class: "breadcrumbs", "aria-label": "Путь к статье" }, link("Персонажи", "/characters")),
    node("div", { class: "character-header" }, hero, profileFacts(page, regions)),
    profileTimeline(article.slug));
  if (biography) profile.append(node("section", { class: "character-section" },
    node("h2", {}, "Биография"), node("div", { class: "article-body" }, biography)));
  if (data.traits?.trim()) profile.append(node("section", { class: "character-section" },
    node("h2", {}, "Характер"), node("div", { class: "article-body" }, data.traits)));
  if (data.abilities?.length) profile.append(node("section", { class: "character-section" },
    node("h2", {}, "Способности"), abilityList(data.abilities)));
  const reading = readingSections(data.resources);
  if (videos.length || reading.length) profile.append(node("section", { class: "character-section" },
    node("h2", {}, "Медиа"),
    ...(videos.length ? [node("section", { class: "character-reading-group" }, node("h3", {}, "Синематики"),
      node("div", { class: "media-grid" }, ...videos))] : []),
    ...reading));
  if (dialog) profile.append(dialog);
  return profile;
}
