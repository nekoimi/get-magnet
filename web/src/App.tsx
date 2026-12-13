import { useEffect, useState } from "react";
import {
  RiStackFill,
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
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { api, isActive, message, timestamp, type History } from "@/lib/api";
import { Library } from "./Library";
import { Runs, Start } from "./Runs";
import "./index.css";

function Brand() {
  return (
    <div className="brand flex h-16 items-center gap-2 border-b px-5 text-2xl font-bold tracking-tight">
      <RiStackFill className="size-7 shrink-0 text-primary" />
      Scrapio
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
  const runs = route === "#runs",
    title = runs ? "采集记录" : "资料库",
    last = history?.runs[0],
    active = isActive(last),
    activeLabel = last?.status === "waiting_age" ? "等待年龄确认" : "采集中";
  const refresh = () => reload((i) => i + 1);
  useEffect(() => {
    const change = () => {
      setRoute(location.hash);
      setMobile(false);
      window.scrollTo(0, 0);
    };
    addEventListener("hashchange", change);
    return () => removeEventListener("hashchange", change);
  }, []);
  useEffect(() => {
    document.title = title + " · Scrapio";
  }, [title]);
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
    async function load() {
      try {
        const h = await api<History>("/runs", undefined, ac.signal);
        setHistory(h);
        setError("");
        if (isActive(h.runs[0])) timer = window.setTimeout(load, 2000);
      } catch (e) {
        if (!ac.signal.aborted) setError(message(e));
      }
    }
    load();
    window.addEventListener("focus", refresh);
    return () => {
      ac.abort();
      clearTimeout(timer);
      window.removeEventListener("focus", refresh);
    };
  }, [runs, revision]);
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
        {[
          ["资料库", "#library"],
          ["采集记录", "#runs"],
        ].map(([text, href], i) => (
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
            {i ? <RiHistoryLine size={16} /> : <RiDatabase2Line size={16} />}
            {!small && text}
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
                    (active
                      ? "bg-primary"
                      : history?.configured
                        ? "bg-success"
                        : "bg-warning")
                  }
                />
                {!history
                  ? "读取中"
                  : active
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
          <div className="flex justify-between items-center mb-3">
            <h1>{title}</h1>
            {active && last ? (
              <Button
                variant={runs ? "destructive" : "default"}
                onClick={async () => {
                  if (!runs) {
                    location.hash = "runs";
                    return;
                  }
                  try {
                    await api("/runs/" + last.id + "/stop", {});
                    refresh();
                  } catch (e) {
                    setError(message(e));
                  }
                }}
              >
                {runs ? "停止采集" : "查看当前采集"}
              </Button>
            ) : (
              <Button onClick={() => setModal("new")}>
                <RiAddLine />
                发起采集
              </Button>
            )}
          </div>
          {error && (
            <div role="alert" className="text-destructive my-3">
              {error}{" "}
              <Button variant="link" onClick={refresh}>
                重新读取
              </Button>
            </div>
          )}
          {runs ? (
            <Runs history={history} />
          ) : (
            <>
              <div className="flex flex-wrap items-center gap-2 text-muted-foreground mb-6">
                {last ? (
                  <>
                    {active ? activeLabel : "最近采集"}{" "}
                    <time className="font-mono">{timestamp(last.started)}</time>
                    <span className="h-3 border-l mx-1" />
                    新增{" "}
                    <strong className="text-foreground font-mono">
                      {last.added}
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
                  "按编号、标题或演员查找已采集的资料。"
                )}
              </div>
              <Library
                route={route}
                version={last?.id + ":" + last?.added + ":" + last?.status}
                start={() => setModal("new")}
              />
            </>
          )}
        </main>
      </div>
      <Dialog
        open={!!modal}
        onOpenChange={(v) => {
          if (!v) setModal("");
        }}
      >
        <DialogContent>
          {modal === "new" ? (
            <Start
              configured={history?.configured}
              presets={history?.presets}
              close={() => setModal("")}
              started={() => {
                setModal("");
                location.hash = "runs";
                refresh();
              }}
            />
          ) : (
            <>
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
            </>
          )}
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
