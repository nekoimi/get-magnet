import { useEffect, useState } from "react";
import {
  RiStackLine,
  RiArrowRightSLine,
  RiArrowLeftLine,
  RiCheckLine,
  RiExternalLinkLine,
  RiEditLine,
  RiCloseLine,
  RiSearchLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import {
  api,
  message,
  type Series,
  type SeriesSummary,
  type Item,
  type Catalog,
} from "@/lib/api";
import { Backfill } from "./Backfill";
import { useBookmarks } from "./Bookmarks";

type List = { series: Series[]; total: number };
type Films = { items: Item[]; total: number };
type Close = { close: () => void };

function useResource<T>(path: string, version: string, delay = 0) {
  const [data, set] = useState<T>();
  const [error, warn] = useState("");
  useEffect(() => set(undefined), [path]);
  useEffect(() => {
    warn("");
    if (!path) return;
    const ac = new AbortController();
    const timer = setTimeout(() => {
      api<T>(path, undefined, ac.signal)
        .then((v) => {
          if (!ac.signal.aborted) set(v);
        })
        .catch((e) => {
          if (!ac.signal.aborted) warn(message(e));
        });
    }, delay);
    return () => {
      clearTimeout(timer);
      ac.abort();
    };
  }, [path, version, delay]);
  return { data, error };
}

function Pages({
  page,
  total,
  size,
  go,
}: {
  page: number;
  total: number;
  size: number;
  go: (n: number) => void;
}) {
  const last = Math.max(1, Math.ceil(total / size));
  useEffect(() => {
    if (page > last) go(last);
  }, [last, page, go]);
  if (last === 1) return null;
  return (
    <div className="flex items-center justify-end gap-3 pt-3">
      <Button
        variant="outline"
        size="sm"
        disabled={page <= 1}
        onClick={() => go(page - 1)}
      >
        上一页
      </Button>
      <span className="hint font-mono">
        {page} / {last}
      </span>
      <Button
        variant="outline"
        size="sm"
        disabled={page >= last}
        onClick={() => go(page + 1)}
      >
        下一页
      </Button>
    </div>
  );
}

function SeriesList({
  version = "",
  choose,
  selected,
  compact = false,
}: {
  version?: string;
  choose: (g: Series) => void;
  selected?: SeriesSummary[];
  compact?: boolean;
}) {
  const [q, search] = useState(""),
    [page, go] = useState(1);
  const size = compact ? 5 : 10;
  const { data, error } = useResource<List>(
    "/series?" +
      new URLSearchParams({ q, page: String(page), size: String(size) }),
    version,
    180,
  );
  return (
    <>
      <div className="flex items-center gap-4 mb-4">
        <div className="relative w-full max-w-md">
          <RiSearchLine
            size={17}
            className="absolute left-3 top-3 text-muted-foreground"
          />
          <Input
            className="pl-10"
            aria-label="搜索系列"
            type="search"
            placeholder="搜索系列名称、别名或片商"
            value={q}
            onChange={(e) => {
              search(e.target.value);
              go(1);
            }}
          />
        </div>
        {!compact && data && (
          <span className="hint shrink-0 ml-auto">共 {data.total} 个系列</span>
        )}
      </div>
      {error ? (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      ) : !data ? (
        <p className="hint">正在读取…</p>
      ) : (
        <>
          <div className="border divide-y">
            {data.series.map((g) => {
              const active = selected?.some((v) => v.id === g.id);
              return (
                <button
                  key={g.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => choose(g)}
                  className={
                    "flex w-full text-left items-center gap-3 p-3 sm:px-4 hover:bg-muted " +
                    (active ? "bg-selection text-link" : "")
                  }
                >
                  <RiStackLine
                    className="shrink-0 text-muted-foreground"
                    size={18}
                  />
                  <span className="flex-1 min-w-0">
                    <strong className="block truncate" title={g.name}>
                      {g.name}
                    </strong>
                    <span className="hint block truncate">
                      {[
                        g.studio,
                        ...g.sources.map(
                          (s) => s.source + " / " + s.external_id,
                        ),
                        ...g.aliases,
                      ]
                        .filter(Boolean)
                        .join(" · ") || "手动创建"}
                    </span>
                  </span>
                  <span className="text-right shrink-0">
                    <span className="tabular-nums">{g.item_count} 部</span>
                    <span className="block hint">
                      已收藏 {g.bookmarked_count} 部
                    </span>
                  </span>
                  {selected ? (
                    active ? (
                      <RiCheckLine size={18} />
                    ) : (
                      <span className="size-[18px]" />
                    )
                  ) : (
                    <RiArrowRightSLine
                      size={18}
                      className="text-muted-foreground"
                    />
                  )}
                </button>
              );
            })}
            {!data.series.length && (
              <p className="text-center text-muted-foreground py-10 px-4">
                {q
                  ? "没有匹配的系列"
                  : compact
                    ? "暂无系列，请先在系列管理中新建。"
                    : "暂无系列。可新建系列，或通过「补全系列」检查已入库的影片。"}
              </p>
            )}
          </div>
          <Pages page={page} size={size} total={data.total} go={go} />
        </>
      )}
    </>
  );
}

function SeriesEditor({
  group,
  close,
  saved,
}: Close & { group?: Series; saved: (id: number) => void }) {
  const [busy, pending] = useState(false),
    [error, warn] = useState("");
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>{group ? "编辑系列" : "新建系列"}</DialogTitle>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            const form = new FormData(e.currentTarget);
            pending(true);
            warn("");
            try {
              const id = await api<number>(
                group ? "/series/" + group.id : "/series",
                {
                  name: String(form.get("name")).trim(),
                  studio: form.get("studio"),
                  aliases: String(form.get("aliases"))
                    .split(/[,，、\n]/)
                    .map((s) => s.trim())
                    .filter(Boolean),
                },
                undefined,
                group ? "PUT" : "POST",
              );
              saved(id);
              close();
            } catch (e) {
              warn(message(e));
            } finally {
              pending(false);
            }
          }}
        >
          <div className="p-6 grid gap-4">
            <label className="field">
              系列名称
              <Input
                required
                autoFocus
                name="name"
                maxLength={300}
                defaultValue={group?.name}
              />
            </label>
            <label className="field">
              片商
              <Input
                name="studio"
                maxLength={200}
                defaultValue={group?.studio}
              />
            </label>
            <label className="field">
              系列别名
              <Input
                name="aliases"
                placeholder="多个别名用逗号分隔"
                defaultValue={group?.aliases.join("，")}
              />
            </label>
            <p className="hint">名称和别名用于检索。同名系列不会自动合并。</p>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
          </div>
          <div className="form-footer">
            <Button
              variant="outline"
              type="button"
              disabled={busy}
              onClick={close}
            >
              取消
            </Button>
            <Button type="submit" disabled={busy}>
              保存系列
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function SeriesDirectory({
  catalog,
  modal,
  close,
  configured,
  refresh,
  version,
}: Close & {
  catalog: Catalog;
  modal: string;
  configured: boolean;
  refresh: () => void;
  version: string;
}) {
  const [id, view] = useState<number>();
  const bookmarks = useBookmarks();
  return (
    <>
      <p className="page-intro">
        查看同系列影片和收藏数量。新采集的影片按站点提供的系列链接归档。
      </p>
      <SeriesList
        version={version + ":" + bookmarks.revision}
        choose={(g) => view(g.id)}
      />
      {modal === "seriesNew" && (
        <SeriesEditor
          close={close}
          saved={(n) => {
            refresh();
            view(n);
          }}
        />
      )}
      {modal === "seriesFill" && (
        <Backfill
          series
          sources={catalog.sources}
          configured={configured}
          close={close}
          refresh={refresh}
        />
      )}
      {id && (
        <SeriesDetail
          key={id}
          id={id}
          close={() => view(undefined)}
          version={version}
          changed={refresh}
          bookmarks={bookmarks}
        />
      )}
      {!id && bookmarks.toast}
    </>
  );
}

