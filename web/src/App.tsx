import { lazy, Suspense, useEffect, useState } from "react";
import {
  RiStackFill,
  RiSettings3Line,
  RiStackLine,
  RiGroupLine,
  RiFolder3Line,
  RiCalendarScheduleLine,
  RiMoonLine,
  RiSunLine,
  RiSidebarFoldLine,
  RiSidebarUnfoldLine,
  RiDatabase2Line,
  RiHistoryLine,
  RiWindowLine,
  RiAddLine,
  RiUser3Line,
  RiLogoutBoxRLine,
  RiArrowRightSLine,
  RiArrowRightLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Toaster } from "@/components/ui/toast";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import {
  api,
  isActive,
  message,
  timestamp,
  type History,
  type Catalog,
} from "@/lib/api";
const Settings = lazy(() => import("./Settings"));
const ActorDetail = lazy(() =>
  import("./ActorDetail").then((m) => ({ default: m.ActorDetail })),
);
const Actors = lazy(() =>
  import("./Actors").then((m) => ({ default: m.Actors })),
);
import { SeriesDirectory } from "./Series";
const Library = lazy(() =>
  import("./Library").then((m) => ({ default: m.Library })),
);
const Runs = lazy(() => import("./Runs").then((m) => ({ default: m.Runs })));
import { Categories, CategoryEditor } from "./Categories";
const Tasks = lazy(() => import("./Tasks").then((m) => ({ default: m.Tasks })));
import { TaskEditor } from "./TaskEditor";
const runLabels: Record<string, string> = {
  film_metadata: "影片资料",
  gfriends_sync: "同步头像索引",
  profile_maintenance: "维护档案",
  profile_translation: "翻译简介",
  profile_sync: "补全档案",
  actor_match: "自动合并",
  actor_profile: "刷新档案",
  avatar_backfill: "补全头像",
  cover_backfill: "补全封面",
  actor_backfill: "补全演员",
  series_backfill: "补全系列",
  magnet_refresh: "更新磁力",
};
const nav = [
  ["资料库", "#library", RiDatabase2Line],
  ["演员管理", "#actors", RiGroupLine],
  ["系列管理", "#series", RiStackLine],
  ["分类管理", "#categories", RiFolder3Line],
  ["采集任务", "#tasks", RiCalendarScheduleLine],
  ["执行记录", "#runs", RiHistoryLine],
  ["系统设置", "#settings", RiSettings3Line],
] as const;

import "./index.css";

