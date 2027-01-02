import { useResource, useListScroll, useView } from "./lib/resources";
import { Cards, Rows, Refreshing } from "./components/Loading";
import { lazy, Suspense, useEffect, useRef, useState } from "react";
import {
  RiStackFill,
  RiFilter3Line,
  RiArrowDownLine,
  RiArrowUpLine,
  RiBookmarkLine,
  RiBookmarkFill,
  RiArrowDownSLine,
  RiArrowLeftSLine,
  RiArrowRightSLine,
  RiCalendarLine,
  RiRefreshLine,
  RiLockLine,
  RiDownload2Line,
  RiFileCopyLine,
  RiSearchLine,
  RiStarFill,
  RiStarLine,
  RiExternalLinkLine,
  RiCloseLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@/components/ui/table";
import {
  api,
  message,
  timestamp,
  download,
  type Filter,
  type Item,
  type Catalog,
  type ActorSummary,
  type SeriesSummary,
} from "@/lib/api";
import {
  SeriesIcon,
  SeriesFavorite,
  SeriesDetail,
  SeriesFilter,
  MembershipEditor,
} from "./Series";
import { CollectionViews, useBookmarks } from "./Bookmarks";
import { Cover, CoverPreview, ImageJob, useCards } from "./Images";
import { Favorite, Avatar } from "./ActorActions";
import { openActor, actorOrigin, restoreScroll } from "./lib/actorRoute";
import { FilmMetadata, FilmHeading, FilmJobs, filmTitle } from "./FilmMetadata";
import { ActorPicker } from "./ActorEditor";

const ImageManager = lazy(() =>
  import("./ImageManager").then((m) => ({ default: m.ImageManager })),
);

function origins(it: Item) {
  const others = new Set(it.sources?.map((s) => s.origin));
  others.delete(it.origin);
  return it.origin + (others.size ? " +" + others.size : "");
}
type Result = {
  all_total: number;
  bookmarked_total: number;
  has_bookmarks: boolean;
  items: Item[];
  total: number;
  favorite_total: number;
  has_favorites: boolean;
  has_favorite_series: boolean;
};

function SeriesPreview({
  item,
  viewSeries,
  showItem,
}: {
  item: Item;
  viewSeries: (id: number) => void;
  showItem: () => void;
}) {
  if (!item.series?.length) return null;
  const group = item.series.find((g) => g.favorited_at) ?? item.series[0];
  return (
    <div className="flex min-w-0 gap-2 items-center text-xs mt-0.5 text-muted-foreground">
      <button
        className={
          "min-w-0 flex items-center gap-1 hover:text-link " +
          (group.favorited_at ? "text-link" : "")
        }
        title={
          (group.favorited_at ? "已收藏系列" : "查看同系列影片") +
          " · " +
          group.name
        }
        onClick={() => viewSeries(group.id)}
      >
        <SeriesIcon group={group} />
        <span className="truncate">{group.name}</span>
      </button>
      {item.series.length > 1 && (
        <button
          className="hover:text-link"
          aria-label="查看全部所属系列"
          onClick={showItem}
        >
          +{item.series.length - 1}
        </button>
      )}
    </div>
  );
}

function CastPreview({
  item,
  compact = false,
  viewActor,
  showItem,
}: {
  item: Item;
  compact?: boolean;
  viewActor: (id: number) => void;
  showItem: () => void;
}) {
  const favorites = item.actors.filter((a) => a.favorite);
  if (compact && !favorites.length) return null;
  if (!item.actors.length) return <span className="hint">待补全</span>;
  const cast = compact
    ? favorites
    : [...favorites, ...item.actors.filter((a) => !a.favorite)];
  const visible = cast.slice(0, compact ? 1 : 2);
  const remaining = cast.length - visible.length;
  return (
    <div
      className={
        compact
          ? "flex xl:hidden items-center gap-2 text-xs mt-0.5"
          : "flex items-center gap-2 min-w-0"
      }
    >
      {visible.map((a) => (
        <button
          key={a.id}
          className="inline-flex items-center gap-1 min-w-0 text-link hover:underline"
          title={a.favorite ? a.name + " · 已收藏演员" : a.name}
          aria-label={a.favorite ? a.name + "，已收藏演员" : a.name}
          onClick={() => viewActor(a.id)}
        >
          {a.favorite && (
            <RiStarFill
              size={15}
              className="shrink-0 text-amber-500"
              aria-hidden
            />
          )}
          <span className="truncate">{a.name}</span>
        </button>
      ))}
      {remaining > 0 && (
        <button
          className="shrink-0 text-link hover:underline text-xs py-1"
          title={
            favorites.length
              ? "已收藏演员 · " + favorites.map((a) => a.name).join("、")
              : cast.map((a) => a.name).join("、")
          }
          aria-label={
            compact
              ? "另有 " + remaining + " 位收藏演员，查看资料详情"
              : "另有 " + remaining + " 位演员，查看资料详情"
          }
          onClick={showItem}
        >
          +{remaining}
        </button>
      )}
    </div>
  );
}

const empty: Omit<Filter, "bookmarked"> = {
  favorite_series: false,
  favorite_actor: false,
  q: "",
  from: "",
  until: "",
  release_from: "",
  release_until: "",
  sort: "",
  run: 0,
  category_id: 0,
  series_id: 0,
  series_unread: false,
  actor_id: 0,
  unread: false,
  source: "",
  task_id: 0,
};
function rangeLabel(from: string, until: string) {
  if (!from && !until) return "";
  if (from === until) return from;
  return (from || "不限") + " – " + (until || "不限");
}
function initial(route: string) {
  const p = new URLSearchParams(route.split("?")[1]);
  const sort = p.get("sort");
  const favorite_series = ["true", "1"].includes(
    p.get("favorite_series") || "",
  );
  return {
    favorite_series,
    bookmarked: ["true", "1"].includes(p.get("bookmarked") || ""),
    favorite_actor: ["true", "1"].includes(p.get("favorite_actor") || ""),
    unread:
      !!Number(p.get("actor_id")) &&
      ["1", "true"].includes(p.get("unread") || ""),
    series_unread:
      !favorite_series &&
      Number(p.get("series_id")) > 0 &&
      ["1", "true"].includes(p.get("series_unread") || ""),
    series_id: favorite_series ? 0 : Number(p.get("series_id")) || 0,
    actor_id: Number(p.get("actor_id")) || 0,
    category_id: Number(p.get("category_id")) || 0,
    task_id: Number(p.get("task_id")) || 0,
    source: p.get("source") || "",
    q: p.get("q") || "",
    from: p.get("from") || "",
    until: p.get("until") || "",
    release_from: p.get("release_from") || "",
    release_until: p.get("release_until") || "",
    sort: sort === "release_desc" || sort === "release_asc" ? sort : "",
    run: Number(p.get("run")) || 0,
    page: Math.max(1, Number(p.get("page")) || 1),
    size: [20, 50].includes(Number(p.get("size"))) ? Number(p.get("size")) : 10,
  };
}
export function Library({
  configured,
  route,
  version,
  start,
  catalog,
  refresh,
}: {
  catalog: Catalog;
  configured: boolean;
  refresh: () => void;
  route: string;
  version: string;
  start: () => void;
}) {
  const [filtersOpen, setFiltersOpen] = useState(false);
  const { cards, toggle } = useCards("libraryView");
  const memory = useView<ReturnType<typeof initial>>("library");
  const [query, set] = useState(() =>
      route === "#library" && memory.initial ? memory.initial : initial(route),
    ),
    [detailError, setError] = useState(""),
    [tick, retry] = useState(0);
  const [selected, select] = useState<number[]>([]),
    [item, details] = useState<Item>(),
    [modal, show] = useState(""),
    [issue, warn] = useState(""),
    [busy, pending] = useState(false);
  const [notice, say] = useState(""),
    [fallback, manual] = useState("");
  const [moving, move] = useState<number[]>([]);
  const [magnetIDs, setMagnetIDs] = useState<number[]>([]);
  const [magnetScope, setMagnetScope] = useState("missing");
  const magnetSource = catalog.sources.find((s) => s.auto_category);
  function checkMagnets(ids: number[]) {
    setMagnetIDs(ids);
    setMagnetScope("missing");
    details(undefined);
    open("magnets");
  }
  const search = useRef<HTMLInputElement>(null);
  const { page, size, ...filter } = query;
  const [seriesId, viewSeries] = useState<number>(),
    [editSeries, setEditSeries] = useState(false);
  const viewActor = (id: number) => openActor(id, { itemId: item?.id });
  const [picking, pick] = useState(false),
    [editing, edit] = useState(false),
    [actorName, showActor] = useState("");
  const bookmarks = useBookmarks(({ id, bookmarked_at }) => {
    const update = (it: Item) => (it.id === id ? { ...it, bookmarked_at } : it);
    details((prev) => prev && update(prev));
    setResult((prev) => prev && { ...prev, items: prev.items.map(update) });
  });
  function seriesChanged(group: SeriesSummary) {
    const update = (it: Item) => ({
      ...it,
      series: it.series.map((g) => (g.id === group.id ? group : g)),
    });
    details((prev) => prev && update(prev));
    setResult((prev) => prev && { ...prev, items: prev.items.map(update) });
    retry((v) => v + 1);
    refresh();
  }
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v) params.set(k, String(v));
  }
  const path = "/items?" + params;
  const {
    data: result,
    error: readError,
    set: setResult,
    refreshing,
  } = useResource<Result>(
    path,
    [version, tick, bookmarks.revision].join(":"),
    200,
  );
  const error = readError || detailError;
  useListScroll("library", path, !!result);
  const currentActor = filter.actor_id;
  useEffect(() => {
    showActor("");
    if (!currentActor) return;
    const ac = new AbortController();
    api<ActorSummary>("/actors/" + currentActor, undefined, ac.signal)
      .then((a) => {
        if (!ac.signal.aborted) showActor(a.name);
      })
      .catch(() => {});
    return () => ac.abort();
  }, [currentActor, tick]);
  const [favoriteError, reportFavorite] = useState("");
  const favoriteCount = item?.actors.filter((a) => a.favorite).length ?? 0;
  function favoriteChanged(actor: ActorSummary) {
    // Keep an open detail usable even if the last match leaves the filtered page.
    const update = (it: Item) => ({
      ...it,
      actors: it.actors.map((a) =>
        a.id === actor.id ? { ...a, favorite: !actor.favorite } : a,
      ),
    });
    details((prev) => prev && update(prev));
    setResult((prev) => prev && { ...prev, items: prev.items.map(update) });
    retry((v) => v + 1);
    refresh();
  }
  useEffect(() => {
    reportFavorite("");
  }, [item?.id]);

  useEffect(() => {
    const itemId = actorOrigin()?.itemId;
    if (!itemId) return;
    const ac = new AbortController();
    api<Item>("/items/" + itemId, undefined, ac.signal)
      .then((v) => {
        if (!ac.signal.aborted) details(v);
      })
      .catch((e) => {
        if (!ac.signal.aborted) setError(message(e));
      });
    return () => ac.abort();
  }, []);
  useEffect(() => {
    if (result) restoreScroll();
  }, [result]);
  function returnToItem() {
    if (!item) return;
    viewSeries(undefined);
    api<Item>("/items/" + item.id)
      .then((updated) =>
        details((prev) => (prev?.id === updated.id ? updated : prev)),
      )
      .catch((e) => reportFavorite(message(e)));
  }

  const rows = result?.items || [],
    total = result?.total || 0,
    max = Math.max(1, Math.ceil(total / size));
  const chosen = rows.filter((it) => selected.includes(it.id));
  function change(patch: Partial<typeof query>) {
    set((prev) => ({ ...prev, page: 1, ...patch }));
    select([]);
    setError("");
  }
  const lastRoute = useRef(route);
  useEffect(() => {
    if (lastRoute.current === route) return;
    lastRoute.current = route;
    change(initial(route));
  }, [route]);
  useEffect(() => {
    memory.save(query);
    if (!location.hash || location.hash.startsWith("#library")) {
      history.replaceState(history.state, "", "#library?" + params);
    }
  }, [query]);
  useEffect(() => {
    if (!result || refreshing) return;
    if (page > max) {
      change({ page: max });
      return;
    }
    details((prev) => {
      if (!prev) return prev;
      const updated = result.items.find((it) => it.id === prev.id);
      return updated &&
        (updated.release_date !== prev.release_date ||
          updated.title_zh !== prev.title_zh ||
          updated.cover_version !== prev.cover_version ||
          updated.cover_locked !== prev.cover_locked)
        ? updated
        : prev;
    });
    select((prev) =>
      prev.filter((id) => result.items.some((it) => it.id === id)),
    );
  }, [result, refreshing]);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (
        e.key === "/" &&
        !item &&
        !modal &&
        !e.defaultPrevented &&
        !e.ctrlKey &&
        !e.metaKey &&
        !e.altKey &&
        !document.querySelector('[role="dialog"]') &&
        !(
          e.target instanceof HTMLElement &&
          e.target.closest("input, textarea, select, [contenteditable=true]")
        )
      ) {
        e.preventDefault();
        search.current?.focus();
      }
    };
    addEventListener("keydown", key);
    return () => removeEventListener("keydown", key);
  }, [modal, item]);
  useEffect(() => {
    if (notice) {
      const timer = setTimeout(() => say(""), 2200);
      return () => clearTimeout(timer);
    }
  }, [notice]);
  async function copy(lines: string[]) {
    const value = lines.join("\n");
    try {
      await navigator.clipboard.writeText(value);
      say("已复制 " + lines.length + " 条链接");
    } catch {
      manual(value);
      show("manual");
    }
  }
  const toast = notice && (
    <div
      role="status"
      className="fixed bottom-6 right-6 bg-foreground text-background px-5 py-3 z-50"
    >
      {notice}
    </div>
  );
  const noBookmarks = filter.bookmarked && result?.has_bookmarks === false;
  const filtered = !!(
    filter.q ||
    filter.from ||
    filter.until ||
    filter.release_from ||
    filter.release_until ||
    filter.run ||
    filter.source ||
    filter.series_id ||
    filter.favorite_series ||
    filter.actor_id ||
    filter.favorite_actor ||
    filter.category_id ||
    filter.task_id
  );
  const allBox = (
    <Checkbox
      aria-label="全选本页"
      disabled={!rows.length}
      checked={!!rows.length && chosen.length === rows.length}
      indeterminate={chosen.length > 0 && chosen.length !== rows.length}
      onCheckedChange={(v) => select(v ? rows.map((it) => it.id) : [])}
    />
  );
  const collectedRange = rangeLabel(filter.from, filter.until);
  const releaseRange = rangeLabel(filter.release_from, filter.release_until);
  const byRelease = !!filter.sort;
  const defaultLabel = filter.bookmarked ? "收藏时间" : "采集时间";
  const SortArrow =
    filter.sort === "release_asc" ? RiArrowUpLine : RiArrowDownLine;
  function collectedOrBookmarkedAt(it: Item) {
    return timestamp(
      filter.bookmarked && it.bookmarked_at ? it.bookmarked_at : it.created,
    );
  }
  const tableHead = (
    <TableHeader>
      <TableRow>
        <TableHead className="w-9 sm:w-12">{allBox}</TableHead>
        <TableHead className="w-10" aria-label="影片收藏" />
        <TableHead className="hidden md:table-cell w-[13%]">编号</TableHead>
        <TableHead className="hidden lg:table-cell w-20">封面</TableHead>
        <TableHead>标题</TableHead>
        <TableHead className="hidden xl:table-cell w-[16%]">演员</TableHead>
        <TableHead className="hidden md:table-cell w-32">分类 / 来源</TableHead>
        <TableHead className="hidden md:table-cell w-22 text-right">
          磁力
        </TableHead>
        <TableHead className="hidden min-[1500px]:table-cell w-48">
          {byRelease ? "发行日期" : defaultLabel}{" "}
          <SortArrow size={15} className="inline" />
        </TableHead>
        <TableHead className="w-20 sm:w-22">操作</TableHead>
      </TableRow>
    </TableHeader>
  );
  const chooseItem = (it: Item) => (
    <Checkbox
      aria-label={"选择 " + it.number}
      checked={selected.includes(it.id)}
      onCheckedChange={(v) =>
        select(v ? [...selected, it.id] : selected.filter((id) => id !== it.id))
      }
    />
  );
  function open(name: string) {
    warn("");
    show(name);
  }
  const actions = (
    <div
      className="library-actions flex gap-2 items-center"
      role="group"
      aria-label={chosen.length ? "所选影片操作" : "资料库操作"}
    >
      <FilmJobs
        filter={filter}
        ids={chosen.map((it) => it.id)}
        refresh={refresh}
      />
      <ImageJob
        configured={configured}
        filter={filter}
        refresh={refresh}
        ids={chosen.map((it) => it.id)}
      />
      {magnetSource && (
        <Button
          variant="outline"
          disabled={!configured || !total || !!error}
          onClick={() => checkMagnets(chosen.map((it) => it.id))}
        >
          <RiRefreshLine />
          {chosen.length ? "刷新所选磁力" : "磁力补全"}
        </Button>
      )}
      <Button
        variant="outline"
        disabled={!total || !!error}
        onClick={() => open("export")}
      >
        <RiDownload2Line />
        {chosen.length ? "导出所选" : "导出"}
        <RiArrowDownSLine />
      </Button>
    </div>
  );
  return (
    <>
      <div className="@container/library">
        <div className="library-views">
          <CollectionViews
            className="min-w-0"
            view={filter.bookmarked ? "saved" : "all"}
            allCount={result?.all_total}
            savedCount={result?.bookmarked_total}
            change={(view) => change({ bookmarked: view === "saved" })}
          />
          {!chosen.length && actions}
          {toggle}
        </div>
        {filter.series_unread && (
          <div className="mb-4 text-sm flex flex-wrap gap-3 items-center">
            仅显示该系列的未读资料
            <Button
              size="sm"
              variant="link"
              onClick={() => viewSeries(filter.series_id)}
            >
              查看系列并管理提醒
            </Button>
            <Button
              size="sm"
              variant="link"
              onClick={() => change({ series_unread: false })}
            >
              显示系列全部影片
            </Button>
          </div>
        )}
        {filter.unread && (
          <div className="mb-4 text-sm flex flex-wrap gap-3 items-center">
            仅显示收藏后未读的资料
            <Button
              size="sm"
              variant="link"
              onClick={() => viewActor(currentActor)}
            >
              查看档案并管理提醒
            </Button>
            <Button
              size="sm"
              variant="link"
              onClick={() => change({ unread: false })}
            >
              显示全部
            </Button>
          </div>
        )}
        {filter.run > 0 && (
          <div className="mb-4 text-sm">
            采集 #{filter.run} 新增的资料{" "}
            <Button variant="link" onClick={() => change(empty)}>
              查看全部
            </Button>
          </div>
        )}
        <div className="library-filters" role="group" aria-label="资料筛选">
          <div className="relative min-w-0">
            <RiSearchLine
              size={17}
              className="absolute top-3 left-3 text-muted-foreground"
            />
            <Input
              ref={search}
              className="pl-10"
              type="search"
              placeholder="搜索编号、标题、演员或系列"
              aria-label="搜索资料"
              value={filter.q}
              onChange={(e) => change({ q: e.target.value })}
            />
            {!filter.q && (
              <kbd className="absolute top-2.5 right-3 border text-xs px-1.5 text-muted-foreground pointer-events-none">
                /
              </kbd>
            )}
          </div>
          <Button
            variant="outline"
            className={
              "library-filter-toggle " +
              (filtered ? "border-primary text-link" : "")
            }
            aria-expanded={filtersOpen}
            onClick={() => setFiltersOpen(!filtersOpen)}
          >
            <RiFilter3Line />
            <span className="@max-[23rem]/library:sr-only">
              {filtersOpen ? "收起筛选" : filtered ? "已筛选" : "筛选"}
            </span>
          </Button>
          <div
            className={
              "library-extra-filters " +
              (filtersOpen
                ? "contents"
                : "hidden @min-[44rem]/library:contents")
            }
          >
            <div className="flex items-center">
              <Button
                variant="outline"
                className={
                  currentActor ? "text-link border-primary max-w-56" : " "
                }
                onClick={() => pick(true)}
              >
                <span className="truncate">
                  {currentActor
                    ? actorName || "演员 #" + currentActor
                    : "全部演员"}
                </span>
                <RiArrowDownSLine />
              </Button>
              {currentActor > 0 && (
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="清除演员筛选"
                  onClick={() => change({ unread: false, actor_id: 0 })}
                >
                  <RiCloseLine />
                </Button>
              )}
            </div>
            <Button
              variant="outline"
              aria-pressed={filter.favorite_actor}
              title="只看至少有一位已收藏演员出演的影片"
              className={
                filter.favorite_actor
                  ? "bg-selection border-primary text-link hover:bg-selection"
                  : ""
              }
              onClick={() => change({ favorite_actor: !filter.favorite_actor })}
            >
              {filter.favorite_actor ? (
                <RiStarFill className="text-amber-500" aria-hidden />
              ) : (
                <RiStarLine className="text-muted-foreground" aria-hidden />
              )}
              含收藏演员
              <span className="font-mono tabular-nums text-xs">
                · {result?.favorite_total ?? "—"}
              </span>
            </Button>
            <select
              aria-label="资料分类"
              value={filter.category_id}
              onChange={(e) => change({ category_id: +e.target.value })}
            >
              <option value={0}>全部分类</option>
              {catalog.categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
            <SeriesFilter
              id={filter.series_id}
              version={version}
              favorite={filter.favorite_series}
              change={(series_id, favorite_series) =>
                change({ series_id, favorite_series, series_unread: false })
              }
            />
            <select
              aria-label="资料来源"
              value={filter.source}
              onChange={(e) => change({ source: e.target.value })}
            >
              <option value="">全部来源</option>
              {catalog.sources.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.name}
                </option>
              ))}
            </select>
            <select
              aria-label="首次采集任务"
              value={filter.task_id}
              onChange={(e) => change({ task_id: +e.target.value })}
            >
              <option value={0}>全部任务</option>
              {catalog.tasks.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
            <Button
              variant="outline"
              title="筛选采集日期和发行日期"
              onClick={() => open("dates")}
              className={
                collectedRange || releaseRange ? "text-link border-primary" : ""
              }
            >
              <RiCalendarLine />
              <span className="truncate">日期筛选</span>
              <RiArrowDownSLine />
            </Button>
          </div>
        </div>
        {chosen.length > 0 && (
          <div
            role="group"
            aria-label="批量操作"
            className="library-batch bg-selection p-2 mb-4 flex gap-2 items-center justify-between flex-wrap"
          >
            <div className="flex items-center gap-2 flex-wrap">
              <Button
                variant="link"
                className="px-1"
                onClick={() => select([])}
              >
                已选 {chosen.length} 条<RiCloseLine />
              </Button>
              <Button
                variant="outline"
                onClick={() => {
                  move(chosen.map((i) => i.id));
                  open("move");
                }}
              >
                移动分类
              </Button>
              <Button
                variant="outline"
                onClick={() => copy(chosen.map((it) => it.links[0]))}
              >
                <RiFileCopyLine />
                复制优选
              </Button>
            </div>
            {actions}
          </div>
        )}
      </div>
      {error && (
        <p role="alert" className="text-destructive mb-4">
          {error} {result && " · 当前显示上次结果"}
          <Button variant="link" onClick={() => retry(tick + 1)}>
            重新读取
          </Button>
        </p>
      )}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 mb-3 text-xs text-muted-foreground">
        {cards && total > 0 && (
          <div className="flex gap-2 items-center">{allBox}全选本页</div>
        )}
        {collectedRange && (
          <button
            className="bg-selection text-link px-2 py-1 flex items-center gap-1"
            aria-label="清除采集日期"
            onClick={() => change({ from: "", until: "" })}
          >
            采集 {collectedRange}
            <RiCloseLine size={14} />
          </button>
        )}
        {releaseRange && (
          <button
            className="bg-selection text-link px-2 py-1 flex items-center gap-1"
            aria-label="清除发行日期"
            onClick={() => change({ release_from: "", release_until: "" })}
          >
            发行 {releaseRange}
            <RiCloseLine size={14} />
          </button>
        )}
        <label
          className={
            "ml-auto flex items-center gap-1.5 hover:text-link " +
            (byRelease ? "text-link" : "")
          }
        >
          <SortArrow size={15} aria-hidden />
          <select
            className="border-0 bg-transparent h-8 pl-0 pr-1 text-sm font-medium"
            aria-label="影片排序"
            value={filter.sort}
            onChange={(e) => change({ sort: e.target.value })}
          >
            <option value="">{defaultLabel}</option>
            <option value="release_desc">最新发行</option>
            <option value="release_asc">最早发行</option>
          </select>
        </label>
      </div>
      {refreshing && <Refreshing />}
      <div className={cards && (total || !result) ? "" : "bg-popover border"}>
        {!result ? (
          !error &&
          (cards ? (
            <Cards />
          ) : (
            <>
              <Table className="table-fixed">{tableHead}</Table>
              <Rows />
            </>
          ))
        ) : !total ? (
          <div className="grid justify-items-center text-center gap-4 px-3 py-20">
            {noBookmarks ? (
              <>
                <RiBookmarkLine size={28} className="text-muted-foreground" />
                <h3>还没有收藏影片</h3>
                <p className="hint">
                  点击影片旁的书签，喜欢的影片就会出现在这里。
                </p>
                <Button
                  variant="outline"
                  onClick={() => change({ ...empty, bookmarked: false })}
                >
                  浏览全部影片
                </Button>
              </>
            ) : (
              <>
                <RiSearchLine size={28} className="text-muted-foreground" />
                {filter.favorite_series && !result.has_favorite_series ? (
                  <>
                    <h3>还没有收藏系列</h3>
                    <p className="hint">收藏系列后，相关影片会出现在这里。</p>
                    <a href="#series" className="text-link hover:underline">
                      管理收藏系列
                    </a>
                  </>
                ) : filter.favorite_actor && !result.has_favorites ? (
                  <>
                    <h3>还没有收藏演员</h3>
                    <p className="hint">
                      在演员管理中点亮星标，相关影片就会出现在这里。
                    </p>
                    <a href="#actors" className="text-link hover:underline">
                      管理收藏演员
                    </a>
                  </>
                ) : (
                  <h3>{filtered ? "没有匹配的资料" : "资料库为空"}</h3>
                )}
                <Button
                  variant="outline"
                  onClick={() => (filtered ? change(empty) : start())}
                >
                  {filtered ? "清空筛选" : "临时采集"}
                </Button>
              </>
            )}
          </div>
        ) : (
          <>
            {cards ? (
              <div>
                <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,265px),1fr))] gap-4">
                  {rows.map((it) => (
                    <article
                      key={it.id}
                      className={
                        "min-w-0 flex flex-col bg-popover border hover:border-primary/50 transition-colors " +
                        (selected.includes(it.id)
                          ? "border-primary ring-1 ring-primary"
                          : "")
                      }
                    >
                      <div className="group/cover relative">
                        <button
                          aria-label={"查看封面和详情 " + it.number}
                          onClick={() => details(it)}
                          className="w-full border-b"
                        >
                          <Cover item={it} />
                        </button>
                        <CoverPreview item={it} shortcut />
                      </div>
                      <div className="px-3 pt-1.5 flex items-center gap-2">
                        {chooseItem(it)}
                        <button
                          className="font-mono font-semibold text-link hover:underline truncate"
                          onClick={() => details(it)}
                          title={it.number}
                        >
                          {it.number}
                        </button>
                        <span
                          className="text-xs bg-muted px-1.5 py-1 truncate max-w-[42%] ml-auto"
                          title={it.category_name}
                        >
                          {it.category_name}
                        </span>
                        {bookmarks.button(it)}
                      </div>
                      <div className="px-3 pb-3 grid grid-cols-1 gap-2">
                        <button
                          className="text-left hover:text-link font-medium line-clamp-2 break-words"
                          title={filmTitle(it)}
                          onClick={() => details(it)}
                        >
                          {filmTitle(it)}
                        </button>
                        {it.release_date ? (
                          <time
                            dateTime={it.release_date}
                            className="hint flex items-center gap-1 tabular-nums"
                          >
                            <RiCalendarLine size={14} aria-hidden="true" />
                            发行 {it.release_date}
                          </time>
                        ) : byRelease ? (
                          <span className="hint">发行日期未知</span>
                        ) : null}
                        <CastPreview
                          item={it}
                          viewActor={viewActor}
                          showItem={() => details(it)}
                        />
                        <SeriesPreview
                          item={it}
                          viewSeries={viewSeries}
                          showItem={() => details(it)}
                        />
                      </div>
                      <div className="mt-auto px-3 py-1.5 border-t flex items-center gap-2 text-xs text-muted-foreground">
                        <span className="font-mono truncate" title={defaultLabel}>
                          {collectedOrBookmarkedAt(it)}
                        </span>
                        <span className="whitespace-nowrap" title={origins(it)}>
                          {it.links.length} 条磁力
                        </span>
                        <Button
                          variant="ghost"
                          size="sm"
                          className="ml-auto text-link"
                          title="复制优选链接"
                          onClick={() => copy([it.links[0]])}
                        >
                          <RiFileCopyLine />
                          复制
                        </Button>
                      </div>
                    </article>
                  ))}
                </div>
              </div>
            ) : (
              <Table className="table-fixed">
                {tableHead}
                <TableBody>
                  {rows.map((it) => (
                    <TableRow
                      key={it.id}
                      data-state={selected.includes(it.id) ? "selected" : ""}
                    >
                      <TableCell>{chooseItem(it)}</TableCell>
                      <TableCell className="px-0!">
                        {bookmarks.button(it)}
                      </TableCell>
                      <TableCell className="hidden md:table-cell">
                        <button
                          className="block truncate max-w-full text-link text-[13px] font-mono font-semibold hover:underline"
                          onClick={() => details(it)}
                          title={it.number}
                        >
                          {it.number}
                        </button>
                      </TableCell>
                      <TableCell className="hidden lg:table-cell">
                        <button
                          aria-label={"查看封面和详情 " + it.number}
                          onClick={() => details(it)}
                        >
                          <Cover item={it} small />
                        </button>
                      </TableCell>
                      <TableCell>
                        <button
                          className="w-full text-left block truncate hover:text-link"
                          title={filmTitle(it)}
                          onClick={() => details(it)}
                        >
                          <span className="block md:hidden font-mono text-link text-xs">
                            {it.number} · {it.category_name} · {origins(it)}
                          </span>
                          {filmTitle(it)}
                        </button>
                        {(byRelease || releaseRange) && (
                          <div
                            className={
                              "hint mt-1 " +
                              (byRelease ? "min-[1500px]:hidden" : "")
                            }
                          >
                            {it.release_date
                              ? "发行 " + it.release_date
                              : "发行日期未知"}
                          </div>
                        )}
                        <SeriesPreview
                          item={it}
                          viewSeries={viewSeries}
                          showItem={() => details(it)}
                        />
                        <CastPreview
                          item={it}
                          compact
                          viewActor={viewActor}
                          showItem={() => details(it)}
                        />
                      </TableCell>
                      <TableCell
                        className="hidden xl:table-cell truncate"
                        title={it.actors.map((a) => a.name).join("、")}
                      >
                        <CastPreview
                          item={it}
                          viewActor={viewActor}
                          showItem={() => details(it)}
                        />
                      </TableCell>
                      <TableCell className="hidden md:table-cell truncate">
                        {it.category_name}
                        <div className="hint">{origins(it)}</div>
                      </TableCell>
                      <TableCell className="hidden md:table-cell text-right font-mono">
                        {it.links.length}
                        <div className="text-xs font-sans flex flex-wrap gap-1 justify-end">
                          {it.link_info?.[0]?.ltx && <span>LTX</span>}
                          {it.link_info?.[0]?.hd && (
                            <span className="text-success">HD</span>
                          )}
                          {it.link_info?.[0]?.subtitle && (
                            <span className="text-link">中字</span>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="hidden min-[1500px]:table-cell text-[13px] font-mono">
                        {byRelease
                          ? it.release_date || "发行日期未知"
                          : collectedOrBookmarkedAt(it)}
                      </TableCell>
                      <TableCell>
                        <Button
                          size="sm"
                          variant="ghost"
                          className="px-1"
                          onClick={() => copy([it.links[0]])}
                          title="复制优选链接"
                        >
                          <RiFileCopyLine />
                          复制
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
            <div
              className={
                (cards ? "mt-4 bg-popover border " : "border-t ") +
                "flex items-center flex-wrap gap-2 px-3 py-2 text-muted-foreground"
              }
            >
              <span>共 {total} 条</span>
              <span className="hidden xl:inline-flex items-center gap-1 text-xs ml-3">
                <RiBookmarkFill size={15} aria-hidden className="text-link" />
                收藏影片
              </span>
              {result.has_favorite_series && (
                <span className="hidden xl:inline-flex items-center gap-1 text-xs ml-3">
                  <RiStackFill size={15} aria-hidden className="text-link" />
                  收藏系列
                </span>
              )}
              {result.favorite_total > 0 && (
                <span className="hidden lg:inline-flex items-center gap-1 text-xs ml-3">
                  <RiStarFill
                    className="text-amber-500"
                    size={15}
                    aria-hidden
                  />
                  收藏演员
                </span>
              )}
              <select
                aria-label="每页条数"
                value={size}
                onChange={(e) => change({ size: +e.target.value })}
                className="ml-auto px-1 text-xs"
              >
                {[10, 20, 50].map((n) => (
                  <option key={n} value={n}>
                    {n} 条 / 页
                  </option>
                ))}
              </select>
              <Button
                variant="outline"
                size="icon"
                aria-label="上一页"
                disabled={page === 1}
                onClick={() => change({ page: page - 1 })}
              >
                <RiArrowLeftSLine />
              </Button>
              <span className="font-mono">
                {page} / {max}
              </span>
              <Button
                variant="outline"
                size="icon"
                aria-label="下一页"
                disabled={page >= max}
                onClick={() => change({ page: page + 1 })}
              >
                <RiArrowRightSLine />
              </Button>
            </div>
          </>
        )}
      </div>
      <Sheet
        open={!!item && !seriesId}
        onOpenChange={(v) => {
          if (!v) details(undefined);
        }}
      >
        <SheetContent className="library-detail">
          {item && (
            <>
              <SheetTitle>资料详情</SheetTitle>
              <div className="flex-1 min-h-0 overflow-auto p-4 sm:p-6 space-y-5 break-words">
                <div className="flex gap-3 justify-between items-center">
                  <span className="font-mono text-link break-all">
                    {item.number}
                  </span>
                  {bookmarks.button(item, true)}
                </div>
                <FilmHeading item={item} />
                <div className="grid grid-cols-1 sm:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] gap-4 sm:gap-6 items-start">
                  <div className="grid grid-cols-1 justify-items-end gap-1 [&_img]:max-h-80">
                    <CoverPreview item={item} full />
                    <Suspense fallback={null}>
                      <ImageManager
                        key={item.id}
                        id={item.id}
                        locked={item.cover_locked}
                        refresh={() => {
                          returnToItem();
                          retry((v) => v + 1);
                          refresh();
                        }}
                        configured={configured}
                      />
                    </Suspense>
                  </div>
                  <div className="min-w-0 space-y-4">
                    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2.5 items-baseline [&_dt]:text-muted-foreground">
                      <dt>分类</dt>
                      <dd className="flex items-center gap-x-2 flex-wrap">
                        <span className="break-all">{item.category_name}</span>
                        {item.category_locked && (
                          <span className="hint inline-flex items-center gap-1">
                            <RiLockLine size={14} />
                            已锁定
                          </span>
                        )}
                        <Button
                          className="ml-auto px-0"
                          size="sm"
                          variant="link"
                          onClick={() => {
                            move([item.id]);
                            details(undefined);
                            open("move");
                          }}
                        >
                          修改分类
                        </Button>
                      </dd>
                      <dt>首次采集</dt>
                      <dd>
                        {item.task_name || "历史导入"}
                        {item.run_id > 0 && " · #" + item.run_id}
                      </dd>
                      <dt>采集时间</dt>
                      <dd>
                        <time className="font-mono">
                          {timestamp(item.created)}
                        </time>
                      </dd>
                      {item.bookmarked_at && (
                        <>
                          <dt>收藏时间</dt>
                          <dd>
                            <time className="font-mono">
                              {timestamp(item.bookmarked_at)}
                            </time>
                          </dd>
                        </>
                      )}
                    </dl>
                    <section aria-label="所属系列" className="border-t pt-3">
                      <div className="flex items-center gap-3">
                        <strong>所属系列</strong>
                        {item.series_locked && (
                          <span className="hint inline-flex gap-1 items-center">
                            <RiLockLine size={14} />
                            已锁定
                          </span>
                        )}
                        <Button
                          className="ml-auto px-0"
                          variant="link"
                          size="sm"
                          onClick={() => setEditSeries(true)}
                        >
                          修改系列
                        </Button>
                      </div>
                      {item.series?.length ? (
                        item.series.map((g) => (
                          <div
                            key={g.id}
                            className="flex items-center justify-between gap-3 py-1"
                          >
                            <button
                              className="min-w-0 flex gap-2 items-center text-link text-left py-1 hover:underline"
                              onClick={() => viewSeries(g.id)}
                            >
                              <SeriesIcon group={g} />
                              <span className="min-w-0 break-words">
                                {g.name}
                              </span>
                            </button>
                            <SeriesFavorite group={g} changed={seriesChanged} />
                          </div>
                        ))
                      ) : (
                        <p className="hint">
                          {item.series_locked
                            ? "已手动设为无系列"
                            : "暂未识别到系列"}
                        </p>
                      )}
                    </section>
                  </div>
                </div>
                <FilmMetadata
                  key={item.id}
                  item={item}
                  version={version}
                  refresh={() => {
                    returnToItem();
                    retry((v) => v + 1);
                    refresh();
                  }}
                />
                <section aria-label="出演演员" className="border-y py-3">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 mb-1">
                    <strong>演员 · {item.actors.length} 人</strong>
                    {favoriteCount > 0 && (
                      <span className="inline-flex items-center gap-1 text-warning text-xs">
                        <RiStarFill size={15} aria-hidden />
                        已收藏 {favoriteCount} 位
                      </span>
                    )}
                    <Button
                      size="sm"
                      variant="link"
                      className="ml-auto px-0"
                      onClick={() => edit(true)}
                    >
                      调整演员
                    </Button>
                  </div>
                  <div className="divide-y">
                    {item.actors.map((a) => (
                      <div
                        key={a.id}
                        className="flex items-center gap-3 min-h-12 py-1.5"
                      >
                        <button
                          className="flex items-center gap-3 text-left text-link min-w-0 flex-1 hover:underline"
                          onClick={() => viewActor(a.id)}
                        >
                          <Avatar actor={a} />
                          <span className="break-all">{a.name}</span>
                        </button>
                        <Favorite
                          actor={a}
                          showLabel
                          changed={() => favoriteChanged(a)}
                          warn={reportFavorite}
                        />
                      </div>
                    ))}
                  </div>
                  {!item.actors.length && (
                    <p className="hint">尚未补全出演名单</p>
                  )}
                  {favoriteError && (
                    <p role="alert" className="text-destructive mt-2">
                      {favoriteError}
                    </p>
                  )}
                </section>
                <section className="grid gap-3">
                  <strong>站点来源 · {item.sources?.length || 1}</strong>
                  {(
                    item.sources || [
                      {
                        origin: item.origin,
                        url: item.url,
                        number: item.number,
                        title: item.title,
                        created: item.created,
                        task: item.task_name,
                        cast: [],
                      },
                    ]
                  ).map((s) => (
                    <div key={s.url} className="border p-3 grid gap-1 min-w-0">
                      <div className="flex flex-wrap gap-x-3 items-center">
                        <a
                          className="text-link hover:underline"
                          href={s.url}
                          target="_blank"
                          rel="noreferrer"
                        >
                          {s.origin}{" "}
                          <RiExternalLinkLine size={14} className="inline" />
                        </a>
                        <span className="font-mono text-xs break-all">
                          {s.number}
                        </span>
                        <span className="hint ml-auto">
                          {timestamp(s.created)}
                        </span>
                      </div>
                      {s.title !== item.title && (
                        <div className="text-sm break-words">{s.title}</div>
                      )}
                      {!!s.cast?.length && (
                        <p className="hint break-words">
                          站点演员　{s.cast.join("、")}
                        </p>
                      )}
                      {s.task && (
                        <p className="hint break-words">来源任务　{s.task}</p>
                      )}
                    </div>
                  ))}
                </section>
                {magnetSource &&
                  item.sources?.some((s) => s.origin === magnetSource.name) && (
                    <div className="flex flex-wrap gap-2 justify-between items-center">
                      <span className="hint">
                        {item.last_checked_at
                          ? "上次磁力检查　" + timestamp(item.last_checked_at)
                          : "磁力属性待补全"}
                      </span>
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={!configured}
                        onClick={() => checkMagnets([item.id])}
                      >
                        <RiRefreshLine />
                        重新获取磁力
                      </Button>
                    </div>
                  )}
                <div className="flex items-center justify-between">
                  <strong>下载链接 ({item.links.length})</strong>
                  <Button variant="ghost" onClick={() => copy(item.links)}>
                    <RiFileCopyLine />
                    复制全部
                  </Button>
                </div>
                {item.links.map((link, i) => (
                  <div key={link} className="border-t pt-2">
                    <div className="flex items-center justify-between">
                      {i === 0 ? "优选链接" : "链接 " + (i + 1)}
                      <Button variant="ghost" onClick={() => copy([link])}>
                        <RiFileCopyLine />
                        复制
                      </Button>
                    </div>
                    {item.link_info?.[i] && (
                      <div className="flex flex-wrap gap-2 items-center mb-1 text-xs">
                        {item.link_info[i].ltx && (
                          <strong title="使用 LTX 模型去除马赛克">LTX</strong>
                        )}
                        {/^ed2k:/i.test(link) && <span>ED2K</span>}
                        {item.link_info[i].subtitle && (
                          <span className="text-link bg-selection px-1.5 py-0.5">
                            中文字幕
                          </span>
                        )}
                        {item.link_info[i].hd && (
                          <span className="text-success">HD</span>
                        )}
                        <span className="hint">{item.link_info[i].origin}</span>
                        <span className="hint">{item.link_info[i].size}</span>
                        {item.link_info[i].name && (
                          <p className="w-full break-all">
                            {item.link_info[i].name}
                          </p>
                        )}
                      </div>
                    )}
                    <p className="font-mono text-[13px] break-all select-all text-muted-foreground">
                      {link}
                    </p>
                  </div>
                ))}
              </div>
              <div className="flex gap-3 justify-end p-5 border-t">
                <Button variant="outline" onClick={() => details(undefined)}>
                  关闭
                </Button>
                <Button onClick={() => copy([item.links[0]])}>复制优选</Button>
              </div>
              {toast}
              {!seriesId && bookmarks.toast}
            </>
          )}
        </SheetContent>
      </Sheet>
      {!item && toast}
      {!item && !seriesId && bookmarks.toast}
      {seriesId && (
        <SeriesDetail
          key={seriesId}
          id={seriesId}
          catalog={catalog}
          configured={configured}
          bookmarks={bookmarks}
          version={version}
          changed={refresh}
          close={() => {
            viewSeries(undefined);
            details(undefined);
          }}
          back={item ? returnToItem : undefined}
          openItem={(it) => {
            viewSeries(undefined);
            details(it);
          }}
        />
      )}
      {editSeries && item && (
        <MembershipEditor
          item={item}
          close={() => setEditSeries(false)}
          saved={() => {
            retry((v) => v + 1);
            refresh();
            returnToItem();
          }}
        />
      )}

      {picking && (
        <ActorPicker
          close={() => pick(false)}
          pick={(a) => {
            change({ unread: false, actor_id: a.id });
            pick(false);
          }}
        />
      )}
      {editing && item && (
        <ActorPicker
          item={item}
          close={() => edit(false)}
          saved={(cast) => {
            details({ ...item, actors: cast });
            retry((v) => v + 1);
          }}
        />
      )}
      <Dialog
        open={!!modal}
        onOpenChange={(v) => {
          if (!v && !busy) show("");
        }}
      >
        <DialogContent>
          <DialogTitle>
            {
              {
                magnets: "检查并补全磁力",
                move: "移动分类",
                dates: "日期筛选",
                export: "导出资料",
                manual: "手动复制",
              }[modal]
            }
          </DialogTitle>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              if (modal === "dates") {
                const from = String(form.get("from")),
                  until = String(form.get("until"));
                if (from && until && from > until) {
                  warn("采集结束日期不能早于开始日期");
                  return;
                }
                const release_from = String(form.get("release_from")),
                  release_until = String(form.get("release_until"));
                if (
                  release_from &&
                  release_until &&
                  release_from > release_until
                ) {
                  warn("发行结束日期不能早于开始日期");
                  return;
                }
                change({ from, until, release_from, release_until });
              }
              if (modal === "magnets") {
                pending(true);
                try {
                  await api("/items/magnets", {
                    source: magnetSource?.key,
                    scope: magnetIDs.length ? "selected" : form.get("scope"),
                    ids: magnetIDs,
                  });
                  refresh();
                  location.hash = "runs";
                } catch (e) {
                  warn(message(e));
                  return;
                } finally {
                  pending(false);
                }
              }
              if (modal === "move") {
                pending(true);
                try {
                  const auto = form.get("category_id") === "auto";
                  const n = await api<number>(
                    auto ? "/items/auto-category" : "/items/move",
                    {
                      category_id: auto ? 0 : Number(form.get("category_id")),
                      ids: moving,
                    },
                  );
                  say((auto ? "已恢复自动分类 " : "已移动 ") + n + " 条资料");
                  select([]);
                  refresh();
                  retry(tick + 1);
                } catch (e) {
                  warn(message(e));
                  return;
                } finally {
                  pending(false);
                }
              }
              if (modal === "export") {
                pending(true);
                try {
                  await download(
                    filter,
                    chosen.map((it) => it.id),
                    String(form.get("format")),
                  );
                } catch (e) {
                  warn(message(e));
                  return;
                } finally {
                  pending(false);
                }
              }
              show("");
            }}
          >
            <div className="p-6 grid gap-4">
              {modal === "magnets" ? (
                <>
                  {magnetIDs.length ? (
                    <p>
                      重新获取所选 {magnetIDs.length} 条资料中的{" "}
                      {magnetSource?.name} 磁力。
                    </p>
                  ) : (
                    <label className="field">
                      检查范围
                      <select
                        name="scope"
                        value={magnetScope}
                        onChange={(e) => setMagnetScope(e.target.value)}
                      >
                        <option value="missing">仅补全缺失属性</option>
                        {magnetSource?.key === "javdb" && (
                          <option value="history">
                            历史资料综合补全（每批 200 条）
                          </option>
                        )}
                        <option value="failed">重试失败资料</option>
                        <option value="all">重新检查全部资料</option>
                      </select>
                      <span className="hint">
                        {magnetScope === "history"
                          ? "仅处理导入后尚未核验磁力的 JavDB 来源。同步补全出演名单、系列和封面地址，保留手动关联。开启「新影片封面」后会另行下载。失败项可单独重试。"
                          : `范围覆盖全库 ${magnetSource?.name} 来源，不受当前筛选条件影响。`}
                      </span>
                    </label>
                  )}
                  <p className="hint">
                    逐条访问详情，保留已有磁力并更新优选。自动分类会同步更新，已锁定的分类保持不变。可在执行记录中查看进度或停止。
                  </p>
                </>
              ) : modal === "move" ? (
                <label className="field">
                  将 {moving.length} 条资料移至
                  <select name="category_id" required defaultValue="">
                    <option value="" disabled>
                      请选择分类
                    </option>
                    {magnetSource && <option value="auto">恢复自动分类</option>}
                    {catalog.categories.map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                  </select>
                  <span className="hint">
                    手动移动会锁定分类。恢复自动分类前需先补全磁力属性。
                  </span>
                </label>
              ) : modal === "dates" ? (
                <>
                  {(["发行", "采集"] as const).map((label) => {
                    const start = label === "发行" ? "release_from" : "from";
                    const end = label === "发行" ? "release_until" : "until";
                    return (
                      <fieldset key={label} className="min-w-0">
                        <legend className="font-medium mb-2">
                          {label}日期
                        </legend>
                        <div className="grid grid-cols-1 min-[420px]:grid-cols-2 gap-3">
                          <label className="field text-xs text-muted-foreground">
                            开始日期
                            <Input
                              aria-label={label + "开始日期"}
                              type="date"
                              name={start}
                              defaultValue={filter[start]}
                              className="text-foreground"
                            />
                          </label>
                          <label className="field text-xs text-muted-foreground">
                            结束日期
                            <Input
                              aria-label={label + "结束日期"}
                              type="date"
                              name={end}
                              defaultValue={filter[end]}
                              className="text-foreground"
                            />
                          </label>
                        </div>
                      </fieldset>
                    );
                  })}
                  <p className="hint">
                    可只填开始或结束日期，包含当天。按发行日期筛选时，未记录发行日期的影片会被排除。
                  </p>
                </>
              ) : modal === "export" ? (
                <>
                  <p>
                    {chosen.length
                      ? "已选择 " + chosen.length + " 条资料"
                      : "全部匹配的 " +
                        total +
                        " 条资料" +
                        (total > size ? "，包含其他分页" : "")}
                  </p>
                  <label>
                    <input
                      type="radio"
                      name="format"
                      value="csv"
                      defaultChecked
                    />
                    　CSV · 全部字段和候选链接
                  </label>
                  <label>
                    <input type="radio" name="format" value="txt" />
                    　TXT · 每行一条优选链接
                  </label>
                </>
              ) : (
                <textarea
                  className="border p-2 min-h-32"
                  readOnly
                  autoFocus
                  onFocus={(e) => e.target.select()}
                  value={fallback}
                />
              )}
              {issue && (
                <p role="alert" className="text-destructive">
                  {issue}
                </p>
              )}
            </div>
            <div className="p-5 flex gap-2 justify-end border-t">
              {modal === "dates" && (
                <Button
                  variant="link"
                  type="button"
                  className="mr-auto px-1"
                  onClick={() => {
                    change({
                      from: "",
                      until: "",
                      release_from: "",
                      release_until: "",
                    });
                    show("");
                  }}
                >
                  清除日期
                </Button>
              )}
              {modal !== "manual" && (
                <Button
                  variant="outline"
                  type="button"
                  disabled={busy}
                  onClick={() => show("")}
                >
                  取消
                </Button>
              )}
              <Button type="submit" disabled={busy}>
                {modal === "magnets"
                  ? "开始检查"
                  : modal === "move"
                    ? "确认移动"
                    : modal === "dates"
                      ? "应用"
                      : modal === "export"
                        ? busy
                          ? "正在导出…"
                          : "确认导出"
                        : "完成"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
