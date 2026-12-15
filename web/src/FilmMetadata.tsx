import { useEffect, useState } from "react";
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
import { api, message, type Filter, type Item, type Run } from "./lib/api";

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
  checks?: { provider: string; reason: string; status: string }[];
};
type Batch = { id: number; total: number };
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
  refresh,
}: {
  filter: Partial<Filter>;
  ids: number[];
  refresh: () => void;
}) {
  const [open, show] = useState(false),
    [policy, set] = useState<Settings>(),
    [provider, source] = useState("javdb"),
    [mode, choose] = useState("missing"),
    [busy, pending] = useState(false),
    [error, warn] = useState(""),
    [count, total] = useState<number>();
  const [coverage, stats] = useState<Record<string, number>>();
  const selection = JSON.stringify(ids.length ? { ids } : filter);
  useEffect(() => {
    if (!open) return;
    const ac = new AbortController();
    stats(undefined);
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
      .then(set)
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [open, selection]);
  useEffect(() => {
    if (!open || !policy) return;
    const ac = new AbortController();
    total(undefined);
    warn("");
    api<Batch>(
      base + "/jobs?preview=1",
      { provider, mode, filter: JSON.parse(selection) },
      ac.signal,
    )
      .then((v) => {
        if (!ac.signal.aborted) total(v.total);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [open, provider, mode, selection, policy]);
  async function submit(save: boolean) {
    pending(true);
    warn("");
    try {
      if (save) {
        set(await api<Settings>(base + "/settings", policy, undefined, "PUT"));
        success("影片资料设置已保存");
      } else {
        const job = await api<Batch>(base + "/jobs", {
          provider,
          mode,
          filter: JSON.parse(selection),
        });
        if (!job.id) throw new Error("当前范围没有需要处理的影片");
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
          total(undefined);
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
            <p className="hint">
              {ids.length ? "已选 " + ids.length + " 部影片" : "当前筛选范围"} ·
              每批最多 200 部，保留人工锁定字段。
            </p>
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
                任务
                <select
                  value={provider}
                  onChange={(e) => source(e.target.value)}
                >
                  {Object.keys(providers)
                    .slice(0, 6)
                    .map((k) => (
                      <option key={k} value={k}>
                        {providers[k]}
                      </option>
                    ))}
                </select>
              </label>
              <label className="field">
                范围
                <select value={mode} onChange={(e) => choose(e.target.value)}>
                  <option value="missing">仅补缺失</option>
                  <option value="failed">重试失败</option>
                  <option value="refresh">主动刷新</option>
                </select>
              </label>
            </div>
            <p className="hint">
              {provider.endsWith("_zh")
                ? "使用系统设置中的平台翻译服务。主动刷新会重新翻译未锁定内容。"
                : "只补充影片资料，不调整磁力、分类和出演。主动刷新仅更新同来源字段。"}
            </p>
            {policy && (
              <details className="border-y py-3">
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
                    外部来源按编号查询。自动翻译只发送对应标题或简介，可能产生模型费用。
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
              <p className="text-destructive" role="alert">
                {error}
              </p>
            ) : (
              count !== undefined && (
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
            <Button disabled={busy || !count} onClick={() => submit(false)}>
              加入队列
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
    [error, warn] = useState(""),
    [busy, pending] = useState(false),
    [editing, edit] = useState(""),
    [text, type] = useState(""),
    [job, watch] = useState(0),
    [zh, language] = useState(true);
  const path = "/items/" + item.id + "/metadata";
  useEffect(() => {
    if (editing) return;
    const ac = new AbortController();
    api<Data>(path, undefined, ac.signal)
      .then((v) => {
        if (!ac.signal.aborted && v?.fields) set(v);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [path, version, editing, job]);
  useEffect(() => {
    if (!job) return;
    const ac = new AbortController();
    const timer = setInterval(async () => {
      try {
        const r = await api<Run>("/runs/" + job, undefined, ac.signal);
        if (
          ac.signal.aborted ||
          ["running", "waiting_age", "queued"].includes(r.status)
        )
          return;
        watch(0);
        if (r.status === "completed") success("影片资料任务已完成");
        else warn(r.errors?.[0] || "任务未完成，请查看执行记录");
        refresh();
      } catch (e) {
        if (!ac.signal.aborted) {
          watch(0);
          warn(message(e));
        }
      }
    }, 1800);
    return () => {
      clearInterval(timer);
      ac.abort();
    };
  }, [job, refresh]);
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
  async function translate(provider: string) {
    pending(true);
    warn("");
    try {
      const b = await api<Batch>(base + "/jobs", {
        mode: "refresh",
        provider,
        filter: { ids: [item.id] },
      });
      if (!b.id) throw new Error("暂无可翻译内容，或任务已在队列中");
      watch(b.id);
      success("翻译任务 #" + b.id + " 已加入队列");
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  if (!data) return error ? <p className="text-destructive">{error}</p> : null;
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
            !!job ||
            data.locks[k] ||
            (k === "description_zh" && !f.description)
          }
          onClick={() => translate(k)}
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
        <FilmJobs filter={{}} ids={[item.id]} refresh={refresh} />
      </div>
      {job > 0 && (
        <a href="#runs" className="text-link">
          翻译任务 #{job} · 查看进度
        </a>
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