function Brand() {
  return (
    <div className="brand flex whitespace-nowrap h-16 items-center gap-2 border-b px-5 text-2xl font-bold tracking-tight">
      <RiStackFill className="size-7 shrink-0 text-primary" />
      get-magnet
    </div>
  );
}
function Login({ done }: { done: () => void }) {
  const [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  return (
    <main className="min-h-dvh grid place-items-center p-4 bg-muted">
      <section className="w-full max-w-[410px] border bg-popover">
        <Brand />
        <form
          className="grid gap-5 p-6"
          onSubmit={async (e) => {
            e.preventDefault();
            const data = new FormData(e.currentTarget);
            setBusy(true);
            setError("");
            try {
              const { token } = await api<{ token: string }>(
                "/auth/login",
                Object.fromEntries(data),
              );
              sessionStorage.setItem("token", token);
              done();
            } catch (e) {
              setError(message(e));
            } finally {
              setBusy(false);
            }
          }}
        >
          <h2>登录工作区</h2>
          <label className="grid gap-2">
            用户名
            <Input name="username" autoComplete="username" required autoFocus />
          </label>
          <label className="grid gap-2">
            密码
            <Input
              type="password"
              name="plain"
              autoComplete="current-password"
              required
            />
          </label>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          <Button type="submit" disabled={busy}>
            {busy ? "正在登录…" : "登录"}
          </Button>
        </form>
      </section>
    </main>
  );
}
function Console({ logout }: { logout: () => void }) {
  const [route, setRoute] = useState(location.hash),
    [dark, setDark] = useState(localStorage.theme === "dark");
  const [username, setUsername] = useState(""),
    [fold, setFold] = useState(false),
    [mobile, setMobile] = useState(false);
  const [modal, setModal] = useState(""),
    [error, setError] = useState(""),
    [history, setHistory] = useState<History>(),
    [revision, reload] = useState(0);
  const [catalog, setCatalog] = useState<Catalog>({
    categories: [],
    sources: [],
    tasks: [],
  });
  const path = route.split("?")[0];
  const actorId = Number(/^#actors\/([1-9]\d{0,17})$/.exec(path)?.[1]) || 0;
  const section = actorId
    ? "#actors"
    : path === "#translation"
      ? "#settings"
      : path;
  const settings = section === "#settings",
    runs = section === "#runs",
    tasks = section === "#tasks",
    series = section === "#series",
    actors = section === "#actors",
    categories = section === "#categories",
    title = nav.find((i) => i[1] === section)?.[0] || "资料库",
    last = history?.active?.find(isActive) || history?.runs[0],
    active = isActive(last),
    profileActive =
      active &&
      (last?.kind?.startsWith("profile_") ||
        last?.kind === "cover_backfill" ||
        last?.kind === "avatar_backfill"),
    activeLabel =
      last?.status === "waiting_age"
        ? "等待年龄确认"
        : profileActive
          ? "执行中"
          : "采集中";
  const refresh = () => reload((i) => i + 1);
  useEffect(() => {
    const change = () => {
      setRoute(location.hash);
      setModal("");
      setMobile(false);
      window.scrollTo(0, 0);
    };
    addEventListener("hashchange", change);
    return () => removeEventListener("hashchange", change);
  }, []);
  useEffect(() => {
    document.title = (actorId ? "演员详情" : title) + " · get-magnet";
  }, [title, actorId]);
  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    localStorage.theme = dark ? "dark" : "light";
  }, [dark]);
  useEffect(() => {
    api<{ username: string }>("/v1/me")
      .then((u) => setUsername(u.username))
      .catch((e) => setError(message(e)));
  }, []);
  useEffect(() => {
    const ac = new AbortController();
    let timer: number;
    let reloadCatalog = true;
    async function load() {
      try {
        const h = await api<History>(
          runs ? route.replace("#", "/") : "/runs",
          undefined,
          ac.signal,
        );
        if (ac.signal.aborted) return;
        if (reloadCatalog || !h.active.length) {
          const [sources, categories, tasks] = await Promise.all([
            api<Catalog["sources"]>("/sources", undefined, ac.signal),
            api<Catalog["categories"]>("/categories", undefined, ac.signal),
            api<Catalog["tasks"]>("/tasks", undefined, ac.signal),
          ]);
          if (ac.signal.aborted) return;
          setCatalog({ sources, categories, tasks });
          reloadCatalog = false;
        }
        setHistory(h);
        setError("");
        timer = window.setTimeout(load, h.active.length ? 2000 : 30000);
      } catch (e) {
        if (!ac.signal.aborted) {
          setError(message(e));
          timer = window.setTimeout(load, 15000);
        }
      }
    }
    load();
    window.addEventListener("focus", refresh);
    return () => {
      ac.abort();
      clearTimeout(timer);
      window.removeEventListener("focus", refresh);
    };
  }, [route, revision]);
  const updates: Record<string, number> = {
    "#actors": history?.actor_updates || 0,
    "#series": history?.series_updates || 0,
  };
  const sidebar = (small: boolean) => (
    <div className="flex h-full flex-col">
      {small ? (
        <div className="flex h-16 items-center justify-center border-b">
          <RiStackFill className="text-primary" />
        </div>
      ) : (
        <Brand />
      )}
      {!small && (
        <p className="mt-6 mx-6 text-xs text-muted-foreground">工作区</p>
      )}
      <nav className="grid gap-1 mt-3">
        {nav.map(([text, href, Icon]) => (
          <a
            key={href}
            href={href}
            onClick={() => setMobile(false)}
            title={text}
            aria-label={text}
            aria-current={title === text ? "page" : undefined}
            className={
              "flex gap-3 items-center border-l-2 min-h-11 lg:min-h-10 " +
              (small ? "justify-center " : "pl-[22px] ") +
              (title === text
                ? "bg-selection text-link font-semibold border-primary"
                : "border-transparent hover:bg-muted")
            }
          >
            <Icon size={16} />
            {!small && text}
            {!small && updates[href] > 0 && (
              <span
                className="ml-auto mr-5 text-xs bg-primary text-primary-foreground px-1.5 py-0.5"
                title={
                  href === "#series"
                    ? "有新资料的收藏系列"
                    : "有新资料的收藏演员"
                }
              >
                {updates[href]}
              </span>
            )}
          </a>
        ))}
      </nav>
      <div className="mt-auto border-t py-5">
        {!small && (
          <p className="text-xs text-muted-foreground mb-3 mx-6">采集环境</p>
        )}
        <div
          className="flex gap-3 justify-center items-start"
          title="远程浏览器"
        >
          <RiWindowLine size={17} className="mt-0.5" />
          {!small && (
            <div className="w-[calc(100%-78px)]">
              远程浏览器
              <div className="text-xs text-muted-foreground mt-1.5 flex items-center gap-2">
                <span
                  className={
                    "size-1.5 " +
                    (active && !profileActive
                      ? "bg-primary"
                      : history?.configured
                        ? "bg-success"
                        : "bg-warning")
                  }
                />
                {!history
                  ? "读取中"
                  : active && !profileActive
                    ? activeLabel
                    : history.configured
                      ? "已配置 · 按需连接"
                      : "未配置"}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
  return (
    <>
      <Toaster />
      <aside
        className={
          "hidden lg:block fixed inset-y-0 left-0 border-r bg-popover " +
          (fold ? "w-12" : "w-56")
        }
      >
        {sidebar(fold)}
      </aside>
      <Sheet open={mobile} onOpenChange={setMobile}>
        <SheetContent side="left">
          <SheetTitle className="sr-only">导航</SheetTitle>
          {sidebar(false)}
        </SheetContent>
      </Sheet>
      <div className={fold ? "lg:ml-12" : "lg:ml-56"}>
        <header className="flex h-16 border-b sticky top-0 z-20 items-center gap-2 sm:gap-4 bg-popover px-3 sm:px-6">
          <Button
            size="icon"
            variant="ghost"
            aria-label="切换导航"
            onClick={() =>
              matchMedia("(min-width:56.3125rem)").matches
                ? setFold(!fold)
                : setMobile(true)
            }
          >
            {fold ? <RiSidebarUnfoldLine /> : <RiSidebarFoldLine />}
          </Button>
          <div className="hidden sm:flex gap-3 items-center border-l pl-5 text-muted-foreground">
            工作区
            <RiArrowRightSLine size={16} />
          </div>
          <strong>{title}</strong>
          {actorId > 0 && (
            <span className="hidden sm:inline text-muted-foreground">
              <RiArrowRightSLine size={16} className="inline mr-2" />
              演员详情
            </span>
          )}
          <Button
            size="icon"
            variant="ghost"
            aria-label="切换明暗主题"
            className="ml-auto"
            onClick={() => setDark(!dark)}
          >
            {dark ? <RiSunLine /> : <RiMoonLine />}
          </Button>
          <div className="border-l pl-2">
            <Button
              variant="ghost"
              aria-label="账号"
              onClick={() => setModal("account")}
            >
              <RiUser3Line />
              {username}
            </Button>
          </div>
        </header>
        <main className="max-w-[1600px] mx-auto px-4 py-6 sm:p-8 xl:px-10">
          {!actorId && (
            <div className="flex flex-wrap gap-2 justify-between items-center mb-3">
              <h1>{title}</h1>
              <div className="flex gap-2 flex-wrap">
                {runs && active && last ? (
                  <Button
                    variant="destructive"
                    onClick={async () => {
                      try {
                        await api("/runs/" + last.id + "/stop", {});
                        refresh();
                      } catch (e) {
                        setError(message(e));
                      }
                    }}
                  >
                    {profileActive ? "停止任务" : "停止采集"}
                  </Button>
                ) : null}
                {!settings && !categories && !actors && !series && (
                  <Button
                    variant={tasks || (runs && active) ? "outline" : "default"}
                    disabled={!catalog.sources.length}
                    onClick={() => setModal("new")}
                  >
                    临时采集
                  </Button>
                )}
                {series && (
                  <>
                    <Button
                      variant="outline"
                      disabled={!catalog.sources.some((s) => s.series_tasks)}
                      onClick={() => setModal("seriesTasks")}
                    >
                      收藏建任务
                    </Button>
                    <Button
                      variant="outline"
                      onClick={() => setModal("seriesFill")}
                    >
                      补全系列
                    </Button>
                    <Button onClick={() => setModal("seriesNew")}>
                      <RiAddLine />
                      新建系列
                    </Button>
                  </>
                )}
                {actors && (
                  <>
                    <Button
                      variant="outline"
                      onClick={() => setModal("maintenance")}
                    >
                      自动维护
                    </Button>
                    <Button
                      variant="outline"
                      onClick={() => setModal("profiles")}
                    >
                      补全档案
                    </Button>
                    <Button
                      variant="outline"
                      onClick={() => setModal("favorites")}
                    >
                      收藏建任务
                    </Button>
                    <Button
                      variant="outline"
                      onClick={() => setModal("backfill")}
                    >
                      补全身份
                    </Button>
                    <Button onClick={() => setModal("actor")}>
                      <RiAddLine />
                      新建演员
                    </Button>
                  </>
                )}
                {(tasks || categories) && (
                  <Button
                    disabled={!history}
                    onClick={() => setModal(tasks ? "task" : "category")}
                  >
                    <RiAddLine />
                    {tasks ? "新建任务" : "新建分类"}
                  </Button>
                )}
              </div>
            </div>
          )}
          {error && (
            <div role="alert" className="text-destructive my-3">
              {error}{" "}
              <Button variant="link" onClick={refresh}>
                重新读取
              </Button>
            </div>
          )}
          <Suspense fallback={<p className="hint">正在加载…</p>}>
            {settings ? (
              <Settings />
            ) : actorId ? (
              <ActorDetail
                key={actorId}
                id={actorId}
                route={route}
                catalog={catalog}
                configured={!!history?.configured}
                changed={refresh}
                version={[
                  revision,
                  history?.actor_updates,
                  last?.id,
                  last?.added,
                  last?.updated_items,
                  last?.translated,
                  last?.pending_profiles,
                  last?.status,
                ].join(":")}
              />
            ) : actors ? (
              <Actors
                key={route}
                catalog={catalog}
                updates={history?.actor_updates || 0}
                modal={modal}
                close={() => setModal("")}
                configured={!!history?.configured}
                refresh={refresh}
                version={[
                  revision,
                  last?.id,
                  last?.added,
                  last?.updated_items,
                  last?.translated,
                  last?.pending_profiles,
                  last?.status,
                ].join(":")}
              />
            ) : series ? (
              <SeriesDirectory
                catalog={catalog}
                modal={modal}
                close={() => setModal("")}
                configured={!!history?.configured}
                refresh={refresh}
                version={[
                  revision,
                  history?.series_updates,
                  last?.id,
                  last?.added,
                  last?.updated_items,
                  last?.status,
                ].join(":")}
              />
            ) : categories ? (
              <Categories categories={catalog.categories} refresh={refresh} />
            ) : tasks ? (
              <Tasks
                key={route}
                route={route}
                catalog={catalog}
                history={history}
                refresh={refresh}
              />
            ) : runs ? (
              <Runs
                history={history}
                route={route}
                catalog={catalog}
                refresh={refresh}
              />
            ) : (
              <>
                <div className="flex flex-wrap items-center gap-2 text-muted-foreground mb-6">
                  {last ? (
                    <>
                      {active ? activeLabel : "最近采集"}{" "}
                      <time className="font-mono">
                        {timestamp(last.started || last.queued_at)}
                      </time>
                      <span className="h-3 border-l mx-1" />
                      {runLabels[last.kind] || "新增"}{" "}
                      <strong className="text-foreground font-mono">
                        {runLabels[last.kind]
                          ? last.updated_items + (last.translated || 0)
                          : last.added}
                      </strong>{" "}
                      条{" "}
                      <a
                        href="#runs"
                        className="text-link inline-flex gap-1 items-center hover:underline"
                      >
                        查看记录
                        <RiArrowRightLine size={15} />
                      </a>
                    </>
                  ) : (
                    "按编号、标题、演员或系列查找已采集的资料。"
                  )}
                </div>
                <Library
                  configured={!!history?.configured}
                  route={route}
                  catalog={catalog}
                  refresh={refresh}
                  version={
                    last?.id +
                    ":" +
                    last?.added +
                    ":" +
                    last?.updated_items +
                    ":" +
                    last?.status +
                    ":" +
                    revision
                  }
                  start={() => setModal("new")}
                />
              </>
            )}
          </Suspense>
        </main>
      </div>
      {(modal === "new" || modal === "task") && (
        <TaskEditor
          temporary={modal === "new"}
          catalog={catalog}
          configured={!!history?.configured}
          refresh={refresh}
          close={() => setModal("")}
        />
      )}
      {modal === "category" && (
        <CategoryEditor saved={refresh} close={() => setModal("")} />
      )}
      <Dialog
        open={modal === "account"}
        onOpenChange={(v) => {
          if (!v) setModal("");
        }}
      >
        <DialogContent>
          <DialogTitle>账号</DialogTitle>
          <div className="p-6 flex items-center justify-between">
            {username}
            <Button
              variant="outline"
              onClick={() => {
                api("/auth/logout", {}).catch(() => {});
                logout();
              }}
            >
              <RiLogoutBoxRLine />
              退出登录
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
export function App() {
  const [logged, setLogged] = useState(!!sessionStorage.getItem("token"));
  function logout() {
    sessionStorage.removeItem("token");
    setLogged(false);
  }
  useEffect(() => {
    addEventListener("signed-out", logout);
    return () => removeEventListener("signed-out", logout);
  }, []);
  return logged ? (
    <Console logout={logout} />
  ) : (
    <Login done={() => setLogged(true)} />
  );
}
