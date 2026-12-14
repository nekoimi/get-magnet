import { useEffect, useState } from "react";
import {
  RiExternalLinkLine,
  RiArrowLeftLine,
  RiArrowRightLine,
  RiEditLine,
} from "@remixicon/react";
import { Sheet, SheetTitle, SheetContent } from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import {
  api,
  message,
  timestamp,
  type ActorDetailData,
  type Catalog,
  type Task,
} from "@/lib/api";
import type { useBookmarks } from "./Bookmarks";
import { Favorite, Avatar, MergeActor } from "./ActorActions";
import { TaskEditor } from "./TaskEditor";
import { ActorEditor } from "./ActorEditor";

export function ActorDetail({
  bookmarks,
  id,
  close,
  back,
  catalog,
  configured,
  merged,
  version: revision,
  changed,
}: {
  bookmarks: ReturnType<typeof useBookmarks>;
  id: number;
  close: () => void;
  back?: () => void;
  catalog: Catalog;
  configured: boolean;
  merged: (id: number) => void;
  version: string;
  changed: () => void;
}) {
  const { sources } = catalog;
  const [merging, merge] = useState(false),
    [task, create] = useState<Task>(),
    [issue, report] = useState(""),
    [busy, pending] = useState(false),
    [notice, say] = useState<"tasks" | "runs">();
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
          演员详情
        </SheetTitle>
        {error ? (
          <p className="p-6 text-destructive" role="alert">
            {error}
          </p>
        ) : !actor ? (
          <p className="p-6 hint">正在读取…</p>
        ) : (
          <div className="divide-y px-6 overflow-auto flex-1 break-words">
            <div className="py-6 grid gap-4">
              <div className="flex items-center gap-4">
                <Avatar actor={actor} size="size-14 text-2xl" />
                <div className="min-w-0 flex-1">
                  <h2>{actor.name}</h2>
                  <div className="hint">
                    #{actor.id} · 创建于 {timestamp(actor.created_at)}
                  </div>
                </div>
                <Favorite actor={actor} changed={refresh} warn={report} />
              </div>
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" size="sm" onClick={() => edit(true)}>
                  <RiEditLine />
                  编辑
                </Button>
                <Button variant="outline" size="sm" onClick={() => merge(true)}>
                  合并档案
                </Button>
              </div>
              <p>
                <span className="text-muted-foreground mr-4">别名</span>
                {actor.aliases.join("、") || "—"}
              </p>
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
              {actor.biography && (
                <p className="whitespace-pre-wrap">{actor.biography}</p>
              )}
              {actor.remark && (
                <p className="whitespace-pre-wrap bg-muted p-3">
                  {actor.remark}
                </p>
              )}
            </div>
            <section className="py-5 grid gap-3">
              <div className="flex items-center justify-between">
                <strong>关联资料 · {actor.item_count}</strong>
                <a
                  className="inline-flex gap-1 text-link items-center"
                  href={target}
                  onClick={close}
                >
                  查看全部
                  <RiArrowRightLine size={15} />
                </a>
              </div>
              {actor.unread > 0 && (
                <div className="bg-selection flex items-center justify-between px-3 py-2 gap-2">
                  <a
                    href={target + "&unread=1"}
                    className="text-link hover:underline"
                    onClick={close}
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
              {actor.categories.map((c) => (
                <a
                  className="flex justify-between hover:text-link"
                  key={c.id}
                  onClick={close}
                  href={target + "&category_id=" + c.id}
                >
                  {c.name}
                  <span className="font-mono">{c.item_count}</span>
                </a>
              ))}
              {!actor.item_count && <p className="hint">暂无关联资料</p>}
            </section>
            <section className="py-5 grid gap-3">
              <strong>站点身份</strong>
              {actor.sources.map((s) => (
                <div
                  className="grid gap-3 min-w-0"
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
              {notice && (
                <a role="status" className="text-link" href={"#" + notice}>
                  {notice === "tasks"
                    ? "任务列表已更新，前往查看。"
                    : "已提交刷新请求，查看执行记录。"}
                </a>
              )}
              {issue && (
                <p role="alert" className="text-destructive">
                  {issue}
                </p>
              )}
              {!actor.sources.length && (
                <p className="hint">尚未关联站点身份</p>
              )}
            </section>
            {actor.recent.length > 0 && (
              <section className="py-5 grid gap-3">
                <strong>最近新增</strong>
                {actor.recent.map((it) => (
                  <div key={it.id} className="flex items-center gap-2 min-w-0">
                    {bookmarks.button(it)}
                    <a
                      href={target + "&q=" + encodeURIComponent(it.number)}
                      onClick={close}
                      className="flex flex-1 gap-3 items-center hover:text-link min-w-0"
                    >
                      <div className="truncate flex-1">
                        <span className="font-mono text-link">{it.number}</span>
                        <div className="hint truncate">{it.title}</div>
                      </div>
                      <time className="hint">
                        {timestamp(it.created).slice(0, 10)}
                      </time>
                    </a>
                  </div>
                ))}
              </section>
            )}
          </div>
        )}
        {bookmarks.toast}
        {merging && actor && (
          <MergeActor
            actor={actor}
            close={() => merge(false)}
            merged={(n) => {
              merge(false);
              set(undefined);
              say(undefined);
              merged(n);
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
            refresh={() => {
              say("tasks");
              changed();
            }}
          />
        )}
        {editing && actor && (
          <ActorEditor
            actor={actor}
            close={() => edit(false)}
            saved={refresh}
          />
        )}
      </SheetContent>
    </Sheet>
  );
}
