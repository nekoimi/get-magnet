import { measurements } from "./measurements";
import { expect, test } from "vitest";
import { levels, mannequin, section } from "./mannequin";
import { renderMannequin } from "./renderMannequin";

const actor = { height_cm: 163.5, bust_cm: 83, waist_cm: 60, hip_cm: 86 };
const data = { height: 163.5, bust: 83, waist: 60, hip: 86 };

test("缺失、单位错误或异常的档案数据不会生成默认人台", () => {
  expect(measurements(actor)).toEqual(data);
  expect(measurements({ ...actor, bust_cm: null, hip_cm: null })).toContain(
    "胸围、臀围",
  );
  for (const invalid of [
    { height_cm: 1.65 },
    { waist_cm: 0 },
    { hip_cm: 999 },
    { bust_cm: NaN },
  ]) {
    expect(measurements({ ...actor, ...invalid })).toContain("超出");
  }
});

test("不同身高下，沿人台的测量截面独立积分可还原三围", () => {
  for (const person of [
    data,
    { height: 175, bust: 95.5, waist: 70, hip: 100 },
  ]) {
    const [torso] = mannequin(person);
    for (const { key, y } of levels) {
      const [, rx, rz] = section(torso, y)!;
      let perimeter = 0;
      const delta = (2 * Math.PI) / 1000;
      for (let i = 0; i < 1000; i++) {
        const theta = delta * i;
        perimeter +=
          Math.hypot(rx * Math.sin(theta), rz * Math.cos(theta)) * delta;
      }
      expect((perimeter * person.height) / 100).toBeCloseTo(person[key], 3);
    }
  }
});

function draw(degrees: number, guides = true, waist = 60) {
  const width = 156,
    height = 300;
  const pixels = new Uint8ClampedArray(width * height * 4);
  const ctx = {
    canvas: { width, height },
    createImageData: () => ({ data: pixels }),
    putImageData: () => {},
  } as unknown as CanvasRenderingContext2D;
  renderMannequin(ctx, { ...data, waist }, degrees, guides);
  return pixels;
}

test("三维投影随角度和腰围变化，隐藏标注不改变轮廓", () => {
  const front = draw(0);
  const silhouette = (rgba: Uint8ClampedArray) =>
    rgba.filter((_, i) => i % 4 === 3);
  const shape = silhouette(front);
  expect(shape.some(Boolean)).toBe(true);
  expect(shape).not.toEqual(silhouette(draw(90)));
  expect(shape).not.toEqual(silhouette(draw(0, true, 70)));
  const plain = draw(0, false);
  expect(front).not.toEqual(plain);
  expect(shape).toEqual(silhouette(plain));
});
