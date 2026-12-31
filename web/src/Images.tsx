import { lazy, Suspense, useRef, useState, type ReactNode } from "react";
import {
  RiImageLine,
  RiExpandDiagonalLine,
  RiImageAddLine,
  RiLayoutGridLine,
  RiListCheck,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { success } from "@/components/ui/toast";
import { useImage } from "./lib/useImage";
import { api, message, type Item, type Filter } from "./lib/api";

// Authenticated images are fetched only as their cards approach the viewport.
export function Picture({
  path,
  alt,
  className,
  children,
}: {
  path?: string;
  alt: string;
  className: string;
  children: ReactNode;
}) {
  const element = useRef<HTMLSpanElement>(null);
  const { url, failed } = useImage(path, element);
  return (
    <span
      className={
        className + " grid place-items-center overflow-hidden shrink-0"
      }
      ref={element}
    >
      {url ? (
        <img
          className="size-full object-contain"
          alt={alt}
          src={url}
          onError={failed}
        />
      ) : (
        children
      )}
    </span>
  );
}
const Viewer = lazy(() => import("./ImageViewer"));
type CoverItem = Pick<Item, "id" | "number" | "cover_version">;

function coverPath(item: CoverItem) {
  return item.cover_version
    ? "/items/" + item.id + "/cover?v=" + item.cover_version
    : undefined;
}
export function Preview({
  path,
  label,
  children,
  className,
}: {
  path?: string;
  label: string;
  children: ReactNode;
  className?: string;
}) {
  if (!path) return <>{children}</>;
  return (
    <Dialog>
      <DialogTrigger
        type="button"
        aria-label={"预览" + label}
        title={"预览" + label}
        className={className || "relative block cursor-zoom-in!"}
      >
        {children}
      </DialogTrigger>
      <DialogContent className="image-viewer" showCloseButton={false}>
        <DialogTitle className="sr-only">{label}大图预览</DialogTitle>
        <Suspense fallback={<p className="m-auto">正在加载…</p>}>
          <Viewer key={path} path={path} label={label} />
        </Suspense>
      </DialogContent>
    </Dialog>
  );
}

export function CoverPreview({
  item,
  full = false,
  small = false,
  shortcut = false,
}: {
  item: CoverItem;
  full?: boolean;
  small?: boolean;
  shortcut?: boolean;
}) {
  const path = coverPath(item);
  if (shortcut && !path) return null;
  return (
    <Preview
      path={path}
      label={item.number + " 封面"}
      className={
        shortcut
          ? "absolute top-2 right-2 grid size-9 place-items-center bg-black/60 text-white hover:bg-black/80 transition-opacity [@media(hover:hover)]:opacity-0 group-hover/cover:opacity-100 focus-visible:opacity-100"
          : small
            ? "block shrink-0 cursor-zoom-in!"
            : "relative block w-full cursor-zoom-in!"
      }
    >
      {shortcut ? (
        <RiExpandDiagonalLine size={18} />
      ) : (
        <>
          <Cover item={item} full={full} small={small} />
          {full && path && (
            <span className="absolute bottom-2 right-2 grid size-8 place-items-center bg-black/60 text-white">
              <RiExpandDiagonalLine size={18} />
            </span>
          )}
        </>
      )}
    </Preview>
  );
}
export function Cover({
  item,
  full = false,
  small = false,
}: {
  item: CoverItem;
  full?: boolean;
  small?: boolean;
}) {
  const original = coverPath(item);
  const path = original && !full ? original + "&size=thumb" : original;
  return (
    <Picture
      path={path}
      alt={item.number + " 封面"}
      className={
        "bg-muted text-muted-foreground " +
        (small
          ? "w-16 aspect-[3/2]"
          : full
            ? "w-full min-h-28 [&_img]:max-h-[55vh]"
            : "w-full aspect-[3/2]")
      }
    >
      <span className="grid justify-items-center gap-2 text-xs">
        <RiImageLine size={small ? 18 : 30} className="opacity-50" />
        {!small && "暂无封面"}
      </span>
    </Picture>
  );
}
export function useCards(key: string) {
  const [cards, view] = useState(() => localStorage.getItem(key) !== "list");
  const label = cards ? "列表视图" : "卡片视图";
  const toggle = (
    <Button
      size="icon"
      variant="outline"
      aria-label={label}
      title={label}
      onClick={() => {
        localStorage.setItem(key, cards ? "list" : "cards");
        view(!cards);
      }}
    >
      {cards ? <RiListCheck /> : <RiLayoutGridLine />}
    </Button>
  );
  return { cards, toggle };
}
export function ImageJob({
  avatar = false,
  configured,
  ids = [],
  filter,
  actors,
  refresh,
  single = false,
}: {
  avatar?: boolean;
  configured: boolean;
  ids?: number[];
  filter?: Filter;
  actors?: object;
  refresh: () => void;
  single?: boolean;
}) {
  const [open, show] = useState(false),
    [busy, pending] = useState(false),
    [error, warn] = useState(""),
    [scope, choose] = useState("missing");
  const [report, preview] = useState<{
    counts: Record<string, number>;
    revision: string;
  }>();
  const noun = avatar ? "头像" : "封面";
  const label = single
    ? "重新获取" + noun
    : ids.length
      ? avatar
        ? "补全所选头像 (" + ids.length + ")"
        : "刷新所选" + noun
      : "补全" + noun;
  async function enqueue() {
    pending(true);
    warn("");
    try {
      const id = await api<number>(
        avatar ? "/actors/avatars" : "/items/covers",
        {
          scope,
          preview: report?.revision,
          ...(scope === "selected" ||
          scope === "selected_missing" ||
          scope === "candidates"
            ? { ids }
            : scope === "current"
              ? { filter, actors }
              : {}),
        },
      );
      success(noun + "补全任务 #" + id + " 已加入队列");
      show(false);
      refresh();
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  return (
    <>
      <Button
        variant={single ? "link" : "outline"}
        size={single ? "sm" : "default"}
        onClick={() => {
          preview(undefined);
          choose(
            ids.length
              ? avatar && !single
                ? "selected_missing"
                : "selected"
              : "missing",
          );
          warn("");
          show(true);
        }}
      >
        <RiImageAddLine />
        {label}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(v) => {
          if (!busy) show(v);
        }}
      >
        <DialogContent>
          <DialogTitle>{label}</DialogTitle>
          <div className="p-6 grid gap-4">
            {ids.length ? (
              <p>
                {avatar && !single
                  ? "仅补全所选 " + ids.length + " 位演员缺失的头像。"
                  : "重新获取" +
                    (single ? "当前记录" : "选中的 " + ids.length + " 部影片") +
                    "的" +
                    noun +
                    "。"}
              </p>
            ) : (
              <label className="field">
                补全范围
                <select
                  value={scope}
                  onChange={(e) => {
                    preview(undefined);
                    choose(e.target.value);
                  }}
                >
                  <option value="missing">全库 · 仅缺少{noun}</option>
                  <option value="current">当前筛选结果 · 仅缺少{noun}</option>
                  <option value="favorites">我的收藏 · 仅缺少{noun}</option>
                  <option value="failed">上次获取失败</option>
                  <option value="all">全库 · 重新获取</option>
                </select>
              </label>
            )}
            {avatar &&
              !single &&
              ["missing", "current", "favorites", "selected_missing"].includes(
                scope,
              ) && (
                <div className="bg-muted/50 p-3 grid gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={async () => {
                      pending(true);
                      warn("");
                      try {
                        preview(
                          await api("/actors/avatars/preview", {
                            scope,
                            ids,
                            actors,
                          }),
                        );
                      } catch (e) {
                        warn(message(e));
                      } finally {
                        pending(false);
                      }
                    }}
                  >
                    预览 Gfriends 匹配
                  </Button>
                  {report && (
                    <div className="grid grid-cols-2 text-sm gap-1">
                      {Object.entries({
                        auto: "可自动补图",
                        review: "待确认",
                        missing: "未命中",
                        present: "已有头像",
                        locked: "已锁定",
                        paused: "已暂停",
                      }).map(([k, v]) => (
                        <span key={k}>
                          {v} · {report.counts[k] || 0}
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              )}
            {single && (
              <label className="flex gap-2 items-center">
                <input
                  type="checkbox"
                  checked={scope === "candidates"}
                  onChange={(e) =>
                    choose(e.target.checked ? "candidates" : "selected")
                  }
                />
                获取所有可用来源的候选图
              </label>
            )}
            <p className="hint">
              {scope === "candidates"
                ? "任务完成后，重新打开图片管理即可选择来源并锁定。"
                : avatar
                  ? "优先使用已启用并同步的 Gfriends。没有自动匹配结果或取图失败时，尝试已绑定的 AVBase 档案。"
                  : "通过 JavDB 详情页核对编号，只更新封面，保留已有磁力和分类。"}
              已锁定的图片不会被覆盖。获取失败保留原图，可在执行记录中查看进度或停止。
            </p>
            {!configured && (
              <p className="text-warning">
                {avatar
                  ? "未配置远程浏览器，可使用已保存的 AVBase 头像地址和已启用的 Gfriends。"
                  : "请先配置远程浏览器。"}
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
              variant="outline"
              disabled={busy}
              onClick={() => show(false)}
            >
              取消
            </Button>
            <Button
              disabled={busy || (!avatar && !configured)}
              onClick={enqueue}
            >
              加入队列
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
