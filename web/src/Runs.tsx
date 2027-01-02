import { Rows } from "./components/Loading";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { Badge } from "@/components/ui/badge";
import { success } from "@/components/ui/toast";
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
  profileProviders,
  type ProfileProvider,
  message,
  timestamp,
  type Catalog,
  type Run,
  type History,
} from "@/lib/api";

const labels: Record<string, string> = {
  queued: "排队中",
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
      {r.status === "running" && r.kind?.startsWith("profile_")
        ? "执行中"
        : labels[r.status]}
    </Badge>
  );
}
const triggers: Record<string, string> = {
  manual: "手动",
  recheck: "重新核对",
  auto_bind: "自动绑定",
  history: "历史补全",
  discovery: "新发现",
  change: "档案更新",
  candidates: "候选图片",
  maintenance: "立即维护",
  schedule: "定时",
};
const triggerLabel = (r: Run) => triggers[r.trigger] || r.trigger;

function AvatarFailure({
  detail,
  refresh,
  batchBusy,
}: {
  detail: string;
  refresh: () => void;
  batchBusy: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const [queued, setQueued] = useState(false);
  const [error, setError] = useState("");
  // Existing runs only have an ID followed by the error text.
  const match = /^#([1-9][0-9]*) · (.+)$/.exec(detail);
  const id = Number(match?.[1]);
  if (!match || !Number.isSafeInteger(id))
    return <p className="text-destructive">{detail}</p>;
  const [first, ...rest] = match[2].split(" · ");
  const named = ["AVBase", "JavDB", "Gfriends"].includes(rest[0]);
  return (
    <div className="border-t pt-3 grid gap-1">
      <div className="flex items-center justify-between gap-3">
        <a href={"#actors/" + id} className="text-link hover:underline">
          #{id}
          {named && " · " + first}
        </a>
        <Button
          size="sm"
          variant="outline"
          disabled={busy || queued || batchBusy}
          onClick={async () => {
            setBusy(true);
            setError("");
            try {
              await api("/actors/avatars", { scope: "selected", ids: [id] });
              setQueued(true);
              refresh();
            } catch (e) {
              setError(message(e));
            } finally {
              setBusy(false);
            }
          }}
        >
          {queued ? "已加入队列" : busy ? "提交中…" : "重试头像"}
        </Button>
      </div>
      <p className="text-destructive">{named ? rest.join(" · ") : match[2]}</p>
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

const isImage = (r: Run) =>
  r.kind === "avatar_backfill" || r.kind === "cover_backfill";
const canRetryImages = (r: Run) =>
  isImage(r) && r.source !== "gfriends" && r.failed > 0 && !!r.finished &&
  !isActive(r) && r.status !== "queued";
const isMaintenance = (r: Run) =>
  isImage(r) ||
  r.kind === "film_metadata" ||
  r.kind === "gfriends_sync" ||
  r.kind === "profile_sync" ||
  r.kind === "profile_translation" ||
  r.kind === "profile_maintenance" ||
  r.kind === "series_backfill" ||
  r.kind === "magnet_refresh" ||
  r.kind === "actor_backfill" ||
  r.kind === "actor_profile" ||
  r.kind === "actor_match";
function Counts({ run: r }: { run: Run }) {
  if (r.kind === "film_metadata" || r.kind === "gfriends_sync")
    return (
      <p>
        已检查 {r.page}　更新 {r.updated_items}　未变化 {r.duplicates}　跳过{" "}
        {r.skipped}　失败 {r.failed}
      </p>
    );
  if (isImage(r))
    return (
      <p>
        已检查 {r.page}　
        {r.trigger === "maintenance" || r.trigger === "schedule" ? (
          <>
            更新 {r.updated_items}　未变化 {r.duplicates}
          </>
        ) : (
          <>已保存 {r.updated_items} 张</>
        )}
        　跳过 {r.skipped}　失败 {r.failed}
      </p>
    );
  if (r.kind === "profile_translation")
    return (
      <p>
        已翻译 {r.translated || 0}　跳过 {r.skipped}　失败 {r.failed}
      </p>
    );
  if (r.kind === "profile_sync" || r.kind === "profile_maintenance") {
    const recheck = r.trigger === "recheck" || r.trigger === "auto_bind";
    return (
      <p>
        {recheck ? "已绑定" : "已同步"} {r.updated_items}
        <a
          className="mx-3 text-link hover:underline"
          href="#actors?pending_profile=1"
        >
          待确认 {r.pending_profiles}
        </a>
        {recheck ? "跳过" : "未匹配"} {r.skipped}　翻译 {r.translated || 0}　失败 {r.failed}
      </p>
    );
  }
  return (
    <p>
      {r.kind === "actor_match"
        ? "自动合并 " + r.updated_items + " 组"
        : r.kind === "actor_profile"
          ? "刷新 " + r.updated_items + " 份档案"
          : r.kind === "actor_backfill" || r.kind === "series_backfill"
            ? "补全 " + r.updated_items + " 条资料"
            : "新增 " +
              r.added +
              "　补充 " +
              (r.updated_items || 0) +
              "　新增链接 " +
              (r.added_links || 0) +
              "　重复 " +
              r.duplicates}
      　失败 {r.failed}
      {r.skipped > 0 && (
        <>
          　{r.kind === "series_backfill" ? "无新增关联" : "无有效链接"} {r.skipped}
        </>
      )}
      {r.category_mode === "auto" && (
        <span className="hint block mt-1">
          {r.kind !== "magnet_refresh" && (
            <>
              新增 LTX {r.added_ltx}　新增中字 {r.added_subtitles}　新增有码 {r.added_censored}　
            </>
          )}
          升级为中字 {r.upgraded}
        </span>
      )}
    </p>
  );
}
const duration = (r: Run) =>
  !r.started
    ? "—"
    : Math.max(
        0,
        Math.round(
          ((r.finished ? Date.parse(r.finished) : Date.now()) -
            Date.parse(r.started)) /
            1000,
        ),
      ) + " 秒";
export function Runs({
  loadError,
  history,
  catalog,
  route,
  refresh,
}: {
  loadError: boolean;
  history?: History;
  catalog: Catalog;
  route: string;
  refresh: () => void;
}) {
  const params = new URLSearchParams(route.split("?")[1]);
  const page = Number(params.get("page")) || 1;
  const pages = Math.max(1, Math.ceil((history?.total || 0) / 10));
  function change(k: string, v: string) {
    if (k !== "page") params.delete("page");
    if (v) params.set(k, v);
    else params.delete(k);
    location.hash = "runs?" + params;
  }
  const [error, warn] = useState("");
  const queued = history?.active?.filter((r) => r.status === "queued") || [];

  const [current, setCurrent] = useState<number>();
  const [retrying, setRetrying] = useState<number>();
  const [retried, setRetried] = useState<Record<number, number>>({});
  const [retryError, setRetryError] = useState<{ id: number; text: string }>();
  function retryButton(run: Run, compact = false) {
    if (!canRetryImages(run)) return null;
    const job = retried[run.id];
    return (
      <Button
        size="sm"
        variant={compact ? "link" : "outline"}
        className={compact ? "px-1 text-link" : ""}
        disabled={retrying !== undefined || !!job}
        onClick={async () => {
          setRetrying(run.id);
          setRetryError(undefined);
          try {
            const path = run.kind === "avatar_backfill" ? "/actors/avatars" : "/items/covers";
            const id = await api<number>(path, { scope: "failed_run", run_id: run.id });
            setRetried((prev) => ({ ...prev, [run.id]: id }));
            success("失败项已加入重试队列 #" + id);
            refresh();
          } catch (e) {
            setRetryError({ id: run.id, text: message(e) });
          } finally {
            setRetrying(undefined);
          }
        }}
      >
        {job
          ? "已入队 #" + job
          : retrying === run.id
            ? "提交中…"
            : compact ? "重试失败项" : "重试全部失败项"}
      </Button>
    );
  }
  const runs = history?.runs || [],
    active = history?.active?.find(isActive),
    r = runs.find((r) => r.id === current);
  return (
    <>
      <p className="text-muted-foreground mb-6">
        查看当前进度、排队任务和历史批次。
      </p>
      {active && (
        <div className="mb-8 p-5 bg-popover border border-l-[3px] border-l-primary grid gap-3">
          <div className="flex items-center gap-3">
            <Status run={active} />
            <strong>
              {active.task_name} ·{" "}
              {isMaintenance(active)
                ? active.page + " / " + active.max_pages + " 条"
                : "第 " + (active.page || 1) + " / " + active.max_pages + " 页"}
            </strong>
            <span className="ml-auto font-mono">{duration(active)}</span>
          </div>
          <progress
            className="w-full h-1 accent-primary"
            value={active.page}
            max={active.max_pages || 1}
          />
          {active.status === "waiting_age" && (
            <p role="status" className="text-warning">
              请在 CloakBrowser Manager
              中查看当前采集标签页。完成年龄确认后采集会自动继续，最多等待 3
              分钟。
            </p>
          )}
          <Counts run={active} />
        </div>
      )}
      {queued.length > 0 && (
        <section className="mb-8">
          <h2 className="mb-3">等待执行 · {queued.length}</h2>
          <div className="border divide-y bg-popover">
            {queued.map((r, i) => (
              <div key={r.id} className="flex gap-3 items-center px-4 py-2">
                <span className="hint">{i + 1}</span>
                <strong className="truncate">{r.task_name}</strong>
                <span className="hint hidden sm:block">
                  {r.category_name} · {timestamp(r.queued_at)}
                </span>
                <Button
                  className="ml-auto"
                  variant="ghost"
                  onClick={async () => {
                    try {
                      await api("/runs/" + r.id + "/stop", {});
                      refresh();
                    } catch (e) {
                      warn(message(e));
                    }
                  }}
                >
                  取消排队
                </Button>
              </div>
            ))}
          </div>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
        </section>
      )}
      <h2 className="mb-4">历史记录</h2>
      {retryError && !r && (
        <p role="alert" className="text-destructive mb-3">
          #{retryError.id} · {retryError.text}
        </p>
      )}
      <div className="flex flex-wrap gap-3 items-center mb-4">
        <select
          aria-label="筛选任务"
          value={params.get("task_id") || ""}
          onChange={(e) => change("task_id", e.target.value)}
        >
          <option value="">全部任务</option>
          {catalog.tasks.map((t) => (
            <option key={t.id} value={t.id}>
              {t.name}
            </option>
          ))}
        </select>
        <select
          aria-label="执行状态"
          value={params.get("status") || ""}
          onChange={(e) => change("status", e.target.value)}
        >
          <option value="">全部状态</option>
          {Object.entries(labels).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </select>
        <Input
          type="date"
          className="w-40"
          aria-label="开始日期"
          value={params.get("from") || ""}
          onChange={(e) => change("from", e.target.value)}
        />
        <Input
          type="date"
          className="w-40"
          aria-label="结束日期"
          value={params.get("until") || ""}
          onChange={(e) => change("until", e.target.value)}
        />
        {params.size > 0 && (
          <Button variant="link" onClick={() => (location.hash = "runs")}>
            重置
          </Button>
        )}
      </div>
      <div className="border bg-popover">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>入队时间</TableHead>
              <TableHead>任务 / 触发方式</TableHead>
              <TableHead>状态</TableHead>
              <TableHead className="text-right">新增 / 更新</TableHead>
              {["重复", "失败", "耗时"].map((s) => (
                <TableHead key={s} className="hidden md:table-cell text-right">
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
                    {timestamp(run.queued_at).slice(5, 10)}
                    <br />
                    {timestamp(run.queued_at).slice(11)}
                  </span>
                  <span className="hidden sm:inline">
                    {timestamp(run.queued_at)}
                  </span>
                </TableCell>
                <TableCell className="max-w-[25vw] truncate">
                  <div className="truncate">{run.task_name}</div>
                  <span className="hint">
                    {triggerLabel(run)} ·{" "}
                    {run.kind === "actor_match"
                      ? "身份匹配"
                      : run.kind === "actor_profile"
                        ? "档案刷新"
                        : isMaintenance(run)
                          ? "信息补全"
                          : run.category_name}
                  </span>
                </TableCell>
                <TableCell>
                  <Status run={run} />
                </TableCell>
                <TableCell className="text-right font-mono">
                  {isMaintenance(run)
                    ? run.updated_items + (run.translated || 0)
                    : run.added + " / " + (run.updated_items || 0)}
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
                  {retryButton(run, true)}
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
        {!history
          ? !loadError && <Rows />
          : !runs.length && (
              <p className="text-center p-12 text-muted-foreground">
                还没有采集记录
              </p>
            )}
      </div>
      <div className="flex items-center justify-end gap-3 py-3">
        <span className="mr-auto hint">
          {history && "共 " + history.total + " 条"}
        </span>
        <Button
          variant="outline"
          disabled={page <= 1}
          onClick={() => change("page", String(page - 1))}
        >
          上一页
        </Button>
        {page} / {pages}
        <Button
          variant="outline"
          disabled={page >= pages}
          onClick={() => change("page", String(page + 1))}
        >
          下一页
        </Button>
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
                <h2>{r.task_name}</h2>
                <p>
                  {(r.kind === "avatar_backfill"
                    ? r.source === "gfriends"
                      ? "Gfriends"
                      : "演员头像来源"
                    : r.kind === "profile_sync"
                      ? profileProviders[r.source as ProfileProvider]
                      : catalog.sources.find((s) => s.key === r.source)
                          ?.name) || r.source}{" "}
                  ·{" "}
                  {r.kind === "actor_match"
                    ? "身份匹配"
                    : r.kind === "actor_profile"
                      ? "档案刷新"
                      : isMaintenance(r)
                        ? "信息补全"
                        : r.category_name}{" "}
                  · {triggerLabel(r)}
                  {r.max_pages && !isMaintenance(r)
                    ? " · 最多 " + r.max_pages + " 页"
                    : ""}
                </p>
                <p>入队时间　{timestamp(r.queued_at)}</p>
                {r.kind && !isMaintenance(r) && (
                  <p>
                    入口类型　
                    {r.kind === "detail"
                      ? "单条详情"
                      : r.kind === "series"
                        ? "系列主页"
                        : r.kind === "actor"
                          ? "演员作品列表"
                          : "列表"}
                  </p>
                )}
                <p>
                  {timestamp(r.started || r.queued_at)} · {duration(r)}
                </p>
                <p className="font-mono">{r.entry}</p>
                <Counts run={r} />
                {canRetryImages(r) && (
                  <div className="grid justify-items-start gap-2">
                    {retryButton(r)}
                    <p className="hint">
                      仅重试本批次的失败项，跳过已补全、已入队、已锁定或暂停维护的记录。
                      {r.failed > r.errors.length && "下方仅显示部分失败明细。"}
                    </p>
                    {retryError?.id === r.id && (
                      <p role="alert" className="text-destructive">{retryError.text}</p>
                    )}
                  </div>
                )}
                {r.errors.map((v, i) =>
                  r.kind === "avatar_backfill" && r.source !== "gfriends" ? (
                    <AvatarFailure
                      key={r.id + "-" + i}
                      detail={v}
                      refresh={refresh}
                      batchBusy={retrying === r.id || !!retried[r.id]}
                    />
                  ) : (
                    <p key={i} className="text-destructive">
                      {v}
                    </p>
                  ),
                )}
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
