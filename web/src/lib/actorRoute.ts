export type DirectoryState = {
  avatar?: string;
  query: string;
  scope: string;
  page: number;
  sort: string;
  source: string;
};
type Origin = { directory?: DirectoryState; itemId?: number; scroll: number };

// Keep navigation context on the originating history entry, not in shared URLs.
export function openActor(id: number, from: Omit<Origin, "scroll">) {
  history.replaceState(
    { ...history.state, actorOrigin: { ...from, scroll: window.scrollY } },
    "",
  );
  history.pushState(
    {
      backLabel: from.directory
        ? "返回演员管理"
        : from.itemId
          ? "返回资料详情"
          : "返回资料库",
    },
    "",
    "#actors/" + id,
  );
  window.dispatchEvent(new Event("hashchange"));
}

export function actorOrigin(): Origin | undefined {
  return history.state?.actorOrigin;
}

export function restoreScroll() {
  const origin = actorOrigin();
  if (!origin) return;
  history.replaceState({ ...history.state, actorOrigin: undefined }, "");
  window.scrollTo(0, origin.scroll);
}

export function replaceActor(id: number, tab = "overview") {
  history.replaceState(
    history.state,
    "",
    "#actors/" + id + (tab === "overview" ? "" : "?tab=" + tab),
  );
  window.dispatchEvent(new Event("hashchange"));
}
