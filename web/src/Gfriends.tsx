import { useEffect, useState } from "react";
import { api, message, type Run } from "./lib/api";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";
type Choice = {
  key: string;
  directory: string;
  file: string;
  name: string;
  reason: string;
  excluded: boolean;
};
type Report = {
  revision: string;
  match: { reason: string; candidates: Choice[] | null };
};
export function Gfriends({
  path,
  update,
}: {
  path: string;
  update: () => void;
}) {
  const [result, set] = useState<Report>(),
    [offset, page] = useState(0),
    [error, warn] = useState(""),
    [job, watch] = useState(0),
    [busy, pending] = useState(false);
  const endpoint = path + "/gfriends";
  useEffect(() => {
    const ac = new AbortController();
    api<Report>(endpoint, undefined, ac.signal)
      .then((r) => {
        if (!ac.signal.aborted) set(r);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [endpoint]);
  useEffect(() => {
    if (!job) return;
    const ac = new AbortController();
    const timer = setInterval(async () => {
      try {
        const r = await api<Run>("/runs/" + job, undefined, ac.signal);
        if (
          ac.signal.aborted ||
          ["running", "queued", "waiting_age"].includes(r.status)
        )
          return;
        watch(0);
        update();
        if (r.status === "completed") success("候选图片已加载");
        else warn(r.errors?.[0] || "请查看执行记录");
      } catch (e) {
        if (!ac.signal.aborted) {
          watch(0);
          warn(message(e));
        }
      }
    }, 1600);
    return () => {
      clearInterval(timer);
      ac.abort();
    };
  }, [job, update]);
  async function act(action: string, key = "") {
    pending(true);
    warn("");
    try {
      const id = await api<number>(endpoint, {
        action,
        key,
        revision: result?.revision,
        offset,
      });
      if (id) {
        watch(id);
        success("候选任务 #" + id + " 已入队");
      } else {
        set(await api<Report>(endpoint));
        update();
        success(action === "restore" ? "已恢复候选" : "已排除候选");
      }
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  if (!result?.match)
    return error ? <p className="text-destructive">{error}</p> : null;
  const list = result.match.candidates || [];
  return (
    <section className="grid gap-2 pt-3 border-t">
      <div className="flex justify-between items-center">
        <strong>Gfriends · {list.length}</strong>
        <span className="hint">{result.match.reason}</span>
      </div>
      {list.slice(offset, offset + 5).map((c) => (
        <div key={c.key} className="flex items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="truncate text-sm" title={c.file}>
              {c.name} · {c.directory}
            </div>
            <p className="hint">
              {c.reason}{" "}
              {c.file.includes("?t=") &&
                " · " +
                  new Date(
                    Number(c.file.split("?t=")[1]) * 1000,
                  ).toLocaleDateString()}
            </p>
          </div>
          <Button
            size="sm"
            variant="ghost"
            disabled={busy || !!job}
            onClick={() => act(c.excluded ? "restore" : "exclude", c.key)}
          >
            {c.excluded ? "恢复" : "排除"}
          </Button>
        </div>
      ))}
      {list.length > 0 && (
        <div className="flex gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={offset === 0}
            onClick={() => page(offset - 5)}
          >
            上一页
          </Button>
          <Button
            className="flex-1"
            size="sm"
            variant="outline"
            disabled={
              busy ||
              !!job ||
              list.slice(offset, offset + 5).every((c) => c.excluded)
            }
            onClick={() => act("fetch")}
          >
            {job ? "正在获取…" : "加载本页候选"}
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={offset + 5 >= list.length}
            onClick={() => page(offset + 5)}
          >
            下一页
          </Button>
        </div>
      )}
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
    </section>
  );
}