export function SeriesDetail({
  id,
  close,
  back,
  version,
  changed,
  bookmarks,
  openItem,
}: Close & {
  id: number;
  back?: () => void;
  version: string;
  changed: () => void;
  bookmarks: ReturnType<typeof useBookmarks>;
  openItem?: (item: Item) => void;
}) {
  const [editing, edit] = useState(false),
    [page, go] = useState(1);
  const revision = version + ":" + bookmarks.revision;
  const { data: g, error } = useResource<Series>("/series/" + id, revision);
  const target = "#library?series_id=" + id;
  const { data: films, error: issue } = useResource<Films>(
    "/items?series_id=" + id + "&size=10&page=" + page,
    revision,
  );
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v) close();
      }}
    >
      <SheetContent>
        <SheetTitle className="flex gap-2 items-center">
          {back && (
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label="返回资料详情"
              onClick={back}
            >
              <RiArrowLeftLine />
            </Button>
          )}
          系列详情
        </SheetTitle>
        <div className="divide-y px-6 overflow-auto flex-1 break-words">
          {error ? (
            <p role="alert" className="text-destructive py-6">
              {error}
            </p>
          ) : !g ? (
            <p className="hint py-6">正在读取…</p>
          ) : (
            <>
              <section className="py-6 grid gap-3">
                <div className="flex items-start justify-between gap-3">
                  <h2 className="min-w-0">{g.name}</h2>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => edit(true)}
                  >
                    <RiEditLine />
                    编辑
                  </Button>
                </div>
                <p>
                  库内 {g.item_count} 部 · 已收藏 {g.bookmarked_count} 部影片
                </p>
                {g.studio && (
                  <p>
                    <span className="text-muted-foreground mr-4">片商</span>
                    {g.studio}
                  </p>
                )}
                {!!g.aliases.length && (
                  <p>
                    <span className="text-muted-foreground mr-4">别名</span>
                    {g.aliases.join("、")}
                  </p>
                )}
                {g.sources.map((s) => (
                  <a
                    key={s.source + ":" + s.external_id}
                    className="text-link hover:underline"
                    href={s.url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    {s.source} / {s.external_id} · {s.name}{" "}
                    <RiExternalLinkLine className="inline" size={14} />
                  </a>
                ))}
              </section>
              <section className="py-5">
                <div className="flex justify-between items-center gap-2 mb-3">
                  <strong>同系列影片</strong>
                  <a
                    className="text-link hover:underline"
                    href={target}
                    onClick={close}
                  >
                    在资料库查看本系列
                  </a>
                </div>
                {issue ? (
                  <p role="alert" className="text-destructive">
                    {issue}
                  </p>
                ) : !films ? (
                  <p className="hint">正在读取…</p>
                ) : (
                  <>
                    {!films.total && (
                      <p className="hint">
                        暂无关联影片。可在资料详情的「所属系列」中添加。
                      </p>
                    )}
                    {films.items.map((f) => (
                      <div key={f.id} className="flex items-center gap-2 py-1">
                        {bookmarks.button(f)}
                        <a
                          href={target + "&q=" + encodeURIComponent(f.number)}
                          onClick={(e) => {
                            if (openItem && !e.ctrlKey && !e.metaKey) {
                              e.preventDefault();
                              openItem(f);
                            } else close();
                          }}
                          className="min-w-0 flex-1 hover:text-link"
                        >
                          <span className="text-link font-mono">
                            {f.number}
                          </span>
                          <span className="block truncate" title={f.title}>
                            {f.title}
                          </span>
                        </a>
                      </div>
                    ))}
                    <Pages page={page} size={10} total={films.total} go={go} />
                  </>
                )}
              </section>
              {editing && (
                <SeriesEditor
                  group={g}
                  saved={changed}
                  close={() => edit(false)}
                />
              )}
            </>
          )}
        </div>
        {bookmarks.toast}
      </SheetContent>
    </Sheet>
  );
}

