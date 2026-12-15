import { levels, type Measurements } from "./lib/measurements";
import { useEffect, useRef, useState } from "react";
import {
  RiArrowLeftRightLine,
  RiZoomInLine,
  RiZoomOutLine,
  RiBodyScanLine,
  RiRuler2Line,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";

import type { createViewer } from "./lib/renderMannequin";

const views = [
  ["正面", 0],
  ["斜侧", 40],
  ["侧面", 90],
  ["背面", 180],
] as const;
const wrap = (angle: number) => ((Math.round(angle) % 360) + 360) % 360;

export function BodyPreview({ data }: { data: Measurements }) {
  const [angle, rotate] = useState(0);
  const [guides, show] = useState(true);

  const canvas = useRef<HTMLCanvasElement>(null);
  const drag = useRef<{ id: number; start: number; angle: number } | null>(
    null,
  );
  const { height, bust, waist, hip, weight, cup } = data;
  const [zoomed, setZoomed] = useState(false);
  type Viewer = ReturnType<typeof createViewer>;
  const [viewer, setViewer] = useState<Viewer | "error" | null>(null);
  const [retry, reload] = useState(0);
  useEffect(() => {
    const el = canvas.current;
    if (!el) return;
    let active = true;
    let instance: Viewer | undefined;
    setViewer(null);
    const frame = requestAnimationFrame(async () => {
      try {
        const { createViewer, loadModel } =
          await import("./lib/renderMannequin");
        if (!active) return;
        const template = await loadModel();
        if (!active) return;
        instance = createViewer(el, template, {
          height,
          bust,
          waist,
          hip,
          weight,
          cup,
        });
        setViewer(instance);
      } catch {
        if (active) setViewer("error");
      }
    });
    return () => {
      active = false;
      cancelAnimationFrame(frame);
      instance?.dispose();
    };
  }, [height, bust, waist, hip, weight, cup, retry]);
  useEffect(() => {
    if (!viewer || viewer === "error") return;
    const draw = () => {
      try {
        viewer.draw(angle);
      } catch {
        setViewer("error");
      }
    };
    const frame = requestAnimationFrame(draw);
    window.addEventListener("resize", draw);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("resize", draw);
    };
  }, [angle, viewer, zoomed]);
  if (viewer === "error")
    return (
      <div className="border p-5 bg-popover">
        <p className="hint">当前浏览器无法绘制 3D 体型，可查看身体数据。</p>
        <Button
          className="mt-2"
          size="sm"
          variant="outline"
          onClick={() => {
            setViewer(null);
            reload((n) => n + 1);
          }}
        >
          重新加载
        </Button>
      </div>
    );
  const modelHeight = !zoomed
    ? "clamp(350px, 44vh, 445px)"
    : "min(215cqw, clamp(510px, 65vh, 680px))";
  return (
    <section aria-label="3D 体型示意" className="border bg-popover min-w-0">
      <div className="flex justify-between items-center gap-2 px-4 sm:px-5 py-3">
        <h2 className="flex items-center gap-2 text-base">
          <RiBodyScanLine size={18} />
          3D 体型
        </h2>
        <Button
          size="sm"
          variant="ghost"
          aria-pressed={guides}
          className="aria-pressed:bg-selection aria-pressed:text-link"
          onClick={() => show(!guides)}
        >
          <RiRuler2Line />
          尺寸标注
        </Button>
      </div>
      <div className="@container relative mx-3 sm:mx-5 bg-gradient-to-b from-[#f3f5f9] to-[#e6ebf2] dark:from-[#202837] dark:to-[#121923] select-none overflow-hidden">
        <div className="absolute inset-0 opacity-25 [background-image:radial-gradient(var(--input)_0.8px,transparent_1px)] [background-size:16px_16px]" />
        <div className="absolute top-3 right-4 font-mono hint" aria-hidden>
          {angle}°
        </div>
        <div className="relative my-8" style={{ height: modelHeight }}>
          {!viewer && (
            <p className="hint absolute inset-0 grid place-items-center">
              正在加载人台…
            </p>
          )}
          <div
            aria-hidden
            className="absolute left-1/2 -translate-x-1/2 bottom-0 translate-y-1/2 h-5 w-32 rounded-[50%] bg-slate-600/15 blur-[3px] dark:bg-slate-400/20"
          />
          {guides && (
            <div
              aria-hidden
              className="absolute left-[6%] top-0 bottom-0 w-3 border-y border-input text-muted-foreground"
            >
              <span className="absolute top-0 left-1/2 h-full border-l border-input" />
              <span className="absolute top-1/2 left-1/2 -translate-1/2 -rotate-90 whitespace-nowrap bg-muted dark:bg-background font-mono text-xs px-2">
                {height} cm
              </span>
            </div>
          )}
          <canvas
            ref={canvas}
            className="absolute h-full w-auto max-w-none aspect-[0.52] left-1/2 -translate-x-1/2 pointer-events-none"
            aria-hidden
          />
          <div
            role="slider"
            tabIndex={0}
            aria-label="旋转体型"
            aria-valuemin={0}
            aria-valuemax={359}
            aria-valuenow={angle}
            aria-valuetext={angle + " 度"}
            className="absolute inset-x-0 -inset-y-7 focus-visible:outline-offset-[-2px] touch-pan-y cursor-grab active:cursor-grabbing"
            onKeyDown={(e) => {
              if (e.key === "ArrowRight" || e.key === "ArrowUp")
                rotate(wrap(angle + 15));
              else if (e.key === "ArrowLeft" || e.key === "ArrowDown")
                rotate(wrap(angle - 15));
              else if (e.key === "Home") rotate(0);
              else if (e.key === "End") rotate(359);
              else return;
              e.preventDefault();
            }}
            onPointerDown={(e) => {
              if (e.button !== 0 || drag.current) return;
              e.currentTarget.setPointerCapture(e.pointerId);
              drag.current = { id: e.pointerId, start: e.clientX, angle };
            }}
            onPointerMove={(e) => {
              const from = drag.current;
              if (from && from.id === e.pointerId)
                rotate(
                  wrap(
                    from.angle +
                      (360 * (e.clientX - from.start)) /
                        e.currentTarget.clientWidth,
                  ),
                );
            }}
            onLostPointerCapture={() => {
              drag.current = null;
            }}
          />
        </div>
        {guides && (
          <div
            aria-hidden
            className="relative flex justify-evenly pb-3 @min-[400px]:absolute @min-[400px]:inset-0 @min-[400px]:my-8 @min-[400px]:pb-0 pointer-events-none"
          >
            {levels.map(({ key, y, label }) => (
              <div
                key={key}
                className="flex gap-1.5 items-center @min-[400px]:absolute @min-[400px]:-translate-y-1/2 right-3"
                style={{
                  top: 100 - y + "%",
                  left: `calc(50% + ${modelHeight} * 0.034)`,
                }}
              >
                <div className="hidden @min-[400px]:block flex-1 relative border-t border-dashed border-link/45">
                  <span className="absolute -left-1 -top-px -translate-y-1/2 size-1.5 rounded-full bg-link ring-1 ring-white/90" />
                </div>
                <span className="text-xs text-muted-foreground whitespace-nowrap bg-popover/90 px-1.5 py-1 shadow-xs">
                  {label} <b className="font-mono text-link">{data[key]}</b>
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
      <div className="flex flex-wrap gap-2 justify-between items-center px-3 sm:px-5 py-3">
        <div
          role="group"
          aria-label="体型视角"
          className="inline-flex border divide-x"
        >
          {views.map(([label, value]) => (
            <Button
              size="sm"
              variant="ghost"
              className="aria-pressed:bg-selection aria-pressed:text-link"
              key={label}
              aria-pressed={angle === value}
              onClick={() => rotate(value)}
            >
              {label}
            </Button>
          ))}
        </div>
        <div className="flex gap-2 items-center">
          <span className="hint hidden sm:inline-flex items-center gap-1">
            <RiArrowLeftRightLine size={14} />
            拖动旋转
          </span>
          <Button
            aria-label={!zoomed ? "放大体型" : "还原大小"}
            variant="outline"
            size="icon-sm"
            onClick={() => setZoomed(!zoomed)}
          >
            {!zoomed ? <RiZoomInLine /> : <RiZoomOutLine />}
          </Button>
        </div>
      </div>
      <p className="hint border-t px-4 sm:px-5 py-3">
        按身高和三围（cm）估算的试衣人台。
        {viewer?.approx && "部分围度超出模型适配范围，请以档案数值为准。"}
      </p>
    </section>
  );
}
