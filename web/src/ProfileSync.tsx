import { useState } from "react";
import { RiExternalLinkLine, RiLockLine } from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { success } from "@/components/ui/toast";
import {
  api,
  message,
  timestamp,
  type ActorDetailData,
  type ProfileSource,
} from "@/lib/api";
import { profileFields } from "./ActorProfile";

type Props = { actor: ActorDetailData; changed: () => void };
export function ProfileJob({
  actor,
  close,
  changed,
}: {
  actor?: ActorDetailData;
  close: () => void;
  changed: (runId: number) => void;
}) {
  const [busy, set] = useState(false),
    [error, warn] = useState("");
  const bound = actor?.profile_sources?.find((s) => s.status === "bound");
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>{actor ? "补全演员档案" : "批量补全档案"}</DialogTitle>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            const data = new FormData(e.currentTarget);
            set(true);
            warn("");
            try {
              const id = actor
                ? await api<number>("/actors/" + actor.id + "/profiles", {
                    url: String(data.get("url") || "").trim(),
                  })
                : await api<number>("/actors/profiles", {
                    scope: data.get("scope"),
                  });
              success("档案补全已加入队列 #" + id);
              changed(id);
              close();
              if (!actor) location.hash = "runs";
            } catch (e) {
              warn(message(e));
            } finally {
              set(false);
            }
          }}
        >
          <div className="grid gap-4 p-6">
            {actor ? (
              <>
                <div className="break-all">
                  演员　<strong>{actor.name}</strong>
                </div>
                {bound && (
                  <p>
                    将核对已绑定的 AVBase 身份 #{bound.external_id}
                    。如主页已改名，可填写新地址。
                  </p>
                )}
                <label className="field">
                  AVBase 演员主页（可选）
                  <Input
                    type="url"
                    name="url"
                    maxLength={1024}
                    placeholder="https://www.avbase.net/talents/…"
                  />
                </label>
                <p className="hint">
                  {bound
                    ? "留空则刷新已绑定页面。"
                    : "留空按演员名查找。手动指定的页面需要你确认后才会绑定。"}
                </p>
              </>
            ) : (
              <label className="field">
                补全范围
                <select name="scope" defaultValue="missing">
                  <option value="missing">
                    未匹配演员（跳过已绑定和待确认）
                  </option>
                  <option value="favorites">收藏演员</option>
                  <option value="all">全部演员</option>
                </select>
              </label>
            )}
            <p className="bg-muted p-3 text-sm leading-6">
              将用演员名和别名访问 AVBase
              公开档案，作品编号仅在本地比对。锁定字段会保留，未锁定字段可能更新。
            </p>
            <p className="hint">
              姓名和至少两部单人作品一致且无冲突时自动绑定。其他候选在「档案待确认」中核对。
              {!actor && "收藏演员优先，可在执行记录中停止任务。"}
            </p>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
          </div>
          <div className="form-footer">
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={close}
            >
              取消
            </Button>
            <Button type="submit" disabled={busy}>
              加入队列
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

const actions = { bind: "确认绑定", reject: "排除此人", unbind: "解除绑定" };
type Action = keyof typeof actions;

