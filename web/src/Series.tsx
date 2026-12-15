import { useEffect, useState } from "react";
import {
  RiStackLine,
  RiStackFill,
  RiArrowRightSLine,
  RiArrowLeftLine,
  RiCheckLine,
  RiExternalLinkLine,
  RiEditLine,
  RiCloseLine,
  RiSearchLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";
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
  type Task,
} from "@/lib/api";
import { CoverPreview } from "./Images";
import { FavoriteTasks } from "./FavoriteTasks";
import { TaskEditor } from "./TaskEditor";
import { Backfill } from "./Backfill";
import { useBookmarks, CollectionViews } from "./Bookmarks";

type List = {
  series: Series[];
  total: number;
  all_total: number;
  favorite_total: number;
  unread_total: number;
};
type FavoriteChanged = (series: SeriesSummary) => void;

export function SeriesIcon({ group }: { group: SeriesSummary }) {
  return group.favorited_at ? (
    <RiStackFill className="text-link shrink-0" size={16} aria-hidden />
  ) : (
    <RiStackLine
      className="shrink-0 text-muted-foreground"
      size={16}
      aria-hidden
    />
  );
}

export function SeriesFavorite({
  group,
  changed,
  compact = false,
}: {
  group: SeriesSummary;
  changed: FavoriteChanged;
  compact?: boolean;
}) {
  const [busy, pending] = useState(false);
  const [error, warn] = useState("");
  const saved = !!group.favorited_at;
  const action = saved ? "取消收藏系列" : "收藏系列";
  return (
    <div className="grid justify-items-end gap-1 shrink-0">
      <Button
        variant="outline"
        size="sm"
        aria-label={action + " " + group.name}
        aria-pressed={saved}
        title={action}
        className={
          (saved
            ? "bg-selection text-link border-transparent hover:text-link "
            : "") + (compact ? "max-sm:px-2" : "")
        }
        disabled={busy}
        onClick={async () => {
          pending(true);
          warn("");
          try {
            const { favorited_at } = await api<
              Pick<SeriesSummary, "favorited_at">
            >(
              "/series/" + group.id + "/favorite",
              { favorite: !saved },
              undefined,
              "PATCH",
            );
            changed({ id: group.id, name: group.name, favorited_at });
          } catch (e) {
            warn(message(e));
          } finally {
            pending(false);
          }
        }}
      >
        <SeriesIcon group={group} />
        <span className={compact ? "max-sm:sr-only" : ""}>
          {saved ? "已收藏系列" : "收藏系列"}
        </span>
      </Button>
      {error && (
        <span
          className="text-xs text-destructive max-w-36 break-all"
          role="alert"
        >
          {error}
        </span>
      )}
    </div>
  );
}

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
  return { data, error, set };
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
  onFavorite,
}: {
  version?: string;
  choose: (g: Series) => void;
  selected?: SeriesSummary[];
  onFavorite?: FavoriteChanged;
  compact?: boolean;
}) {
  const [q, search] = useState(""),
    [page, go] = useState(1);
  const [view, setView] = useState<"all" | "saved" | "unread">("all");
  const size = compact ? 5 : 10;
  const { data, error, set } = useResource<List>(
    "/series?" +
      new URLSearchParams({
        q,
        ...(view === "saved"
          ? { favorite: "true" }
          : view === "unread"
            ? { unread: "true" }
            : {}),
        page: String(page),
        size: String(size),
      }),
    version,
    180,
  );
  return (
    <>
      {!compact && (
        <CollectionViews
          series
          view={view}
          unreadCount={data?.unread_total}
          allCount={data?.all_total}
          savedCount={data?.favorite_total}
          change={(v) => {
            setView(v);
            go(1);
          }}
        />
      )}
      <div className="flex flex-wrap items-center gap-3 mb-4">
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
        {!compact && (
          <a
            href="#library?favorite_series=true"
            className="ml-auto text-link inline-flex gap-1 items-center hover:underline"
          >
            查看已收藏系列的影片
            <RiArrowRightSLine size={16} />
          </a>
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
                <div key={g.id} className="flex items-center">
                  <button
                    type="button"
                    aria-pressed={active}
                    onClick={() => choose(g)}
                    className={
                      "flex flex-1 min-w-0 text-left items-center gap-3 p-3 sm:px-4 hover:bg-muted " +
                      (active ? "bg-selection text-link" : "")
                    }
                  >
                    <SeriesIcon group={g} />
                    <span className="flex-1 min-w-0">
                      <span className="flex flex-wrap items-center gap-x-2">
                        <strong className="truncate" title={g.name}>
                          {g.name}
                        </strong>
                        {!compact && g.unread > 0 && (
                          <span className="text-xs bg-selection px-1.5 text-link tabular-nums">
                            {g.unread} 条未读
                          </span>
                        )}
                      </span>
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
                  {onFavorite && (
                    <div className="pr-3">
                      <SeriesFavorite
                        group={g}
                        changed={(summary) => {
                          set(
                            (prev) =>
                              prev && {
                                ...prev,
                                series: prev.series.map((v) =>
                                  v.id === summary.id
                                    ? { ...v, ...summary }
                                    : v,
                                ),
                              },
                          );
                          onFavorite(summary);
                        }}
                        compact
                      />
                    </div>
                  )}
                </div>
              );
            })}
            {!data.series.length && (
              <p className="text-center text-muted-foreground py-10 px-4">
                {q
                  ? "没有匹配的系列"
                  : view === "unread"
                    ? "暂无新资料。收藏系列后，新入库的影片会在这里提醒。"
                    : view === "saved"
                      ? "还没有收藏系列。可在「全部系列」中选择感兴趣的系列。"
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
              const name = String(form.get("name")).trim();
              const id = await api<number>(
                group ? "/series/" + group.id : "/series",
                {
                  name,
                  studio: form.get("studio"),
                  aliases: String(form.get("aliases"))
                    .split(/[,，、\n]/)
                    .map((s) => s.trim())
                    .filter(Boolean),
                },
                undefined,
                group ? "PUT" : "POST",
              );
              success(`已${group ? "更新" : "新建"}系列「${name}」`);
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
        收藏系列后，新入库的影片会在这里提醒。可从系列详情创建定向采集任务。
      </p>
      <SeriesList
        version={version + ":" + bookmarks.revision}
        choose={(g) => view(g.id)}
        onFavorite={refresh}
      />
      {modal === "seriesTasks" && (
        <FavoriteTasks
          series
          catalog={catalog}
          close={close}
          changed={refresh}
        />
      )}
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
          catalog={catalog}
          configured={configured}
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
  catalog,
  configured,
  close,
  back,
  version,
  changed,
  bookmarks,
  openItem,
}: Close & {
  id: number;
  catalog: Catalog;
  configured: boolean;
  back?: () => void;
  version: string;
  changed: () => void;
  bookmarks: ReturnType<typeof useBookmarks>;
  openItem?: (item: Item) => void;
}) {
  const [task, createTask] = useState<Task>(),
    [created, showCreated] = useState(false);
  const [reading, marking] = useState(false),
    [readError, report] = useState("");
  const [editing, edit] = useState(false),
    [page, go] = useState(1);
  const revision = version + ":" + bookmarks.revision;
  const {
    data: g,
    error,
    set,
  } = useResource<Series>("/series/" + id, revision);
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
                <div className="flex items-center gap-3">
                  <SeriesFavorite
                    group={g}
                    changed={(summary) => {
                      set((prev) => prev && { ...prev, ...summary });
                      changed();
                    }}
                  />
                  <p className="hint">
                    收藏后，新入库的影片会产生未读提醒。取消收藏会清除提醒，保留采集任务和影片书签。
                  </p>
                </div>
                {g.unread > 0 && (
                  <div className="flex items-center flex-wrap justify-between gap-2 bg-selection p-3">
                    <a
                      href={target + "&series_unread=1"}
                      onClick={close}
                      className="text-link hover:underline"
                    >
                      {g.unread} 条未读资料
                    </a>
                    <Button
                      variant="link"
                      size="sm"
                      disabled={reading}
                      onClick={async () => {
                        marking(true);
                        report("");
                        try {
                          await api("/series/" + id + "/read", {
                            through: g.last_unread_id,
                          });
                          changed();
                        } catch (e) {
                          report(message(e));
                        } finally {
                          marking(false);
                        }
                      }}
                    >
                      全部标为已读
                    </Button>
                  </div>
                )}
                {readError && (
                  <p className="text-destructive" role="alert">
                    {readError}
                  </p>
                )}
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
                  <div
                    key={s.source + ":" + s.external_id}
                    className="flex flex-wrap gap-2 items-center justify-between"
                  >
                    <a
                      className="text-link hover:underline"
                      href={s.url}
                      target="_blank"
                      rel="noreferrer"
                    >
                      {s.source} / {s.external_id} · {s.name}{" "}
                      <RiExternalLinkLine className="inline" size={14} />
                    </a>
                    {catalog.sources.some(
                      (src) => src.key === s.source && src.series_tasks,
                    ) && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => {
                          showCreated(false);
                          createTask({
                            id: 0,
                            name: ("系列 · " + g.name).slice(0, 100),
                            source: s.source,
                            category_id: 0,
                            entry_url: s.url,
                            max_pages: 3,
                            cron: "",
                            schedule_enabled: false,
                            remark: "",
                          });
                        }}
                      >
                        创建采集任务
                      </Button>
                    )}
                  </div>
                ))}
                {created && (
                  <a
                    className="text-link hover:underline"
                    role="status"
                    href="#tasks"
                  >
                    任务列表已更新，前往查看。
                  </a>
                )}
                {task && (
                  <TaskEditor
                    task={task}
                    temporary={false}
                    configured={configured}
                    catalog={catalog}
                    close={() => createTask(undefined)}
                    refresh={changed}
                    onSaved={() => showCreated(true)}
                  />
                )}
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
                      <div key={f.id} className="flex items-center gap-3 py-2">
                        <CoverPreview item={f} small />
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
                        {bookmarks.button(f)}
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
  favorite,
  change,
  version,
}: {
  id: number;
  favorite: boolean;
  change: (id: number, favorite: boolean) => void;
  version: string;
}) {
  const [picking, pick] = useState(false);
  const { data } = useResource<Series>(id ? "/series/" + id : "", version);
  return (
    <div className="flex items-center">
      <Button
        variant="outline"
        className={id || favorite ? "text-link border-primary max-w-56" : ""}
        onClick={() => pick(true)}
      >
        {favorite ? <RiStackFill /> : <RiStackLine />}
        <span className="truncate">
          {favorite
            ? "已收藏系列的影片"
            : id
              ? data?.name || "系列 #" + id
              : "全部系列"}
        </span>
      </Button>
      {(!!id || favorite) && (
        <Button
          variant="ghost"
          size="icon"
          aria-label="清除系列筛选"
          onClick={() => change(0, false)}
        >
          <RiCloseLine />
        </Button>
      )}
      {picking && (
        <Dialog open onOpenChange={(v) => pick(v)}>
          <DialogContent>
            <DialogTitle>筛选系列</DialogTitle>
            <div className="p-5 min-w-0">
              <Button
                variant={favorite ? "secondary" : "outline"}
                className="w-full mb-3 justify-start text-link"
                onClick={() => {
                  change(0, true);
                  pick(false);
                }}
              >
                <RiStackFill />
                已收藏系列的影片
              </Button>
              <SeriesList
                compact
                choose={(g) => {
                  change(g.id, false);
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
      success(
        auto
          ? `已恢复「${item.number}」的自动系列归属`
          : `已更新「${item.number}」的系列归属`,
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
