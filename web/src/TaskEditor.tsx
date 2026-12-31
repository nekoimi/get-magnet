import { useEffect, useState } from "react";
import { RiAddLine } from "@remixicon/react";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { api, message, timestamp, type Task, type Catalog } from "@/lib/api";
import { CategoryEditor } from "./Categories";

const presets = [
  ["每小时", "0 * * * *"],
  ["每 6 小时", "0 */6 * * *"],
  ["每 12 小时", "0 */12 * * *"],
  ["每天 03:00 和 14:00", "0 3,14 * * *"],
  ["每周一 03:00", "0 3 * * 1"],
];
const daily = /^(\d{1,2}) (\d{1,2}) \* \* \*$/;
export function scheduleName(cron: string) {
  if (!cron) return "仅手动";
  const parts = daily.exec(cron);
  return parts
    ? "每天 " + parts[2].padStart(2, "0") + ":" + parts[1].padStart(2, "0")
    : presets.find((p) => p[1] === cron)?.[0] || cron;
}
export function Schedule({
  task,
  set,
}: {
  task: Pick<Task, "cron" | "schedule_enabled">;
  set: (patch: Partial<Pick<Task, "cron" | "schedule_enabled">>) => void;
}) {
  const [mode, choose] = useState(
    !task.cron || daily.test(task.cron)
      ? "daily"
      : presets.some((p) => p[1] === task.cron)
        ? task.cron
        : "custom",
  );
  const [info, preview] = useState(""),
    [error, warn] = useState("");
  useEffect(() => {
    preview("");
    warn("");
    if (!task.schedule_enabled || !task.cron) return;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      api<string[]>(
        "/tasks/cron-preview",
        { cron: task.cron },
        controller.signal,
      )
        .then((times) => preview(times.map(timestamp).join("  ·  ")))
        .catch((e) => {
          if (!controller.signal.aborted) warn(message(e));
        });
    }, 250);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [task.cron, task.schedule_enabled]);
  return (
    <section className="grid gap-4 border-t pt-5">
      <div className="flex justify-between items-center">
        <strong>定时执行</strong>
        <button
          type="button"
          className="toggle"
          role="switch"
          aria-label="定时执行"
          aria-checked={task.schedule_enabled}
          onClick={() =>
            set({
              schedule_enabled: !task.schedule_enabled,
              cron: task.cron || "0 3 * * *",
            })
          }
        >
          <span />
        </button>
      </div>
      {task.schedule_enabled ? (
        <>
          <label className="field">
            执行周期
            <select
              value={mode}
              onChange={(e) => {
                const v = e.target.value;
                choose(v);
                set({
                  cron:
                    v === "daily"
                      ? "0 3 * * *"
                      : v === "custom"
                        ? task.cron
                        : v,
                });
              }}
            >
              <option value="daily">每天</option>
              {presets.map(([k, v]) => (
                <option key={v} value={v}>
                  {k}
                </option>
              ))}
              <option value="custom">自定义 Cron</option>
            </select>
          </label>
          {mode === "daily" && (
            <label className="field">
              执行时间
              <Input
                required
                type="time"
                value={scheduleName(task.cron).slice(3)}
                onChange={(e) => {
                  const [h, m] = e.target.value.split(":");
                  set({ cron: e.target.value ? +m + " " + +h + " * * *" : "" });
                }}
              />
            </label>
          )}
          {mode === "custom" && (
            <label className="field">
              Cron 表达式
              <Input
                required
                className="font-mono"
                placeholder="分 时 日 月 星期"
                value={task.cron}
                onChange={(e) => set({ cron: e.target.value })}
              />
            </label>
          )}
          <div className="bg-muted px-4 py-3">
            <div className="hint">未来三次执行 · 上海时间</div>
            <div className="text-xs font-mono mt-1 leading-6">
              {info || <span className="text-destructive">{error}</span>}
            </div>
          </div>
        </>
      ) : (
        <div className="hint">
          {task.cron ? (
            <span>
              已暂停 · {scheduleName(task.cron)}{" "}
              <button
                type="button"
                className="text-link ml-2"
                onClick={() => {
                  set({ cron: "" });
                  choose("daily");
                }}
              >
                清除周期
              </button>
            </span>
          ) : (
            "仅手动执行"
          )}
        </div>
      )}
    </section>
  );
}

