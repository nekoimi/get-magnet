import { useEffect, useState, type RefObject } from "react";
import { request } from "./api";

// Defer card images until near the viewport. The viewer needs its original immediately.
export function useImage(
  path?: string,
  element?: RefObject<HTMLElement | null>,
) {
  const [image, set] = useState<{ path: string; url?: string }>();
  const [attempt, retry] = useState(0);
  useEffect(() => {
    set(undefined);
    if (!path) return;
    const ac = new AbortController();
    let url = "";
    const load = () =>
      request(path, undefined, ac.signal)
        .then((r) => r.blob())
        .then((blob) => {
          if (ac.signal.aborted) return;
          url = URL.createObjectURL(blob);
          set({ path, url });
        })
        .catch(() => {
          if (!ac.signal.aborted) set({ path });
        });
    let observer: IntersectionObserver | undefined;
    if (!element?.current || typeof IntersectionObserver === "undefined")
      void load();
    else {
      observer = new IntersectionObserver(
        (entries) => {
          if (entries.some((entry) => entry.isIntersecting)) {
            observer?.disconnect();
            void load();
          }
        },
        { rootMargin: "200px" },
      );
      observer.observe(element.current);
    }
    return () => {
      observer?.disconnect();
      ac.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [path, element, attempt]);
  const current = image?.path === path ? image : undefined;
  return {
    url: current?.url,
    error: !!current && !current.url,
    failed: () => {
      if (path) set({ path });
    },
    retry: () => retry((n) => n + 1),
  };
}
