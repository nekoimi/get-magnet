import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  RiImageLine,
  RiImageAddLine,
  RiLayoutGridLine,
  RiListCheck,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { success } from "@/components/ui/toast";
import { api, message, request, type Item, type Filter } from "./lib/api";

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
  const [image, set] = useState<{ path: string; url: string }>();
  useEffect(() => {
    const node = element.current;
    if (!node || !path) return;
    set(undefined);
    const ac = new AbortController();
    let url = "";
    const load = () =>
      request(path, undefined, ac.signal)
        .then((r) => r.blob())
        .then((blob) => {
          if (ac.signal.aborted) return;
          url = URL.createObjectURL(blob);
          set({ path, url });
        })
        .catch(() => {});
    let observer: IntersectionObserver | undefined;
    if (typeof IntersectionObserver === "undefined") void load();
    else {
      observer = new IntersectionObserver(
        (entries) => {
          if (entries.some((entry) => entry.isIntersecting)) {
            observer?.disconnect();
            void load();
          }
        },
        { rootMargin: "200px" },
      );
      observer.observe(node);
    }
    return () => {
      observer?.disconnect();
      ac.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [path]);
  return (
    <span
      className={
        className + " grid place-items-center overflow-hidden shrink-0"
      }
      ref={element}
    >
      {image && image.path === path ? (
        <img
          className="size-full object-contain"
          alt={alt}
          src={image.url}
          onError={() => set(undefined)}
        />
      ) : (
        children
      )}
    </span>
  );
}
export function Cover({
  item,
  full = false,
  small = false,
}: {
  item: Item;
  full?: boolean;
  small?: boolean;
}) {
  const path = item.cover_version
    ? "/items/" +
      item.id +
      "/cover?v=" +
      item.cover_version +
      (full ? "" : "&size=thumb")
    : undefined;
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
  const noun = avatar ? "头像" : "封面";
  const label = single
    ? "重新获取" + noun
    : ids.length
      ? "刷新所选" + noun
      : "补全" + noun;
  async function enqueue() {
    pending(true);
    warn("");
    try {
      const id = await api<number>(
        avatar ? "/actors/avatars" : "/items/covers",
        {
          scope,
          ...(scope === "selected"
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
          choose(ids.length ? "selected" : "missing");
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
                重新获取
                {single ? "当前记录" : "选中的 " + ids.length + " 部影片"}的
                {noun}。
              </p>
            ) : (
              <label className="field">
                补全范围
                <select value={scope} onChange={(e) => choose(e.target.value)}>
                  <option value="missing">全库 · 仅缺少{noun}</option>
                  <option value="current">当前筛选结果 · 仅缺少{noun}</option>
                  <option value="favorites">我的收藏 · 仅缺少{noun}</option>
                  <option value="failed">上次获取失败</option>
                  <option value="all">全库 · 重新获取</option>
                </select>
              </label>
            )}
            <p className="hint">
              {avatar
                ? "优先使用已绑定的 AVBase 档案，其次读取 JavDB 演员主页。"
                : "通过 JavDB 详情页核对编号，只更新封面，保留已有磁力和分类。"}
              已锁定的图片不会被覆盖。获取失败保留原图，可在执行记录中查看进度或停止。
            </p>
            {!configured && (
              <p className="text-warning">
                {avatar
                  ? "未配置远程浏览器，仅能读取已绑定的 AVBase 档案。"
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