export function TaskEditor({
  task,
  temporary,
  catalog,
  configured,
  close,
  refresh,
  onSaved,
}: {
  task?: Task;
  temporary: boolean;
  catalog: Catalog;
  configured: boolean;
  close: () => void;
  refresh: () => void;
  onSaved?: () => void;
}) {
  const [t, update] = useState<Task>(
    task || {
      id: 0,
      name: "",
      source: catalog.sources[0]?.key || "",
      category_id: 0,
      entry_url: "",
      max_pages: 3,
      remark: "",
      schedule_enabled: false,
      cron: "",
    },
  );
  const autoCapable = catalog.sources.find(
    (s) => s.key === t.source,
  )?.auto_category;
  const mode =
    autoCapable &&
    (t.category_mode ?? (t.category_id ? "fixed" : "auto")) === "auto"
      ? "auto"
      : "fixed";
  const set = (patch: Partial<Task>) =>
    update((prev) => ({ ...prev, ...patch }));
  const [busy, pending] = useState(false),
    [error, warn] = useState(""),
    [kind, identify] = useState(""),
    [issue, invalid] = useState(""),
    [creating, add] = useState(false);
  useEffect(() => {
    identify("");
    invalid("");
    if (!t.entry_url.trim() || !t.source) return;
    const ac = new AbortController();
    const timer = setTimeout(() => {
      api<{ kind: string }>(
        "/sources/" + t.source + "/validate",
        { url: t.entry_url.trim() },
        ac.signal,
      )
        .then((res) => {
          if (!ac.signal.aborted) identify(res.kind);
        })
        .catch((e) => {
          if (!ac.signal.aborted) invalid(message(e));
        });
    }, 250);
    return () => {
      clearTimeout(timer);
      ac.abort();
    };
  }, [t.entry_url, t.source]);
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <SheetContent>
        <SheetTitle>
          {temporary ? "临时采集" : t.id ? "编辑采集任务" : "新建采集任务"}
        </SheetTitle>
        <form
          className="flex flex-col min-h-0 flex-1"
          onSubmit={async (e) => {
            e.preventDefault();
            pending(true);
            warn("");
            const pages = kind === "detail" ? 1 : t.max_pages;
            try {
              if (temporary) {
                await api("/runs", {
                  url: t.entry_url,
                  source: t.source,
                  category_id: t.category_id,
                  category_mode: mode,
                  pages,
                });
                location.hash = "runs";
              } else {
                await api(
                  t.id ? "/tasks/" + t.id : "/tasks",
                  { ...t, category_mode: mode, max_pages: pages },
                  undefined,
                  t.id ? "PUT" : "POST",
                );
                success(`已${t.id ? "更新" : "新建"}任务「${t.name.trim()}」`);
                onSaved?.();
              }
              refresh();
              close();
            } catch (e) {
              warn(message(e));
            } finally {
              pending(false);
            }
          }}
        >
          <div className="grid gap-5 overflow-y-auto content-start flex-1 p-6">
            {!temporary && (
              <label className="field">
                任务名称
                <Input
                  required
                  maxLength={100}
                  autoFocus
                  placeholder="为这条采集计划命名"
                  value={t.name}
                  onChange={(e) => set({ name: e.target.value })}
                />
              </label>
            )}
            <label className="field">
              采集源
              <select
                required
                value={t.source}
                onChange={(e) =>
                  set({
                    source: e.target.value,
                    category_mode: undefined,
                    category_id: 0,
                    entry_url: "",
                  })
                }
              >
                {catalog.sources.map((s) => (
                  <option key={s.key} value={s.key}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
            {t.source === "javdb" && (
              <div className="flex items-center gap-2 flex-wrap">
                {[
                  ["有码磁力", "https://javdb.com/censored?vft=1&vst=2"],
                  ["中文字幕", "https://javdb.com/censored?vft=2&vst=2"],
                  ["LTX", "https://javdb.com/censored?vft=7"],
                ].map(([label, url]) => {
                  return (
                    <Button
                      key={label}
                      type="button"
                      size="sm"
                      variant={t.entry_url === url ? "default" : "outline"}
                      onClick={() => set({ entry_url: url })}
                    >
                      {label}
                    </Button>
                  );
                })}
                <span className="hint">也可填写自定义地址</span>
              </div>
            )}
            <label className="field">
              采集地址
              <Input
                type="url"
                required
                maxLength={2048}
                placeholder="https://"
                value={t.entry_url}
                onChange={(e) => set({ entry_url: e.target.value })}
              />
            </label>
            <p
              className={
                "-mt-3 text-xs " +
                (issue
                  ? "text-destructive"
                  : kind
                    ? "text-success"
                    : "text-muted-foreground")
              }
            >
              {issue ||
                (kind
                  ? kind === "detail"
                    ? "已识别为单条详情"
                    : kind === "series"
                      ? "已识别为系列主页"
                      : kind === "actor"
                        ? "已识别为演员作品列表"
                        : "已识别为列表页"
                  : catalog.sources.find((s) => s.key === t.source)
                      ?.description)}
            </p>
            {autoCapable && (
              <label className="field">
                分类方式
                <select
                  value={mode}
                  onChange={(e) =>
                    set({
                      category_mode:
                        e.target.value === "auto" ? "auto" : "fixed",
                      category_id: 0,
                    })
                  }
                >
                  <option value="auto">自动分类</option>
                  <option value="fixed">固定分类</option>
                </select>
              </label>
            )}
            {mode === "auto" ? (
              <div className="border bg-muted/40 grid gap-2 p-3 text-sm">
                <div className="flex justify-between">
                  <span>来自 LTX 列表或链接标有 LTX</span>
                  <strong>{catalog.categories.find((c) => c.code === "ltx")?.name || "LTX"}</strong>
                </div>
                <div className="flex justify-between">
                  <span>同一条链接含高清和中字</span>
                  <strong className="text-link">中文字幕</strong>
                </div>
                <div className="flex justify-between">
                  <span>其余有码影片</span>
                  <strong>有码磁力</strong>
                </div>
                <p className="hint">
                  磁力和 ED2K 链接按以上顺序分类。未命中时归入未分类，手动锁定的分类不变。
                </p>
              </div>
            ) : (
              <div className="grid gap-2">
                <div className="flex justify-between">
                  <label htmlFor="category">归属分类</label>
                  <button
                    className="inline-flex items-center text-link gap-1"
                    type="button"
                    onClick={() => add(true)}
                  >
                    <RiAddLine size={14} />
                    新建分类
                  </button>
                </div>
                <select
                  id="category"
                  required
                  value={t.category_id || ""}
                  onChange={(e) => set({ category_id: +e.target.value })}
                >
                  <option value="" disabled>
                    选择分类
                  </option>
                  {catalog.categories
                    .filter((c) => !autoCapable || !c.code)
                    .map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                </select>
              </div>
            )}
            {kind !== "detail" && (
              <label className="field">
                最多采集页数
                <select
                  value={t.max_pages}
                  onChange={(e) => set({ max_pages: +e.target.value })}
                >
                  {Array.from({ length: 20 }, (_, i) => (
                    <option key={i} value={i + 1}>
                      {i + 1} 页
                    </option>
                  ))}
                </select>
              </label>
            )}
            {!temporary && (
              <>
                <label className="field">
                  备注
                  <Input
                    maxLength={500}
                    placeholder="可选"
                    value={t.remark}
                    onChange={(e) => set({ remark: e.target.value })}
                  />
                </label>
                <Schedule task={t} set={set} />
              </>
            )}
            {!configured && (
              <p className="text-warning">
                请先在服务端配置浏览器和 Profile，再运行采集。
              </p>
            )}
          </div>
          {error && (
            <p role="alert" className="px-5 pb-3 text-destructive">
              {error}
            </p>
          )}
          <div className="form-footer">
            <Button type="button" variant="outline" onClick={close}>
              取消
            </Button>
            <Button
              type="submit"
              disabled={busy || !kind || (temporary && !configured)}
            >
              {busy ? "正在提交…" : temporary ? "开始采集" : "保存任务"}
            </Button>
          </div>
        </form>
        {creating && (
          <CategoryEditor
            close={() => add(false)}
            saved={(id) => {
              refresh();
              set({ category_id: id });
            }}
          />
        )}
      </SheetContent>
    </Sheet>
  );
}
