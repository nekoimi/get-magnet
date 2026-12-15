import { BufferAttribute, BufferGeometry } from "three";
import { levels, type Measurements } from "./measurements";

type Point = [number, number];
const clamp = (v: number, limit: number) =>
  Math.min(limit, Math.max(-limit, v));

// A virtual tape is taut across concavities. Compute its convex hull in the
// horizontal plane, excluding the arms even when they are close to the torso.
function perimeter(points: Point[]) {
  const hull: Point[] = [];
  points.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  function half() {
    const start = hull.length;
    for (const p of points) {
      while (hull.length >= start + 2) {
        const a = hull[hull.length - 2],
          b = hull[hull.length - 1];
        if ((b[0] - a[0]) * (p[1] - a[1]) > (b[1] - a[1]) * (p[0] - a[0]))
          break;
        hull.pop();
      }
      hull.push(p);
    }
    hull.pop();
  }
  half();
  points.reverse();
  half();
  let length = 0;
  for (let i = 0; i < hull.length; i++) {
    const a = hull[i],
      b = hull[(i + 1) % hull.length];
    length += Math.hypot(a[0] - b[0], a[1] - b[1]);
  }
  return length;
}

// The morphs change only X and Z. Intersect the edges once and interpolate the
// same samples for each candidate weight during the fit.
function tape(geometry: BufferGeometry, y: number) {
  const pos = geometry.getAttribute("position"),
    fit = geometry.getAttribute("_fit");
  const index = geometry.index!;
  const inputs = [pos, ...(geometry.morphAttributes.position ?? [])];
  const samples: Point[][] = [];
  for (let i = 0; i < index.count; i++) {
    const a = index.getX(i),
      b = index.getX(i % 3 === 2 ? i - 2 : i + 1);
    if (pos.getY(a) > y || pos.getY(b) <= y || fit.getX(a) > 0.18) continue;
    const t = (y - pos.getY(a)) / (pos.getY(b) - pos.getY(a));
    samples.push(
      inputs.map((attr) => [
        attr.getX(a) * (1 - t) + attr.getX(b) * t,
        attr.getZ(a) * (1 - t) + attr.getZ(b) * t,
      ]),
    );
  }
  return (weights: number[]) =>
    perimeter(
      samples.map((row) => {
        let [x, z] = row[0];
        weights.forEach((value, i) => {
          x += row[i + 1][0] * value;
          z += row[i + 1][1] * value;
        });
        return [x, z];
      }),
    );
}

export function circumferences(geometry: BufferGeometry) {
  return levels.map((l) => tape(geometry, l.y)([]));
}

export function fitMannequin(template: BufferGeometry, data: Measurements) {
  const inputs = template.morphAttributes.position!;
  const build = data.weight
    ? clamp((data.weight / (data.height / 100) ** 2 - 20) * 0.029, 0.19)
    : 0;
  const profile = data.cup
    ? clamp((data.cup.charCodeAt(0) - 68) * 0.019, 0.09)
    : 0;
  const weights = [0, 0, 0, build, profile];
  const sections = levels.map((l) => tape(template, l.y));
  for (let pass = 0; pass < 3; pass++) {
    sections.forEach((measure, i) => {
      const target = (100 * data[levels[i].key]) / data.height;
      const current = measure(weights);
      weights[i] += 0.01;
      const slope = (measure(weights) - current) * 100;
      weights[i] = clamp(weights[i] - 0.01 + (target - current) / slope, 0.37);
    });
  }
  const approx = sections.some(
    (measure, i) =>
      Math.abs((measure(weights) * data.height) / 100 - data[levels[i].key]) >
      0.5,
  );
  // Bake once per profile change, so CPU fallback and WebGL use identical
  // positions, normals and clothing. The cached source is never mutated.
  const position = new Float32Array(template.getAttribute("position").array);
  for (let j = 0; j < inputs.length; j++) {
    const delta = inputs[j].array;
    for (let i = 0; i < position.length; i++)
      position[i] += delta[i] * weights[j];
  }
  const mesh = new BufferGeometry();
  mesh.setIndex(template.index);
  mesh.setAttribute("position", new BufferAttribute(position, 3));
  mesh.setAttribute("_fit", template.getAttribute("_fit"));
  mesh.computeVertexNormals();
  return { mesh, approx };
}
