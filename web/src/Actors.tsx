import { useEffect, useState } from "react";
import {
  RiDeleteBinLine,
  RiEditLine,
  RiSearchLine,
  RiRefreshLine,
} from "@remixicon/react";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@/components/ui/table";
import { api, message, timestamp, type Actor, type Source } from "@/lib/api";
import { ActorEditor, useActors } from "./ActorEditor";
import { ActorDetail } from "./ActorDetail";

function Backfill({
  sources,
  configured,
  refresh,
  close,
}: {
  sources: Source[];
  configured: boolean;
  refresh: () => void;
  close: () => void;
}) {
  const [counts, set] = useState<Record<string, number>>(),
    [source, select] = useState(""),
    [busy, pending] = useState(false),
    [error, warn] = useState("");
  useEffect(() => {
    const ac = new AbortController();
    api<Record<string, number>>("/actors/backfill", undefined, ac.signal)
      .then((v) => {
        set(v);
        select(Object.keys(v).find((k) => v[k]) || Object.keys(v)[0] || "");
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, []);
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>补全站点身份</DialogTitle>
        <div className="grid gap-4 p-6">
          <label className="field">
            采集源
            <select value={source} onChange={(e) => select(e.target.value)}>
              {sources
                .filter((s) => counts?.[s.key] !== undefined)
                .map((s) => (
                  <option key={s.key} value={s.key}>
                    {s.name}
                  </option>
                ))}
            </select>
          </label>
          {counts && (
            <strong>
              {counts[source]
                ? "待补全 " + counts[source] + " 条资料"
                : "当前来源没有待补全的资料"}
            </strong>
          )}
          <p className="hint">
            通过远程浏览器重新读取资料详情，只补充演员姓名和站点身份。手动调整过的关联会跳过，可在执行记录中查看进度或停止。
          </p>
          {!configured && <p className="text-warning">请先配置远程浏览器。</p>}
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
        </div>
        <div className="form-footer">
          <Button variant="outline" onClick={close}>
            取消
          </Button>
          <Button
            disabled={!counts?.[source] || !configured || busy}
            onClick={async () => {
              pending(true);
              try {
                const res = await api<{ id: number }>("/actors/backfill", {
                  source,
                });
                if (!res.id) {
                  warn("当前没有待补全的资料");
                  return;
                }
                refresh();
                close();
                location.hash = "runs";
              } catch (e) {
                warn(message(e));
              } finally {
                pending(false);
              }
            }}
          >
            加入队列
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function Actors({
  sources,
  version,
  refresh,
  modal,
  close,
  configured,
}: {
  sources: Source[];
  version: string;
  refresh: () => void;
  modal: string;
  close: () => void;
  configured: boolean;
}) {
  const [query, search] = useState(""),
    [source, filter] = useState(""),
    [sort, order] = useState("count"),
    [page, go] = useState(1);
  const [current, open] = useState<number>(),
    [editing, edit] = useState<Actor>(),
    [deleting, remove] = useState<Actor>(),
    [error, warn] = useState(""),
    [busy, pending] = useState(false);
  const params = new URLSearchParams({
    q: query,
    sort,
    page: String(page),
    size: "20",
  });
  if (source === "missing") params.set("missing", "1");
  else if (source) params.set("source", source);
  const result = useActors(params, version);
  const data = result.data,
    pages = Math.max(1, Math.ceil((data?.total || 0) / 20));
  useEffect(() => {
    if (data && pages < page) go(pages);
  }, [data, pages, page]);
  return (
    <>
      <p className="page-intro">
        管理演员名称、别名和站点身份。点击资料数量查看关联资料。
      </p>
      <div className="flex gap-3 items-center mb-4 flex-wrap">
        <div className="relative w-full sm:w-72">
          <RiSearchLine
            size={16}
            className="absolute top-3 left-3 text-muted-foreground"
          />
          <Input
            className="pl-9"
            value={query}
            onChange={(e) => {
              search(e.target.value);
              go(1);
            }}
            type="search"
            placeholder="搜索名称、别名或站点原名"
            aria-label="搜索演员"
          />
        </div>
        <select
          aria-label="站点身份"
          value={source}
          onChange={(e) => {
            filter(e.target.value);
            go(1);
          }}
        >
          <option value="">全部来源</option>
          {sources.map((s) => (
            <option key={s.key} value={s.key}>
              {s.name}
            </option>
          ))}
          <option value="missing">无站点身份</option>
        </select>
        <select
          aria-label="排序"
          value={sort}
          onChange={(e) => {
            order(e.target.value);
            go(1);
          }}
        >
          <option value="count">资料数量</option>
          <option value="latest">最近新增资料</option>
          <option value="created">最近创建</option>
          <option value="name">演员名称</option>
        </select>
        <Button
          size="icon"
          variant="outline"
          aria-label="刷新"
          onClick={refresh}
          className="ml-auto"
        >
          <RiRefreshLine />
        </Button>
      </div>
      <div className="border bg-popover">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>演员名称</TableHead>
              <TableHead className="hidden lg:table-cell">别名</TableHead>
              <TableHead className="hidden sm:table-cell">站点身份</TableHead>
              <TableHead className="text-right">资料数</TableHead>
              <TableHead className="hidden md:table-cell">最近新增</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.actors.map((a) => {
              const identity =
                a.sources
                  .map(
                    (v) =>
                      (sources.find((s) => s.key === v.source)?.name ||
                        v.source) +
                      " · " +
                      v.external_id,
                  )
                  .join("、") || "未关联";
              return (
                <TableRow key={a.id}>
                  <TableCell className="max-w-[40vw] md:max-w-60">
                    <button
                      onClick={() => open(a.id)}
                      className="flex max-w-full items-center gap-3 text-left group"
                    >
                      <span className="bg-selection text-link font-semibold grid place-items-center size-8 shrink-0">
                        {Array.from(a.name)[0]}
                      </span>
                      <span className="truncate">
                        <span className="block truncate text-link font-medium group-hover:underline">
                          {a.name}
                        </span>
                        <span className="block truncate hint">
                          #{a.id}
                          <span className="sm:hidden"> · {identity}</span>
                        </span>
                      </span>
                    </button>
                  </TableCell>
                  <TableCell
                    title={a.aliases.join("、")}
                    className="hidden lg:table-cell truncate max-w-44"
                  >
                    {a.aliases.join("、") || "—"}
                  </TableCell>
                  <TableCell className="hidden sm:table-cell truncate max-w-48 text-muted-foreground">
                    {identity}
                  </TableCell>
                  <TableCell className="text-right">
                    <a
                      href={"#library?actor_id=" + a.id}
                      className="font-mono text-link hover:underline"
                    >
                      {a.item_count}
                    </a>
                  </TableCell>
                  <TableCell className="hidden md:table-cell font-mono text-xs">
                    {a.latest_item_at ? timestamp(a.latest_item_at) : "—"}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      aria-label={"编辑 " + a.name}
                      onClick={() => edit(a)}
                    >
                      <RiEditLine />
                    </Button>
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      disabled={a.item_count > 0}
                      title={a.item_count ? "需先解除资料关联" : "删除演员"}
                      aria-label={"删除 " + a.name}
                      onClick={() => {
                        warn("");
                        remove(a);
                      }}
                    >
                      <RiDeleteBinLine />
                    </Button>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
        {!data?.actors.length && (
          <div className="text-center p-10 text-muted-foreground">
            {result.error || (data ? "没有匹配的演员" : "正在读取…")}
          </div>
        )}
        {data && (
          <div className="border-t flex gap-3 items-center p-3">
            <span className="mr-auto hint">共 {data.total} 位演员</span>
            <Button
              variant="outline"
              size="sm"
              onClick={() => go(page - 1)}
              disabled={page <= 1}
            >
              上一页
            </Button>
            {page} / {pages}
            <Button
              variant="outline"
              size="sm"
              onClick={() => go(page + 1)}
              disabled={page >= pages}
            >
              下一页
            </Button>
          </div>
        )}
      </div>
      {current && (
        <ActorDetail
          id={current}
          sources={sources}
          changed={refresh}
          close={() => open(undefined)}
        />
      )}
      {(editing || modal === "actor") && (
        <ActorEditor
          actor={editing}
          saved={refresh}
          close={() => {
            edit(undefined);
            close();
          }}
        />
      )}
      {modal === "backfill" && (
        <Backfill
          sources={sources}
          configured={configured}
          refresh={refresh}
          close={close}
        />
      )}
      {deleting && (
        <Dialog
          open
          onOpenChange={(v) => {
            if (!v) remove(undefined);
          }}
        >
          <DialogContent>
            <DialogTitle>删除演员</DialogTitle>
            <p className="p-6 break-words">
              确认删除「{deleting.name}」及其站点身份？此操作无法撤销。
            </p>
            {error && (
              <p role="alert" className="text-destructive px-6 pb-3">
                {error}
              </p>
            )}
            <div className="form-footer">
              <Button variant="outline" onClick={() => remove(undefined)}>
                取消
              </Button>
              <Button
                variant="destructive"
                disabled={busy}
                onClick={async () => {
                  pending(true);
                  try {
                    await api(
                      "/actors/" + deleting.id,
                      undefined,
                      undefined,
                      "DELETE",
                    );
                    remove(undefined);
                    refresh();
                  } catch (e) {
                    warn(message(e));
                  } finally {
                    pending(false);
                  }
                }}
              >
                确认删除
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </>
  );
}
