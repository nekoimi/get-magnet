import { measurements } from "./measurements";
import { expect, test } from "vitest";
import { circumferences, fitMannequin } from "./mannequin";
import { readFileSync } from "node:fs";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import type { Mesh } from "three";
import { drawTriangles } from "./renderMannequin";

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

test("体重与罩杯均可选，忽略无效数据", () => {
  expect(measurements({ ...actor, weight_kg: 49.5, cup: " d " })).toEqual({
    ...data,
    weight: 49.5,
    cup: "D",
  });
  expect(measurements({ ...actor, weight_kg: 0, cup: "未知" })).toEqual(data);
});

const file = readFileSync(new URL("./mannequin.glb", import.meta.url));
const gltf = await new GLTFLoader().parseAsync(
  Uint8Array.from(file).buffer,
  "",
);
const template = (gltf.scene.children[0] as Mesh).geometry;

test("拟合后的模型实测三围与档案一致，辅助参数不改变围度", () => {
  for (const person of [
    data,
    { height: 175, bust: 95.5, waist: 70, hip: 100 },
    { ...data, cup: "F", weight: 52 },
    { ...data, bust: 96, waist: 71, hip: 99, cup: "F", weight: 61 },
  ]) {
    const { mesh, approx } = fitMannequin(template, person);
    expect(approx).toBe(false);
    circumferences(mesh).forEach((value, i) =>
      expect((value * person.height) / 100).toBeCloseTo(
        [person.bust, person.waist, person.hip][i],
        1,
      ),
    );
  }
  expect(fitMannequin(template, { ...data, waist: 125 }).approx).toBe(true);
});
test("软件渲染按视角和尺寸更新轮廓", () => {
  function draw(angle: number, waist = 60) {
    const { mesh } = fitMannequin(template, { ...data, waist });
    const width = 156,
      height = 300;
    const pixels = new Uint8ClampedArray(width * height * 4);
    const ctx = {
      canvas: { width, height },
      createImageData: () => ({ data: pixels }),
      putImageData: () => {},
    } as unknown as CanvasRenderingContext2D;
    drawTriangles(
      ctx,
      mesh,
      Math.cos(angle),
      Math.sin(angle),
      new Uint8ClampedArray(mesh.getAttribute("position").count * 3),
    );
    return pixels.filter((_, i) => i % 4 === 3);
  }
  const front = draw(0);
  expect(front.some(Boolean)).toBe(true);
  expect(front).not.toEqual(draw(Math.PI / 2));
  expect(front).not.toEqual(draw(0, 70));
});
