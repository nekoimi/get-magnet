// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { ProfileOverview } from "./ActorProfile";
import type { ActorDetailData } from "./lib/api";

const actor = (waist: number | null) =>
  ({
    profile: {
      height_cm: 163,
      bust_cm: 83,
      waist_cm: waist,
      hip_cm: 86,
      locked_fields: [],
    },
  }) as unknown as ActorDetailData;

afterEach(() => {
  cleanup();
  vi.doUnmock("./lib/renderMannequin");
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

test("补齐尺寸后显示人台，调整视角、标注及编辑档案后保持同步", async () => {
  vi.stubGlobal("requestAnimationFrame", () => 1);
  vi.stubGlobal("cancelAnimationFrame", vi.fn());
  const { rerender } = render(<ProfileOverview actor={actor(null)} />);
  screen.getByText(/补齐腰围/);
  expect(screen.queryByRole("slider")).toBeNull();
  rerender(<ProfileOverview actor={actor(61)} />);
  const slider = await screen.findByRole("slider", { name: "旋转体型" });
  const angle = () => slider.getAttribute("aria-valuenow");
  fireEvent.keyDown(slider, { key: "ArrowLeft" });
  expect(angle()).toBe("345");
  fireEvent.click(screen.getByRole("button", { name: "斜侧" }));
  expect(angle()).toBe("40");
  fireEvent.click(screen.getByRole("button", { name: "放大体型" }));
  fireEvent.click(screen.getByRole("button", { name: "还原大小" }));
  expect(angle()).toBe("40");
  fireEvent.click(screen.getByRole("button", { name: "侧面" }));
  expect(angle()).toBe("90");
  rerender(<ProfileOverview actor={actor(62.5)} />);
  screen.getByText("62.5", { selector: "b" });
  expect(angle()).toBe("90");
  fireEvent.click(screen.getByRole("button", { name: "尺寸标注" }));
  expect(screen.queryByText("62.5", { selector: "b" })).toBeNull();
  rerender(<ProfileOverview actor={actor(null)} />);
  expect(screen.queryByRole("slider")).toBeNull();
});

test("模型加载失败时保留档案数据，重试可恢复预览", async () => {
  vi.stubGlobal("requestAnimationFrame", (f: () => void) => {
    queueMicrotask(f);
    return 1;
  });
  vi.stubGlobal("cancelAnimationFrame", vi.fn());
  const loadModel = vi
    .fn()
    .mockRejectedValueOnce(Error("failed"))
    .mockResolvedValue({});
  const draw = vi.fn(),
    dispose = vi.fn();
  vi.doMock("./lib/renderMannequin", () => ({
    loadModel,
    createViewer: () => ({ draw, dispose, approx: true }),
  }));
  render(<ProfileOverview actor={actor(61)} />);
  await screen.findByText(/当前浏览器无法绘制/);
  screen.getByText("61", { selector: "dd" });
  fireEvent.click(screen.getByRole("button", { name: "重新加载" }));
  await screen.findByText(/部分围度超出/);
  expect(loadModel).toHaveBeenCalledTimes(2);
  expect(draw).toHaveBeenCalledWith(0);
  cleanup();
  expect(dispose).toHaveBeenCalledOnce();
});
