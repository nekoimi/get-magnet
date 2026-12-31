import { Rows, LoadError } from "./components/Loading";
import { useEffect, useEffectEvent, useState } from "react";
import {
  RiTranslate2,
  RiEditLine,
  RiLockLine,
  RiLockUnlockLine,
  RiFileList3Line,
  RiExternalLinkLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { success } from "@/components/ui/toast";
import {
  api,
  message,
  timestamp,
  type Filter,
  type Item,
  type Run,
} from "./lib/api";

const names: Record<string, string> = {
  title_zh: "中文标题",
  release_date: "发行日期",
  runtime_minutes: "时长",
  studio: "片商",
  label: "厂牌",
  directors: "导演",
  tags: "标签",
  description: "简介原文",
  description_zh: "中文简介",
};
const providers: Record<string, string> = {
  javdb: "JavDB 详情",
  official: "片商官网",
  avbase: "AVBase",
  sod: "SOD",
  title_zh: "翻译标题",
  description_zh: "翻译简介",
  translation: "平台翻译",
  manual: "手动编辑",
};
const options: Record<string, string> = {
  official: "片商官网",
  avbase: "AVBase",
  sod: "SOD（实验）",
  auto_title: "新增影片自动翻译标题",
  auto_description: "获取简介后自动翻译",
};
type Settings = Record<string, boolean>;
type Source = {
  provider: string;
  key: string;
  number: string;
  title: string;
  url: string;
  fields: Record<string, string>;
  extra?: Record<string, string>;
  excluded: boolean;
  fetched: string;
};
type Data = {
  revision: number;
  fields: Record<string, string>;
  origins: Record<string, string>;
  locks: Record<string, boolean>;
  stale: Record<string, boolean>;
  sources?: Source[];
  active_jobs?: Activity[];
  checks?: { provider: string; reason: string; status: string }[];
};
type Activity = { id: number; provider: string; status: string };
type Batch = {
  id: number;
  total: number;
  reason?: string;
  active_job?: Activity;
  last_check?: { status: string; checked_at: string; reason: string };
};
const outcomes: Record<string, string> = {
  ok: "补全成功",
  failed: "补全失败",
  conflict: "资料冲突",
  missing: "未找到资料",
  skipped: "已跳过",
};
function activityLabel(status: string) {
  return status === "queued"
    ? "排队中"
    : status === "waiting_age"
      ? "等待确认"
      : "执行中";
}
const base = "/items/metadata";
export function filmTitle(item: Pick<Item, "title" | "title_zh">) {
  return item.title_zh?.trim() || item.title.trim();
}
export function FilmHeading({
  item,
}: {
  item: Pick<Item, "title" | "title_zh">;
}) {
  const title = filmTitle(item);
  return (
    <header className="grid gap-1">
      <h2>{title}</h2>
      {title !== item.title.trim() && (
        <p className="text-sm text-muted-foreground leading-relaxed">
          {item.title}
        </p>
      )}
    </header>
  );
}

export function FilmJobs({
  filter,
  ids,
  single,
  refresh,
}: {
  filter: Partial<Filter>;
  ids: number[];
  single?: { item: Item; queued: (job: Activity) => void; active: Activity[] };
  refresh: () => void;
}) {
  const [open, show] = useState(false),
    [policy, set] = useState<Settings>(),
    [saved, remember] = useState<Settings>(),
    [provider, source] = useState("javdb"),
    [mode, choose] = useState(single ? "refresh" : "missing"),
    [busy, pending] = useState(false),
    [error, warn] = useState(""),
    [preview, setPreview] = useState<Batch>(),
    [retry, recheck] = useState(0);
  const count = preview?.total,
    last = preview?.last_check;
  const detail = !!single;
  const current = single?.active.find((j) => j.provider === provider);
  const active = current || preview?.active_job;
  const disabledSource = saved && provider in options && !saved[provider];
  const [coverage, stats] = useState<Record<string, number>>();
  const selection = JSON.stringify(ids.length ? { ids } : filter);
  useEffect(() => {
    if (!open) return;
    const ac = new AbortController();
    stats(undefined);
    if (!detail)
      api<Record<string, number>>(
        base + "/coverage",
        JSON.parse(selection),
        ac.signal,
      )
        .then((c) => {
          if (!ac.signal.aborted) stats(c);
        })
        .catch((e) => {
          if (!ac.signal.aborted) warn(message(e));
        });
    api<Settings>(base + "/settings", undefined, ac.signal)
      .then((v) => {
        if (!ac.signal.aborted) {
          set(v);
          remember(v);
        }
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [open, selection, detail]);
  useEffect(() => {
    if (!open || !saved) return;
    const ac = new AbortController();
    setPreview(undefined);
    warn("");
    if (disabledSource) return;
    api<Batch>(
      base + "/jobs?preview=1",
      { provider, mode, filter: JSON.parse(selection) },
      ac.signal,
    )
      .then((v) => {
        if (!ac.signal.aborted) setPreview(v);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [open, provider, mode, selection, saved, retry, current?.id]);
  useEffect(() => {
    if (!open || !preview?.active_job || current) return;
    const timer = setTimeout(() => recheck((i) => i + 1), 2000);
    return () => clearTimeout(timer);
  }, [open, preview, current]);
  async function submit(save: boolean) {
    pending(true);
    warn("");
    try {
      if (save) {
        const updated = await api<Settings>(
          base + "/settings",
          policy,
          undefined,
          "PUT",
        );
        set(updated);
        remember(updated);
        success("影片资料设置已保存");
      } else {
        const job = await api<Batch>(base + "/jobs", {
          provider,
          mode,
          filter: JSON.parse(selection),
        });
        if (!job.id) {
          recheck((i) => i + 1);
          return;
        }
        single?.queued({ id: job.id, provider, status: "queued" });
        success("任务 #" + job.id + " 已加入队列");
        show(false);
        refresh();
      }
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  return (
    <>
      <Button
        variant="outline"
        onClick={() => {
          set(undefined);
          remember(undefined);
          choose(single ? "refresh" : "missing");
          setPreview(undefined);
          warn("");
          show(true);
        }}
      >
        <RiFileList3Line />
        资料补全
      </Button>
      <Dialog open={open} onOpenChange={show}>
        <DialogContent>
          <DialogTitle>影片资料补全</DialogTitle>
          <div className="grid gap-4 p-5">
            {single ? (
              <div>
                <strong>{single.item.number}</strong>
                <p className="hint line-clamp-2">{filmTitle(single.item)}</p>
              </div>
            ) : (
              <p className="hint">
                {ids.length ? "已选 " + ids.length + " 部影片" : "当前筛选范围"}{" "}
                · 每批最多 200 部，保留人工锁定字段。
              </p>
            )}
            {coverage && (
              <dl className="grid grid-cols-2 sm:grid-cols-4 gap-3 bg-muted/50 p-3">
                {Object.entries({
                  complete: "基础字段齐全",
                  title: "中文标题",
                  description: "原文简介",
                  zh: "中文简介",
                }).map(([k, v]) => (
                  <div key={k}>
                    <dt className="hint">{v}</dt>
                    <dd className="font-semibold tabular-nums">
                      {coverage[k]}{" "}
                      <span className="font-normal hint">/ {coverage.all}</span>
                    </dd>
                  </div>
                ))}
              </dl>
            )}
            <div className="grid grid-cols-2 gap-3">
              <label className="field">
                {single ? "资料来源" : "任务"}
                <select
                  value={provider}
                  onChange={(e) => source(e.target.value)}
                >
                  {(single
                    ? ["javdb", "official", "avbase", "sod"]
                    : [
                        "javdb",
                        "official",
                        "avbase",
                        "sod",
                        "title_zh",
                        "description_zh",
                      ]
                  ).map((k) => (
                    <option key={k} value={k}>
                      {providers[k]}
                    </option>
                  ))}
                </select>
              </label>
              {!single ? (
                <label className="field">
                  范围
                  <select value={mode} onChange={(e) => choose(e.target.value)}>
                    <option value="missing">仅补缺失</option>
                    <option value="failed">重试失败</option>
                    <option value="refresh">主动刷新</option>
                  </select>
                </label>
              ) : (
                <div className="field">
                  最近一次补全
                  <p className="hint">
                    {last
                      ? (outcomes[last.status] || last.status) +
                        " · " +
                        timestamp(last.checked_at)
                      : preview
                        ? "暂无检查记录"
                        : "—"}
                  </p>
                </div>
              )}
            </div>
            <p className="hint">
              {single
                ? "重新获取该来源的资料，保留人工锁定字段，不调整磁力、分类和出演。"
                : provider.endsWith("_zh")
                  ? "使用系统设置中的平台翻译服务。主动刷新会重新翻译未锁定内容。"
                  : "只补充影片资料，不调整磁力、分类和出演。主动刷新仅更新同来源字段。"}
            </p>
            {policy && (
              <details
                className="border-y py-3"
                open={disabledSource || undefined}
              >
                <summary className="cursor-pointer font-medium">
                  来源与自动翻译设置
                </summary>
                <div className="grid gap-3 mt-3">
                  {Object.entries(options).map(([k, v]) => (
                    <label key={k} className="flex gap-2 items-center">
                      <input
                        type="checkbox"
                        checked={!!policy[k]}
                        onChange={(e) =>
                          set({ ...policy, [k]: e.target.checked })
                        }
                      />
                      {v}
                    </label>
                  ))}
                  <p className="hint">
                    外部来源按编号查询。AVBase 和 JavDB 需要远程浏览器。自动翻译只发送对应标题或简介，可能产生模型费用。
                  </p>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={busy}
                    onClick={() => submit(true)}
                  >
                    保存资料设置
                  </Button>
                </div>
              </details>
            )}
            {error ? (
              <p role="alert" className="text-destructive">
                {error}{" "}
                <Button
                  variant="link"
                  onClick={() => (policy ? recheck((i) => i + 1) : show(false))}
                >
                  {policy ? "重新检查" : "关闭"}
                </Button>
              </p>
            ) : active ? (
              <p role="status">
                任务 #{active.id} · {activityLabel(active.status)}
              </p>
            ) : disabledSource ? (
              <p className="hint">
                此来源尚未启用，勾选并保存资料设置后即可使用。
              </p>
            ) : count === undefined ? (
              <p className="hint">正在检查可用任务…</p>
            ) : !count ? (
              <p className="hint">
                {detail
                  ? "该来源暂不支持此影片或缺少来源记录。"
                  : "当前范围没有符合条件的影片，已在队列中的影片会自动跳过。"}
                {mode !== "refresh" && (
                  <Button variant="link" onClick={() => choose("refresh")}>
                    切换到主动刷新
                  </Button>
                )}
              </p>
            ) : (
              !detail && (
                <p>
                  符合条件 {count} 部，本批处理 {Math.min(200, count)} 部
                </p>
              )
            )}
          </div>
          <div className="form-footer">
            <a className="text-link mr-auto" href="#runs">
              执行记录 ↗
            </a>
            <Button variant="outline" onClick={() => show(false)}>
              取消
            </Button>
            <Button
              disabled={busy || !count || !!active || !!error}
              onClick={() => submit(false)}
            >
              {active
                ? activityLabel(active.status)
                : single && last
                  ? "重新补全"
                  : "加入队列"}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}

export function FilmMetadata({
  item,
  refresh,
  version,
}: {
  item: Item;
  refresh: () => void;
  version: string;
}) {
  const [data, set] = useState<Data>(),
    [pollError, reportPoll] = useState(""),
    [failedProvider, failed] = useState(""),
    [error, warn] = useState(""),
    [busy, pending] = useState(false),
    [editing, edit] = useState(""),
    [text, type] = useState(""),
    [jobs, track] = useState<Activity[]>([]),
    [notice, notify] = useState(""),
    [revision, reload] = useState(0),
    [zh, language] = useState(true);
  const path = "/items/" + item.id + "/metadata";
  useEffect(() => {
    if (editing) return;
    const ac = new AbortController();
    api<Data>(path, undefined, ac.signal)
      .then((v) => {
        if (!ac.signal.aborted && v?.fields) {
          set(v);
          for (const j of v.active_jobs || []) watch(j);
        }
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [path, version, editing, revision]);
  function watch(job: Activity) {
    track((old) => (old.some((j) => j.id === job.id) ? old : [...old, job]));
    notify("");
    warn("");
    failed("");
  }
  const finish = useEffectEvent((j: Activity, r: Run) => {
    track((old) => old.filter((x) => x.id !== j.id));
    const label = providers[j.provider] + " #" + j.id;
    if (r.status !== "completed" || (r.max_pages === 1 && r.failed)) {
      failed(j.provider);
      warn(label + " · " + (r.errors?.[0] || "任务未完成，可重新提交"));
    } else {
      const info =
        label +
        (r.max_pages === 1 && r.skipped
          ? " · 未找到可更新资料"
          : " · 任务已完成");
      notify(info);
      success(info);
    }
    reload((i) => i + 1);
    refresh();
  });
  const ids = jobs.map((j) => j.id).join(",");
  useEffect(() => {
    if (!ids) return;
    const ac = new AbortController();
    const timers = new Set<number>();
    async function poll(j: Activity) {
      try {
        const r = await api<Run>("/runs/" + j.id, undefined, ac.signal);
        if (ac.signal.aborted) return;
        reportPoll("");
        if (!["running", "waiting_age", "queued"].includes(r.status)) {
          finish(j, r);
          return;
        }
        track((old) =>
          old.some((x) => x.id === j.id && x.status !== r.status)
            ? old.map((x) =>
                x.id === j.id && x.status !== r.status
                  ? { ...x, status: r.status }
                  : x,
              )
            : old,
        );
      } catch (e) {
        if (ac.signal.aborted) return;
        reportPoll(message(e));
      }
      const timer = window.setTimeout(() => {
        timers.delete(timer);
        void poll(j);
      }, 2000);
      timers.add(timer);
    }
    for (const job of jobs) void poll(job);
    return () => {
      ac.abort();
      timers.forEach((t) => clearTimeout(t));
    };
  }, [ids]);
  async function save(action: string, field: string, value = "", origin = "") {
    if (!data || busy) return;
    pending(true);
    warn("");
    try {
      set(
        await api<Data>(
          path,
          { action, field, value, origin, revision: data.revision },
          undefined,
          "PATCH",
        ),
      );
      edit("");
      success("影片资料已更新");
      refresh();
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  async function queue(provider: string) {
    pending(true);
    warn("");
    try {
      const b = await api<Batch>(base + "/jobs", {
        mode: "refresh",
        provider,
        filter: { ids: [item.id] },
      });
      if (!b.id) throw new Error("暂无可处理内容，或任务已在队列中");
      watch({ id: b.id, status: "queued", provider });
      success(providers[provider] + " #" + b.id + " 已加入队列");
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  if (!data)
    return error ? (
      <LoadError
        error={error}
        retry={() => {
          warn("");
          reload((i) => i + 1);
        }}
      />
    ) : (
      <section className="grid gap-3">
        <strong>影片资料</strong>
        <Rows count={3} />
        <strong>影片简介</strong>
        <Rows count={1} />
      </section>
    );
  const f = data.fields;
  const controls = (k: string) => (
    <div className="flex gap-1 items-center flex-wrap">
      {data.stale[k] && (
        <span className="text-xs text-warning">原文已更新</span>
      )}
      {k.endsWith("_zh") && (
        <Button
          size="sm"
          variant="link"
          disabled={
            busy ||
            jobs.some((j) => j.provider === k) ||
            data.locks[k] ||
            (k === "description_zh" && !f.description)
          }
          onClick={() => queue(k)}
        >
          <RiTranslate2 />
          {providers[k]}
        </Button>
      )}
      <Button
        size="sm"
        variant="ghost"
        aria-label={"编辑" + names[k]}
        title={"编辑" + names[k]}
        onClick={() => {
          edit(k);
          type(f[k] || "");
          warn("");
        }}
      >
        <RiEditLine />
      </Button>
      <Button
        size="sm"
        variant="ghost"
        disabled={busy}
        aria-label={(data.locks[k] ? "解锁" : "锁定") + names[k]}
        title={data.locks[k] ? "解锁" : "锁定"}
        onClick={() => save(data.locks[k] ? "unlock" : "lock", k)}
      >
        {data.locks[k] ? (
          <RiLockLine className="text-link" />
        ) : (
          <RiLockUnlockLine />
        )}
      </Button>
    </div>
  );
  const desc = zh && f.description_zh ? "description_zh" : "description";
  return (
    <section className="grid gap-3 text-sm" aria-label="影片资料">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <strong>影片资料</strong>
        {controls("title_zh")}
        <FilmJobs
          filter={{}}
          ids={[item.id]}
          refresh={refresh}
          single={{ item, queued: watch, active: jobs }}
        />
      </div>
      {pollError && jobs.length > 0 && (
        <p className="text-warning">进度读取失败，将自动重试。{pollError}</p>
      )}
      {jobs.map((j) => (
        <a key={j.id} href="#runs" className="text-link">
          {providers[j.provider]} #{j.id} · {activityLabel(j.status)} · 查看进度
          ↗
        </a>
      ))}
      {notice && (
        <p role="status" className="text-success">
          {notice}
        </p>
      )}
      <dl className="grid sm:grid-cols-2 gap-x-6 gap-y-2">
        {[
          "release_date",
          "runtime_minutes",
          "studio",
          "label",
          "directors",
          "tags",
        ].map((k) => (
          <div key={k} className="flex items-center gap-3 min-w-0">
            <dt className="text-muted-foreground shrink-0">{names[k]}</dt>
            <dd className="min-w-0 flex-1 break-words">
              {f[k]?.split("\n").join("、") || "—"}
              {k === "runtime_minutes" && f[k] ? " 分钟" : ""}
            </dd>
            {controls(k)}
          </div>
        ))}
      </dl>
      <div className="bg-muted/50 p-3 grid gap-2">
        <div className="flex items-center flex-wrap gap-2">
          <strong>影片简介</strong>
          <Button
            size="sm"
            variant={zh ? "secondary" : "ghost"}
            onClick={() => language(true)}
          >
            中文
          </Button>
          <Button
            size="sm"
            variant={!zh ? "secondary" : "ghost"}
            onClick={() => language(false)}
          >
            原文
          </Button>
          <div className="ml-auto">
            {controls(zh ? "description_zh" : "description")}
          </div>
        </div>
        {zh && !f.description_zh && f.description && (
          <span className="hint">暂无译文，显示原文</span>
        )}
        <p className="whitespace-pre-line leading-relaxed">
          {f[desc] || "暂无简介"}
        </p>
      </div>
      <details>
        <summary className="cursor-pointer text-link">字段来源与差异</summary>
        <div className="grid gap-2 pt-3">
          {Object.entries(data.origins).map(([k, v]) => (
            <p key={k} className="hint">
              {names[k]} · {providers[v.split("/")[0]] || v}
            </p>
          ))}
          {data.sources?.map((s) => {
            const key = s.provider + "/" + s.key;
            return (
              <div className="border p-3 grid gap-2 min-w-0" key={key}>
                <div className="flex items-center justify-between gap-2">
                  <a
                    href={s.url}
                    target="_blank"
                    rel="noreferrer"
                    className="text-link inline-flex items-center gap-1"
                  >
                    {providers[s.provider]} · {s.number}
                    <RiExternalLinkLine size={14} />
                  </a>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={busy}
                    onClick={() =>
                      save(s.excluded ? "restore" : "exclude", "", "", key)
                    }
                  >
                    {s.excluded ? "恢复来源" : "排除来源"}
                  </Button>
                </div>
                <p>{s.title}</p>
                <p className="hint">
                  {[s.fields?.studio, s.fields?.release_date]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
                <p className="hint break-all">
                  {s.key} · {s.fetched?.slice(0, 16)}
                </p>
                {s.extra?.score && (
                  <p>
                    评分 {s.extra.score} / {s.extra.scale}{" "}
                    {s.extra.votes && " · " + s.extra.votes + " 人"}
                  </p>
                )}
                {s.extra?.preview?.startsWith("https://") && (
                  <a
                    className="text-link"
                    rel="noreferrer"
                    target="_blank"
                    href={s.extra.preview}
                  >
                    查看来源预览 ↗
                  </a>
                )}
                {!s.excluded &&
                  Object.entries(s.fields || {})
                    .filter(([k, v]) => f[k] !== v)
                    .map(([k, v]) => (
                      <div className="border-t pt-2" key={k}>
                        <span className="hint">{names[k]}</span>
                        <p className="whitespace-pre-line">{v}</p>
                        <Button
                          size="sm"
                          variant="link"
                          disabled={busy}
                          onClick={() => save("select", k, v, key)}
                        >
                          采用并锁定
                        </Button>
                      </div>
                    ))}
              </div>
            );
          })}
          {data.checks?.map(
            (c) =>
              c.reason && (
                <p className="hint" key={c.provider}>
                  {providers[c.provider]} · {c.reason}
                </p>
              ),
          )}
        </div>
      </details>
      {error && (
        <p className="text-destructive" role="alert">
          {error}
          {failedProvider && (
            <Button
              variant="link"
              disabled={busy || jobs.some((j) => j.provider === failedProvider)}
              onClick={() => queue(failedProvider)}
            >
              重新尝试
            </Button>
          )}
          <a className="text-link" href="#runs">
            查看执行记录
          </a>
        </p>
      )}
      <Dialog
        open={!!editing}
        onOpenChange={(v) => {
          if (!v) edit("");
        }}
      >
        <DialogContent>
          <DialogTitle>编辑{names[editing]}</DialogTitle>
          <div className="p-5 grid gap-3">
            <textarea
              className="border p-3 min-h-28"
              aria-label={names[editing]}
              value={text}
              onChange={(e) => type(e.target.value)}
            />
            <p className="hint">
              {editing === "release_date"
                ? "日期格式 YYYY-MM-DD。"
                : editing === "runtime_minutes"
                  ? "填写正整数分钟。"
                  : editing === "tags" || editing === "directors"
                    ? "多个值请用逗号或换行分隔。"
                    : ""}
              保存后锁定此字段，清空也会锁定。
            </p>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
          </div>
          <div className="form-footer">
            <Button variant="outline" onClick={() => edit("")}>
              取消
            </Button>
            <Button disabled={busy} onClick={() => save("edit", editing, text)}>
              保存并锁定
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </section>
  );
}
