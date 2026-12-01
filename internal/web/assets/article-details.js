import { imageField, profileImage, protectedProfileImageURL } from "./character-profile.js";
import { field, node } from "./ui.js";

export const regionFields = [
  ["symbol_id", "Символ региона"],
  ["summary", "Краткое описание"],
  ["history", "История"],
  ["geography", "География"],
  ["culture", "Культура"],
];

export const itemFields = [
  ["type", "Тип предмета"],
  ["origin", "Происхождение"],
];

export function detailsEditor(article, kind, selectedField) {
  const region = kind === "region";
  const fields = region ? regionFields : itemFields;
  const initial = region ? article.region_details : article.item_details;
  const imageURL = protectedProfileImageURL(article.id);
  const controls = fields.filter(([key]) => !selectedField || key === selectedField).map(([key, label]) => {
    if (key === "symbol_id") return [key, imageField("region-symbol", initial?.[key], imageURL, label)];
    const control = node(region ? "textarea" : "input", { name: `${kind}-${key}`, ...(region ? { rows: 4 } : {}) });
    control.value = initial?.[key] ?? (key === "summary" && article.kind === "region" ? article.body : "") ?? "";
    return [key, { element: field(label, control), value: () => control.value.trim() }];
  });
  return {
    element: node("div", { class: "editorial-stack" }, ...controls.map(([, editor]) => editor.element)),
    value: () => ({ ...initial, ...Object.fromEntries(controls.map(([key, editor]) => [key, editor.value()])) }),
  };
}

export function detailsReview(article) {
  const region = article.kind === "region";
  const details = region ? article.region_details : article.item_details;
  if (!details) return [];
  const fields = (region ? regionFields : itemFields).flatMap(([key, label]) => {
    const value = details[key];
    if (!value) return [];
    return [
      node("h4", {}, label),
      ...(key === "symbol_id" ? profileImage(value, label, protectedProfileImageURL(article.id))
        : [node("div", { class: "editorial-body" }, value)]),
    ];
  });
  if (region) {
    for (const [key, label] of [["representative_names", "Представители без статьи"], ["connection_names", "Связи без статьи"]]) {
      if (details[key]?.length) fields.push(node("h4", {}, label),
        node("ul", {}, ...details[key].map(name => node("li", {}, name))));
    }
  }
  return fields;
}
