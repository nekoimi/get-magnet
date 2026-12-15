import { useLayoutEffect, useRef, useState } from "react";
import {
  RiCloseLine,
  RiFullscreenLine,
  RiImageLine,
  RiZoomInLine,
  RiZoomOutLine,
} from "@remixicon/react";
import { DialogClose } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { useImage } from "./lib/useImage";

export default function ImageViewer({
  path,
  label,
}: {
  path: string;
  label: string;
}) {
  const { url, error, failed, retry } = useImage(path);
  const viewport = useRef<HTMLDivElement>(null);
  const [bounds, resize] = useState({ width: 0, height: 0 });
  const [photo, measure] = useState({ width: 0, height: 0 });
  const [zoom, setZoom] = useState(1);
  const drag = useRef<{ x: number; y: number } | null>(null);
  const ready = photo.width > 0 && !error;
  const fit = ready
    ? Math.min(1, bounds.width / photo.width, bounds.height / photo.height)
    : 1;
  const scale = fit * zoom;
  const zoomBy = (step: number) =>
    setZoom((v) => Math.min(5, Math.max(1, v + step)));
  useLayoutEffect(() => {
    const el = viewport.current!;
    if (document.activeElement === el.closest('[role="dialog"]')) {
      el.focus({ preventScroll: true });
    }
    const update = () =>
      resize({ width: el.clientWidth, height: el.clientHeight });
    update();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  useLayoutEffect(() => {
    const el = viewport.current!;
    el.scrollLeft = (el.scrollWidth - el.clientWidth) / 2;
    el.scrollTop = (el.scrollHeight - el.clientHeight) / 2;
  }, [scale, photo]);
  return (
    <div
      className="grid min-h-0 grid-rows-[auto_minmax(0,1fr)_auto] grid-cols-1"
      onKeyDown={(e) => {
        if (!ready || e.ctrlKey || e.metaKey || e.altKey) return;
        if (e.key === "+" || e.key === "=") zoomBy(0.5);
        else if (e.key === "-") zoomBy(-0.5);
        else if (e.key === "0") setZoom(1);
        else return;
        e.preventDefault();
      }}
    >
      <div className="flex gap-3 items-center pl-4 pr-2 py-1 border-b border-white/15">
        <RiImageLine size={18} className="text-white/70 shrink-0" />
        <span className="font-medium truncate">{label}</span>
        {ready && (
          <span className="hidden sm:block text-xs tabular-nums text-white/65">
            {photo.width} × {photo.height}
          </span>
        )}
        <DialogClose
          aria-label="关闭大图预览"
          className="ml-auto grid size-11 shrink-0 place-items-center hover:bg-white/15"
        >
          <RiCloseLine size={22} />
        </DialogClose>
      </div>
      <div
        ref={viewport}
        className="overflow-auto overscroll-contain flex bg-black/30 min-h-0"
        tabIndex={0}
        role="region"
        aria-label="图片预览区域"
      >
        {error ? (
          <div className="m-auto grid gap-3 justify-items-center">
            <p role="alert">图片加载失败</p>
            <Button size="sm" onClick={retry}>
              重新加载
            </Button>
          </div>
        ) : !url ? (
          <span className="m-auto text-white/70" role="status">
            正在加载图片…
          </span>
        ) : (
          <img
            src={url}
            alt={label + "大图"}
            draggable={false}
            onError={failed}
            onLoad={(e) =>
              measure({
                width: e.currentTarget.naturalWidth,
                height: e.currentTarget.naturalHeight,
              })
            }
            className={
              "m-auto shrink-0 max-w-none select-none " +
              (zoom > 1
                ? "cursor-grab active:cursor-grabbing"
                : "cursor-zoom-in")
            }
            style={{
              width: Math.floor(photo.width * scale),
              height: Math.floor(photo.height * scale),
            }}
            onDoubleClick={() => setZoom(zoom === 1 ? 2 : 1)}
            onPointerDown={(e) => {
              if (e.pointerType !== "mouse" || zoom === 1 || e.button !== 0)
                return;
              const el = viewport.current!;
              drag.current = {
                x: e.clientX + el.scrollLeft,
                y: e.clientY + el.scrollTop,
              };
              e.currentTarget.setPointerCapture(e.pointerId);
            }}
            onPointerMove={(e) => {
              const el = viewport.current!;
              if (
                !drag.current ||
                !e.currentTarget.hasPointerCapture(e.pointerId)
              )
                return;
              el.scrollLeft = drag.current.x - e.clientX;
              el.scrollTop = drag.current.y - e.clientY;
            }}
            onLostPointerCapture={() => {
              drag.current = null;
            }}
          />
        )}
      </div>
      <div className="flex gap-1 items-center justify-center py-1 border-t border-white/15">
        <button
          aria-label="缩小"
          title="缩小 (-)"
          disabled={!ready || zoom <= 1}
          className="grid size-11 place-items-center enabled:hover:bg-white/15 disabled:opacity-35"
          onClick={() => zoomBy(-0.5)}
        >
          <RiZoomOutLine size={20} />
        </button>
        <output className="text-center w-16 tabular-nums">
          {ready ? Math.round(scale * 100) + "%" : "—"}
        </output>
        <button
          aria-label="放大"
          title="放大 (+)"
          disabled={!ready || zoom >= 5}
          className="grid size-11 place-items-center enabled:hover:bg-white/15 disabled:opacity-35"
          onClick={() => zoomBy(0.5)}
        >
          <RiZoomInLine size={20} />
        </button>
        <span className="mx-1 h-5 border-l border-white/20" />
        <button
          disabled={!ready}
          title="适应窗口 (0)"
          className="inline-flex items-center h-11 gap-2 px-2 enabled:hover:bg-white/15 disabled:opacity-35"
          onClick={() => setZoom(1)}
        >
          <RiFullscreenLine size={18} />
          适应窗口
        </button>
      </div>
    </div>
  );
}
