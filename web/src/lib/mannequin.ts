import type { Measurements } from "./measurements";

export const levels = [
  { key: "bust", label: "胸围", y: 73 },
  { key: "waist", label: "腰围", y: 62 },
  { key: "hip", label: "臀围", y: 52 },
] as const;

// Each horizontal section is an ellipse. Units are hundredths of standing height.
// Solve for its radii using Ramanujan's approximation of the perimeter.
function radii(perimeter: number, ratio: number) {
  const k = ((1 - ratio) / (1 + ratio)) ** 2;
  const width =
    perimeter /
    (Math.PI * (1 + ratio) * (1 + (3 * k) / (10 + Math.sqrt(4 - 3 * k))));
  return [width, width * ratio] as const;
}

type Ring = [y: number, rx: number, rz: number, x: number, z: number];

// Cross sections from sole to crown. Only the three measured sections and
// total height are known. Limb lengths and front/back proportions are estimates.
export function mannequin({
  height,
  bust,
  waist,
  hip,
}: Measurements): Ring[][] {
  const [b, d] = radii((100 * bust) / height, 0.76);
  const [w, e] = radii((100 * waist) / height, 0.74);
  const [h, f] = radii((100 * hip) / height, 0.7);
  const shoulder = 6.4 + b * 0.35;
  const thigh = h * 0.495;
  const arm = 1.26 + 0.14 * b;
  const wrist = Math.max(shoulder + 6, h + 4.9, w + 5.5);
  const chest = levels[0].y,
    middle = levels[1].y,
    seat = levels[2].y;
  const torso: Ring[] = [
    [45, 0.2, 0.3, 0, 0.3],
    [46, h * 0.55, f * 0.51, 0, 0.3],
    [48, h * 0.88, f * 0.85, 0, -0.1],
    [seat, h, f, 0, -0.7],
    [55, h * 0.96, f * 0.94, 0, -0.5],
    [59, w * 0.65 + h * 0.35, e * 0.65 + f * 0.35, 0, 0.25],
    [middle, w, e, 0, 0.5],
    [66, w * 0.63 + b * 0.37, e * 0.62 + d * 0.38, 0, 0.35],
    [69, b * 0.92, d * 0.88, 0, 0.42],
    [chest, b, d, 0, 0.78],
    [77, b * 0.96, d * 0.88, 0, 0.2],
    [80, shoulder, 5.25, 0, -0.28],
    [81.8, shoulder * 0.89, 4.8, 0, -0.35],
    [83, 5.4, 3.9, 0, -0.14],
    [84.5, 3.04, 3.14, 0, 0],
    [88, 2.88, 3.2, 0, 0.15],
    [90, 2, 2, 0, 0.15],
  ];
  const head: Ring[] = [
    [86.5, 0.25, 0.2, 0, 4.5],
    [87.1, 2.25, 2.35, 0, 3.1],
    [89, 3.7, 4.7, 0, 1.3],
    [92, 4.54, 5.95, 0, 0.6],
    [95, 4.65, 5.68, 0, 0.2],
    [97.6, 3.98, 4.88, 0, 0],
    [99.25, 2.56, 3.14, 0, 0],
    [100, 0.12, 0.16, 0, 0],
  ];
  const leg: Ring[] = [
    [0, 2.45, 6.15, 6.35, 2.92],
    [1, 2.62, 6.35, 6.32, 2.95],
    [2.1, 2.44, 5.8, 6.23, 2.48],
    [3.7, 1.86, 3.25, 6.12, 0.1],
    [5.1, 1.68, 2.19, 6.05, -0.63],
    [7.3, 1.55, 1.93, 5.97, -0.66],
    [11, 2.1, 2.53, 5.83, -0.92],
    [17, 3.26, 3.7, 5.48, -0.85],
    [20, 3.17, 3.43, 5.26, -0.42],
    [24, 2.73, 2.87, 4.98, 0.54],
    [27, 2.96, 3.37, 4.81, 1],
    [30, 3.32, 3.83, 4.68, 0.6],
    [37, thigh * 0.84, thigh * 1.01, h * 0.48, 0.33],
    [44, thigh, thigh * 1.21, h * 0.5, 0],
    [48, thigh * 1.01, thigh * 1.24, h * 0.49, -0.49],
    [51, thigh * 0.8, thigh * 1.04, h * 0.44, -0.76],
    [54, 0.3, 0.3, h * 0.4, -0.5],
  ];
  const sleeve: Ring[] = [
    [36, 0.21, 0.16, wrist + 0.4, 5.1],
    [37, 0.84, 1.43, wrist + 0.48, 4.93],
    [40, 1.17, 2.16, wrist + 0.45, 4.1],
    [42, 1.16, 2.05, wrist + 0.32, 3.37],
    [44.5, 1.29, 1.58, wrist, 2.6],
    [50, 1.93, 2.1, wrist - 1, 1.12],
    [55, 2.21, 2.38, wrist - 1.85, -0.18],
    [59, 1.96, 2.21, wrist - 2.55, -1.25],
    [62, 2.2, 2.34, wrist - 3.11, -1.64],
    [69, arm * 0.98, arm * 1.09, Math.max(shoulder + 2.4, b + 2.6), -1.29],
    [76, arm * 1.09, arm * 1.25, shoulder + 1.35, -0.73],
    [79, arm * 1.07, arm * 1.16, shoulder + 0.33, -0.35],
    [81, arm * 0.85, arm * 0.95, shoulder - 0.49, -0.4],
    [82.1, 0.3, 0.4, shoulder - 1.9, -0.28],
  ];
  const mirror = (rings: Ring[]) =>
    rings.map(([y, a, b, x, z]): Ring => [y, a, b, -x, z]);
  return [torso, head, leg, mirror(leg), sleeve, mirror(sleeve)];
}

// Shape-preserving cubic Hermite interpolation. Flat extrema keep the exact
// bust, waist and hip radii without overshooting between adjacent sections.
export function section(rings: Ring[], y: number): Ring | undefined {
  if (y < rings[0][0] || y > rings[rings.length - 1][0]) return;
  let i = 1;
  while (rings[i][0] < y) i++;
  const a = rings[i - 1],
    b = rings[i];
  const span = b[0] - a[0],
    t = (y - a[0]) / span;
  function field(k: number) {
    const slope = (l: Ring, r: Ring) => (r[k] - l[k]) / (r[0] - l[0]);
    const tangent = (u: number, v: number) =>
      u * v <= 0 ? 0 : (2 * u * v) / (u + v);
    const s = slope(a, b);
    const m = i === 1 ? s : tangent(slope(rings[i - 2], a), s);
    const n = i + 1 === rings.length ? s : tangent(s, slope(b, rings[i + 1]));
    return (
      a[k] +
      (b[k] - a[k]) * t * t * (3 - 2 * t) +
      span * t * (1 - t) * ((1 - t) * m - t * n)
    );
  }
  return [y, field(1), field(2), field(3), field(4)];
}