export function SeriesFilter({
  id,
  change,
  version,
}: {
  id: number;
  change: (id: number) => void;
  version: string;
}) {
  const [picking, pick] = useState(false);
  const { data } = useResource<Series>(id ? "/series/" + id : "", version);
  return (
    <div className="flex items-center">
      <Button
        variant="outline"
        className={id ? "text-link border-primary max-w-56" : ""}
        onClick={() => pick(true)}
      >
        <RiStackLine />
        <span className="truncate">
          {id ? data?.name || "系列 #" + id : "全部系列"}
        </span>
      </Button>
      {!!id && (
        <Button
          variant="ghost"
          size="icon"
          aria-label="清除系列筛选"
          onClick={() => change(0)}
        >
          <RiCloseLine />
        </Button>
      )}
      {picking && (
        <Dialog open onOpenChange={(v) => pick(v)}>
          <DialogContent>
            <DialogTitle>筛选系列</DialogTitle>
            <div className="p-5 min-w-0">
              <SeriesList
                compact
                choose={(g) => {
                  change(g.id);
                  pick(false);
                }}
              />
            </div>
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}

export function MembershipEditor({
  item,
  close,
  saved,
}: Close & { item: Item; saved: () => void }) {
  const [selected, set] = useState<SeriesSummary[]>(item.series || []);
  const [busy, pending] = useState(false),
    [error, warn] = useState("");
  function toggle(g: SeriesSummary) {
    set((prev) =>
      prev.some((v) => v.id === g.id)
        ? prev.filter((v) => v.id !== g.id)
        : [...prev, g],
    );
  }
  async function save(auto: boolean) {
    pending(true);
    warn("");
    try {
      await api(
        "/items/" + item.id + "/series",
        auto ? { auto: true } : { ids: selected.map((v) => v.id) },
        undefined,
        "PUT",
      );
      saved();
      close();
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>修改所属系列</DialogTitle>
        <div className="p-5 min-w-0">
          <p className="hint mb-3">
            {item.number} ·
            可多选。保存后锁定归属，清空后保存表示不属于任何系列。
          </p>
          {!!selected.length && (
            <div className="flex flex-wrap gap-2 mb-4">
              {selected.map((g) => (
                <button
                  key={g.id}
                  className="flex items-center gap-1 max-w-full bg-selection px-2 py-1 text-link"
                  aria-label={"移除 " + g.name}
                  onClick={() => toggle(g)}
                >
                  <span className="truncate">{g.name}</span>
                  <RiCloseLine size={14} />
                </button>
              ))}
            </div>
          )}
          <SeriesList compact selected={selected} choose={toggle} />
          {error && (
            <p role="alert" className="text-destructive mt-2">
              {error}
            </p>
          )}
        </div>
        <div className="form-footer flex-wrap">
          {item.series_locked && (
            <Button
              className="mr-auto px-0"
              variant="link"
              disabled={busy}
              onClick={() => save(true)}
            >
              恢复自动关联
            </Button>
          )}
          <Button variant="outline" disabled={busy} onClick={close}>
            取消
          </Button>
          <Button disabled={busy} onClick={() => save(false)}>
            保存归属
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
