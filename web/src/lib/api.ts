export type Category = {
  code?: string;
  id: number;
  name: string;
  color: string;
  description: string;
  sort_order: number;
  is_system: boolean;
  tasks: number;
  items: number;
  updated_at: string;
};
export type Source = {
  series_tasks?: boolean;
  auto_category?: boolean;
  key: string;
  name: string;
  description: string;
};
export type Task = {
  category_mode?: "auto" | "fixed";
  id: number;
  name: string;
  source: string;
  category_id: number;
  entry_url: string;
  max_pages: number;
  cron: string;
  schedule_enabled: boolean;
  remark: string;
  next_run?: string;
  last_run?: string;
};
export type Catalog = {
  tasks: Task[];
  categories: Category[];
  sources: Source[];
};
export type ActorSummary = {
  avatar_version?: number;
  id: number;
  name: string;
  favorite: boolean;
};
export type ActorInfo = {
  romanized_name: string;
  kana: string;
  birthday: string;
  birthplace: string;
  blood_type: string;
  height_cm: number | null;
  weight_kg: number | null;
  bust_cm: number | null;
  waist_cm: number | null;
  hip_cm: number | null;
  cup: string;
  agency: string;
  debut_date: string;
  activity: string;
  hobbies: string;
  skills: string;
  locked_fields: string[];
};
export type Actor = ActorSummary & {
  profile?: ActorInfo;
  chinese?: {
    text: string;
    locked: boolean;
    model: string;
    updated_at: string | null;
    stale: boolean;
  };
  aliases: string[];
  name_locked: boolean;
  unread: number;
  last_unread_id: number;
  biography: string;
  avatar_version: number;
  avatar_locked?: boolean;
  remark: string;
  item_count: number;
  latest_item_at: string | null;
  created_at: string;
  sources: {
    source: string;
    name: string;
    url: string;
    external_id: string;
    profile_aliases: string[];
    synced_at: string | null;
  }[];
};
export const profileProviders = {
  avbase: "AVBase",
  jawiki: "日文维基百科",
} as const;
export type ProfileProvider = keyof typeof profileProviders;
export type ProfileSource = {
  provider: ProfileProvider;
  external_id: number;
  url: string;
  name: string;
  aliases: string[];
  common: string[];
  status: "bound" | "pending";
  reason: string;
  profile: ActorInfo;
  biography: string;
  fetched_at: string;
};
export type ActorDetailData = Actor & {
  translation_enabled?: boolean;
  maintenance?: {
    enabled: boolean;
    paused: boolean;
    eligible: boolean;
    attempts: {
      provider: ProfileProvider | "translation";
      outcome: string;
      error: string;
      last: string | null;
      next: string | null;
    }[];
  };
  profile_origins?: Record<string, ProfileProvider>;
  profile_sources?: ProfileSource[];
  bookmarked_count: number;
  series: { id: number; name: string; item_count: number }[];
  name_history: {
    name: string;
    source: string;
    external_id: string;
    seen: string;
  }[];
  categories: { id: number; name: string; item_count: number }[];
  recent: Pick<
    Item,
    "id" | "number" | "title" | "created" | "bookmarked_at" | "cover_version"
  >[];
};
export type SeriesSummary = {
  id: number;
  name: string;
  favorited_at: string | null;
};
export type Series = SeriesSummary & {
  unread: number;
  last_unread_id: number;
  studio: string;
  aliases: string[];
  item_count: number;
  bookmarked_count: number;
  sources: { source: string; name: string; url: string; external_id: string }[];
};
export type Item = {
  release_date?: string;
  title_zh?: string;
  cover_version?: number;
  cover_locked?: boolean;
  series: SeriesSummary[];
  series_locked: boolean;
  bookmarked_at: string | null;
  category_locked: boolean;
  last_checked_at: string | null;
  sources: {
    origin: string;
    url: string;
    number: string;
    title: string;
    task: string;
    created: string;
    cast: string[];
  }[];
  link_info: {
    name: string;
    size: string;
    hd: boolean;
    ltx: boolean;
    subtitle: boolean;
    origin: string;
  }[];
  category_id: number;
  category_name: string;
  task_id: number;
  task_name: string;
  run_id: number;
  id: number;
  number: string;
  title: string;
  origin: string;
  actors: ActorSummary[];
  url: string;
  created: string;
  links: string[];
};
export type Run = {
  pending_profiles: number;
  category_mode: string;
  added_subtitles: number;
  added_censored: number;
  added_ltx: number;
  upgraded: number;
  skipped: number;
  id: number;
  entry: string;
  started: string | null;
  queued_at: string;
  task_id: number;
  task_name: string;
  source: string;
  category_id: number;
  category_name: string;
  max_pages: number;
  kind: string;
  finished: string | null;
  translated?: number;
  trigger: string;
  page: number;
  added: number;
  updated_items: number;
  added_links: number;
  duplicates: number;
  failed: number;
  errors: string[];
  status: string;
};
export type History = {
  runs: Run[];
  actor_updates: number;
  series_updates: number;
  configured: boolean;
  active: Run[];
  total: number;
};
export const isActive = (run?: Run) =>
  run?.status === "running" || run?.status === "waiting_age";
export type Filter = {
  series_id: number;
  series_unread: boolean;
  favorite_series: boolean;
  bookmarked: boolean;
  favorite_actor: boolean;
  actor_id: number;
  unread: boolean;
  q: string;
  from: string;
  until: string;
  release_from: string;
  release_until: string;
  sort: string;
  run: number;
  task_id: number;
  category_id: number;
  source: string;
};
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
  method = body ? "POST" : "GET",
) {
  const r = await fetch("/api" + path, {
    method,
    headers: {
      Authorization: sessionStorage.getItem("token") || "",
      "Content-Type":
        body instanceof Blob
          ? body.type || "application/octet-stream"
          : "application/json",
    },
    body: body instanceof Blob ? body : body ? JSON.stringify(body) : undefined,
    signal,
  });
  if (!r.ok) {
    if (r.status === 401) window.dispatchEvent(new Event("signed-out"));
    const t = await r.text();
    if (r.headers.get("content-type")?.includes("application/json"))
      throw new Error(JSON.parse(t).msg);
    throw new Error(t.slice(0, 160) || "请求失败");
  }
  // Invalidate task/category counts only after writes that can change them.
  if (
    method !== "GET" &&
    /^\/(?:tasks(?:$|\/\d+)|categories(?:$|\/)|(?:actors|series)\/favorite-tasks|items\/(?:move|auto-category))/.test(
      path,
    )
  ) {
    window.dispatchEvent(new Event("catalog-changed"));
  }
  return r;
}
export async function api<T>(
  path: string,
  body?: object,
  signal?: AbortSignal,
  method = body ? "POST" : "GET",
): Promise<T> {
  return (await (await request(path, body, signal, method)).json()).data;
}
export async function download(filter: Filter, ids: number[], format: string) {
  const r = await request("/items/export", { ...filter, ids, format });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(await r.blob());
  a.download =
    "get-magnet-" +
    timestamp(new Date().toISOString()).slice(0, 10) +
    "." +
    format;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
}
