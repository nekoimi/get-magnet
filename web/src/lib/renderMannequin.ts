import {
  BufferAttribute,
  type BufferGeometry,
  Mesh,
  MeshBasicMaterial,
  OrthographicCamera,
  Scene,
  WebGLRenderer,
} from "three";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import { fitMannequin } from "./mannequin";
import type { Measurements } from "./measurements";

const modelURL = new URL("./mannequin.glb", import.meta.url).href;
let asset: Promise<BufferGeometry> | undefined;
export async function loadModel() {
  asset ??= new GLTFLoader()
    .loadAsync(modelURL)
    .then(({ scene }) => {
      const body = scene.children[0] as Mesh;
      return body.geometry;
    })
    .catch((error) => {
      asset = undefined;
      throw error;
    });
  return asset;
}

type RGB = readonly [number, number, number];
const shirt: RGB = [229, 239, 249],
  slate: RGB = [82, 108, 146];
const hair: RGB = [89, 77, 77],
  porcelain: RGB = [231, 212, 193];
const cuff: RGB = [170, 196, 222],
  belt: RGB = [59, 79, 114];

// The GLB has edge loops at each material boundary. All morphs preserve height.
function fabric(mesh: BufferGeometry) {
  const p = mesh.getAttribute("position"),
    fit = mesh.getAttribute("_fit");
  return Array.from({ length: p.count }, (_, i) => {
    const y = p.getY(i),
      arm = fit.getX(i),
      part = fit.getY(i);
    if (part === 2) return hair;
    if (part === 1 || y > 84.6) return porcelain;
    if (arm > 0.35) return y < 54 ? cuff : shirt;
    if (y < 4.5 || y >= 62) return shirt;
    return y < 59.5 ? slate : belt;
  });
}

// Shared studio lighting for hardware and software rendering. Work in sRGB
// here so both paths keep the same matte fabric and cool bounce light.
function shade(
  mesh: BufferGeometry,
  colors: RGB[],
  c: number,
  s: number,
  out: Uint8ClampedArray,
) {
  const normals = mesh.getAttribute("normal"),
    p = mesh.getAttribute("position");
  for (let i = 0; i < normals.count; i++) {
    const x = normals.getX(i) * c + normals.getZ(i) * s;
    const y = normals.getY(i);
    const z = normals.getZ(i) * c - normals.getX(i) * s;
    const key = Math.max(0, -0.58 * x + 0.56 * y + 0.59 * z);
    const fill = Math.max(0, 0.58 * x + 0.2 * y + 0.36 * z);
    const rim = Math.max(0, 0.77 * x + 0.52 * y - 0.4 * z) ** 2;
    const light = 0.5 + 0.46 * key + 0.17 * fill + 0.33 * rim + 0.05 * y;
    const shadow = 1 - 0.18 * Math.max(0, 1 - p.getY(i) / 2);
    const rgb = colors[i];
    out[3 * i] = rgb[0] * light * shadow;
    out[3 * i + 1] = (rgb[1] * light + 4 * (1 - key)) * shadow;
    out[3 * i + 2] = (rgb[2] * light + 10 * (1 - key)) * shadow;
  }
}

