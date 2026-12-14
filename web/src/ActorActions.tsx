import { useEffect, useState } from "react";
import { RiStarFill, RiStarLine, RiArrowRightLine } from "@remixicon/react";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  api,
  request,
  message,
  type Actor,
  type ActorSummary,
  type Catalog,
} from "@/lib/api";
import { useActors } from "./ActorEditor";

export function Avatar({
  actor,
  size = "size-8",
}: {
  actor: Actor;
  size?: string;
}) {
  const [src, set] = useState("");
  const { id, avatar_version: v } = actor;
  useEffect(() => {
    set("");
    if (!v) return;
    const ac = new AbortController();
    let url = "";
    request("/actors/" + id + "/avatar?v=" + v, undefined, ac.signal)
      .then((r) => r.blob())
      .then((blob) => {
        if (!ac.signal.aborted) {
          url = URL.createObjectURL(blob);
          set(url);
        }
      })
      .catch(() => {});
    return () => {
      ac.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [id, v]);
  return (
    <span
      aria-hidden
      className={
        size +
        " grid place-items-center bg-selection text-link shrink-0 font-semibold"
      }
    >
      {src ? (
        <img src={src} className="size-full object-cover" alt="" />
      ) : (
        Array.from(actor.name)[0]
      )}
    </span>
  );
}

export function Favorite({
  actor,
  showLabel = false,
  changed,
  warn,
}: {
  actor: ActorSummary;
  showLabel?: boolean;
  changed: () => void;
  warn: (e: string) => void;
}) {
  const [busy, set] = useState(false);
  const label = actor.favorite ? "取消收藏" : "收藏";
  return (
    <Button
      variant="ghost"
      size={showLabel ? "sm" : "icon-sm"}
      title={actor.favorite ? "取消收藏并清除未读提醒" : "收藏并接收新增提醒"}
      aria-label={label + " " + actor.name}
      aria-pressed={!!actor.favorite}
      disabled={busy}
      onClick={async () => {
        set(true);
        warn("");
        try {
          await api(
            "/actors/" + actor.id + "/favorite",
            { favorite: !actor.favorite },
            undefined,
            "PATCH",
          );
          changed();
        } catch (e) {
          warn(message(e));
        } finally {
          set(false);
        }
      }}
    >
      {actor.favorite ? (
        <RiStarFill className="text-amber-500" />
      ) : (
        <RiStarLine className="text-muted-foreground" />
      )}
      {showLabel && (actor.favorite ? "已收藏" : "收藏")}
    </Button>
  );
}

type DialogProps = { close: () => void; changed: () => void };
export function FavoriteTasks({
  catalog,
  close,
  changed,
}: DialogProps & { catalog: Catalog }) {
  const [source, setSource] = useState(catalog.sources[0]?.key || "");
  const auto = catalog.sources.find((s) => s.key === source)?.auto_category;
  const [busy, set] = useState(false),
    [error, warn] = useState(""),
    [result, show] = useState<{ created: number; skipped: number }>();
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>为收藏演员创建任务</DialogTitle>
        {result ? (
          <>
            <div className="p-6">
              已创建 {result.created} 个任务，跳过 {result.skipped} 位演员。
            </div>
            <div className="form-footer">
              <Button variant="outline" onClick={close}>
                关闭
              </Button>
              <Button
                onClick={() => {
                  close();
                  location.hash = "tasks";
                }}
              >
                查看任务
                <RiArrowRightLine />
              </Button>
            </div>
          </>
        ) : (
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              const data = new FormData(e.currentTarget);
              set(true);
              warn("");
              try {
                show(
                  await api<{ created: number; skipped: number }>(
                    "/actors/favorite-tasks",
                    {
                      source: data.get("source"),
                      category_id: Number(data.get("category")),
                      category_mode:
                        data.get("category") === "0" ? "auto" : "fixed",
                      pages: Number(data.get("pages")),
                    },
                  ),
                );
                changed();
              } catch (e) {
                warn(message(e));
              } finally {
                set(false);
              }
            }}
          >
            <div className="p-6 grid gap-4">
              <p className="hint">
                为收藏演员在该站点的每个身份创建一个手动任务。跳过没有该站点身份的演员，以及同一来源、地址和分类下已有的任务。
              </p>
              <label className="field">
                采集源
                <select
                  required
                  name="source"
                  value={source}
                  onChange={(e) => setSource(e.target.value)}
                >
                  {catalog.sources.map((s) => (
                    <option key={s.key} value={s.key}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                归属分类
                <select
                  required
                  name="category"
                  key={source}
                  defaultValue={auto ? "0" : ""}
                >
                  {auto && <option value="0">自动分类</option>}
                  <option value="" disabled>
                    选择分类
                  </option>
                  {catalog.categories
                    .filter((c) => !auto || !c.code)
                    .map((c) => (
                      <option value={c.id} key={c.id}>
                        {c.name}
                      </option>
                    ))}
                </select>
              </label>
              <label className="field">
                最多采集页数
                <Input
                  required
                  name="pages"
                  type="number"
                  min={1}
                  max={20}
                  defaultValue={3}
                />
              </label>
              {error && (
                <p role="alert" className="text-destructive">
                  {error}
                </p>
              )}
            </div>
            <div className="form-footer">
              <Button type="button" variant="outline" onClick={close}>
                取消
              </Button>
              <Button type="submit" disabled={busy}>
                批量创建
              </Button>
            </div>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}

function identity(a: Actor) {
  return (
    <div className="min-w-0 flex-1 break-words">
      <strong>{a.name}</strong>{" "}
      <span className="hint">
        #{a.id} · {a.item_count} 条资料
      </span>
      <p className="hint">
        {a.sources.map((s) => s.source + " / " + s.external_id).join("、") ||
          "无站点身份"}
      </p>
    </div>
  );
}
export function MergeActor({
  actor,
  close,
  merged,
}: {
  actor: Actor;
  close: () => void;
  merged: (id: number) => void;
}) {
  const [query, search] = useState(""),
    [target, choose] = useState<Actor>(),
    [busy, set] = useState(false),
    [error, warn] = useState(""),
    [page, go] = useState(1);
  const params = new URLSearchParams({ page: String(page), size: "8" });
  if (query.trim()) params.set("q", query);
  else params.set("suggest_for", String(actor.id));
  const result = useActors(params);
  const candidates = result.data?.actors.filter((a) => a.id !== actor.id);
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>合并演员档案</DialogTitle>
        <div className="p-5 grid gap-4 min-w-0">
          <div className="flex gap-3 items-center">
            <Avatar actor={actor} />
            {identity(actor)}
          </div>
          {target ? (
            <>
              <p className="hint">将以上档案合并到</p>
              <div className="flex gap-3 items-center border border-primary bg-selection p-3">
                <Avatar actor={target} />
                {identity(target)}
              </div>
              {target.sources.some((s) =>
                actor.sources.some((v) => s.source === v.source),
              ) && (
                <p className="text-warning">
                  两份档案在同一站点拥有不同
                  ID。请确认是同一位演员，合并后会保留两个身份。
                </p>
              )}
              <p>
                保留目标名称，迁移站点身份、别名、收藏、简介和备注。重复关联只保留一份。可在智能整理的合并历史中撤销。
              </p>
            </>
          ) : (
            <>
              <Input
                autoFocus
                type="search"
                aria-label="搜索目标演员"
                placeholder="搜索要保留的演员名称或别名"
                value={query}
                onChange={(e) => {
                  search(e.target.value);
                  go(1);
                }}
              />
              <p className="hint">
                {query.trim()
                  ? "选择要保留的档案"
                  : "以下演员与当前档案有相同的名称或别名，请核对身份。"}
              </p>
              <div className="divide-y border max-h-[36dvh] overflow-auto">
                {candidates?.map((a) => {
                  const conflict = a.sources.some((s) =>
                    actor.sources.some((v) => v.source === s.source),
                  );
                  return (
                    <button
                      key={a.id}
                      className="w-full flex items-center gap-3 p-3 text-left hover:bg-muted disabled:opacity-60"
                      onClick={() => choose(a)}
                    >
                      <Avatar actor={a} />
                      {identity(a)}
                      {conflict ? (
                        <span className="hint">同站不同 ID</span>
                      ) : (
                        <RiArrowRightLine size={16} />
                      )}
                    </button>
                  );
                })}
                {!candidates?.length && (
                  <p className="hint text-center p-4">
                    {result.error ||
                      (candidates
                        ? "没有匹配的档案，可尝试其他名称"
                        : "正在读取…")}
                  </p>
                )}
              </div>
              {result.data && result.data.total > 8 && (
                <div className="flex items-center justify-end gap-3">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={page === 1}
                    onClick={() => go(page - 1)}
                  >
                    上一页
                  </Button>
                  {page}
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={page * 8 >= result.data.total}
                    onClick={() => go(page + 1)}
                  >
                    下一页
                  </Button>
                </div>
              )}
            </>
          )}
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
        </div>
        {target && (
          <div className="form-footer">
            <Button
              variant="outline"
              disabled={busy}
              onClick={() => {
                choose(undefined);
                warn("");
              }}
            >
              重新选择
            </Button>
            <Button
              variant="destructive"
              disabled={busy}
              onClick={async () => {
                set(true);
                try {
                  const id = await api<number>(
                    "/actors/" + actor.id + "/merge",
                    {
                      target_id: target.id,
                      confirm_same_site:
                        target.sources.some((s) =>
                          actor.sources.some((v) => s.source === v.source),
                        ) || undefined,
                    },
                  );
                  merged(id);
                } catch (e) {
                  warn(message(e));
                } finally {
                  set(false);
                }
              }}
            >
              确认合并
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
