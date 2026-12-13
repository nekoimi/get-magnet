import { useEffect, useRef, useState } from "react";
import {
  RiArrowDownLine,
  RiArrowDownSLine,
  RiArrowLeftSLine,
  RiArrowRightSLine,
  RiCalendarLine,
  RiDownload2Line,
  RiFileCopyLine,
  RiSearchLine,
  RiExternalLinkLine,
  RiCloseLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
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
  download,
  type Filter,
  type Item,
} from "@/lib/api";
type Result = { items: Item[]; total: number };
const empty: Filter = { q: "", from: "", until: "", run: 0 };
function initial(route: string) {
  const p = new URLSearchParams(route.split("?")[1]);
  return {
    q: p.get("q") || "",
    from: p.get("from") || "",
    until: p.get("until") || "",
    run: Number(p.get("run")) || 0,
    page: Math.max(1, Number(p.get("page")) || 1),
    size: [20, 50].includes(Number(p.get("size"))) ? Number(p.get("size")) : 10,
  };
}
export function Library({
  route,
  version,
  start,
}: {
  route: string;
  version: string;
  start: () => void;
}) {
  const [query, set] = useState(() => initial(route)),
    [result, setResult] = useState<Result>(),
    [error, setError] = useState(""),
    [tick, retry] = useState(0);
  const [selected, select] = useState<number[]>([]),
    [item, details] = useState<Item>(),
    [modal, show] = useState(""),
    [issue, warn] = useState(""),
    [busy, pending] = useState(false);
  const [notice, say] = useState(""),
    [fallback, manual] = useState("");
  const search = useRef<HTMLInputElement>(null);
  const { page, size, ...filter } = query;
  const rows = result?.items || [],
    total = result?.total || 0,
    max = Math.max(1, Math.ceil(total / size));
  const chosen = rows.filter((it) => selected.includes(it.id));
  function change(patch: Partial<typeof query>) {
    set((prev) => ({ ...prev, page: 1, ...patch }));
    select([]);
    setResult(undefined);
  }
  useEffect(() => {
    change(initial(route));
  }, [route]);
  useEffect(() => {
    const params = new URLSearchParams();
    for (const [k, v] of Object.entries(query)) {
      if (v) params.set(k, String(v));
    }
    if (location.hash !== "#runs") {
      history.replaceState(null, "", "#library?" + params);
    }
    const a = new AbortController();
    setError("");
    const timer = setTimeout(() => {
      api<Result>("/items?" + params, undefined, a.signal)
        .then((r) => {
          if (a.signal.aborted) return;
          if (page > 1 && !r.items.length) change({ page: 1 });
          else {
            setResult(r);
            select((prev) =>
              prev.filter((id) => r.items.some((it) => it.id === id)),
            );
          }
        })
        .catch((e) => {
          if (!a.signal.aborted) setError(message(e));
        });
    }, 200);
    return () => {
      a.abort();
      clearTimeout(timer);
    };
  }, [query, version, tick]);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (
        e.key === "/" &&
        !item &&
        !modal &&
        !e.defaultPrevented &&
        !e.ctrlKey &&
        !e.metaKey &&
        !e.altKey &&
        !document.querySelector('[role="dialog"]') &&
        !(
          e.target instanceof HTMLElement &&
          e.target.closest("input, textarea, select, [contenteditable=true]")
        )
      ) {
        e.preventDefault();
        search.current?.focus();
      }
    };
    addEventListener("keydown", key);
    return () => removeEventListener("keydown", key);
  }, [modal, item]);
  useEffect(() => {
    if (notice) {
      const timer = setTimeout(() => say(""), 2200);
      return () => clearTimeout(timer);
    }
  }, [notice]);
  async function copy(lines: string[]) {
    const value = lines.join("\n");
    try {
      await navigator.clipboard.writeText(value);
      say("已复制 " + lines.length + " 条链接");
    } catch {
      manual(value);
      show("manual");
    }
  }
  const toast = notice && (
    <div
      role="status"
      className="fixed bottom-6 right-6 bg-foreground text-background px-5 py-3 z-50"
    >
      {notice}
    </div>
  );
  const filtered = !!(filter.q || filter.from || filter.until || filter.run);
  function open(name: string) {
    warn("");
    show(name);
  }
  return (
    <>
      {filter.run > 0 && (
        <div className="mb-4 text-sm">
          采集 #{filter.run} 新增的资料{" "}
          <Button variant="link" onClick={() => change(empty)}>
            查看全部
          </Button>
        </div>
      )}
      <div className="flex flex-wrap gap-3 mb-4 items-center">
        <div className="relative w-full sm:w-[300px] xl:w-[348px]">
          <RiSearchLine
            size={17}
            className="absolute top-3 left-3 text-muted-foreground"
          />
          <Input
            ref={search}
            className="pl-10"
            type="search"
            placeholder="搜索编号、标题或演员"
            aria-label="搜索资料"
            value={filter.q}
            onChange={(e) => change({ q: e.target.value })}
          />
          {!filter.q && (
            <kbd className="absolute top-2.5 right-3 border text-xs px-1.5 text-muted-foreground pointer-events-none">
              /
            </kbd>
          )}
        </div>
        <Button
          variant="outline"
          onClick={() => open("dates")}
          className={
            filter.from || filter.until ? "text-link border-primary" : ""
          }
        >
          <RiCalendarLine />
          {filter.from || filter.until
            ? [filter.from || "不限", filter.until || "不限"].join(" – ")
            : "采集日期"}
          <RiArrowDownSLine />
        </Button>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {chosen.length > 0 && (
            <>
              <Button
                variant="link"
                className="px-1"
                onClick={() => select([])}
              >
                已选 {chosen.length} 条<RiCloseLine />
              </Button>
              <Button
                variant="outline"
                onClick={() => copy(chosen.map((it) => it.links[0]))}
              >
                <RiFileCopyLine />
                复制优选
              </Button>
            </>
          )}
          <Button
            variant="outline"
            disabled={!total || !!error}
            onClick={() => open("export")}
          >
            <RiDownload2Line />
            {chosen.length ? "导出所选" : "导出"}
            <RiArrowDownSLine />
          </Button>
        </div>
      </div>
      {error && (
        <p role="alert" className="text-destructive mb-4">
          {error} {result && " · 当前显示上次结果"}
          <Button variant="link" onClick={() => retry(tick + 1)}>
            重新读取
          </Button>
        </p>
      )}
      <div className="bg-popover border">
        {!result ? (
          <p className="py-14 text-center text-muted-foreground">
            {error ? "读取失败" : "正在读取…"}
          </p>
        ) : !total ? (
          <div className="grid justify-items-center gap-4 py-20">
            <RiSearchLine size={28} className="text-muted-foreground" />
            <h3>{filtered ? "没有匹配的资料" : "资料库为空"}</h3>
            <Button
              variant="outline"
              onClick={() => (filtered ? change(empty) : start())}
            >
              {filtered ? "清空筛选" : "发起采集"}
            </Button>
          </div>
        ) : (
          <>
            <Table className="table-fixed">
              <TableHeader>
                <TableRow>
                  <TableHead className="w-9 sm:w-12">
                    <Checkbox
                      aria-label="全选本页"
                      checked={chosen.length === rows.length}
                      indeterminate={
                        chosen.length > 0 && chosen.length !== rows.length
                      }
                      onCheckedChange={(v) =>
                        select(v ? rows.map((it) => it.id) : [])
                      }
                    />
                  </TableHead>
                  <TableHead className="hidden md:table-cell w-[15%]">
                    编号
                  </TableHead>
                  <TableHead>标题</TableHead>
                  <TableHead className="hidden xl:table-cell w-[13%]">
                    演员
                  </TableHead>
                  <TableHead className="hidden md:table-cell w-22 text-right">
                    链接数
                  </TableHead>
                  <TableHead className="hidden min-[1100px]:table-cell w-48">
                    采集时间 <RiArrowDownLine size={15} className="inline" />
                  </TableHead>
                  <TableHead className="w-20 sm:w-26">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((it) => (
                  <TableRow
                    key={it.id}
                    data-state={selected.includes(it.id) ? "selected" : ""}
                  >
                    <TableCell>
                      <Checkbox
                        aria-label={"选择 " + it.number}
                        checked={selected.includes(it.id)}
                        onCheckedChange={(v) =>
                          select(
                            v
                              ? [...selected, it.id]
                              : selected.filter((id) => id !== it.id),
                          )
                        }
                      />
                    </TableCell>
                    <TableCell className="hidden md:table-cell">
                      <button
                        className="block truncate max-w-full text-link text-[13px] font-mono font-semibold hover:underline"
                        onClick={() => details(it)}
                        title={it.number}
                      >
                        {it.number}
                      </button>
                    </TableCell>
                    <TableCell>
                      <button
                        className="w-full text-left block truncate hover:text-link"
                        title={it.title}
                        onClick={() => details(it)}
                      >
                        <span className="block md:hidden font-mono text-link text-xs">
                          {it.number}
                        </span>
                        {it.title}
                      </button>
                    </TableCell>
                    <TableCell
                      className="hidden xl:table-cell truncate"
                      title={it.actors}
                    >
                      {it.actors || "—"}
                    </TableCell>
                    <TableCell className="hidden md:table-cell text-right font-mono">
                      {it.links.length}
                    </TableCell>
                    <TableCell className="hidden min-[1100px]:table-cell text-[13px] font-mono">
                      {timestamp(it.created)}
                    </TableCell>
                    <TableCell>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="px-1"
                        onClick={() => copy([it.links[0]])}
                        title="复制优选链接"
                      >
                        <RiFileCopyLine />
                        复制
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <div className="border-t flex items-center flex-wrap gap-2 px-3 py-2 text-muted-foreground">
              <span>共 {total} 条</span>
              <select
                aria-label="每页条数"
                value={size}
                onChange={(e) => change({ size: +e.target.value })}
                className="ml-auto px-1 text-xs"
              >
                {[10, 20, 50].map((n) => (
                  <option key={n} value={n}>
                    {n} 条 / 页
                  </option>
                ))}
              </select>
              <Button
                variant="outline"
                size="icon"
                aria-label="上一页"
                disabled={page === 1}
                onClick={() => change({ page: page - 1 })}
              >
                <RiArrowLeftSLine />
              </Button>
              <span className="font-mono">
                {page} / {max}
              </span>
              <Button
                variant="outline"
                size="icon"
                aria-label="下一页"
                disabled={page >= max}
                onClick={() => change({ page: page + 1 })}
              >
                <RiArrowRightSLine />
              </Button>
            </div>
          </>
        )}
      </div>
      <Sheet
        open={!!item}
        onOpenChange={(v) => {
          if (!v) details(undefined);
        }}
      >
        <SheetContent>
          {item && (
            <>
              <SheetTitle>资料详情</SheetTitle>
              <div className="flex-1 overflow-auto p-6 space-y-4 break-words">
                <span className="font-mono text-link">{item.number}</span>
                <h2>{item.title}</h2>
                <p>演员　　　{item.actors || "—"}</p>
                <p>
                  来源　　　
                  <a
                    className="text-link"
                    href={item.url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    {item.origin}{" "}
                    <RiExternalLinkLine size={14} className="inline" />
                  </a>
                </p>
                <p>
                  采集时间　
                  <time className="font-mono">{timestamp(item.created)}</time>
                </p>
                <div className="flex items-center justify-between">
                  <strong>磁力链接 ({item.links.length})</strong>
                  <Button variant="ghost" onClick={() => copy(item.links)}>
                    <RiFileCopyLine />
                    复制全部
                  </Button>
                </div>
                {item.links.map((link, i) => (
                  <div key={link} className="border-t pt-2">
                    <div className="flex items-center justify-between">
                      {i === 0 ? "优选链接" : "链接 " + (i + 1)}
                      <Button variant="ghost" onClick={() => copy([link])}>
                        <RiFileCopyLine />
                        复制
                      </Button>
                    </div>
                    <p className="font-mono text-[13px] break-all select-all text-muted-foreground">
                      {link}
                    </p>
                  </div>
                ))}
              </div>
              <div className="flex gap-3 justify-end p-5 border-t">
                <Button variant="outline" onClick={() => details(undefined)}>
                  关闭
                </Button>
                <Button onClick={() => copy([item.links[0]])}>复制优选</Button>
              </div>
              {toast}
            </>
          )}
        </SheetContent>
      </Sheet>
      {!item && toast}
      <Dialog
        open={!!modal}
        onOpenChange={(v) => {
          if (!v && !busy) show("");
        }}
      >
        <DialogContent>
          <DialogTitle>
            {
              { dates: "采集日期", export: "导出资料", manual: "手动复制" }[
                modal
              ]
            }
          </DialogTitle>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              if (modal === "dates") {
                const from = String(form.get("from")),
                  until = String(form.get("until"));
                if (from && until && from > until) {
                  warn("结束日期不能早于开始日期");
                  return;
                }
                change({ from, until });
              }
              if (modal === "export") {
                pending(true);
                try {
                  await download(
                    filter,
                    chosen.map((it) => it.id),
                    String(form.get("format")),
                  );
                } catch (e) {
                  warn(message(e));
                  return;
                } finally {
                  pending(false);
                }
              }
              show("");
            }}
          >
            <div className="p-6 grid gap-4">
              {modal === "dates" ? (
                <>
                  <label>
                    开始日期
                    <Input type="date" name="from" defaultValue={filter.from} />
                  </label>
                  <label>
                    结束日期
                    <Input
                      type="date"
                      name="until"
                      defaultValue={filter.until}
                    />
                  </label>
                </>
              ) : modal === "export" ? (
                <>
                  <p>
                    {chosen.length
                      ? "已选择 " + chosen.length + " 条资料"
                      : "全部匹配的 " +
                        total +
                        " 条资料" +
                        (total > size ? "，包含其他分页" : "")}
                  </p>
                  <label>
                    <input
                      type="radio"
                      name="format"
                      value="csv"
                      defaultChecked
                    />
                    　CSV · 全部字段和候选链接
                  </label>
                  <label>
                    <input type="radio" name="format" value="txt" />
                    　TXT · 每行一条优选链接
                  </label>
                </>
              ) : (
                <textarea
                  className="border p-2 min-h-32"
                  readOnly
                  autoFocus
                  onFocus={(e) => e.target.select()}
                  value={fallback}
                />
              )}
              {issue && (
                <p role="alert" className="text-destructive">
                  {issue}
                </p>
              )}
            </div>
            <div className="p-5 flex gap-2 justify-end border-t">
              {modal === "dates" && (
                <Button
                  variant="link"
                  type="button"
                  className="mr-auto px-1"
                  onClick={() => {
                    change({ from: "", until: "" });
                    show("");
                  }}
                >
                  清除日期
                </Button>
              )}
              {modal !== "manual" && (
                <Button
                  variant="outline"
                  type="button"
                  disabled={busy}
                  onClick={() => show("")}
                >
                  取消
                </Button>
              )}
              <Button type="submit" disabled={busy}>
                {modal === "dates"
                  ? "应用"
                  : modal === "export"
                    ? busy
                      ? "正在导出…"
                      : "确认导出"
                    : "完成"}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
