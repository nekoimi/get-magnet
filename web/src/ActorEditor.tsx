import { useEffect, useState } from "react";
import {
  RiArrowUpLine,
  RiCloseLine,
  RiAddLine,
  RiSearchLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { ProfileEditor, profileFrom } from "./ActorProfile";
import { Input } from "@/components/ui/input";
import {
  api,
  message,
  type Actor,
  type ActorSummary,
  type Item,
} from "@/lib/api";

type Page = { actors: Actor[]; total: number };
export function useActors(
  params: URLSearchParams,
  version: string | number = 0,
) {
  const [data, set] = useState<Page>(),
    [error, warn] = useState("");
  const query = params.toString();
  useEffect(() => set(undefined), [query]);
  useEffect(() => {
    const controller = new AbortController();
    warn("");
    const timer = setTimeout(
      () =>
        api<Page>("/actors?" + query, undefined, controller.signal)
          .then((v) => {
            if (!controller.signal.aborted) set(v);
          })
          .catch((e) => {
            if (!controller.signal.aborted) warn(message(e));
          }),
      180,
    );
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [query, version]);
  return { data, error };
}

export function ActorEditor({
  actor,
  close,
  saved,
}: {
  actor?: Actor;
  close: () => void;
  saved: (actor: ActorSummary) => void;
}) {
  const [initialChinese] = useState(actor?.chinese);
  const [locked, lock] = useState(actor?.name_locked ?? true);
  const [busy, pending] = useState(false),
    [error, warn] = useState("");
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent className="actor-editor">
        <DialogTitle>{actor ? "编辑演员" : "新建演员"}</DialogTitle>
        <form
          className="flex min-h-0 flex-col"
          onSubmit={async (e) => {
            e.preventDefault();
            const form = new FormData(e.currentTarget);
            const name = String(form.get("name")).trim();
            const text = String(form.get("biography_zh") ?? "").trim();
            const zhLocked = form.has("zh_locked");
            const chinese =
              text !== (initialChinese?.text ?? "") ||
              zhLocked !== !!initialChinese?.locked
                ? {
                    text,
                    locked: zhLocked,
                    updated_at: initialChinese?.updated_at,
                  }
                : undefined;
            const aliases = String(form.get("aliases"))
              .split(/[,，、\n]/)
              .map((s) => s.trim())
              .filter(Boolean);
            pending(true);
            warn("");
            try {
              const id = await api<number>(
                actor ? "/actors/" + actor.id : "/actors",
                {
                  name,
                  aliases,
                  name_locked: form.has("lock"),
                  chinese,
                  biography: form.get("biography"),
                  profile: profileFrom(form),
                  remark: form.get("remark"),
                },
                undefined,
                actor ? "PUT" : "POST",
              );
              success(`已${actor ? "更新" : "新建"}演员「${name}」`);
              saved({ id, name, favorite: actor?.favorite ?? false });
              close();
            } catch (e) {
              warn(message(e));
            } finally {
              pending(false);
            }
          }}
        >
          <div className="grid gap-5 p-6 overflow-y-auto min-h-0">
            <label className="field">
              显示名称
              <Input
                name="name"
                autoFocus
                required
                defaultValue={actor?.name}
                onChange={() => lock(true)}
                maxLength={120}
              />
            </label>
            <label className="flex gap-2 items-center text-sm">
              <input
                type="checkbox"
                name="lock"
                checked={locked}
                onChange={(e) => lock(e.target.checked)}
              />
              锁定显示名称，刷新站点档案时保留此名称
            </label>
            <label className="field">
              别名
              <Input
                name="aliases"
                defaultValue={actor?.aliases.join("，")}
                placeholder="多个别名用逗号分隔"
              />
            </label>
            <ProfileEditor actor={actor} />
            <label className="field">
              备注
              <textarea
                name="remark"
                className="min-h-24 resize-y border border-input p-3"
                maxLength={1000}
                defaultValue={actor?.remark}
              />
            </label>
            {actor?.sources.length ? (
              <p className="hint">
                修改显示名称会同步更新资料库和导出内容。站点原名保持不变。
              </p>
            ) : null}
          </div>
          {error && (
            <p role="alert" className="text-destructive px-6 py-2">
              {error}
            </p>
          )}
          <div className="form-footer shrink-0">
            <Button type="button" variant="outline" onClick={close}>
              取消
            </Button>
            <Button type="submit" disabled={busy}>
              保存演员
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function ActorPicker({
  item,
  close,
  pick,
  saved,
}: {
  item?: Item;
  close: () => void;
  pick?: (a: ActorSummary) => void;
  saved?: (cast: ActorSummary[]) => void;
}) {
  const [selected, set] = useState(item?.actors || []),
    [query, search] = useState(""),
    [page, go] = useState(1);
  const [busy, pending] = useState(false),
    [error, warn] = useState(""),
    [creating, create] = useState(false);
  const { data, error: loadError } = useActors(
    new URLSearchParams({
      q: query,
      page: String(page),
      size: "8",
      sort: "count",
    }),
  );
  const add = (a: ActorSummary) =>
    set((prev) => [...prev, { id: a.id, name: a.name, favorite: a.favorite }]);
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>{item ? "调整关联演员" : "按演员筛选"}</DialogTitle>
        <div className="p-5 grid gap-4 min-w-0">
          {item && (
            <>
              <div className="flex justify-between items-center">
                <strong>
                  {item.number} · 已选 {selected.length} 位
                </strong>
                <Button variant="link" size="sm" onClick={() => create(true)}>
                  <RiAddLine />
                  新建演员
                </Button>
              </div>
              <div className="flex gap-2 flex-wrap">
                {selected.map((a, i) => (
                  <span
                    key={a.id}
                    className="flex gap-1 px-2 py-1 items-center bg-selection text-link max-w-full"
                  >
                    <span className="truncate">{a.name}</span>
                    {i > 0 && (
                      <button
                        aria-label={"前移 " + a.name}
                        onClick={() => {
                          const next = selected.slice();
                          next.splice(i, 1);
                          next.splice(i - 1, 0, a);
                          set(next);
                        }}
                      >
                        <RiArrowUpLine size={15} />
                      </button>
                    )}
                    <button
                      aria-label={"移除 " + a.name}
                      onClick={() => set(selected.filter((x) => x.id !== a.id))}
                    >
                      <RiCloseLine size={16} />
                    </button>
                  </span>
                ))}
                {!selected.length && (
                  <span className="hint">保存后将清空当前关联。</span>
                )}
              </div>
            </>
          )}
          <div className="relative">
            <RiSearchLine
              size={16}
              className="absolute left-3 top-3 text-muted-foreground"
            />
            <Input
              type="search"
              autoFocus
              className="pl-9"
              aria-label="搜索演员"
              placeholder="搜索名称或别名"
              value={query}
              onChange={(e) => {
                search(e.target.value);
                go(1);
              }}
            />
          </div>
          <div className="divide-y border max-h-[38dvh] overflow-auto">
            {data?.actors.map((a) => {
              const chosen = selected.some((x) => x.id === a.id);
              return (
                <button
                  key={a.id}
                  disabled={chosen}
                  className="px-3 py-2 w-full flex gap-3 items-center text-left hover:bg-muted disabled:opacity-60"
                  onClick={() => (item ? add(a) : pick?.(a))}
                >
                  <div className="min-w-0 flex-1">
                    <div className="truncate">{a.name}</div>
                    <div className="hint truncate">
                      #{a.id} ·{" "}
                      {a.sources
                        .map((s) => s.source + " / " + s.external_id)
                        .join("、") || "无站点身份"}{" "}
                      {a.aliases.join(" · ")}
                    </div>
                  </div>
                  <span className="hint">
                    {chosen ? "已选" : a.item_count + " 条"}
                  </span>
                </button>
              );
            })}
            {!data?.actors.length && (
              <p className="p-5 text-center hint">
                {loadError || (data ? "没有匹配的演员" : "正在读取…")}
              </p>
            )}
          </div>
          {data && data.total > 8 && (
            <div className="flex gap-3 items-center justify-end">
              <Button
                size="sm"
                variant="outline"
                disabled={page === 1}
                onClick={() => go(page - 1)}
              >
                上一页
              </Button>
              {page} / {Math.ceil(data.total / 8)}
              <Button
                size="sm"
                variant="outline"
                disabled={page * 8 >= data.total}
                onClick={() => go(page + 1)}
              >
                下一页
              </Button>
            </div>
          )}
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
        </div>
        {item && (
          <div className="form-footer">
            <Button variant="outline" onClick={close}>
              取消
            </Button>
            <Button
              disabled={busy}
              onClick={async () => {
                pending(true);
                try {
                  await api(
                    "/items/" + item.id + "/actors",
                    { actor_ids: selected.map((x) => x.id) },
                    undefined,
                    "PUT",
                  );
                  success(`已更新「${item.number}」的关联演员`);
                  saved?.(selected);
                  close();
                } catch (e) {
                  warn(message(e));
                } finally {
                  pending(false);
                }
              }}
            >
              保存关联
            </Button>
          </div>
        )}
        {creating && <ActorEditor close={() => create(false)} saved={add} />}
      </DialogContent>
    </Dialog>
  );
}
