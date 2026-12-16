import { useListScroll, useView } from "./lib/resources";
import { Cards, Rows, LoadError, Refreshing } from "./components/Loading";
import { useEffect, useState } from "react";
import {
  RiDeleteBinLine,
  RiEditLine,
  RiSearchLine,
  RiRefreshLine,
} from "@remixicon/react";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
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
  type Actor,
  type ActorDetailData,
  type Catalog,
} from "@/lib/api";
import { ActorEditor, useActors } from "./ActorEditor";
import { FavoriteTasks } from "./FavoriteTasks";
import { Avatar, Favorite } from "./ActorActions";
import { ActorReview } from "./ActorReview";
import { openActor, actorOrigin, restoreScroll } from "./lib/actorRoute";
import { ImageJob, useCards } from "./Images";
import { Backfill } from "./Backfill";
import { Maintenance } from "./Maintenance";
import { ProfileJob } from "./ProfileSync";

export function Actors({
  catalog,
  route,
  updates,
  version,
  refresh,
  modal,
  close,
  configured,
}: {
  catalog: Catalog;
  route: string;
  updates: number;
  version: string;
  refresh: () => void;
  modal: string;
  close: () => void;
  configured: boolean;
}) {
  const { sources } = catalog;
  const { initial, save } =
    useView<import("./lib/actorRoute").DirectoryState>("actors");
  const saved =
    actorOrigin()?.directory ?? (route === "#actors" ? initial : undefined);
  const [scope, select] = useState(
      saved?.scope ??
        (location.hash === "#actors?pending_profile=1"
          ? "pending_profile"
          : ""),
    ),
    { cards, toggle } = useCards("actorView");
  const [query, search] = useState(saved?.query ?? ""),
    [source, filter] = useState(saved?.source ?? ""),
    [sort, order] = useState(saved?.sort ?? "count"),
    [page, go] = useState(saved?.page ?? 1);
  const [avatar, setAvatar] = useState(saved?.avatar ?? "");
  const open = (id: number) =>
    openActor(id, { directory: { scope, query, source, sort, page, avatar } });
  const [editing, edit] = useState<ActorDetailData>(),
    [deleting, remove] = useState<Actor>(),
    [error, warn] = useState(""),
    [busy, pending] = useState(false);
  const params = new URLSearchParams({
    q: query,
    sort,
    page: String(page),
    size: "20",
  });
  if (scope && scope !== "review") params.set(scope, "1");
  if (source === "missing") params.set("missing", "1");
  else if (source) params.set("source", source);
  if (avatar) params.set("avatar", avatar);
  const [selected, pick] = useState<number[]>([]);
  const queryKey = params.toString();
  useEffect(() => pick([]), [queryKey]);
  const result = useActors(params, version);
  useListScroll("actors", queryKey, !!result.data);
  useEffect(
    () => save({ scope, query, source, sort, page, avatar }),
    [queryKey, scope],
  );
  useEffect(() => {
    if (route === "#actors?pending_profile=1") {
      select("pending_profile");
      go(1);
    }
  }, [route]);
  function selectActor(a: Actor) {
    return (
      <Checkbox
        aria-label={"选择演员 " + a.name}
        checked={selected.includes(a.id)}
        onCheckedChange={(v) =>
          pick((ids) => (v ? [...ids, a.id] : ids.filter((id) => id !== a.id)))
        }
      />
    );
  }
  const data = result.data,
    pages = Math.max(1, Math.ceil((data?.total || 0) / 20));
  useEffect(() => {
    if (data && pages < page) go(pages);
  }, [data, pages, page]);
  useEffect(() => {
    if (data) restoreScroll();
  }, [data]);
  async function editActor(id: number) {
    warn("");
    pending(true);
    try {
      edit(await api<ActorDetailData>("/actors/" + id));
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  return (
    <>
      <p className="page-intro">
        {scope === "review"
          ? "按名称、别名和共同作品匹配档案。请核对站点身份，再选择需要保留的演员。"
          : "收藏演员后，新采集的关联资料会在这里提醒。点击演员可查看档案或创建定向任务。"}
      </p>
      <div className="flex gap-3 sm:gap-5 mb-4 border-b items-center flex-wrap">
        {[
          ["", "全部演员"],
          ["favorite", "我的收藏"],
          ["unread", "有新资料"],
          ["pending_profile", "档案待确认"],
          ["review", "智能整理"],
        ].map(([key, name]) => (
          <button
            key={key}
            aria-pressed={scope === key}
            className={
              "py-3 border-b-2 " +
              (scope === key
                ? "text-link border-primary font-medium"
                : "border-transparent text-muted-foreground")
            }
            onClick={() => {
              select(key);
              go(1);
            }}
          >
            {name}
            {key === "unread" && updates > 0 && (
              <span className="ml-1 text-link font-mono">{updates}</span>
            )}
          </button>
        ))}
      </div>
      {scope === "review" ? (
        <ActorReview version={version} refresh={refresh} open={open} />
      ) : (
        <>
          {scope === "pending_profile" && (
            <p className="mb-4 hint">
              点击演员姓名核对来源候选。各来源独立绑定，已锁定的资料会保留。
            </p>
          )}
          {error && !deleting && (
            <p role="alert" className="mb-3 text-destructive">
              {error}
            </p>
          )}
          <div className="flex gap-2 sm:gap-3 items-center mb-4 flex-wrap">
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
              className="max-sm:flex-1 max-sm:min-w-0 max-sm:px-1.5"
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
              aria-label="头像状态"
              className="max-sm:flex-1 max-sm:min-w-0 max-sm:px-1.5"
              value={avatar}
              onChange={(e) => {
                setAvatar(e.target.value);
                go(1);
              }}
            >
              <option value="">全部头像</option>
              <option value="present">已有头像</option>
              <option value="missing">缺少头像</option>
              <option value="review">头像待确认</option>
              <option value="failed">获取失败</option>
            </select>
            <select
              className="max-sm:flex-1 max-sm:min-w-0 max-sm:px-1.5"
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
            <div className="flex gap-2 ml-auto">
              <ImageJob
                ids={selected}
                avatar
                configured={configured}
                refresh={refresh}
                actors={{
                  query,
                  avatar,
                  source: source === "missing" ? "" : source,
                  missing: source === "missing",
                  favorite: scope === "favorite",
                  unread: scope === "unread",
                  pendingProfile: scope === "pending_profile",
                }}
              />
              {toggle}
              <Button
                size="icon"
                variant="outline"
                aria-label="刷新"
                onClick={refresh}
              >
                <RiRefreshLine />
              </Button>
            </div>
          </div>
          <div className="border bg-popover">
            {result.refreshing && <Refreshing />}
            {cards ? (
              <div className="grid sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4 gap-px overflow-hidden">
                {data?.actors.map((a) => (
                  <article
                    className="bg-popover min-w-0 p-4 ring-1 ring-border hover:bg-muted/50"
                    key={a.id}
                  >
                    <div className="flex items-start gap-2">
                      {selectActor(a)}
                      <button
                        onClick={() => open(a.id)}
                        className="flex items-center gap-3 min-w-0 flex-1 text-left group"
                      >
                        <Avatar actor={a} size="size-20 text-2xl" />
                        <div className="min-w-0">
                          <div className="truncate text-link font-medium group-hover:underline">
                            {a.name}
                          </div>
                          <div className="hint truncate mt-1">
                            {a.aliases.join("、") || "#" + a.id}
                          </div>
                        </div>
                      </button>
                      <div className="flex flex-col items-center">
                        <Favorite actor={a} changed={refresh} warn={warn} />
                        <Button
                          size="icon-sm"
                          variant="ghost"
                          aria-label={"编辑 " + a.name}
                          disabled={busy}
                          onClick={() => editActor(a.id)}
                        >
                          <RiEditLine />
                        </Button>
                      </div>
                    </div>
                    <div className="flex gap-2 items-center mt-4 text-xs">
                      <span className="truncate text-muted-foreground mr-auto">
                        {a.sources
                          .map(
                            (v) =>
                              sources.find((s) => s.key === v.source)?.name ||
                              v.source,
                          )
                          .join(" · ") || "无站点身份"}
                      </span>
                      {a.unread > 0 && (
                        <a
                          className="text-link bg-selection px-1.5 py-1"
                          href={"#library?actor_id=" + a.id + "&unread=1"}
                        >
                          {a.unread} 条未读
                        </a>
                      )}
                      <a
                        className="text-link hover:underline"
                        href={"#library?actor_id=" + a.id}
                      >
                        {a.item_count} 条资料
                      </a>
                    </div>
                  </article>
                ))}
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>演员名称</TableHead>
                    <TableHead className="hidden lg:table-cell">别名</TableHead>
                    <TableHead className="hidden sm:table-cell">
                      站点身份
                    </TableHead>
                    <TableHead className="text-right">资料数</TableHead>
                    <TableHead className="hidden md:table-cell">
                      最近新增
                    </TableHead>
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
                          <div className="flex gap-2 items-center">
                            {selectActor(a)}
                            <button
                              onClick={() => open(a.id)}
                              className="flex max-w-full items-center gap-3 text-left group"
                            >
                              <Avatar actor={a} />
                              <span className="truncate">
                                <span className="block truncate text-link font-medium group-hover:underline">
                                  {a.name}
                                </span>
                                <span className="block truncate hint">
                                  {a.unread > 0 ? (
                                    <span className="text-link">
                                      {a.unread} 条未读
                                    </span>
                                  ) : (
                                    "#" + a.id
                                  )}
                                  <span className="sm:hidden">
                                    {" "}
                                    · {identity}
                                  </span>
                                </span>
                              </span>
                            </button>
                          </div>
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
                          <Favorite actor={a} changed={refresh} warn={warn} />
                          <Button
                            size="icon-sm"
                            variant="ghost"
                            aria-label={"编辑 " + a.name}
                            disabled={busy}
                            onClick={() => editActor(a.id)}
                          >
                            <RiEditLine />
                          </Button>
                          <Button
                            size="icon-sm"
                            variant="ghost"
                            disabled={a.item_count > 0}
                            title={
                              a.item_count ? "需先解除资料关联" : "删除演员"
                            }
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
            )}
            {result.error && <LoadError error={result.error} retry={refresh} />}
            {!data && !result.error && (cards ? <Cards actor /> : <Rows />)}
            {data && !data.actors.length && (
              <div className="text-center p-10 text-muted-foreground">
                没有匹配的演员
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
        </>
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
      {modal === "favorites" && (
        <FavoriteTasks catalog={catalog} changed={refresh} close={close} />
      )}
      {(modal === "maintenance" ||
        location.hash === "#actors?maintenance=1") && (
        <Maintenance
          refresh={refresh}
          close={() => {
            close();
            if (location.hash === "#actors?maintenance=1")
              location.hash = "actors";
          }}
        />
      )}
      {modal === "profiles" && <ProfileJob close={close} changed={refresh} />}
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
                    success(`已删除演员「${deleting.name}」`);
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
