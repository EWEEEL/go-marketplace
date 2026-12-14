import { useEffect, useState } from "react";

export type Seller = {
  id: number;
  username: string;
  city: string;
  telegram: string;
  bio: string;
  created_at: string;
  product_count: number;
  avatar_url: string;
};
export type User = Seller & { email: string };
export type Category = { id: number; name: string };
export type Photo = { id: number; url: string };
export type Product = {
  id: number;
  title: string;
  description: string;
  price: number;
  category: Category;
  seller: number;
  seller_name: string;
  seller_avatar: string;
  images: Photo[];
  favorite: boolean;
  created_at: string;
};
export type Page = { items: Product[]; has_more: boolean; page: number };
export type Session = { access_token: string; expires_at: number; user: User };
export class ApiError extends Error {
  field?: string;
  constructor(text: string, field?: string) {
    super(text);
    this.field = field;
  }
}
export const money = new Intl.NumberFormat("ru-RU", {
  style: "currency",
  currency: "RUB",
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
});
export const date = new Intl.DateTimeFormat("ru-RU", {
  day: "numeric",
  month: "long",
  year: "numeric",
});

// Only the HttpOnly cookie persists. Serialize rotation across tabs.
let current: Session | undefined;
let refreshing: Promise<Session | undefined> | undefined;
const accountKey = "labs-account";
export const signedIn = () => !!localStorage.getItem(accountKey);
export function remember(s?: Session) {
  current = s;
  if (s) localStorage.setItem(accountKey, String(s.user.id));
  else localStorage.removeItem(accountKey);
}
window.addEventListener("storage", (e) => {
  if (e.key === accountKey && e.newValue !== e.oldValue) location.reload();
});
function renew() {
  async function rotate() {
    if (!signedIn()) return;
    const response = await fetch("/api/v1/auth/refresh", { method: "POST" });
    if (response.status === 401) {
      remember();
      window.dispatchEvent(new Event("sessionexpired"));
      return;
    }
    if (!response.ok)
      throw new Error("Не удалось обновить сеанс. Попробуйте ещё раз.");
    const session: Session = await response.json();
    if (String(session.user.id) !== localStorage.getItem(accountKey)) return;
    remember(session);
    return session;
  }
  if (!refreshing)
    refreshing = (
      navigator.locks
        ? navigator.locks.request("labs-session", rotate)
        : rotate()
    ).finally(() => {
      refreshing = undefined;
    });
  return refreshing;
}
export async function restore() {
  if (signedIn()) return (await renew())?.user;
}
export async function signOut() {
  if (refreshing) await refreshing;
  await api("/auth/logout", "POST");
  remember();
}
export async function api<T>(
  path: string,
  method = "GET",
  body?: unknown,
  signal?: AbortSignal,
  retry = true,
): Promise<T> {
  const headers = new Headers();
  const auth = path.startsWith("/auth/");
  if (
    !auth &&
    signedIn() &&
    (!current || current.expires_at * 1000 <= Date.now() + 10000)
  )
    await renew();
  const token = current?.access_token;
  if (token) headers.set("Authorization", "Bearer " + token);
  const files = body instanceof FormData;
  if (body && !files) headers.set("Content-Type", "application/json");
  const response = await fetch("/api/v1" + path, {
    method,
    headers,
    body: files ? body : JSON.stringify(body),
    signal,
  });
  if (response.status === 204) return undefined as T;
  const data = await response
    .json()
    .catch(() => ({ error: "Не удалось получить ответ сервера" }));
  if (!response.ok) {
    if (response.status === 401 && retry && token && !auth) {
      if (token === current?.access_token) await renew();
      if (current) return api<T>(path, method, body, signal, false);
    }
    throw new ApiError(data.error || "Не удалось выполнить запрос", data.field);
  }
  return data;
}

export function message(e: unknown) {
  return e instanceof Error && !(e instanceof TypeError)
    ? e.message
    : "Сервер недоступен. Проверьте подключение.";
}

export function useLoad<T>(path: string, preview?: T) {
  const [state, set] = useState<{
    data?: T;
    error?: string;
    loadedPath?: string;
  }>({ data: preview });
  const [tick, refresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    // Keep the previous results on screen while the next filter is loading.
    set((prev) => (prev.error ? {} : prev));
    api<T>(path, "GET", undefined, controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) set({ data, loadedPath: path });
      })
      .catch((e) => {
        if (!controller.signal.aborted)
          set({ error: message(e), loadedPath: path });
      });
    return () => controller.abort();
  }, [path, tick]);
  return {
    ...state,
    pending: state.loadedPath !== path,
    retry: () => refresh((n) => n + 1),
  };
}
