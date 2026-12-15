import { useState } from "react";
import { RiArrowRightLine } from "@remixicon/react";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api, message, type Catalog } from "@/lib/api";

type DialogProps = { close: () => void; changed: () => void };
export function FavoriteTasks({
  catalog,
  series = false,
  close,
  changed,
}: DialogProps & { catalog: Catalog; series?: boolean }) {
  const sources = catalog.sources.filter((s) => !series || s.series_tasks);
  const [source, setSource] = useState(sources[0]?.key || "");
  const auto = catalog.sources.find((s) => s.key === source)?.auto_category;
  const [busy, set] = useState(false),
    [error, warn] = useState(""),
    [result, show] = useState<{ created: number; skipped: number }>();
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>
          {series ? "为收藏系列创建任务" : "为收藏演员创建任务"}
        </DialogTitle>
        {result ? (
          <>
            <div className="p-6">
              已创建 {result.created} 个任务，跳过 {result.skipped}{" "}
              {series ? "个系列" : "位演员"}。
            </div>
            <div className="form-footer">
              <Button variant="outline" onClick={close}>
                关闭
              </Button>
              <Button
                onClick={() => {
                  close();
                  location.hash = "tasks";
                }}
              >
                查看任务
                <RiArrowRightLine />
              </Button>
            </div>
          </>
        ) : (
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              const data = new FormData(e.currentTarget);
              set(true);
              warn("");
              try {
                show(
                  await api<{ created: number; skipped: number }>(
                    series
                      ? "/series/favorite-tasks"
                      : "/actors/favorite-tasks",
                    {
                      source: data.get("source"),
                      category_id: Number(data.get("category")),
                      category_mode:
                        data.get("category") === "0" ? "auto" : "fixed",
                      pages: Number(data.get("pages")),
                    },
                  ),
                );
                changed();
              } catch (e) {
                warn(message(e));
              } finally {
                set(false);
              }
            }}
          >
            <div className="p-6 grid gap-4">
              <p className="hint">
                {series
                  ? "为全部收藏系列创建手动任务，跳过缺少站点主页的系列和同来源、地址、分类的已有任务。可在采集任务中单独设置定时周期。"
                  : "为收藏演员在该站点的每个身份创建一个手动任务。跳过没有该站点身份的演员，以及同一来源、地址和分类下已有的任务。"}
              </p>
              <label className="field">
                采集源
                <select
                  required
                  name="source"
                  value={source}
                  onChange={(e) => setSource(e.target.value)}
                >
                  {sources.map((s) => (
                    <option key={s.key} value={s.key}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                归属分类
                <select
                  required
                  name="category"
                  key={source}
                  defaultValue={auto ? "0" : ""}
                >
                  {auto && <option value="0">自动分类</option>}
                  <option value="" disabled>
                    选择分类
                  </option>
                  {catalog.categories
                    .filter((c) => !auto || !c.code)
                    .map((c) => (
                      <option value={c.id} key={c.id}>
                        {c.name}
                      </option>
                    ))}
                </select>
              </label>
              <label className="field">
                最多采集页数
                <Input
                  required
                  name="pages"
                  type="number"
                  min={1}
                  max={20}
                  defaultValue={3}
                />
              </label>
              {error && (
                <p role="alert" className="text-destructive">
                  {error}
                </p>
              )}
            </div>
            <div className="form-footer">
              <Button type="button" variant="outline" onClick={close}>
                取消
              </Button>
              <Button type="submit" disabled={busy || !source}>
                批量创建
              </Button>
            </div>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
