import { type Measurements } from "./lib/measurements";
import { useEffect, useRef, useState } from "react";
import {
  RiArrowLeftRightLine,
  RiBodyScanLine,
  RiRuler2Line,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { levels } from "./lib/mannequin";
import { renderMannequin } from "./lib/renderMannequin";

const views = [
  ["正面", 0],
  ["侧面", 90],
  ["背面", 180],
] as const;
const wrap = (angle: number) => ((Math.round(angle) % 360) + 360) % 360;

export function BodyPreview({ data }: { data: Measurements }) {
  const [angle, rotate] = useState(0);
  const [guides, show] = useState(true);
  const [failed, fail] = useState(false);
  const canvas = useRef<HTMLCanvasElement>(null);
  const drag = useRef<{ id: number; start: number; angle: number } | null>(
    null,
  );
  const { height, bust, waist, hip } = data;
  useEffect(() => {
    const el = canvas.current;
    if (!el) return;
    const ctx = el.getContext("2d");
    if (!ctx) {
      fail(true);
      return;
    }
    const frame = requestAnimationFrame(() => {
      const pixels = Math.min(
        1000,
        Math.round(el.clientHeight * Math.max(1.5, window.devicePixelRatio)),
      );
      if (!pixels) return;
      if (el.height !== pixels) {
        el.width = Math.round(pixels * 0.52);
        el.height = pixels;
      }
      renderMannequin(ctx, { height, bust, waist, hip }, angle, guides);
    });
    return () => cancelAnimationFrame(frame);
  }, [angle, guides, height, bust, waist, hip]);

  if (failed)
    return <p className="hint">当前浏览器无法绘制 3D 体型，可查看身体数据。</p>;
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
      <div className="relative mx-3 sm:mx-5 bg-muted dark:bg-background select-none overflow-hidden">
        <div className="absolute inset-0 opacity-45 [background-image:radial-gradient(var(--input)_0.8px,transparent_1px)] [background-size:16px_16px]" />
        <div className="absolute top-3 right-4 font-mono hint" aria-hidden>
          {angle}°
        </div>
        <div className="relative h-[360px] sm:h-[410px] my-7">
          <div
            aria-hidden
            className="absolute left-1/2 -translate-x-1/2 bottom-0 translate-y-1/2 h-5 w-32 rounded-[50%] bg-slate-600/15 blur-[3px] dark:bg-slate-400/20"
          />
          {guides && (
            <div
              aria-hidden
              className="absolute left-[10%] top-0 bottom-0 w-3 border-y border-input text-muted-foreground"
            >
              <span className="absolute top-0 left-1/2 h-full border-l border-input" />
              <span className="absolute top-1/2 left-1/2 -translate-1/2 -rotate-90 whitespace-nowrap bg-muted dark:bg-background font-mono text-xs px-2">
                {height} cm
              </span>
            </div>
          )}
          <canvas
            ref={canvas}
            className="absolute h-full w-auto aspect-[0.52] left-1/2 -translate-x-1/2 pointer-events-none"
            aria-hidden
          />
          {guides &&
            levels.map(({ key, y, label }) => (
              <div
                key={key}
                aria-hidden
                className="absolute -translate-y-1/2 flex gap-1.5 items-center left-[58%] right-3 sm:right-5"
                style={{ top: 100 - y + "%" }}
              >
                <div className="flex-1 border-t border-dashed border-link/55" />
                <span className="text-xs text-muted-foreground whitespace-nowrap bg-muted dark:bg-background">
                  {label} <b className="font-mono text-link">{data[key]}</b>
                </span>
              </div>
            ))}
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
        <span className="hint inline-flex items-center gap-1">
          <RiArrowLeftRightLine size={14} />
          拖动旋转
        </span>
      </div>
      <p className="hint border-t px-4 sm:px-5 py-3">
        根据身高和三围（cm）生成比例示意，肩宽、四肢和身体厚度为估算值。
      </p>
    </section>
  );
}
