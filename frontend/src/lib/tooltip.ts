// Shared tooltips: `use:tip={"текст"}` on a control, `use:tipLayer` on the single
// fixed #tip element. Shown on hover after a short delay and immediately on
// keyboard focus; hidden on leave, click, scroll, resize or Escape.

let layer: HTMLElement | null = null;
let active: HTMLElement | null = null;
let timer: number | null = null;

export function tip(node: HTMLElement, text: string) {
  node.dataset.tip = text;
  return {
    update(next: string) {
      node.dataset.tip = next;
    },
  };
}

function hide() {
  if (timer !== null) {
    clearTimeout(timer);
    timer = null;
  }
  if (active) active.removeAttribute("aria-describedby");
  active = null;
  if (layer) {
    layer.hidden = true;
    layer.dataset.side = "";
  }
}

function show(target: HTMLElement) {
  if (!layer) return;
  const text = target.dataset.tip || "";
  if (!text) return;
  layer.textContent = text;
  layer.hidden = false;
  layer.style.visibility = "hidden";

  const r = target.getBoundingClientRect();
  const tw = layer.offsetWidth;
  const th = layer.offsetHeight;
  const above = r.top - th - 10 >= 8;
  const top = above ? r.top - th - 8 : r.bottom + 8;
  const left = Math.min(Math.max(8, r.left + r.width / 2 - tw / 2), window.innerWidth - tw - 8);
  const tail = Math.min(Math.max(12, r.left + r.width / 2 - left), tw - 12);

  layer.style.left = Math.round(left) + "px";
  layer.style.top = Math.round(top) + "px";
  layer.style.setProperty("--tail", Math.round(tail) + "px");
  layer.dataset.side = above ? "top" : "bottom";
  layer.style.visibility = "";
  target.setAttribute("aria-describedby", layer.id);
}

function targetFrom(e: Event): HTMLElement | null {
  const t = e.target as Element | null;
  return t && t.closest ? (t.closest("[data-tip]") as HTMLElement | null) : null;
}

export function tipLayer(node: HTMLElement) {
  layer = node;
  if (!node.id) node.id = "tip";

  const onOver = (e: MouseEvent) => {
    const el = targetFrom(e);
    if (el === active) return;
    if (timer !== null) clearTimeout(timer);
    if (!el) {
      hide();
      return;
    }
    active = el;
    timer = window.setTimeout(() => {
      timer = null;
      if (active === el) show(el);
    }, 400);
  };
  const onOut = (e: MouseEvent) => {
    if (!active) return;
    const to = e.relatedTarget as Node | null;
    if (to && active.contains(to)) return;
    hide();
  };
  const onFocusIn = (e: FocusEvent) => {
    const el = targetFrom(e);
    if (!el) return;
    if (timer !== null) clearTimeout(timer);
    timer = null;
    active = el;
    show(el);
  };
  const onFocusOut = () => hide();
  const onClick = () => hide();
  const onScroll = () => hide();
  const onResize = () => hide();
  const onKey = (e: KeyboardEvent) => {
    if (e.key === "Escape") hide();
  };

  document.addEventListener("mouseover", onOver);
  document.addEventListener("mouseout", onOut);
  document.addEventListener("focusin", onFocusIn);
  document.addEventListener("focusout", onFocusOut);
  document.addEventListener("click", onClick, true);
  window.addEventListener("scroll", onScroll, true);
  window.addEventListener("resize", onResize);
  window.addEventListener("keydown", onKey);

  return {
    destroy() {
      document.removeEventListener("mouseover", onOver);
      document.removeEventListener("mouseout", onOut);
      document.removeEventListener("focusin", onFocusIn);
      document.removeEventListener("focusout", onFocusOut);
      document.removeEventListener("click", onClick, true);
      window.removeEventListener("scroll", onScroll, true);
      window.removeEventListener("resize", onResize);
      window.removeEventListener("keydown", onKey);
      hide();
      layer = null;
    },
  };
}
