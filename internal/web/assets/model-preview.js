import { node } from "./ui.js";

const viewerURL = "https://cdn.jsdelivr.net/npm/@google/model-viewer@4.4.0/dist/model-viewer.min.js";

export function modelPreview(url, title, label = "3D-модель") {
  const close = node("button", { class: "button secondary", type: "button", "aria-label": "Закрыть модель" }, "×");
  const status = node("p", { class: "model-preview-status", role: "status" });
  const dialog = node("dialog", { class: "character-gallery model-preview", "aria-label": title },
    node("header", {}, node("h2", {}, title), close), status);
  const trigger = node("button", { type: "button", class: "button secondary", "aria-haspopup": "dialog" }, label);

  close.addEventListener("click", () => dialog.close());
  trigger.addEventListener("click", async () => {
    dialog.showModal();
    if (dialog.querySelector("model-viewer")) return;
    status.textContent = "Загружается 3D-модель…";
    try {
      await import(viewerURL);
      if (!dialog.open || dialog.querySelector("model-viewer")) return;
      const viewer = node("model-viewer", {
        alt: title, "camera-controls": "", "touch-action": "pan-y", "interaction-prompt": "none",
      });
      viewer.addEventListener("load", () => { status.textContent = ""; }, { once: true });
      viewer.addEventListener("error", () => {
        viewer.remove();
        status.textContent = "Не удалось открыть 3D-модель.";
      }, { once: true });
      status.before(viewer);
      viewer.src = url;
    } catch {
      status.textContent = "Не удалось загрузить просмотрщик 3D.";
    }
  });

  return node("div", {}, trigger, dialog);
}
