export type Item = {
  id: number;
  number: string;
  title: string;
  origin: string;
  actors: string;
  url: string;
  created: string;
  links: string[];
};
export type Run = {
  id: number;
  entry: string;
  started: string;
  finished: string | null;
  trigger: string;
  page: number;
  added: number;
  duplicates: number;
  failed: number;
  errors: string[];
  status: string;
};
export type History = { runs: Run[]; configured: boolean; presets: string[] };
export const isActive = (run?: Run) =>
  run?.status === "running" || run?.status === "waiting_age";
export type Filter = { q: string; from: string; until: string; run: number };
export const timestamp = (s: string) =>
  new Date(s)
    .toLocaleString("sv-SE", { timeZone: "Asia/Shanghai" })
    .slice(0, 16);
export const message = (e: unknown) =>
  e instanceof Error ? e.message : "请求失败";
export async function request(
  path: string,
  body?: object,
  signal?: AbortSignal,
) {
  const r = await fetch("/api" + path, {
    method: body ? "POST" : "GET",
    headers: {
      Authorization: sessionStorage.getItem("token") || "",
      "Content-Type": "application/json",
    },
    body: body ? JSON.stringify(body) : undefined,
    signal,
  });
  if (!r.ok) {
    if (r.status === 401) window.dispatchEvent(new Event("signed-out"));
    const t = await r.text();
    if (r.headers.get("content-type")?.includes("application/json"))
      throw new Error(JSON.parse(t).msg);
    throw new Error(t.slice(0, 160) || "请求失败");
  }
  return r;
}
export async function api<T>(
  path: string,
  body?: object,
  signal?: AbortSignal,
): Promise<T> {
  return (await (await request(path, body, signal)).json()).data;
}
export async function download(filter: Filter, ids: number[], format: string) {
  const r = await request("/items/export", { ...filter, ids, format });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(await r.blob());
  a.download =
    "scrapio-" +
    timestamp(new Date().toISOString()).slice(0, 10) +
    "." +
    format;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
}
