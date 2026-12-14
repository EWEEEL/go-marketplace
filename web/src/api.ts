import { useEffect, useState } from "react";

export type User = { id: number; email: string };
export type Category = { id: number; name: string };
export type Photo = { id: number; url: string };
export type Product = {
  id: number;
  title: string;
  description: string;
  price: number;
  category: Category;
  seller: number;
  images: Photo[];
  favorite: boolean;
  created_at: string;
};
export type Page = { items: Product[]; has_more: boolean; page: number };
export type Session = { access_token: string; user: User };
export class ApiError extends Error {
  field?: "email" | "password";
  constructor(text: string, field?: string) {
    super(text);
    if (field === "email" || field === "password") this.field = field;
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

export async function api<T>(
  path: string,
  method = "GET",
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const headers = new Headers();
  const token = sessionStorage.getItem("access");
  if (token) headers.set("Authorization", "Bearer " + token);
  const files = body instanceof FormData;
  if (body && !files) headers.set("Content-Type", "application/json");
  const response = await fetch("/api" + path, {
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
    if (
      response.status === 401 &&
      token &&
      token === sessionStorage.getItem("access")
    ) {
      sessionStorage.removeItem("access");
      window.dispatchEvent(new Event("sessionexpired"));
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