export function createViewer(
  canvas: HTMLCanvasElement,
  template: BufferGeometry,
  data: Measurements,
) {
  const { mesh, approx } = fitMannequin(template, data);
  const colors = fabric(mesh);
  const rgb = new Uint8ClampedArray(colors.length * 3);
  const gl = canvas.getContext("webgl2", { alpha: true, antialias: true });
  const renderer = gl
    ? new WebGLRenderer({ canvas, context: gl, alpha: true, antialias: true })
    : null;
  const ctx = renderer ? null : canvas.getContext("2d");
  if (!renderer && !ctx) throw Error("Canvas unavailable");
  const scene = new Scene(),
    camera = new OrthographicCamera(-26, 26, 100, 0, 0.1, 250);
  camera.position.z = 120;
  const material = new MeshBasicMaterial({ vertexColors: true });
  const model = new Mesh(mesh, material);
  scene.add(model);
  const attr = new BufferAttribute(new Uint8Array(rgb.buffer), 3, true);
  mesh.setAttribute("color", attr);
  // The vertex colors already contain the display transform.
  if (renderer) renderer.outputColorSpace = "srgb-linear";
  return {
    approx,
    draw(degrees: number) {
      const angle = (degrees * Math.PI) / 180,
        c = Math.cos(angle),
        s = Math.sin(angle);
      const height = Math.min(
        1350,
        Math.round(
          canvas.clientHeight * Math.max(1.75, window.devicePixelRatio),
        ),
      );
      if (!height) return;
      const width = Math.round(height * 0.52);
      shade(mesh, colors, c, s, rgb);
      if (renderer) {
        if (canvas.height !== height) renderer.setSize(width, height, false);
        attr.needsUpdate = true;
        model.rotation.y = angle;
        renderer.render(scene, camera);
      } else if (ctx) {
        if (canvas.height !== height) {
          canvas.width = width;
          canvas.height = height;
        }
        drawTriangles(ctx, mesh, c, s, rgb);
      }
    },
    dispose() {
      renderer?.dispose();
      material.dispose();
      mesh.dispose();
    },
  };
}

// Orthographic depth-buffer fallback for clients without WebGL2. Interpolate
// vertex lighting, keeping the same GLB instead of falling back to a stock pose.
export function drawTriangles(
  ctx: CanvasRenderingContext2D,
  mesh: BufferGeometry,
  c: number,
  s: number,
  rgb: Uint8ClampedArray,
) {
  const { width, height } = ctx.canvas,
    scale = height / 100;
  const image = ctx.createImageData(width, height),
    pixels = image.data;
  const zbuf = new Float32Array(width * height).fill(-Infinity);
  const pos = mesh.getAttribute("position"),
    index = mesh.index!;
  const px = new Float32Array(pos.count),
    py = new Float32Array(pos.count),
    pz = new Float32Array(pos.count);
  for (let i = 0; i < pos.count; i++) {
    px[i] = width / 2 + scale * (pos.getX(i) * c + pos.getZ(i) * s);
    py[i] = height - pos.getY(i) * scale;
    pz[i] = pos.getZ(i) * c - pos.getX(i) * s;
  }
  for (let k = 0; k < index.count; k += 3) {
    const a = index.getX(k),
      b = index.getX(k + 1),
      d = index.getX(k + 2);
    const x = px[a],
      y = py[a],
      u = px[b] - x,
      v = py[b] - y,
      r = px[d] - x,
      t = py[d] - y;
    const det = u * t - v * r;
    if (det >= -1e-6) continue;
    const left = Math.max(0, Math.floor(Math.min(x, px[b], px[d]))),
      right = Math.min(width, Math.ceil(Math.max(x, px[b], px[d])));
    const top = Math.max(0, Math.floor(Math.min(y, py[b], py[d]))),
      bottom = Math.min(height, Math.ceil(Math.max(y, py[b], py[d])));
    for (let j = top; j < bottom; j++)
      for (let i = left; i < right; i++) {
        const dx = i + 0.5 - x,
          dy = j + 0.5 - y;
        const B = (dx * t - dy * r) / det,
          D = (u * dy - v * dx) / det,
          A = 1 - B - D;
        if (A < 0 || B < 0 || D < 0) continue;
        const z = A * pz[a] + B * pz[b] + D * pz[d],
          idx = j * width + i;
        if (z <= zbuf[idx]) continue;
        zbuf[idx] = z;
        for (let channel = 0; channel < 3; channel++)
          pixels[4 * idx + channel] =
            A * rgb[3 * a + channel] +
            B * rgb[3 * b + channel] +
            D * rgb[3 * d + channel];
        pixels[4 * idx + 3] = 255;
      }
  }
  ctx.putImageData(image, 0, 0);
}
