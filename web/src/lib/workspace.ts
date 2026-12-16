import { useEffect, useRef, useState } from "react";
import { type Catalog, type History } from "./api";
import { useResource } from "./resources";

export function useCatalog() {
  const [revision, invalidate] = useState(0);
  const [retry, reload] = useState(0);
  const sources = useResource<Catalog["sources"]>("/sources", retry);
  const categories = useResource<Catalog["categories"]>(
    "/categories",
    revision + retry,
  );
  const tasks = useResource<Catalog["tasks"]>("/tasks", revision + retry);
  const refresh = () => invalidate((i) => i + 1);
  useEffect(() => {
    window.addEventListener("catalog-changed", refresh);
    return () => window.removeEventListener("catalog-changed", refresh);
  }, []);
  return {
    catalog: {
      sources: sources.data ?? [],
      categories: categories.data ?? [],
      tasks: tasks.data ?? [],
    },
    ready: !!(sources.data && categories.data && tasks.data),
    error: sources.error || categories.error || tasks.error,
    refresh,
    retry: () => reload((i) => i + 1),
  };
}

// Keep polling independent of navigation. Only execution-history filters change the URL.
export function useRunStatus(
  path: string,
  revision: number,
  refreshCatalog: () => void,
) {
  const [tick, poll] = useState(0);
  const { data, error, refreshing } = useResource<History>(
    path,
    revision + ":" + tick,
  );
  const previous = useRef<
    | { path: string; activity: string; progress: string; latest?: number }
    | undefined
  >(undefined);
  const [generation, bump] = useState(0);
  useEffect(() => {
    if (!data) return;
    const activity = data.active.map((r) => r.id + ":" + r.status).join(",");
    const r = data.active.find((x) => x.status !== "queued") || data.runs[0];
    const progress = [
      activity,
      r?.id,
      r?.added,
      r?.updated_items,
      r?.translated,
      r?.pending_profiles,
      r?.status,
      data.actor_updates,
      data.series_updates,
    ].join(":");
    const last = previous.current;
    previous.current = { path, activity, progress, latest: r?.id };
    if (!last) return;
    if (
      last.activity !== activity ||
      (last.path === path && last.latest !== r?.id)
    )
      refreshCatalog();
    if (last.path === path && last.progress !== progress) bump((i) => i + 1);
  }, [path, data]);
  useEffect(() => {
    if (refreshing || (!data && !error)) return;
    const timer = setTimeout(
      () => poll((i) => i + 1),
      error ? 15000 : data?.active.length ? 2000 : 30000,
    );
    return () => clearTimeout(timer);
  }, [data, error, refreshing, tick, path]);
  useEffect(() => {
    const focus = () => poll((i) => i + 1);
    window.addEventListener("focus", focus);
    return () => window.removeEventListener("focus", focus);
  }, []);
  return { history: data, error, version: revision + ":" + generation };
}
