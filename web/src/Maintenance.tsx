import { useEffect, useState } from "react";
import { RiCalendarScheduleLine } from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { success } from "@/components/ui/toast";
import {
  api,
  message,
  timestamp,
  profileProviders,
  type ActorDetailData,
} from "@/lib/api";

const intervals = [
  ["favorite_days", "收藏演员"],
  ["regular_days", "普通演员"],
  ["incomplete_days", "档案不完整"],
  ["missing_days", "未匹配"],
  ["retry_days", "失败重试"],
] as const;
type Settings = Record<(typeof intervals)[number][0], number> & {
  enabled: boolean;
  favorites_only: boolean;
  on_discovery: boolean;
  avbase: boolean;
  auto_bind_name: boolean;
  jawiki: boolean;
  cron: string;
  translate: boolean;
  limit: number;
};
type Response = { settings: Settings; translation_enabled: boolean };
export function Maintenance({
  close,
  refresh,
}: {
  close: () => void;
  refresh: () => void;
}) {
  const [data, set] = useState<Response>(),
    [error, warn] = useState(""),
    [busy, pending] = useState(false),
    [dirty, mark] = useState(false),
    [next, preview] = useState("");
  const settings = data?.settings;
  const cron = settings?.cron;
  useEffect(() => {
    const ac = new AbortController();
    api<Response>("/actors/maintenance", undefined, ac.signal)
      .then(set)
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, []);
  useEffect(() => {
    preview("");
    if (!cron) return;
    const ac = new AbortController();
    const timer = setTimeout(
      () =>
        api<string[]>("/tasks/cron-preview", { cron }, ac.signal)
          .then((times) => preview("下次检查　" + timestamp(times[0])))
          .catch((e) => {
            if (!ac.signal.aborted) preview(message(e));
          }),
      300,
    );
    return () => {
      ac.abort();
      clearTimeout(timer);
    };
  }, [cron]);
  function update(p: Partial<Settings>) {
    if (data) {
      set({ ...data, settings: { ...data.settings, ...p } });
      mark(true);
      warn("");
    }
  }
  function check(
    key: "enabled" | "on_discovery" | "avbase" | "jawiki" | "translate" | "auto_bind_name",
    label: string,
  ) {
    return (
      <label className="flex gap-2 items-center">
        <input
          type="checkbox"
          checked={!!settings?.[key]}
          disabled={
            key === "translate" &&
            !data?.translation_enabled &&
            !settings?.translate
          }
          onChange={(e) => update({ [key]: e.target.checked })}
        />
        {label}
      </label>
    );
  }
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent className="actor-editor">
        <DialogTitle>自动维护</DialogTitle>
        {settings ? (
          <form
            className="flex min-h-0 flex-col"
            onSubmit={async (e) => {
              e.preventDefault();
              pending(true);
              warn("");
              try {
                await api("/actors/maintenance", settings, undefined, "PUT");
                success("已保存自动维护设置");
                mark(false);
                refresh();
              } catch (e) {
                warn(message(e));
              } finally {
                pending(false);
              }
            }}
          >
            <div className="min-h-0 overflow-auto">
              <fieldset
                disabled={busy}
                className="grid gap-5 min-w-0 p-5 sm:p-6"
              >
                <div className="grid gap-4 sm:grid-cols-2 items-center">
                  <div className="font-medium">
                    {check("enabled", "启用演员档案维护")}
                  </div>
                  <select
                    aria-label="维护范围"
                    value={settings.favorites_only ? "favorites" : "all"}
                    onChange={(e) =>
                      update({ favorites_only: e.target.value === "favorites" })
                    }
                  >
                    <option value="all">全部演员</option>
                    <option value="favorites">仅收藏演员</option>
                  </select>
                </div>
                <div className="border-t pt-4 grid gap-3">
                  <strong>档案来源</strong>
                  <div className="flex gap-5 flex-wrap">
                    {check("avbase", "AVBase")}
                    {check("jawiki", "日文维基百科")}
                  </div>
                  <p className="hint">
                    通过远程浏览器查询 AVBase，再用维基补空。两个来源都保留已锁定字段，跳过待确认和已排除的身份。
                  </p>
                  {check("on_discovery", "影片采集后立即检查新发现的演员")}
                </div>
                <div className="border-t pt-4 grid gap-2">
                  <strong>自动绑定</strong>
                  <p className="hint">
                    候选唯一且无冲突时，姓名或别名与完整生日一致即可绑定。AVBase 也可按主名和一部共同单人作品，或别名和两部共同单人作品绑定。
                  </p>
                  {check("auto_bind_name", "允许 AVBase 仅凭唯一主名自动绑定")}
                  <p className="hint">
                    缺少生日和作品佐证时可能误绑同名演员。保存后对手动补全和自动维护均生效。已有候选可在「补全档案」中批量复核。
                  </p>
                </div>
                <div className="grid gap-4 border-t pt-4">
                  <div className="grid gap-4 sm:grid-cols-[2fr_1fr]">
                    <label className="field">
                      定时检查（上海时间）
                      <Input
                        required
                        className="font-mono"
                        value={settings.cron}
                        onChange={(e) => update({ cron: e.target.value })}
                      />
                    </label>
                    <label className="field">
                      每批人数上限
                      <Input
                        required
                        min={1}
                        max={500}
                        type="number"
                        value={settings.limit || ""}
                        onChange={(e) =>
                          update({ limit: Number(e.target.value) })
                        }
                      />
                    </label>
                  </div>
                  <p className="hint -mt-2">
                    {settings.enabled ? next : "未启用，保存后不会自动执行。"}
                  </p>
                  <strong>刷新间隔（天）</strong>
                  <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
                    {intervals.map(([key, label]) => (
                      <label key={key} className="field">
                        {label}
                        <Input
                          required
                          min={1}
                          max={365}
                          type="number"
                          value={settings[key] || ""}
                          onChange={(e) =>
                            update({ [key]: Number(e.target.value) })
                          }
                        />
                      </label>
                    ))}
                  </div>
                  <p className="hint">
                    缺少生日、身高或原文简介视为档案不完整。已绑定的收藏演员优先按收藏间隔刷新。
                  </p>
                </div>
                <div className="border-t pt-4 grid gap-2">
                  {check("translate", "自动翻译中文简介")}
                  <p className="hint">
                    仅将缺少译文或原文已变化的简介发送至
                    <a href="#settings" className="text-link">
                      平台翻译服务
                    </a>
                    。手填内容默认锁定。
                    {!data.translation_enabled && "请先在系统设置中启用翻译。"}
                  </p>
                </div>
              </fieldset>
            </div>
            {error && (
              <p role="alert" className="px-5 pb-3 text-destructive">
                {error}
              </p>
            )}
            <div className="form-footer flex-wrap items-center shrink-0 max-sm:gap-2 max-sm:px-3">
              <Button
                variant="outline"
                className="mr-auto"
                type="button"
                disabled={!settings.enabled || busy || dirty}
                title={dirty ? "请先保存设置" : undefined}
                onClick={async () => {
                  pending(true);
                  warn("");
                  try {
                    const id = await api<number>("/actors/maintenance/run", {});
                    success(
                      id
                        ? "已加入维护队列 #" + id
                        : "暂无到期演员或已有维护任务",
                    );
                    refresh();
                    if (id) {
                      close();
                      location.hash = "runs";
                    }
                  } catch (e) {
                    warn(message(e));
                  } finally {
                    pending(false);
                  }
                }}
              >
                检查到期档案
              </Button>
              <Button
                variant="outline"
                type="button"
                onClick={close}
                disabled={busy}
              >
                完成
              </Button>
              <Button type="submit" disabled={busy || !dirty}>
                保存设置
              </Button>
            </div>
          </form>
        ) : (
          <p className="p-6">{error || "读取设置中…"}</p>
        )}
      </DialogContent>
    </Dialog>
  );
}

