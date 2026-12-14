import { type Measurements } from "./measurements";
import { levels, mannequin, section } from "./mannequin";

// Orthographic software renderer. At a given height each part has an elliptical
// cross section. Solve the front intersection of every view ray analytically.
// This keeps the view usable with hardware acceleration disabled.
export function renderMannequin(
  ctx: CanvasRenderingContext2D,
  data: Measurements,
  degrees: number,
  guides: boolean,
) {
  const { width, height } = ctx.canvas;
  const scale = height / 100;
  const angle = (degrees * Math.PI) / 180,
    c = Math.cos(angle),
    s = Math.sin(angle);
  const image = ctx.createImageData(width, height);
  const depth = new Float32Array(width * height).fill(-100);
  const material = new Uint8Array(width * height);
  const parts = mannequin(data);
  for (let row = 0; row < height; row++) {
    const y = 100 - (row + 0.5) / scale;
    const band = guides && levels.some((l) => Math.abs(y - l.y) < 0.34);
    parts.forEach((rings, index) => {
      const slice = section(rings, y);
      if (!slice) return;
      const [, a, b, x, z] = slice;
      const cx = x * c + z * s,
        cz = z * c - x * s;
      const radius = Math.hypot(a * c, b * s),
        extent = (a * b) / radius;
      const shear = ((b * b - a * a) * s * c) / (radius * radius);
      const first = Math.max(
        0,
        Math.ceil((cx - radius) * scale + width / 2 - 0.5),
      );
      const last = Math.min(
        width - 1,
        Math.floor((cx + radius) * scale + width / 2 - 0.5),
      );
      // A fitted suit makes the template distinct from the actor's appearance.
      const suit =
        index === 0 ? y < 84 : index >= 4 ? y > 71 : index >= 2 && y > 6;
      const color = index === 0 && band ? 3 : !suit ? 0 : y < 61 ? 2 : 1;
      const blend =
        (index >= 4 && y > 73) || ((index === 2 || index === 3) && y > 45)
          ? 1.9
          : 0;
      for (let col = first; col <= last; col++) {
        const dx = (col + 0.5 - width / 2) / scale - cx;
        const front =
          cz +
          dx * shear +
          extent * Math.sqrt(Math.max(0, 1 - (dx / radius) ** 2));
        const i = row * width + col;
        // Blend shoulder and upper leg joins, keeping the hands and paired legs separate.
        const diff = front - depth[i];
        const overlap = Math.max(0, blend - Math.abs(diff));
        depth[i] =
          Math.max(depth[i], front) +
          (blend ? (overlap * overlap) / (4 * blend) : 0);
        if (diff > 0) material[i] = color;
      }
    });
  }
  // Normals from the depth buffer, with a soft key light and a cool rim.
  const pixels = image.data;
  for (let i = 0; i < depth.length; i++) {
    const z = depth[i];
    if (z === -100) continue;
    const nx = (depth[i - 1] - depth[i + 1]) * scale * 0.5;
    const ny =
      ((depth[i + width] ?? z) - (depth[i - width] ?? z)) * scale * 0.5;
    const nz = 1 / Math.sqrt(1 + nx * nx + ny * ny);
    const light = Math.max(0, (-0.55 * nx + 0.57 * ny + 0.61) * nz);
    const rim = (1 - nz) ** 3;
    const tone = light * 0.84 + rim * 0.39 + 0.15 * nz;
    const j = i * 4;
    if (material[i] === 3) {
      pixels[j] = 10;
      pixels[j + 1] = 132 + 42 * tone;
      pixels[j + 2] = 255;
    } else if (material[i] === 2) {
      pixels[j] = 23 + 66 * tone;
      pixels[j + 1] = 38 + 79 * tone;
      pixels[j + 2] = 63 + 98 * tone;
    } else if (material[i] === 1) {
      pixels[j] = 32 + 87 * tone;
      pixels[j + 1] = 57 + 103 * tone;
      pixels[j + 2] = 93 + 116 * tone;
    } else {
      pixels[j] = 56 + 159 * tone;
      pixels[j + 1] = 78 + 153 * tone;
      pixels[j + 2] = 113 + 139 * tone;
    }
    pixels[j + 3] = 255;
  }
  ctx.putImageData(image, 0, 0);
}
