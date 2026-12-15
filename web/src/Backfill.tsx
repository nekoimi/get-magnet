import { useState, useEffect } from "react";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { api, message, type Source } from "@/lib/api";
export function Backfill({
  series = false,
  sources,
  configured,
  refresh,
  close,
}: {
  series?: boolean;
  sources: Source[];
  configured: boolean;
  refresh: () => void;
  close: () => void;
}) {
  const path = series ? "/series/backfill" : "/actors/backfill";
  const [counts, set] = useState<Record<string, number>>(),
    [source, select] = useState(""),
    [busy, pending] = useState(false),
    [error, warn] = useState("");
  useEffect(() => {
    const ac = new AbortController();
    api<Record<string, number>>(path, undefined, ac.signal)
      .then((v) => {
        set(v);
        select(Object.keys(v).find((k) => v[k]) || Object.keys(v)[0] || "");
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [path]);
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>{series ? "补全系列" : "补全站点身份"}</DialogTitle>
        <div className="grid gap-4 p-6">
          <label className="field">
            采集源
            <select value={source} onChange={(e) => select(e.target.value)}>
              {sources
                .filter((s) => counts?.[s.key] !== undefined)
                .map((s) => (
                  <option key={s.key} value={s.key}>
                    {s.name}
                  </option>
                ))}
            </select>
          </label>
          {counts && (
            <strong>
              {counts[source]
                ? "待补全 " +
                  counts[source] +
                  (series ? " 条来源记录" : " 条资料")
                : "当前来源没有待补全的资料"}
            </strong>
          )}
          <p className="hint">
            {series
              ? "通过远程浏览器检查历史来源的系列信息，保留影片收藏、分类和磁力链接。"
              : "通过远程浏览器重新读取资料详情，只补充演员姓名和站点身份。"}
            手动调整过的关联会跳过，可在执行记录中查看进度或停止。
          </p>
          {!configured && <p className="text-warning">请先配置远程浏览器。</p>}
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
        </div>
        <div className="form-footer">
          <Button variant="outline" onClick={close}>
            取消
          </Button>
          <Button
            disabled={!counts?.[source] || !configured || busy}
            onClick={async () => {
              pending(true);
              try {
                const res = await api<{ id: number }>(path, {
                  source,
                });
                if (!res.id) {
                  warn("当前没有待补全的资料");
                  return;
                }
                refresh();
                close();
                location.hash = "runs";
              } catch (e) {
                warn(message(e));
              } finally {
                pending(false);
              }
            }}
          >
            加入队列
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
