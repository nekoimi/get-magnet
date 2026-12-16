import { useResource } from "./lib/resources";
import {
  Cards,
  ProfileSkeleton,
  LoadError,
  Refreshing,
} from "./components/Loading";
import { lazy, Suspense, useEffect, useState } from "react";
import {
  RiExternalLinkLine,
  RiArrowLeftLine,
  RiArrowRightLine,
  RiEditLine,
} from "@remixicon/react";
import { ProfileOverview } from "./ActorProfile";
import { ProfileJob, ProfileSources } from "./ProfileSync";
import { replaceActor } from "./lib/actorRoute";
import { Button } from "@/components/ui/button";
import {
  api,
  message,
  timestamp,
  type ActorDetailData,
  type Catalog,
  type Task,
} from "@/lib/api";
import { useBookmarks } from "./Bookmarks";
import { Favorite, Avatar, MergeActor } from "./ActorActions";
import { CoverPreview, Preview } from "./Images";
const ImageManager = lazy(() =>
  import("./ImageManager").then((m) => ({ default: m.ImageManager })),
);
import { TaskEditor } from "./TaskEditor";
import { ActorEditor } from "./ActorEditor";

const tabs = [
  ["overview", "概览"],
  ["films", "出演影片"],
  ["series", "所属系列"],
  ["sources", "资料来源"],
];
export function ActorDetail({
  id,
  route,
  catalog,
  configured,
  version: revision,
  changed,
}: {
  id: number;
  route: string;
  catalog: Catalog;
  configured: boolean;
  version: string;
  changed: () => void;
}) {
  const bookmarks = useBookmarks();
  const selected = new URLSearchParams(route.split("?")[1]).get("tab");
  const tab = tabs.find(([key]) => key === selected)?.[0] ?? "overview";
  const backLabel = history.state?.backLabel;
  function back() {
    if (backLabel) history.back();
    else location.hash = "actors";
  }
  const { sources } = catalog;
  const [merging, merge] = useState(false),
    [syncing, sync] = useState(false),
    [task, create] = useState<Task>(),
    [issue, report] = useState(""),
    [busy, pending] = useState(false),
    [notice, say] = useState<"tasks" | "runs" | number>();
  const [actor, set] = useState<ActorDetailData>(),
    [error, warn] = useState(""),
    [editing, edit] = useState(false),
    [version, reload] = useState(0);
  useEffect(() => {
    const ac = new AbortController();
    warn("");
    api<ActorDetailData>("/actors/" + id, undefined, ac.signal)
      .then((v) => {
        if (!ac.signal.aborted) set(v);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [id, version, revision, bookmarks.revision]);
  function refresh() {
    reload((i) => i + 1);
    changed();
  }
  async function action(path: string, body: object) {
    pending(true);
    report("");
    say(undefined);
    try {
      await api("/actors/" + id + path, body);
      if (path === "/profile") say("runs");
      refresh();
    } catch (e) {
      report(message(e));
    } finally {
      pending(false);
    }
  }

  const target = "#library?actor_id=" + id;

  const info = actor?.profile;
  return (
    <>
      <div className="mb-5 flex items-center justify-between gap-3 flex-wrap">
        <button
          className="flex items-center gap-2 text-muted-foreground hover:text-link"
          aria-label={backLabel || "返回演员管理"}
          onClick={back}
        >
          <RiArrowLeftLine size={17} />
          {backLabel || "返回演员管理"}
        </button>
        {actor && (
          <div className="flex gap-2">
            <Button variant="outline" size="sm" onClick={() => sync(true)}>
              补全档案
            </Button>
            <Button variant="outline" size="sm" onClick={() => merge(true)}>
              合并档案
            </Button>
            <Button size="sm" onClick={() => edit(true)}>
              <RiEditLine />
              编辑档案
            </Button>
          </div>
        )}
      </div>
      {error && (
        <p role="alert" className="text-destructive">
          {error}{" "}
          <Button variant="link" onClick={refresh}>
            重试
          </Button>
        </p>
      )}
      {!actor ? (
        !error && <ProfileSkeleton />
      ) : (
        <article
          aria-label="演员档案"
          className="grid grid-cols-1 gap-5 min-w-0 [overflow-wrap:anywhere]"
        >
          <div className="border bg-popover min-w-0">
            <div className="flex gap-4 sm:gap-6 items-center p-5 sm:p-6">
              <div className="shrink-0 grid justify-items-center gap-1">
                <Preview
                  label={actor.name + " 头像"}
                  path={
                    actor.avatar_version
                      ? "/actors/" +
                        actor.id +
                        "/avatar?v=" +
                        actor.avatar_version
                      : undefined
                  }
                >
                  <Avatar actor={actor} size="size-20 sm:size-28 text-4xl" />
                </Preview>
                <Suspense fallback={<span className="h-8" />}>
                  <ImageManager
                    avatar
                    configured={configured}
                    key={actor.id}
                    id={actor.id}
                    locked={actor.avatar_locked}
                    refresh={refresh}
                  />
                </Suspense>
              </div>
              <div className="min-w-0 grid grid-cols-1 gap-2">
                <div className="flex items-center flex-wrap gap-2">
                  <h1>{actor.name}</h1>
                  <Favorite
                    actor={actor}
                    showLabel
                    changed={refresh}
                    warn={report}
                  />
                </div>
                <p className="text-muted-foreground">
                  {[info?.romanized_name, info?.kana, ...actor.aliases]
                    .filter(Boolean)
                    .join(" · ") || "演员 #" + id}
                </p>
                <div className="flex flex-wrap gap-2 items-center text-sm">
                  {info?.activity && (
                    <span className="px-2 bg-selection text-link">
                      {info.activity}
                    </span>
                  )}
                  {info?.agency && <span>{info.agency}</span>}
                  <span className="hint">
                    建档于 {timestamp(actor.created_at).slice(0, 10)}
                  </span>
                </div>
              </div>
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-4 border-t gap-px bg-border [&>*]:bg-popover [&>*]:p-4 sm:[&>*]:px-6 [&>*]:grid [&>*]:gap-1 [&>*]:text-left [&>*:hover]:bg-muted [&_b]:font-medium [&_b]:text-2xl [&_b]:tabular-nums">
              <a href={target}>
                <span className="hint">收录影片</span>
                <b>{actor.item_count}</b>
              </a>
              <a href={target + "&bookmarked=true"}>
                <span className="hint">收藏影片</span>
                <b>{actor.bookmarked_count ?? 0}</b>
              </a>
              <button onClick={() => replaceActor(id, "series")}>
                <span className="hint">参演系列</span>
                <b>{actor.series?.length ?? 0}</b>
              </button>
              <a href={target + "&unread=1"}>
                <span className="hint">未读更新</span>
                <b className={actor.unread ? "text-link" : ""}>
                  {actor.unread}
                </b>
              </a>
            </div>
          </div>
          {actor.unread > 0 && (
            <div className="flex items-center justify-between gap-3 bg-selection px-4 py-1">
              <a
                className="text-link hover:underline"
                href={target + "&unread=1"}
              >
                {actor.unread} 条未读资料
              </a>
              <Button
                variant="link"
                size="sm"
                disabled={busy}
                onClick={() =>
                  action("/read", { through: actor.last_unread_id })
                }
              >
                全部标为已读
              </Button>
            </div>
          )}
          <nav
            aria-label="演员档案分区"
            className="flex gap-4 sm:gap-8 border-b overflow-auto whitespace-nowrap"
          >
            {tabs.map(([key, label]) => (
              <button
                key={key}
                aria-current={tab === key ? "page" : undefined}
                className={
                  "border-b-2 pb-3 " +
                  (tab === key
                    ? "text-link font-medium border-primary"
                    : "text-muted-foreground border-transparent hover:text-foreground")
                }
                onClick={() => replaceActor(id, key)}
              >
                {label}
              </button>
            ))}
          </nav>
          {issue && (
            <p role="alert" className="text-destructive">
              {issue}
            </p>
          )}
          {notice && (
            <a
              role="status"
              className="text-link"
              href={notice === "tasks" ? "#tasks" : "#runs"}
            >
              {typeof notice === "number"
                ? "档案补全 #" + notice + " · 查看执行记录"
                : notice === "tasks"
                  ? "任务列表已更新，前往查看。"
                  : "已提交刷新请求，查看执行记录。"}
            </a>
          )}
          {(tab === "sources" ||
            (tab === "overview" && !!actor.profile_sources?.length)) && (
            <ProfileSources
              actor={actor}
              changed={refresh}
              start={() => sync(true)}
            />
          )}
          {tab === "overview" && (
            <ProfileOverview actor={actor} refresh={refresh} />
          )}
          {tab === "films" && (
            <FilmPage
              target={target}
              bookmarks={bookmarks}
              version={revision}
            />
          )}
          {tab === "series" && (
            <section className="grid sm:grid-cols-2 xl:grid-cols-3 gap-3">
              {actor.series?.map((g) => (
                <a
                  key={g.id}
                  href={target + "&series_id=" + g.id}
                  className="flex gap-3 items-center p-4 border hover:border-primary min-w-0"
                >
                  <span className="text-link flex-1 truncate" title={g.name}>
                    {g.name}
                  </span>
                  <span className="hint">{g.item_count} 部</span>
                  <RiArrowRightLine size={16} />
                </a>
              ))}
              {!actor.series?.length && <p className="hint">暂无关联系列</p>}
            </section>
          )}
          {tab === "overview" && (
            <section className="grid grid-cols-1 gap-4 border p-5 min-w-0">
              <div className="flex items-center justify-between">
                <h2 className="text-base">最近新增</h2>
                <a
                  href={target}
                  className="text-link inline-flex gap-1 items-center"
                >
                  查看全部
                  <RiArrowRightLine size={15} />
                </a>
              </div>
              <div className="flex gap-2 flex-wrap">
                {actor.categories.map((c) => (
                  <a
                    key={c.id}
                    className="inline-flex gap-3 bg-muted px-3 py-1 hover:text-link"
                    href={target + "&category_id=" + c.id}
                  >
                    <span>{c.name}</span>
                    <span className="font-mono">{c.item_count}</span>
                  </a>
                ))}
              </div>
              <Films
                target={target}
                items={actor.recent}
                bookmarks={bookmarks}
              />
            </section>
          )}
          {(tab === "overview" || tab === "sources") && (
            <section className="grid gap-3 min-w-0">
              <h2 className="text-base">站点身份</h2>
              <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                {actor.sources.map((s) => (
                  <div
                    className="grid gap-3 min-w-0 border p-4"
                    key={s.source + ":" + s.external_id}
                  >
                    <div className="flex gap-2 items-center justify-between">
                      <div>
                        {sources.find((v) => v.key === s.source)?.name ||
                          s.source}{" "}
                        · {s.name}
                        <div className="hint font-mono">{s.external_id}</div>
                      </div>
                      <a
                        href={s.url}
                        target="_blank"
                        rel="noreferrer"
                        className="text-link inline-flex items-center gap-1"
                      >
                        访问主页
                        <RiExternalLinkLine size={14} />
                      </a>
                    </div>
                    {s.profile_aliases?.length > 0 && (
                      <p className="hint">
                        站点别名　{s.profile_aliases.join("、")}
                      </p>
                    )}
                    <div className="flex gap-2 flex-wrap items-center">
                      <Button
                        size="sm"
                        disabled={!sources.some((v) => v.key === s.source)}
                        onClick={() =>
                          create({
                            id: 0,
                            name: ("演员 · " + actor.name).slice(0, 100),
                            source: s.source,
                            category_id: 0,
                            entry_url: s.url,
                            max_pages: 3,
                            cron: "",
                            schedule_enabled: false,
                            remark: "",
                          })
                        }
                      >
                        创建采集任务
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={
                          !configured ||
                          busy ||
                          !sources.some((v) => v.key === s.source)
                        }
                        onClick={() =>
                          action("/profile", {
                            source: s.source,
                            external_id: s.external_id,
                          })
                        }
                      >
                        刷新档案
                      </Button>
                    </div>
                    <p className="hint">
                      {s.synced_at
                        ? "上次刷新 " + timestamp(s.synced_at)
                        : "刷新档案可获取头像和站点别名。"}
                      {!configured && " 请先配置远程浏览器。"}
                    </p>
                  </div>
                ))}
              </div>
              {!actor.sources.length && (
                <p className="hint">尚未关联站点身份</p>
              )}
              {tab === "sources" && (
                <p className="hint">
                  站点身份用于采集影片。这里的「刷新档案」仅同步头像、别名和未锁定的显示名称。
                </p>
              )}
              {!!actor.name_history?.length && (
                <details>
                  <summary className="text-link cursor-pointer">
                    曾用名与站点别名记录 · {actor.name_history.length}
                  </summary>
                  <div className="grid gap-2 mt-3">
                    {actor.name_history.map((h) => (
                      <div
                        className="flex flex-wrap gap-2 items-center"
                        key={h.source + h.external_id + h.name}
                      >
                        {h.name}
                        <span className="hint">
                          {h.source} / {h.external_id}
                        </span>
                        <span className="hint ml-auto">
                          {timestamp(h.seen)}
                        </span>
                      </div>
                    ))}
                  </div>
                </details>
              )}
            </section>
          )}
        </article>
      )}
      {bookmarks.toast}
      {actor && syncing && (
        <ProfileJob
          actor={actor}
          close={() => sync(false)}
          changed={(runId) => {
            say(runId);
            refresh();
          }}
        />
      )}
      {merging && actor && (
        <MergeActor
          actor={actor}
          close={() => merge(false)}
          merged={(n) => {
            merge(false);
            set(undefined);
            say(undefined);
            replaceActor(n);
            changed();
          }}
        />
      )}
      {task && (
        <TaskEditor
          task={task}
          temporary={false}
          catalog={catalog}
          configured={configured}
          close={() => create(undefined)}
          refresh={changed}
          onSaved={() => say("tasks")}
        />
      )}
      {editing && actor && (
        <ActorEditor actor={actor} close={() => edit(false)} saved={refresh} />
      )}
    </>
  );
}

type FilmListProps = {
  target: string;
  bookmarks: ReturnType<typeof useBookmarks>;
};
type FilmResult = { items: ActorDetailData["recent"]; total: number };
function Films({
  target,
  items,
  bookmarks,
}: FilmListProps & Pick<FilmResult, "items">) {
  if (!items.length) return <p className="hint">暂无关联资料</p>;
  return (
    <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,205px),1fr))] gap-3 min-w-0">
      {items.map((it) => (
        <li
          key={it.id}
          className="min-w-0 bg-popover border hover:border-primary/50"
        >
          <CoverPreview item={it} />
          <div className="flex gap-1 items-start pl-3 pr-1 pb-3 pt-1 border-t">
            <a
              href={target + "&q=" + encodeURIComponent(it.number)}
              className="flex-1 min-w-0 pt-2 grid gap-1 hover:text-link"
            >
              <span className="font-mono font-semibold text-link truncate">
                {it.number}
              </span>
              <span className="line-clamp-2" title={it.title}>
                {it.title}
              </span>
              <time className="hint" dateTime={it.created}>
                {timestamp(it.created).slice(0, 10)}
              </time>
            </a>
            {bookmarks.button(it)}
          </div>
        </li>
      ))}
    </ul>
  );
}

function FilmPage({
  target,
  version,
  bookmarks,
}: FilmListProps & { version: string }) {
  const [page, go] = useState(1);
  const { data, error, retry, refreshing } = useResource<FilmResult>(
    "/items?" + target.split("?")[1] + "&page=" + page + "&size=20",
    version + ":" + bookmarks.revision,
  );
  if (!data)
    return error ? <LoadError error={error} retry={retry} /> : <Cards small />;
  return (
    <section className="grid gap-5 min-w-0">
      <a className="text-link" href={target}>
        在资料库中筛选和导出 ↗
      </a>
      {error && <LoadError error={error} retry={retry} />}
      {refreshing && <Refreshing />}
      <Films target={target} items={data.items} bookmarks={bookmarks} />
      {data.total > 20 && (
        <div className="flex gap-3 items-center justify-end">
          <Button
            variant="outline"
            disabled={page === 1}
            onClick={() => go(page - 1)}
          >
            上一页
          </Button>
          {page} / {Math.ceil(data.total / 20)}
          <Button
            variant="outline"
            disabled={page * 20 >= data.total}
            onClick={() => go(page + 1)}
          >
            下一页
          </Button>
        </div>
      )}
    </section>
  );
}
