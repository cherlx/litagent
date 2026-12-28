import { writable } from "svelte/store";

export type ToastKind = "ok" | "err" | "info";
export type Toast = { id: number; msg: string; kind: ToastKind };

export const toasts = writable<Toast[]>([]);

let seq = 0;

export function dismissToast(id: number) {
  toasts.update((list) => list.filter((t) => t.id !== id));
}

export function pushToast(msg: string, kind: ToastKind = "info") {
  const id = ++seq;
  toasts.update((list) => [...list, { id, msg, kind }]);
  setTimeout(() => dismissToast(id), 3800);
}
