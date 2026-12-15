import { useEffect, useState } from "react";
import {
  RiRefreshLine,
  RiArrowRightLine,
  RiHistoryLine,
  RiUserSearchLine,
  RiForbidLine,
  RiArrowGoBackLine,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { api, message, timestamp } from "@/lib/api";

type Evidence = {
  same_name: boolean;
  shared: number;
  solo: number;
  smaller: number;
  same_site: boolean;
  together: boolean;
  eligible: boolean;
};
type Pair = Evidence & {
  lo: number;
  hi: number;
  left_name: string;
  right_name: string;
  left_sites: string[];
  right_sites: string[];
  numbers: string[];
  id: number;
  created_at: string;
  reverted_at: string | null;
  method: string;
  evidence: Evidence;
};
type Results = { automatic: boolean; total: number; entries: Pair[] };
const tabs = [
  ["pending", "待确认", RiUserSearchLine],
  ["history", "合并历史", RiHistoryLine],
  ["excluded", "已排除", RiForbidLine],
] as const;
function EvidenceSummary({ data: d }: { data: Evidence }) {
  if (d?.shared === undefined)
    return <span className="hint">手动指定目标</span>;
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs items-center text-muted-foreground">
      <span>
        共同作品 <b className="text-foreground">{d.shared}</b>
      </span>
      <span>
        单人共同作品 <b className="text-foreground">{d.solo}</b>
      </span>
      <span>
        重合率{" "}
        <b className="text-foreground">
          {d.smaller ? Math.round((d.shared * 100) / d.smaller) + "%" : "—"}
        </b>
      </span>
      {d.same_name && <span>名称或别名相同</span>}
      {d.same_site && <span className="text-warning">同站不同 ID</span>}
      {d.together && <span className="text-destructive">曾共同出演</span>}
      {d.eligible && <span className="text-success">符合高可信规则</span>}
    </div>
  );
}

