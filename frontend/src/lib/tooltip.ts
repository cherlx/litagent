// Shared tooltips: `use:tip={"текст"}` on a control, `use:tipLayer` on the single
// fixed #tip element. Shown on hover after a short delay and immediately on
// keyboard focus; hidden on leave, click, scroll, resize or Escape.

let layer: HTMLElement | null = null;
let active: HTMLElement | null = null;
let timer: number | null = null;
let pointerX = 0;
let pointerY = 0;
let activeByPointer = false;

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
  activeByPointer = false;
  if (layer) {
    layer.hidden = true;
    layer.dataset.side = "";
  }
}

function show(target: HTMLElement, byPointer: boolean) {
  if (!layer) return;
  const text = target.dataset.tip || "";
  if (!text) return;
  layer.textContent = text;
  layer.hidden = false;
  layer.style.visibility = "hidden";

  const tw = layer.offsetWidth;
  const th = layer.offsetHeight;
  if (byPointer) {
    const gap = 14;
    let left = pointerX + gap;
    if (left + tw > window.innerWidth - 8) left = pointerX - tw - gap;
    left = Math.max(8, Math.min(left, window.innerWidth - tw - 8));
    let top = pointerY + gap + 4;
    let side: "top" | "bottom" = "bottom";
    if (top + th > window.innerHeight - 8) {
      top = pointerY - th - gap;
      side = "top";
    }
    top = Math.max(8, top);
    const tail = Math.min(Math.max(12, pointerX - left), tw - 12);
    layer.style.left = Math.round(left) + "px";
    layer.style.top = Math.round(top) + "px";
    layer.style.setProperty("--tail", Math.round(tail) + "px");
    layer.dataset.side = side;
  } else {
    const r = target.getBoundingClientRect();
    const above = r.top - th - 10 >= 8;
    const top = above ? r.top - th - 8 : r.bottom + 8;
    const left = Math.min(Math.max(8, r.left + r.width / 2 - tw / 2), window.innerWidth - tw - 8);
    const tail = Math.min(Math.max(12, r.left + r.width / 2 - left), tw - 12);
    layer.style.left = Math.round(left) + "px";
    layer.style.top = Math.round(top) + "px";
    layer.style.setProperty("--tail", Math.round(tail) + "px");
    layer.dataset.side = above ? "top" : "bottom";
  }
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
    pointerX = e.clientX;
    pointerY = e.clientY;
    const el = targetFrom(e);
    if (el === active) return;
    if (timer !== null) clearTimeout(timer);
    if (!el) {
      hide();
      return;
    }
    active = el;
    activeByPointer = true;
    timer = window.setTimeout(() => {
      timer = null;
      if (active === el) show(el, true);
    }, 400);
  };
  const onMove = (e: MouseEvent) => {
    if (!active) return;
    pointerX = e.clientX;
    pointerY = e.clientY;
    if (activeByPointer && layer && !layer.hidden) show(active, true);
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
    activeByPointer = false;
    show(el, false);
  };
  const onFocusOut = () => hide();
  const onClick = () => hide();
  const onScroll = () => hide();
  const onResize = () => hide();
  const onKey = (e: KeyboardEvent) => {
    if (e.key === "Escape") hide();
  };

  document.addEventListener("mouseover", onOver);
  document.addEventListener("mousemove", onMove);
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
      document.removeEventListener("mousemove", onMove);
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
