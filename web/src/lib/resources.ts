import {
  createContext,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type SetStateAction,
} from "react";
import { api, message } from "./api";

type RequestEntry = {
  ac: AbortController;
  promise: Promise<unknown>;
  readers: number;
};
export function createResources() {
  const cached = new Map<string, { expires: number; data: unknown }>();
  const requests = new Map<string, RequestEntry>();
  return {
    views: new Map<string, unknown>(),
    read<T>(path: string) {
      const hit = cached.get(path);
      if (hit && hit.expires > Date.now()) return hit.data as T;
    },
    remember(path: string, data: unknown) {
      cached.delete(path);
      if (data === undefined) return;
      if (cached.size >= 32) cached.delete(cached.keys().next().value!);
      cached.set(path, { data, expires: Date.now() + 30000 });
    },
    subscribe(path: string) {
      let entry = requests.get(path);
      if (!entry) {
        const ac = new AbortController();
        const promise = api<unknown>(path, undefined, ac.signal).finally(() => {
          if (requests.get(path)?.ac === ac) requests.delete(path);
        });
        entry = { ac, promise, readers: 0 };
        requests.set(path, entry);
      }
      const shared = entry;
      shared.readers++;
      return {
        promise: shared.promise,
        release() {
          if (--shared.readers === 0 && requests.get(path) === shared) {
            requests.delete(path);
            shared.ac.abort();
          }
        },
      };
    },
  };
}
// Each logged-in console owns its own short-lived cache.
export const Resources = createContext<ReturnType<
  typeof createResources
> | null>(null);
export function useResource<T>(
  path: string,
  version: string | number,
  delay = 0,
) {
  const shared = useContext(Resources);
  const [cache] = useState(() => shared ?? createResources());
  const [attempt, retry] = useState(0);
  const [state, update] = useState<{
    path: string;
    data?: T;
    error?: string;
    loading: boolean;
  }>(() => ({ path, data: cache.read<T>(path), loading: !!path }));
  const current =
    state.path === path
      ? state
      : { path, data: cache.read<T>(path), loading: !!path };
  const previous = useRef(path);
  useEffect(() => {
    if (!path) return;
    let live = true;
    let release: (() => void) | undefined;
    const changed = previous.current !== path;
    previous.current = path;
    update((old) => ({
      path,
      data: old.path === path ? old.data : cache.read<T>(path),
      loading: true,
    }));
    const timer = setTimeout(
      () => {
        const sub = cache.subscribe(path);
        release = sub.release;
        sub.promise
          .then((value) => {
            if (!live) return;
            update({ path, data: value as T, loading: false });
          })
          .catch((e) => {
            if (live)
              update((old) => ({ ...old, loading: false, error: message(e) }));
          });
      },
      changed ? delay : 0,
    );
    return () => {
      live = false;
      clearTimeout(timer);
      release?.();
    };
  }, [cache, path, version, attempt, delay]);
  useEffect(() => {
    if (state.data !== undefined && !state.loading && !state.error)
      cache.remember(state.path, state.data);
  }, [cache, state]);
  function set(action: SetStateAction<T | undefined>) {
    update((old) =>
      old.path !== path
        ? old
        : {
            ...old,
            data:
              typeof action === "function"
                ? (action as (v?: T) => T | undefined)(old.data)
                : action,
          },
    );
  }
  return {
    data: current.data,
    error: current.error || "",
    refreshing: current.loading && !!current.data,
    set,
    retry: () => retry((i) => i + 1),
  };
}

export function useView<T>(key: string) {
  const resources = useContext(Resources);
  const [initial] = useState(() => resources?.views.get(key) as T | undefined);
  return {
    initial,
    save: (value: T) => {
      if (key) resources?.views.set(key, value);
    },
  };
}

// Restore only after the results have established the document height.
export function useListScroll(section: string, path: string, ready: boolean) {
  const { initial, save } = useView<{ path: string; offset: number }>(
    section && section + "-scroll",
  );
  const restored = useRef(false);
  useLayoutEffect(() => {
    if (!section || !ready) return;
    if (!restored.current && initial?.path === path && initial.offset)
      window.scrollTo(0, initial.offset);
    restored.current = true;
    const scroll = () => save({ path, offset: window.scrollY });
    window.addEventListener("scroll", scroll);
    return () => window.removeEventListener("scroll", scroll);
  }, [section, path, ready]);
}