export function ProfileSources({
  actor,
  changed,
  start,
}: Props & { start: () => void }) {
  const [confirm, ask] = useState<{ source: ProfileSource; action: Action }>();
  const [busy, set] = useState(false),
    [error, warn] = useState("");
  function decide(source: ProfileSource, action: Action) {
    warn("");
    ask({ source, action });
  }
  const records = actor.profile_sources || [];
  return (
    <section className="grid grid-cols-1 gap-3">
      {!records.length && (
        <div className="flex items-center gap-3 justify-between border p-4">
          <p className="hint">尚未绑定 AVBase 演员档案</p>
          <Button size="sm" variant="outline" onClick={start}>
            查找档案
          </Button>
        </div>
      )}
      {records.map((s) => {
        const bound = s.status === "bound";
        return (
          <div
            className="border bg-popover p-4 grid grid-cols-1 gap-3 wrap-anywhere"
            key={s.external_id}
          >
            <div className="flex items-center gap-3 flex-wrap">
              <span
                className={
                  "text-xs px-2 py-1 " +
                  (bound ? "bg-muted text-success" : "bg-selection text-link")
                }
              >
                {bound ? "AVBase 已绑定" : "AVBase 待确认"}
              </span>
              <a
                target="_blank"
                rel="noreferrer"
                href={s.url}
                className="text-link inline-flex gap-1 items-center hover:underline"
              >
                {s.name}
                <RiExternalLinkLine size={15} />
              </a>
              <span className="hint">
                #{s.external_id} · {timestamp(s.fetched_at)}
              </span>
              <div className="ml-auto flex gap-2">
                {bound ? (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => decide(s, "unbind")}
                  >
                    解除绑定
                  </Button>
                ) : (
                  <>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => decide(s, "reject")}
                    >
                      排除此人
                    </Button>
                    <Button size="sm" onClick={() => decide(s, "bind")}>
                      核对并绑定
                    </Button>
                  </>
                )}
              </div>
            </div>
            <p className="hint">
              {s.reason}
              {s.aliases?.length ? " · 别名 " + s.aliases.join("、") : ""}
              {s.common?.length ? " · 共同单人作品 " + s.common.join("、") : ""}
            </p>
            <details open={!bound}>
              <summary className="cursor-pointer text-link">
                查看来源资料
              </summary>
              <dl className="mt-3 grid grid-cols-2 md:grid-cols-3 gap-3">
                {profileFields.map(({ key, label, unit }) =>
                  s.profile[key] ? (
                    <div key={key}>
                      <dt className="hint flex items-center gap-1">
                        {label}
                        {actor.profile?.locked_fields.includes(key) && (
                          <RiLockLine size={12} aria-label="本地已锁定" />
                        )}
                      </dt>
                      <dd>
                        {s.profile[key]} {unit}
                      </dd>
                    </div>
                  ) : null,
                )}
              </dl>
              {s.biography && (
                <p className="mt-3 whitespace-pre-wrap">{s.biography}</p>
              )}
            </details>
          </div>
        );
      })}
      {confirm && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open && !busy) ask(undefined);
          }}
        >
          <DialogContent>
            <DialogTitle>{actions[confirm.action]}</DialogTitle>
            <div className="grid gap-3 p-6 break-all">
              <p>
                {actor.name} · AVBase「{confirm.source.name}」 #
                {confirm.source.external_id}
              </p>
              <p>
                {confirm.action === "bind"
                  ? "请确认是同一位演员。将写入来源中的非空资料，保留锁定字段，并排除其他候选。"
                  : confirm.action === "reject"
                    ? "后续按名称查找会跳过该候选。仍可手动指定主页重新核对。"
                    : "已同步的个人资料将保留，按名称查找时跳过该身份。"}
              </p>
              {error && (
                <p role="alert" className="text-destructive">
                  {error}
                </p>
              )}
            </div>
            <div className="form-footer">
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => ask(undefined)}
              >
                取消
              </Button>
              <Button
                disabled={busy}
                onClick={async () => {
                  set(true);
                  try {
                    await api(
                      "/actors/" + actor.id + "/profiles",
                      {
                        action: confirm.action,
                        external_id: confirm.source.external_id,
                      },
                      undefined,
                      "PATCH",
                    );
                    success(
                      confirm.action === "bind"
                        ? "已绑定并同步档案"
                        : confirm.action === "reject"
                          ? "已排除候选"
                          : "已解除绑定",
                    );
                    ask(undefined);
                    changed();
                  } catch (e) {
                    warn(message(e));
                  } finally {
                    set(false);
                  }
                }}
              >
                {actions[confirm.action]}
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </section>
  );
}