const outcomes: Record<string, string> = {
  bound: "已绑定",
  pending: "待确认",
  rejected: "已排除",
  skipped: "未匹配",
  failed: "失败",
  translated: "已翻译",
};
export function MaintenanceCard({
  actor,
  refresh,
}: {
  actor: ActorDetailData;
  refresh: () => void;
}) {
  const m = actor.maintenance;
  const [busy, pending] = useState(false),
    [error, warn] = useState("");
  if (!m) return null;
  const active = m.enabled && m.eligible;
  return (
    <section className="border bg-popover p-5 grid gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="flex items-center gap-2 text-base">
          <RiCalendarScheduleLine size={18} />
          自动维护
        </h2>
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={async () => {
            pending(true);
            warn("");
            try {
              await api(
                "/actors/" + actor.id + "/maintenance",
                { paused: !m.paused },
                undefined,
                "PATCH",
              );
              success(
                m.paused ? "已恢复此演员的维护资格" : "已暂停此演员的自动维护",
              );
              refresh();
            } catch (e) {
              warn(message(e));
            } finally {
              pending(false);
            }
          }}
        >
          {m.paused ? "恢复维护" : "暂停维护"}
        </Button>
      </div>
      <p className="hint flex items-center gap-3">
        {m.paused
          ? "此演员已暂停"
          : !m.enabled
            ? "全局维护未启用"
            : !m.eligible
              ? "不在当前维护范围"
              : "参与自动维护"}
        <a href="#actors?maintenance=1" className="text-link">
          维护设置
        </a>
      </p>
      {m.attempts.map((a) => (
        <div key={a.provider} className="border-t pt-3">
          <div className="flex justify-between gap-2">
            <span>
              {a.provider === "translation"
                ? "中文简介"
                : profileProviders[a.provider]}
            </span>
            <span className="hint">{outcomes[a.outcome] || "尚未执行"}</span>
          </div>
          <p className="hint">
            {a.last && "最近尝试 " + timestamp(a.last) + "　"}
            {active &&
              (a.provider !== "translation" || actor.translation_enabled) &&
              a.next &&
              (new Date(a.next).getTime() <= Date.now()
                ? "已到期"
                : "下次到期 " + timestamp(a.next))}
          </p>
          {a.error && <p className="text-destructive">{a.error}</p>}
        </div>
      ))}
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
    </section>
  );
}
