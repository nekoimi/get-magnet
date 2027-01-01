import { useEffect, useState } from "react";
import { RiExternalLinkLine, RiLockLine } from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { success } from "@/components/ui/toast";
import {
  api,
  message,
  profileProviders,
  timestamp,
  type ProfileProvider,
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
  const [provider, choose] = useState<ProfileProvider>("avbase");
  const [scope, setScope] = useState("missing");
  const recheck = !actor && scope === "pending";
  const site = profileProviders[provider];
  const wiki = provider === "jawiki";
  const bound = actor?.profile_sources?.find(
    (s) => s.provider === provider && s.status === "bound",
  );
  const [nameOnly, setNameOnly] = useState<boolean>();
  useEffect(() => {
    if (wiki || bound) return;
    const ac = new AbortController();
    api<{ settings: { auto_bind_name: boolean } }>(
      "/actors/maintenance",
      undefined,
      ac.signal,
    )
      .then(({ settings }) => setNameOnly(!!settings.auto_bind_name))
      .catch(() => setNameOnly(undefined));
    return () => ac.abort();
  }, [wiki, bound]);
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
                    provider,
                    url: String(data.get("url") || "").trim(),
                  })
                : await api<number>("/actors/profiles", {
                    provider,
                    scope,
                  });
              success((recheck ? "档案复核" : "档案补全") + "已加入队列 #" + id);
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
            <label className="field">
              档案来源
              <select
                value={provider}
                disabled={busy}
                onChange={(e) => {
                  choose(e.target.value as ProfileProvider);
                  warn("");
                }}
              >
                {Object.entries(profileProviders).map(([key, name]) => (
                  <option key={key} value={key}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
            {actor ? (
              <>
                <div className="break-all">
                  演员　<strong>{actor.name}</strong>
                </div>
                {bound && (
                  <p>
                    将核对已绑定的 {site} 身份 #{bound.external_id}
                    。如主页已改名，可填写新地址。
                  </p>
                )}
                <label className="field">
                  {site} {wiki ? "人物词条" : "演员主页"}（可选）
                  <Input
                    key={provider}
                    type="url"
                    name="url"
                    maxLength={1024}
                    placeholder={
                      wiki
                        ? "https://ja.wikipedia.org/wiki/…"
                        : "https://www.avbase.net/talents/…"
                    }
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
                <select
                  value={scope}
                  disabled={busy}
                  onChange={(e) => {
                    setScope(e.target.value);
                    warn("");
                  }}
                >
                  <option value="missing">
                    未匹配演员（跳过此来源已绑定和待确认的演员）
                  </option>
                  <option value="pending">复核待确认档案（按当前规则自动绑定）</option>
                  <option value="favorites">收藏演员</option>
                  <option value="all">全部演员</option>
                </select>
              </label>
            )}
            <p className="bg-muted p-3 text-sm leading-6">
              {recheck
                ? "使用已保存的候选重新判断，不重新抓取档案。跳过已暂停维护的演员。"
                : bound
                  ? "将访问已绑定页面或指定地址。"
                  : "将用演员名和别名或指定地址访问" + site + "。"}
              {wiki
                ? "仅填补未锁定的空项，保留已有值。"
                : "绑定后可能更新未锁定的资料。"}
            </p>
            {!bound && (
              <p className="hint">
                候选唯一且无冲突时，姓名或别名与完整生日一致即可自动绑定。
                {!wiki &&
                  (nameOnly
                    ? "已允许 AVBase 仅凭唯一主名绑定，可能误绑同名演员。"
                    : "AVBase 也可按主名和一部共同单人作品，或别名和两部共同单人作品绑定。")}
                {!wiki && nameOnly === undefined && "仅凭主名绑定以「自动维护」中的设置为准。"}
                {recheck && "手动指定的页面仍需确认。"}
                {!actor && "收藏演员优先，可在执行记录中停止任务。"}
              </p>
            )}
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

const actions = {
  bind: "确认绑定",
  reject: "排除此人",
  unbind: "解除绑定",
  adopt: "采纳并锁定",
};
type Action = keyof typeof actions;

export function ProfileSources({
  actor,
  changed,
  start,
}: Props & { start: () => void }) {
  const [confirm, ask] = useState<{
    source: ProfileSource;
    action: Action;
    field?: string;
    description?: string;
  }>();
  const [busy, set] = useState(false),
    [error, warn] = useState("");
  function decide(source: ProfileSource, action: Action) {
    warn("");
    ask({ source, action });
  }
  function adopt(source: ProfileSource, field: string, description: string) {
    warn("");
    ask({ source, action: "adopt", field, description });
  }
  const records = actor.profile_sources || [];
  return (
    <section className="grid grid-cols-1 gap-3">
      {!records.length && (
        <div className="flex items-center gap-3 justify-between border p-4">
          <p className="hint">尚未绑定外部演员档案</p>
          <Button size="sm" variant="outline" onClick={start}>
            查找档案
          </Button>
        </div>
      )}
      {records.map((s) => {
        const bound = s.status === "bound";
        const values = profileFields
          .map(({ key, label, unit }) => ({
            key,
            label,
            unit,
            local: actor.profile?.[key],
            observed: s.profile[key],
          }))
          .filter((v) => v.observed);
        const fields = s.biography
          ? [
              ...values,
              {
                key: "biography",
                label: "简介",
                unit: undefined,
                local: actor.biography,
                observed: s.biography,
              },
            ]
          : values;
        const differences = fields.filter(
          (v) => v.local && v.local !== v.observed,
        ).length;
        return (
          <div
            className="border bg-popover p-4 grid grid-cols-1 gap-3 wrap-anywhere"
            key={s.provider + ":" + s.external_id}
          >
            <div className="flex items-center gap-3 flex-wrap">
              <span
                className={
                  "text-xs px-2 py-1 " +
                  (bound ? "bg-muted text-success" : "bg-selection text-link")
                }
              >
                {profileProviders[s.provider]} {bound ? "已绑定" : "待确认"}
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
                {differences > 0 && (
                  <span className="ml-2 text-xs text-warning">
                    {differences} 项与本地不同
                  </span>
                )}
              </summary>
              {fields.length === 0 ? (
                <p className="hint mt-3">该来源暂无可补全的字段。</p>
              ) : (
                <div className="mt-3 text-sm">
                  <div className="grid grid-cols-[5rem_1fr_1fr] gap-3 bg-muted px-2 py-2 hint sm:grid-cols-[6rem_1fr_1fr_5rem]">
                    <span>字段</span>
                    <span>本地资料</span>
                    <span>{profileProviders[s.provider]}</span>
                  </div>
                  {fields.map(({ key, label, unit, local, observed }) => {
                    const locked = actor.profile?.locked_fields.includes(key);
                    const origin = actor.profile_origins?.[key];
                    const different = local !== observed;
                    return (
                      <div
                        key={key}
                        className="grid grid-cols-[5rem_1fr_1fr] sm:grid-cols-[6rem_1fr_1fr_5rem] gap-x-3 max-sm:text-xs gap-y-1 items-center border-b px-2 py-2"
                      >
                        <span className="inline-flex items-center gap-1 text-xs sm:text-sm text-muted-foreground">
                          {label}
                          {locked && (
                            <RiLockLine size={13} aria-label="本地已锁定" />
                          )}
                        </span>
                        <span className="whitespace-pre-wrap">
                          {local || "—"}
                          {local && unit && " " + unit}
                          {origin && (
                            <span className="block hint">
                              {profileProviders[origin]}
                            </span>
                          )}
                        </span>
                        <span
                          className={
                            "whitespace-pre-wrap " +
                            (different ? "text-link" : "")
                          }
                        >
                          {observed}
                          {unit && " " + unit}
                        </span>
                        {bound && different && !locked && (
                          <Button
                            size="sm"
                            variant="outline"
                            className="max-sm:col-start-3 justify-self-start"
                            aria-label={
                              "采纳" +
                              profileProviders[s.provider] +
                              "的" +
                              label
                            }
                            onClick={() =>
                              adopt(
                                s,
                                key,
                                label +
                                  "将从「" +
                                  (local || "空白") +
                                  "」改为「" +
                                  observed +
                                  "」并锁定。可在编辑档案中解锁。",
                              )
                            }
                          >
                            采纳
                          </Button>
                        )}
                      </div>
                    );
                  })}
                </div>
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
                {actor.name} · {profileProviders[confirm.source.provider]}「
                {confirm.source.name}」 #{confirm.source.external_id}
              </p>
              <p>
                {confirm.action === "adopt"
                  ? confirm.description
                  : confirm.action === "bind"
                    ? "请确认是同一位演员。" +
                      (confirm.source.provider === "jawiki"
                        ? "仅填补未锁定的空项。"
                        : "将更新未锁定的资料。") +
                      "仅排除该来源下的其他候选。"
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
                        provider: confirm.source.provider,
                        field: confirm.field,
                        fetched_at: confirm.source.fetched_at,
                        external_id: confirm.source.external_id,
                      },
                      undefined,
                      "PATCH",
                    );
                    success(
                      confirm.action === "adopt"
                        ? "已采纳来源值并锁定字段"
                        : confirm.action === "bind"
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
