import { Rows } from "./components/Loading";
import { useEffect, useState } from "react";
import {
  RiMoreLine,
  RiPlayLine,
  RiRefreshLine,
  RiStopLine,
} from "@remixicon/react";
import { Menu } from "@base-ui/react/menu";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";
import { Input } from "@/components/ui/input";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  api,
  message,
  timestamp,
  type Catalog,
  type Task,
  type History,
} from "@/lib/api";
import { CategoryLabel } from "./Categories";
import { TaskEditor, scheduleName } from "./TaskEditor";

export function Tasks({
  retryCatalog,
  loadError,
  loading,
  catalog,
  history,
  refresh,
  route,
}: {
  retryCatalog: () => void;
  loadError: boolean;
  loading: boolean;
  catalog: Catalog;
  history?: History;
  refresh: () => void;
  route: string;
}) {
  const [query, search] = useState(""),
    [source, filter] = useState(""),
    [status, change] = useState(""),
    [category, select] = useState(
      Number(new URLSearchParams(route.split("?")[1]).get("category_id")) || 0,
    );
  useEffect(() => {
    select(
      Number(new URLSearchParams(route.split("?")[1]).get("category_id")) || 0,
    );
  }, [route]);
  const [error, warn] = useState(""),
    [editing, edit] = useState<Task>(),
    [deleting, remove] = useState<Task>(),
    [busy, pending] = useState(false);
  const rows = catalog.tasks.filter(
    (t) =>
      t.name.toLowerCase().includes(query.toLowerCase()) &&
      (!source || source === t.source) &&
      (!category ||
        (category === -1
          ? t.category_mode === "auto"
          : category === t.category_id)) &&
      (!status ||
        status ===
          (t.schedule_enabled ? "enabled" : t.cron ? "paused" : "manual")),
  );
  async function action(path: string, method = "POST", body?: object) {
    pending(true);
    warn("");
    try {
      await api(path, body, undefined, method);
      if (method === "DELETE" && deleting)
        success(`已删除任务「${deleting.name}」`);
      remove(undefined);
      refresh();
      if (path.endsWith("/run")) location.hash = "runs";
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  return (
    <>
      <p className="page-intro">
        管理采集入口和执行计划。多个任务按入队顺序依次执行。
      </p>
      <div className="flex gap-3 mb-4 flex-wrap">
        <Input
          className="sm:w-60"
          aria-label="搜索任务"
          placeholder="搜索任务名称"
          type="search"
          value={query}
          onChange={(e) => search(e.target.value)}
        />
        <select
          aria-label="采集源筛选"
          value={source}
          onChange={(e) => filter(e.target.value)}
        >
          <option value="">全部采集源</option>
          {catalog.sources.map((s) => (
            <option key={s.key} value={s.key}>
              {s.name}
            </option>
          ))}
        </select>
        <select
          aria-label="分类筛选"
          value={category}
          onChange={(e) => select(+e.target.value)}
        >
          <option value={0}>全部分类</option>
          {catalog.sources.some((s) => s.auto_category) && (
            <option value={-1}>自动分类</option>
          )}
          {catalog.categories.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
        <select
          aria-label="定时状态"
          value={status}
          onChange={(e) => change(e.target.value)}
        >
          <option value="">全部状态</option>
          <option value="manual">仅手动</option>
          <option value="enabled">定时已启用</option>
          <option value="paused">定时已暂停</option>
        </select>
        <Button
          className="ml-auto"
          variant="outline"
          size="icon"
          aria-label="刷新"
          onClick={() => {
            retryCatalog();
            refresh();
          }}
        >
          <RiRefreshLine />
        </Button>
      </div>
      {history && !history.configured && (
        <p className="mb-4 text-warning">
          请在服务端配置远程浏览器后再执行任务。
        </p>
      )}
      {error && !deleting && (
        <p role="alert" className="text-destructive mb-3">
          {error}
        </p>
      )}
      <div className="border bg-popover">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>任务名称 / 采集源</TableHead>
              <TableHead className="hidden md:table-cell">分类</TableHead>
              <TableHead className="hidden sm:table-cell">
                执行周期 · 上海时间
              </TableHead>
              <TableHead className="hidden xl:table-cell">最近入队</TableHead>
              <TableHead>状态</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((t) => {
              const run = history?.active.find((r) => r.task_id === t.id);
              const path = "/tasks/" + t.id;
              const cat = catalog.categories.find(
                (c) => c.id === t.category_id,
              );
              const stop = run?.status === "queued" ? "取消排队" : "停止执行";
              return (
                <TableRow key={t.id}>
                  <TableCell className="max-w-[38vw] md:max-w-64">
                    <button
                      className="block truncate text-link font-medium max-w-full"
                      onClick={() => edit(t)}
                    >
                      {t.name}
                    </button>
                    <div className="hint truncate" title={t.entry_url}>
                      {catalog.sources.find((s) => s.key === t.source)?.name ||
                        t.source}{" "}
                      · {t.max_pages} 页 · {t.entry_url}
                    </div>
                    <div className="md:hidden hint truncate">
                      {t.category_mode === "auto" ? "自动分类" : cat?.name}{" "}
                      <span className="sm:hidden">{scheduleName(t.cron)}</span>
                    </div>
                  </TableCell>
                  <TableCell className="hidden md:table-cell max-w-40">
                    {t.category_mode === "auto" ? (
                      <span className="text-link">自动分类</span>
                    ) : (
                      <CategoryLabel category={cat} />
                    )}
                  </TableCell>
                  <TableCell className="hidden sm:table-cell">
                    <div className="truncate max-w-48" title={t.cron}>
                      {scheduleName(t.cron)}
                    </div>
                    {t.next_run && (
                      <div className="hint">下次 {timestamp(t.next_run)}</div>
                    )}
                  </TableCell>
                  <TableCell className="hidden xl:table-cell font-mono text-xs">
                    {t.last_run ? timestamp(t.last_run) : "—"}
                  </TableCell>
                  <TableCell>
                    <span
                      className={
                        run
                          ? "text-link"
                          : t.schedule_enabled
                            ? "text-success"
                            : "text-muted-foreground"
                      }
                    >
                      {run
                        ? run.status === "queued"
                          ? "排队中"
                          : run.status === "waiting_age"
                            ? "待确认"
                            : "运行中"
                        : t.schedule_enabled
                          ? "已启用"
                          : t.cron
                            ? "已暂停"
                            : "仅手动"}
                    </span>
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      title={run ? stop : "立即执行"}
                      aria-label={run ? stop : "立即执行"}
                      disabled={busy || (!run && !history?.configured)}
                      onClick={() =>
                        action(
                          run ? "/runs/" + run.id + "/stop" : path + "/run",
                        )
                      }
                    >
                      {run ? (
                        <RiStopLine className="text-destructive" />
                      ) : (
                        <RiPlayLine className="text-link" />
                      )}
                    </Button>
                    <Menu.Root>
                      <Menu.Trigger
                        className="size-9 inline-grid place-items-center hover:bg-muted align-middle"
                        aria-label={"管理 " + t.name}
                      >
                        <RiMoreLine size={17} />
                      </Menu.Trigger>
                      <Menu.Portal>
                        <Menu.Positioner
                          align="end"
                          sideOffset={4}
                          className="z-40"
                        >
                          <Menu.Popup className="bg-popover border shadow-lg p-1 min-w-36">
                            <Menu.Item onClick={() => edit(t)}>
                              编辑任务
                            </Menu.Item>
                            <Menu.Item
                              onClick={() =>
                                edit({
                                  ...t,
                                  id: 0,
                                  name: t.name + " · 副本",
                                  schedule_enabled: false,
                                })
                              }
                            >
                              复制任务
                            </Menu.Item>
                            <Menu.Item
                              onClick={() =>
                                (location.hash = "runs?task_id=" + t.id)
                              }
                            >
                              执行记录
                            </Menu.Item>
                            <Menu.Item
                              onClick={() =>
                                (location.hash = "library?task_id=" + t.id)
                              }
                            >
                              查看资料
                            </Menu.Item>
                            {t.cron && (
                              <Menu.Item
                                onClick={() =>
                                  action(path + "/schedule", "PATCH", {
                                    schedule_enabled: !t.schedule_enabled,
                                  })
                                }
                              >
                                {t.schedule_enabled ? "暂停定时" : "启用定时"}
                              </Menu.Item>
                            )}
                            <Menu.Item
                              className="border-t text-destructive"
                              disabled={!!run}
                              onClick={() => {
                                warn("");
                                remove(t);
                              }}
                            >
                              删除任务
                            </Menu.Item>
                          </Menu.Popup>
                        </Menu.Positioner>
                      </Menu.Portal>
                    </Menu.Root>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
        {loading && <Rows />}
        {!loading && !loadError && rows.length === 0 && (
          <div className="text-center py-14 text-muted-foreground">
            {catalog.tasks.length ? "没有匹配的任务" : "还没有采集任务"}
          </div>
        )}
        <div className="border-t py-3 px-4 text-muted-foreground">
          {!loading && !loadError && "共 " + rows.length + " 个任务"}
        </div>
      </div>
      {editing && (
        <TaskEditor
          task={editing}
          temporary={false}
          catalog={catalog}
          configured={!!history?.configured}
          refresh={refresh}
          close={() => edit(undefined)}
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
            <DialogTitle>删除任务</DialogTitle>
            <p className="p-6 break-all">
              确认删除「{deleting.name}」？历史记录与已采集的资料会保留。
            </p>
            {error && (
              <p role="alert" className="px-6 pb-4 text-destructive">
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
                onClick={() => action("/tasks/" + deleting.id, "DELETE")}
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
