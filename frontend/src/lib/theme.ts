import { WindowSetDarkTheme, WindowSetLightTheme, WindowSetSystemDefaultTheme } from "../../wailsjs/runtime/runtime";

export type Theme = "auto" | "light" | "dark";

const KEY = "litagent.theme";
const mq = typeof window !== "undefined" && window.matchMedia ? window.matchMedia("(prefers-color-scheme: dark)") : null;

export function readTheme(): Theme {
  try {
    const t = localStorage.getItem(KEY);
    if (t === "auto" || t === "light" || t === "dark") return t;
  } catch (e) {
    // localStorage may be unavailable — fall back to auto
  }
  return "auto";
}

export function resolvedTheme(t: Theme): "light" | "dark" {
  if (t === "auto") return mq && mq.matches ? "dark" : "light";
  return t;
}

export function applyTheme(t: Theme) {
  document.documentElement.dataset.theme = resolvedTheme(t);
  try {
    localStorage.setItem(KEY, t);
  } catch (e) {
    // ignore quota / privacy mode errors
  }
  try {
    if (t === "auto") WindowSetSystemDefaultTheme();
    else if (t === "light") WindowSetLightTheme();
    else WindowSetDarkTheme();
  } catch (e) {
    // window theme API exists only in the Wails runtime
  }
}

export function onSystemThemeChange(cb: () => void): () => void {
  if (!mq) return () => {};
  mq.addEventListener("change", cb);
  return () => mq.removeEventListener("change", cb);
}
