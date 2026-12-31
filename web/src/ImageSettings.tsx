import { SettingsSkeleton } from "./components/Loading";
import { useEffect, useState } from "react";
import {
  RiDeleteBinLine,
  RiImageLine,
  RiRefreshLine,
  RiTimeLine,
  RiPlayLine,
  RiHardDrive2Line,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { success } from "@/components/ui/toast";
import { api, message, timestamp, type Run } from "@/lib/api";
import { Schedule } from "./TaskEditor";

type Policy = {
  gfriends: boolean;
  gfriends_daily: boolean;
  face_crop: boolean;
  discover_avatars: boolean;
  discover_covers: boolean;
  enabled: boolean;
  cron: string;
  avatars: boolean;
  covers: boolean;
  favorites_only: boolean;
  avatar_days: number;
  cover_days: number;
  limit: number;
  retry_days: number[];
};
type Coverage = {
  total: number;
  available: number;
  missing: number;
  never: number;
  no_source_image: number;
};
type Usage = { files: number; bytes: number };
type Storage = {
  avatars: Usage;
  covers: Usage;
  thumbs: Usage;
  unused: Usage;
  revision?: string;
  removed: Usage;
};
type Stats = {
  checked: string;
  actors: Coverage;
  items: Coverage;
  retries: number;
  due: number;
  blocked: number;
  missing_thumbs: number;
  storage: Storage;
};
type Data = {
  index?: {
    version: string;
    dirs: number;
    count: number;
    checked: string;
    error: string;
  };
  settings: Policy;
  directory: string;
  browser: boolean;
  latest: Run[];
  stats: Stats | null;
};

function bytes(n: number) {
  const power = Math.min(4, Math.floor(Math.log2(Math.max(1, n)) / 10));
  return (
    Number((n / 1024 ** power).toFixed(1)) +
    " " +
    ["B", "KB", "MB", "GB", "TB"][power]
  );
}
const labels = {
  avatars: "演员头像",
  covers: "封面原图",
  thumbs: "封面缩略图",
} as const;
const colors = {
  avatars: "bg-primary",
  covers: "bg-teal-600",
  thumbs: "bg-amber-500",
} as const;
function Summary({ stats }: { stats: Stats }) {
  const { actors, items, storage } = stats;
  const kinds = Object.keys(labels) as (keyof typeof labels)[];
  const size = kinds.reduce((sum, k) => sum + storage[k].bytes, 0);
  const count = kinds.reduce((sum, k) => sum + storage[k].files, 0);
  const ratio = (c: Coverage) =>
    c.total ? Math.round((1000 * c.available) / c.total) / 10 + "%" : "—";
  return (
    <>
      <dl className="grid grid-cols-2 sm:grid-cols-4 bg-border gap-px border-y">
        {[
          [
            "头像覆盖率",
            ratio(actors),
            actors.available + " / " + actors.total + " 位",
          ],
          [
            "封面覆盖率",
            ratio(items),
            items.available + " / " + items.total + " 部",
          ],
          ["磁盘占用", bytes(size), count + " 个文件"],
          ["待重试", stats.retries, stats.due + " 条已到期"],
        ].map(([label, value, hint]) => (
          <div key={label} className="bg-muted p-4 sm:p-5">
            <dt className="hint">{label}</dt>
            <dd className="font-semibold text-xl sm:text-2xl tabular-nums my-1">
              {value}
            </dd>
            <dd className="hint">{hint}</dd>
          </div>
        ))}
      </dl>
      <div className="p-5 grid gap-4">
        <div className="flex h-2 bg-muted">
          {kinds.map((k) => (
            <span
              key={k}
              style={{
                width: (size ? (100 * storage[k].bytes) / size : 0) + "%",
              }}
              className={colors[k]}
            />
          ))}
        </div>
        <div className="grid gap-2 sm:grid-cols-3">
          {kinds.map((k) => (
            <div
              key={k}
              className="flex sm:grid sm:grid-cols-[auto_1fr] items-center gap-x-2 gap-y-1"
            >
              <span className={"size-2 " + colors[k]} />
              {labels[k]}
              <span className="hint ml-auto sm:ml-0 col-start-2">
                {bytes(storage[k].bytes)} · {storage[k].files} 个
              </span>
            </div>
          ))}
        </div>
        <p className="hint border-t pt-3 flex flex-wrap gap-x-4 gap-y-1">
          <span>未获取 {actors.never + items.never}</span>
          <span>
            来源暂无图 {actors.no_source_image + items.no_source_image}
          </span>
          <span>原图缺失 {actors.missing + items.missing}</span>
          <span>缩略图缺失 {stats.missing_thumbs}</span>
          <span>需人工核对 {stats.blocked}</span>
        </p>
      </div>
    </>
  );
}
export default function ImageSettings() {
  const [data, set] = useState<Data>();
  const [draft, edit] = useState<Policy>();
  const [delays, type] = useState("");
  const [error, warn] = useState("");
  const [busy, pending] = useState("");
  const [plan, preview] = useState<Storage>();
  const [reload, refresh] = useState(0);
  const [feedback, say] = useState("");
  function load(v: Data) {
    set(v);
    edit(v.settings);
    type(v.settings.retry_days.join(", "));
  }
  useEffect(() => {
    const ac = new AbortController();
    warn("");
    api<Data>("/images/settings", undefined, ac.signal)
      .then(async (v) => {
        if (ac.signal.aborted) return;
        load(v);
        if (!v.stats) {
          pending("stats");
          try {
            const stats = await api<Stats>("/images/stats", {}, ac.signal);
            if (!ac.signal.aborted) set((d) => d && { ...d, stats });
          } finally {
            if (!ac.signal.aborted) pending("");
          }
        }
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [reload]);
  const running = data?.latest?.some((r) =>
    ["running", "queued", "waiting_age"].includes(r.status),
  );
  useEffect(() => {
    if (!running || busy) return;
    const ac = new AbortController();
    const t = setTimeout(async () => {
      try {
        const v = await api<Data>("/images/settings", undefined, ac.signal);
        if (
          !v.latest?.some((r) =>
            ["running", "queued", "waiting_age"].includes(r.status),
          )
        )
          v.stats = await api<Stats>("/images/stats", {}, ac.signal);
        if (!ac.signal.aborted) set(v);
      } catch (e) {
        if (!ac.signal.aborted) warn(message(e));
      }
    }, 4000);
    return () => {
      clearTimeout(t);
      ac.abort();
    };
  }, [running, data, busy]);
  if (!data || !draft)
    return error ? (
      <p role="alert" className="text-destructive">
        {error}{" "}
        <Button variant="link" onClick={() => refresh((v) => v + 1)}>
          重试
        </Button>
      </p>
    ) : (
      <SettingsSkeleton
        title="图片管理"
        fields={["图片存储", "自动维护", "演员头像", "影片封面"]}
      />
    );
  const dirty =
    JSON.stringify(data.settings) !== JSON.stringify(draft) ||
    delays !== data.settings.retry_days.join(", ");
  const patch = (v: Partial<Policy>) => {
    edit({ ...draft, ...v });
    warn("");
    say("");
  };
  async function perform(
    action: "sync" | "stats" | "save" | "maintenance" | "preview" | "cleanup",
  ) {
    if (busy || !draft) return;
    pending(action);
    warn("");
    say("");
    try {
      if (action === "save") {
        const retry_days = delays.trim()
          ? delays
              .trim()
              .split(/[,，\s]+/)
              .map(Number)
          : [];
        if (
          retry_days.length > 10 ||
          retry_days.some((v) => !Number.isInteger(v) || v < 1 || v > 365)
        )
          throw new Error("请输入最多 10 个间隔，每个间隔为 1 到 365 天");
        load(
          await api<Data>(
            "/images/settings",
            { ...draft, retry_days },
            undefined,
            "PUT",
          ),
        );
        success("图片设置已保存，立即生效");
      } else if (action === "sync") {
        const id = await api<number>("/images/gfriends/sync", {});
        success("索引同步任务 #" + id + " 已加入队列");
        say("同步任务 #" + id + " 已加入队列");
        set(await api<Data>("/images/settings"));
      } else if (action === "maintenance") {
        const ids = await api<number[]>("/images/maintenance", {});
        const note = ids.length
          ? "图片维护已加入队列 · " + ids.map((id) => "#" + id).join("、")
          : "当前没有到期且可维护的图片";
        success(note);
        say(note);
        const v = await api<Data>("/images/settings");
        set(v);
        if (
          !v.latest?.some((r) =>
            ["running", "queued", "waiting_age"].includes(r.status),
          )
        )
          await updateStats();
      } else if (action === "preview") {
        preview(await api<Storage>("/images/cleanup"));
      } else if (action === "cleanup" && plan?.revision) {
        const v = await api<Storage>("/images/cleanup", {
          revision: plan.revision,
        });
        success(
          "已清理 " +
            v.removed.files +
            " 个文件，释放 " +
            bytes(v.removed.bytes),
        );
        preview(undefined);
        await updateStats();
      } else {
        await updateStats();
        success("图片统计已刷新");
      }
    } catch (e) {
      warn(message(e));
      preview(undefined);
    } finally {
      pending("");
    }
  }
  async function updateStats() {
    const stats = await api<Stats>("/images/stats", {});
    set((d) => d && { ...d, stats });
  }
  function toggle(
    key:
      | "gfriends"
      | "gfriends_daily"
      | "face_crop"
      | "avatars"
      | "covers"
      | "discover_avatars"
      | "discover_covers"
      | "favorites_only",
    name: string,
  ) {
    return (
      <label className="flex gap-2 items-center">
        <Checkbox
          checked={draft![key]}
          onCheckedChange={(v) => patch({ [key]: !!v })}
        />
        {name}
      </label>
    );
  }
  function field(key: "avatar_days" | "cover_days" | "limit", title: string) {
    return (
      <label className="field">
        {title}
        <Input
          type="number"
          required
          min={1}
          max={key === "limit" ? 500 : 365}
          value={draft![key] || ""}
          onChange={(e) => patch({ [key]: Number(e.target.value) })}
        />
      </label>
    );
  }
  return (
    <div className="grid grid-cols-1 @5xl/settings:grid-cols-[minmax(0,2fr)_minmax(0,1fr)] gap-5 pb-8">
      {error && (
        <p
          role="alert"
          className="col-span-full sticky top-2 z-10 border border-destructive/30 bg-popover p-3 text-destructive"
        >
          {error}
        </p>
      )}
      <section className="border bg-popover">
        <div className="flex items-center justify-between p-5 gap-3 flex-wrap">
          <div>
            <h2 className="flex items-center gap-2">
              <RiImageLine size={20} />
              图片概览
            </h2>
            <p className="hint mt-1">
              {data.stats
                ? "统计于 " + timestamp(data.stats.checked)
                : "尚未统计"}
            </p>
          </div>
          <Button
            disabled={!!busy}
            variant="outline"
            onClick={() => perform("stats")}
          >
            <RiRefreshLine />
            {busy === "stats" ? "统计中…" : "刷新统计"}
          </Button>
        </div>
        {data.stats && <Summary stats={data.stats} />}
      </section>
      <section className="border bg-popover flex flex-col">
        <div className="grid gap-1 p-5">
          <h2 className="flex items-center gap-2">
            <RiHardDrive2Line size={20} />
            图片存储
          </h2>
          <p className="hint">本地图片目录</p>
        </div>
        <div className="bg-muted border-y p-5 break-all font-mono text-xs">
          {data.directory}
        </div>
        <div className="flex flex-col items-start gap-3 p-5 flex-1">
          <div className="flex items-center justify-between flex-wrap w-full gap-2">
            <strong>清理无引用图片</strong>
            {data.stats && (
              <span className="hint tabular-nums">
                {data.stats.storage.unused.files} 个文件 ·{" "}
                {bytes(data.stats.storage.unused.bytes)}
              </span>
            )}
          </div>
          <p className="hint">
            保留候选图、锁定图和合并前的头像。只在确认后删除文件。
          </p>
          <Button
            className="mt-auto self-end"
            variant="outline"
            disabled={!!busy}
            onClick={() => perform("preview")}
          >
            <RiDeleteBinLine />
            预览清理
          </Button>
        </div>
      </section>
      <form
        className="col-span-full border bg-popover"
        onSubmit={(e) => {
          e.preventDefault();
          void perform("save");
        }}
      >
        <div className="flex gap-2 justify-between items-center flex-wrap border-b p-5">
          <h2 className="flex items-center gap-2">
            <RiTimeLine size={20} />
            图片自动维护
          </h2>
          <a className="text-link hover:underline" href="#runs">
            查看执行记录 ↗
          </a>
        </div>
        <fieldset
          disabled={!!busy}
          className="p-5 grid grid-cols-1 gap-5 min-w-0"
        >
          <section className="grid gap-3 border-b pb-4">
            <div className="flex gap-2 items-center justify-between">
              <strong>演员头像来源 · Gfriends</strong>
              <Button
                variant="outline"
                size="sm"
                type="button"
                disabled={!data.settings.gfriends || dirty}
                onClick={() => perform("sync")}
              >
                <RiRefreshLine />
                立即同步
              </Button>
            </div>
            <p className="hint">
              头像补全和定时维护优先使用 Gfriends，其次使用已绑定的 AVBase 档案。
              仅供技术、学术交流，禁止商业及盈利用途。姓名在本地匹配，取图时上游可见文件名。
              <a
                className="text-link"
                href="https://github.com/gfriends/gfriends"
                target="_blank"
                rel="noreferrer"
              >
                查看使用条件 ↗
              </a>
            </p>
            <div className="flex flex-wrap gap-4">
              {toggle("gfriends", "启用 Gfriends")}
              {draft.gfriends &&
                toggle("gfriends_daily", "每日 02:15 检查更新")}
              {toggle("face_crop", "自动头像按人脸裁剪")}
            </div>
            {draft.gfriends && (
              <p className="hint">
                {data.index?.version
                  ? "索引 " +
                    data.index.version.slice(0, 10) +
                    " · " +
                    data.index.dirs +
                    " 个目录 · " +
                    data.index.count +
                    " 条映射 · " +
                    timestamp(data.index.checked)
                  : "保存后点击立即同步，再到演员管理预览匹配。"}
              </p>
            )}
            {data.index?.error && (
              <p className="text-warning">{data.index.error}</p>
            )}
          </section>
          {!data.browser && (
            <p className="text-warning">
              未配置远程浏览器，可使用已保存的 AVBase 头像地址和已启用的 Gfriends。
            </p>
          )}
          <div className="grid grid-cols-1 @4xl/settings:grid-cols-2 gap-5 @4xl/settings:gap-10">
            <div className="grid grid-cols-1 content-start gap-5">
              <div className="grid gap-2">
                <strong>新增时自动补图</strong>
                <div className="flex gap-x-6 gap-y-2 flex-wrap">
                  {toggle("discover_avatars", "新演员头像")}
                  {toggle("discover_covers", "新影片封面")}
                </div>
                <p className="hint">
                  头像开关同时控制 AVBase 档案绑定或同步后的补图。
                </p>
              </div>
              <Schedule
                task={{ cron: draft.cron, schedule_enabled: draft.enabled }}
                set={(p) =>
                  patch({
                    enabled: p.schedule_enabled ?? draft.enabled,
                    cron: p.cron ?? draft.cron,
                  })
                }
              />
            </div>
            <div className="grid grid-cols-1 content-start gap-5">
              <div className="grid gap-2">
                <strong>维护范围</strong>
                <div className="flex gap-x-6 gap-y-2 flex-wrap">
                  {toggle("avatars", "演员头像")}
                  {toggle("covers", "影片封面")}
                  {toggle("favorites_only", "仅收藏")}
                </div>
                <p className="hint">
                  优先补缺和处理到期重试，收藏优先。跳过已锁定的图片和暂停维护的演员。
                </p>
              </div>
              <div className="grid gap-4 sm:grid-cols-3">
                {field("avatar_days", "头像刷新周期（天）")}
                {field("cover_days", "封面刷新周期（天）")}
                {field("limit", "每批上限（条）")}
              </div>
              <label className="field">
                失败重试间隔（天）
                <Input
                  placeholder="留空关闭自动重试"
                  value={delays}
                  onChange={(e) => {
                    type(e.target.value);
                    warn("");
                  }}
                />
              </label>
              <p className="hint -mt-3">
                按次填写，用逗号分隔，最多 10
                次。留空关闭网络失败重试。来源明确无图时，30 天后复查。
              </p>
            </div>
          </div>
          {data.latest?.length > 0 && (
            <div className="grid gap-2 p-3 bg-muted">
              <strong>最近维护</strong>
              {data.latest.map((r) => (
                <p key={r.id} className="hint">
                  #{r.id} · {r.task_name} ·{" "}
                  {timestamp(r.finished || r.queued_at)} ·{" "}
                  {
                    (
                      {
                        queued: "排队中",
                        running: "执行中",
                        completed: "已完成",
                        failed: "失败",
                        partial: "部分失败",
                        stopped: "已停止",
                        manual: "需人工处理",
                        waiting_age: "等待确认",
                        interrupted: "已中断",
                      } as Record<string, string>
                    )[r.status]
                  }{" "}
                  · 更新 {r.updated_items}　未变化 {r.duplicates}　跳过{" "}
                  {r.skipped}　失败 {r.failed}
                </p>
              ))}
            </div>
          )}
          {feedback && (
            <p role="status" className="text-link">
              {feedback}
            </p>
          )}
        </fieldset>
        <div className="form-footer flex-wrap items-center">
          <span className="hint mr-auto">
            {dirty ? "请先保存修改" : "立即维护不改变定时设置"}
          </span>
          <Button
            type="button"
            disabled={!!busy || dirty || running}
            variant="outline"
            onClick={() => perform("maintenance")}
          >
            <RiPlayLine />
            立即维护
          </Button>
          <Button disabled={!!busy || !dirty} type="submit">
            保存设置
          </Button>
        </div>
      </form>
      <Dialog
        open={!!plan}
        onOpenChange={(v) => {
          if (!v && !busy) preview(undefined);
        }}
      >
        <DialogContent>
          <DialogTitle>清理无引用图片</DialogTitle>
          {plan && (
            <div className="p-5 grid gap-3">
              {plan.unused.files ? (
                <>
                  <p>
                    将删除 <strong>{plan.unused.files}</strong> 个文件，预计释放{" "}
                    <strong>{bytes(plan.unused.bytes)}</strong>。
                  </p>
                  <p className="hint">
                    请确认图片目录仅由当前实例使用。删除后无法撤销。文件或引用发生变化时需要重新预览。
                  </p>
                </>
              ) : (
                <p>没有可清理的图片。</p>
              )}
            </div>
          )}
          <div className="form-footer flex-wrap">
            <Button
              disabled={!!busy}
              variant="outline"
              onClick={() => preview(undefined)}
            >
              {plan?.revision ? "取消" : "关闭"}
            </Button>
            {plan?.revision && (
              <Button
                disabled={!!busy}
                variant="destructive"
                onClick={() => perform("cleanup")}
              >
                确认删除
              </Button>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
