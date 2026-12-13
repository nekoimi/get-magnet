import { useState } from "react";
import { RiPlayLine } from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DialogTitle } from "@/components/ui/dialog";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { Badge } from "@/components/ui/badge";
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
  isActive,
  message,
  timestamp,
  type Run,
  type History,
} from "@/lib/api";

export function Start({
  close,
  started,
  configured,
  presets = [],
}: {
  close: () => void;
  started: () => void;
  configured?: boolean;
  presets?: string[];
}) {
  const [url, setUrl] = useState(""),
    [pages, setPages] = useState(3),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const detail = url.includes("/v/");
  return (
    <>
      <DialogTitle>发起采集</DialogTitle>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          try {
            await api("/runs", { url: url.trim(), pages: detail ? 1 : pages });
            started();
          } catch (e) {
            setError(message(e));
          } finally {
            setBusy(false);
          }
        }}
      >
        <div className="p-6 grid gap-5">
          <div className="grid gap-2">
            <div className="flex items-center justify-between gap-2">
              <label htmlFor="entry">JavDB 地址</label>
              <div className="flex gap-3">
                {presets.map((value, i) => (
                  <button
                    key={value}
                    type="button"
                    title={value}
                    className="text-link hover:underline"
                    onClick={() => {
                      setUrl(value);
                      setError("");
                    }}
                  >
                    {i === 0 ? "默认列表" : "备用列表"}
                  </button>
                ))}
              </div>
            </div>
            <Input
              id="entry"
              type="url"
              autoFocus
              value={url}
              onChange={(e) => {
                setUrl(e.target.value);
                setError("");
              }}
              placeholder="留空使用默认列表"
            />
            <span className="text-muted-foreground text-xs">
              {detail
                ? "已识别为单条详情"
                : "支持 /censored 列表和 /v/ 详情地址。"}
            </span>
          </div>
          {!detail && (
            <label className="grid gap-2">
              最多采集页数
              <select value={pages} onChange={(e) => setPages(+e.target.value)}>
                {[1, 2, 3, 4, 5, 10, 20].map((n) => (
                  <option key={n} value={n}>
                    {n} 页
                  </option>
                ))}
              </select>
            </label>
          )}
          {configured === false && (
            <p className="text-warning">
              请先在服务端配置浏览器管理器和 Profile，然后重启服务。
            </p>
          )}
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-3 p-5 border-t">
          <Button type="button" variant="outline" onClick={close}>
            取消
          </Button>
          <Button type="submit" disabled={busy || !configured}>
            <RiPlayLine />
            {busy ? "正在提交…" : "开始采集"}
          </Button>
        </div>
      </form>
    </>
  );
}
const labels: Record<string, string> = {
  running: "正在采集",
  waiting_age: "等待年龄确认",
  completed: "已完成",
  failed: "失败",
  partial: "部分失败",
  manual: "需人工处理",
  stopped: "已停止",
  interrupted: "已中断",
};
function Status({ run: r }: { run: Run }) {
  return (
    <Badge
      className={
        "font-mono text-xs px-2 py-1 h-auto border-none " +
        (r.status === "completed"
          ? "text-success bg-success/10"
          : r.status === "failed"
            ? "text-destructive bg-destructive/10"
            : r.status === "running"
              ? "text-link bg-selection"
              : "text-warning bg-warning/10")
      }
    >
      <span className="size-1.5 bg-current" />
      {labels[r.status]}
    </Badge>
  );
}
const duration = (r: Run) =>
  Math.max(
    0,
    Math.round(
      ((r.finished ? Date.parse(r.finished) : Date.now()) -
        Date.parse(r.started)) /
        1000,
    ),
  ) + " 秒";
export function Runs({ history }: { history?: History }) {
  const [current, setCurrent] = useState<number>();
  const runs = history?.runs || [],
    active = runs.find(isActive),
    r = runs.find((r) => r.id === current);
  return (
    <>
      <p className="text-muted-foreground mb-6">
        查看最近 100 次采集的进度、结果和失败原因。
      </p>
      {active && (
        <div className="mb-8 p-5 bg-popover border border-l-[3px] border-l-primary grid gap-3">
          <div className="flex items-center gap-3">
            <Status run={active} />
            <strong>JavDB · 第 {active.page || 1} 页</strong>
            <span className="ml-auto font-mono">{duration(active)}</span>
          </div>
          {active.status === "waiting_age" && (
            <p role="status" className="text-warning">
              请在 CloakBrowser Manager
              中查看当前采集标签页。完成年龄确认后采集会自动继续，最多等待 3
              分钟。
            </p>
          )}
          <strong>
            已处理 {active.added + active.duplicates + active.failed} 条
          </strong>
          <p>
            新增 {active.added}　重复 {active.duplicates}　失败 {active.failed}
          </p>
        </div>
      )}
      <h2 className="mb-4">历史记录</h2>
      <div className="border bg-popover">
        {!history || !runs.length ? (
          <p className="text-center p-12 text-muted-foreground">
            {history ? "还没有采集记录" : "正在读取…"}
          </p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>开始时间</TableHead>
                <TableHead className="hidden md:table-cell">入口</TableHead>
                <TableHead>状态</TableHead>
                <TableHead className="text-right">新增</TableHead>
                {["重复", "失败", "耗时"].map((s) => (
                  <TableHead
                    key={s}
                    className="hidden md:table-cell text-right"
                  >
                    {s}
                  </TableHead>
                ))}
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {runs.map((run) => (
                <TableRow key={run.id}>
                  <TableCell className="font-mono text-xs">
                    <span className="sm:hidden">
                      {timestamp(run.started).slice(5, 10)}
                      <br />
                      {timestamp(run.started).slice(11)}
                    </span>
                    <span className="hidden sm:inline">
                      {timestamp(run.started)}
                    </span>
                  </TableCell>
                  <TableCell className="hidden md:table-cell">
                    {run.trigger === "manual" ? "手动" : "定时"} ·{" "}
                    {run.entry.includes("/v/") ? "详情" : "列表"}
                  </TableCell>
                  <TableCell>
                    <Status run={run} />
                  </TableCell>
                  <TableCell className="text-right font-mono">
                    {run.added}
                  </TableCell>
                  {[run.duplicates, run.failed, duration(run)].map((v, i) => (
                    <TableCell
                      key={i}
                      className="hidden md:table-cell text-right font-mono"
                    >
                      {v}
                    </TableCell>
                  ))}
                  <TableCell className="text-right">
                    <Button
                      variant="link"
                      className="px-1 text-link"
                      onClick={() => setCurrent(run.id)}
                    >
                      详情
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </div>
      <Sheet
        open={!!r}
        onOpenChange={(v) => {
          if (!v) setCurrent(undefined);
        }}
      >
        <SheetContent>
          {r && (
            <>
              <SheetTitle>采集记录 #{r.id}</SheetTitle>
              <div className="p-6 space-y-5 overflow-auto break-all">
                <Status run={r} />
                <p>
                  {timestamp(r.started)} · {duration(r)}
                </p>
                <p className="font-mono">{r.entry}</p>
                <p>
                  新增 {r.added}　重复 {r.duplicates}　失败 {r.failed}
                </p>
                {r.errors.map((v, i) => (
                  <p key={i} className="text-destructive">
                    {v}
                  </p>
                ))}
                {r.added > 0 && (
                  <Button
                    onClick={() => (location.hash = "library?run=" + r.id)}
                  >
                    查看本次新增
                  </Button>
                )}
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>
    </>
  );
}