type Action = {
  title: string;
  detail: string;
  path: string;
  body: object;
  method?: string;
};
export function ActorReview({
  version,
  refresh,
  open,
}: {
  version: string;
  refresh: () => void;
  open: (id: number) => void;
}) {
  const [selected, pick] = useState<Pair[]>([]);

  const [tab, select] = useState("pending"),
    [data, set] = useState<Results>(),
    [page, go] = useState(1),
    [busy, pending] = useState(false),
    [error, warn] = useState(""),
    [notice, say] = useState(""),
    [confirm, ask] = useState<Action>();
  useEffect(() => {
    pick([]);
    const ac = new AbortController();
    api<Results>(
      "/actors/matches?tab=" + tab + "&page=" + page,
      undefined,
      ac.signal,
    )
      .then((v) => {
        if (ac.signal.aborted) return;
        if (page > 1 && !v.entries.length) {
          go(page - 1);
          return;
        }
        set(v);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [tab, page, version]);
  async function act(action: Action) {
    pending(true);
    warn("");
    say("");
    try {
      const res = await api<number>(
        action.path,
        action.body,
        undefined,
        action.method,
      );
      say(
        action.path.endsWith("/run")
          ? "已提交匹配任务 #" + res + "，可在执行记录查看结果。"
          : action.title + "已完成",
      );
      ask(undefined);
      refresh();
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  function identity(id: number, name: string, sites: string[]) {
    return (
      <button className="min-w-0 text-left group" onClick={() => open(id)}>
        <span className="text-link font-medium group-hover:underline break-all">
          {name}
        </span>{" "}
        <span className="hint">#{id}</span>
        <span className="block hint break-all">
          {sites?.join("、") || "无站点身份"}
        </span>
      </button>
    );
  }
  return (
    <section className="grid gap-4">
      <div className="flex flex-wrap gap-3 items-center">
        <div className="mr-auto">
          <strong>
            {data?.automatic ? "高可信自动合并已开启" : "仅推荐，人工确认"}
          </strong>
          <p className="hint mt-1">
            采集结束后增量匹配。全量匹配会重新检查全部档案。
          </p>
        </div>
        <Button
          variant="outline"
          disabled={!data || busy}
          onClick={() =>
            ask({
              title: data?.automatic ? "关闭自动合并" : "开启自动合并",
              path: "/actors/matches/settings",
              method: "PUT",
              body: { automatic: !data?.automatic },
              detail: data?.automatic
                ? "之后只生成候选，已完成的合并保持不变。"
                : "后续匹配会自动合并双方唯一的高可信候选，保留较早的档案。名称匹配需要至少 3 部双方单人作品且重合率达到 80%，名称不同需要至少 5 部且重合率达到 90%。同站不同 ID、共同出演或已排除的档案不会自动合并。",
            })
          }
        >
          {data?.automatic ? "关闭自动合并" : "开启自动合并"}
        </Button>
        <Button
          disabled={busy || !data}
          onClick={() => {
            const action = {
              title: "全量匹配",
              path: "/actors/matches/run",
              body: {},
              detail: "已开启自动合并，满足规则的唯一候选将自动合并。",
            };
            if (data?.automatic) ask(action);
            else act(action);
          }}
        >
          <RiRefreshLine />
          全量匹配
        </Button>
      </div>
      <div className="border bg-popover min-w-0">
        <div className="flex gap-1 border-b p-2">
          {tabs.map(([k, label, Icon]) => (
            <Button
              key={k}
              size="sm"
              className={tab === k ? "bg-selection text-link" : ""}
              variant="ghost"
              aria-pressed={tab === k}
              onClick={() => {
                select(k);
                go(1);
                set(undefined);
                warn("");
                say("");
              }}
            >
              <Icon />
              {label}
            </Button>
          ))}
        </div>
        {selected.length > 0 && (
          <div className="flex gap-3 items-center p-3 bg-selection">
            <span className="mr-auto">已选 {selected.length} 组</span>
            <Button variant="outline" size="sm" onClick={() => pick([])}>
              取消选择
            </Button>
            <Button
              size="sm"
              onClick={() =>
                ask({
                  title: "批量合并",
                  detail:
                    "每组保留编号较小的档案，以下为要合并的档案编号。" +
                    selected.map((p) => "#" + p.hi + " → #" + p.lo).join("，"),
                  path: "/actors/matches/merge",
                  body: { pairs: selected.map((p) => [p.lo, p.hi]) },
                })
              }
            >
              批量合并
            </Button>
          </div>
        )}
        {notice && (
          <p className="text-link px-4 py-3 bg-selection" role="status">
            {notice}
          </p>
        )}
        {error && !confirm && (
          <p className="p-4 text-destructive" role="alert">
            {error}
          </p>
        )}
        <div className="divide-y">
          {data?.entries.map((p) => {
            const exclude = {
              title: tab === "excluded" ? "取消排除" : "标记为不同演员",
              path: "/actors/matches/exclude",
              body: { lo: p.lo, hi: p.hi, exclude: tab !== "excluded" },
              detail:
                p.left_name +
                " #" +
                p.lo +
                " 与 " +
                p.right_name +
                " #" +
                p.hi +
                (tab === "excluded"
                  ? " 将重新参与匹配。"
                  : " 将不再互相推荐或合并。"),
            };
            const merge = (reverse: boolean) => {
              const [from, to, name, keep] = reverse
                ? [p.lo, p.hi, p.left_name, p.right_name]
                : [p.hi, p.lo, p.right_name, p.left_name];
              ask({
                title: "确认合并",
                detail:
                  "将 " +
                  name +
                  " #" +
                  from +
                  " 合并到 " +
                  keep +
                  " #" +
                  to +
                  "，保留后者名称及双方来源。" +
                  (p.same_site
                    ? "这两份档案在同站拥有不同 ID，请仔细核实。"
                    : "") +
                  (p.together ? "两人曾共同出演，请核对原始记录。" : ""),
                path: "/actors/" + from + "/merge",
                body: { target_id: to, confirm_same_site: p.same_site },
              });
            };
            return (
              <article
                className="grid gap-3 p-4 sm:p-5"
                key={p.id || p.lo + "-" + p.hi}
              >
                {tab === "pending" ? (
                  <>
                    <div className="grid grid-cols-2 gap-3">
                      {identity(p.lo, p.left_name, p.left_sites)}
                      {identity(p.hi, p.right_name, p.right_sites)}
                    </div>
                    <div className="flex flex-wrap items-center gap-3">
                      <EvidenceSummary data={p} />
                      {p.eligible && (
                        <label className="flex gap-1.5 items-center text-xs sm:ml-auto">
                          <input
                            type="checkbox"
                            checked={selected.includes(p)}
                            onChange={(e) =>
                              pick(
                                e.target.checked
                                  ? [...selected, p]
                                  : selected.filter((x) => x !== p),
                              )
                            }
                          />
                          选择此组
                        </label>
                      )}
                    </div>
                    {!!p.numbers?.length && (
                      <details className="text-xs">
                        <summary className="cursor-pointer text-link">
                          查看共同作品{p.shared > 20 ? "（前 20 条）" : ""}
                        </summary>
                        <div className="flex flex-wrap gap-2 mt-2">
                          {p.numbers.map((n) => (
                            <a
                              className="border px-2 py-1 hover:text-link"
                              key={n}
                              href={"#library?q=" + encodeURIComponent(n)}
                            >
                              {n}
                            </a>
                          ))}
                        </div>
                      </details>
                    )}
                    <div className="flex gap-2 justify-end items-center flex-wrap">
                      <Button
                        size="sm"
                        variant="ghost"
                        className="mr-auto"
                        onClick={() => ask(exclude)}
                      >
                        不同演员
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => merge(true)}
                      >
                        保留 #{p.hi}
                      </Button>
                      <Button size="sm" onClick={() => merge(false)}>
                        保留 #{p.lo}
                      </Button>
                    </div>
                  </>
                ) : (
                  <>
                    <div className="flex flex-wrap items-center gap-2 break-all">
                      <strong>
                        {p.right_name} #{p.hi}
                      </strong>
                      {tab === "history" ? (
                        <RiArrowRightLine size={16} />
                      ) : (
                        " / "
                      )}
                      <strong>
                        {p.left_name} #{p.lo}
                      </strong>
                      <time className="sm:ml-auto hint">
                        {timestamp(p.created_at)}
                      </time>
                    </div>
                    {tab === "history" && <EvidenceSummary data={p.evidence} />}
                    <div className="flex gap-3 items-center justify-end">
                      {tab === "excluded" ? (
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => ask(exclude)}
                        >
                          取消排除
                        </Button>
                      ) : (
                        <>
                          <span className="hint mr-auto">
                            {p.method === "auto" ? "自动合并" : "人工确认"}
                          </span>
                          {p.reverted_at ? (
                            <span className="hint">已撤销</span>
                          ) : (
                            <Button
                              variant="outline"
                              size="sm"
                              onClick={() =>
                                ask({
                                  title: "撤销合并",
                                  detail:
                                    "恢复两份档案及各自的来源和出演记录。两份档案将加入排除列表，防止再次自动合并。",
                                  path: "/actors/merges/" + p.id + "/undo",
                                  body: {},
                                })
                              }
                            >
                              <RiArrowGoBackLine />
                              撤销合并
                            </Button>
                          )}
                        </>
                      )}
                    </div>
                  </>
                )}
              </article>
            );
          })}
          {!data?.entries.length && (
            <p className="p-10 text-center hint">
              {!data
                ? "正在读取…"
                : tab === "pending"
                  ? "暂无待确认档案，可执行全量匹配。"
                  : tab === "history"
                    ? "暂无合并记录"
                    : "暂无排除记录"}
            </p>
          )}
        </div>
        {data && (
          <div className="border-t p-3 flex items-center gap-2">
            <span className="hint mr-auto">共 {data.total} 组</span>
            <Button
              variant="outline"
              size="sm"
              disabled={page === 1}
              onClick={() => go(page - 1)}
            >
              上一页
            </Button>
            {page}
            <Button
              variant="outline"
              size="sm"
              disabled={page * 20 >= data.total}
              onClick={() => go(page + 1)}
            >
              下一页
            </Button>
          </div>
        )}
      </div>
      {confirm && (
        <Dialog
          open
          onOpenChange={(v) => {
            if (!v && !busy) {
              ask(undefined);
              warn("");
            }
          }}
        >
          <DialogContent>
            <DialogTitle>{confirm.title}</DialogTitle>
            <div className="p-6 break-words">
              {confirm.detail}
              {error && (
                <p className="text-destructive mt-3" role="alert">
                  {error}
                </p>
              )}
            </div>
            <div className="form-footer">
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => {
                  ask(undefined);
                  warn("");
                }}
              >
                取消
              </Button>
              <Button disabled={busy} onClick={() => act(confirm)}>
                确认
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </section>
  );
}
