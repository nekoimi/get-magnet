import type { ActorInfo } from "./api";

export type Measurements = {
  height: number;
  bust: number;
  waist: number;
  hip: number;
  weight?: number;
  cup?: string;
};

// Heights in the rig are percentages of standing height.
export const levels = [
  { key: "bust", label: "胸围", y: 73.5 },
  { key: "waist", label: "腰围", y: 64 },
  { key: "hip", label: "臀围", y: 50 },
] as const;

const dimensions = [
  ["height_cm", "身高"],
  ["bust_cm", "胸围"],
  ["waist_cm", "腰围"],
  ["hip_cm", "臀围"],
] as const;

export function measurements(info?: Partial<ActorInfo>): Measurements | string {
  const missing = dimensions.filter(([key]) => info?.[key] == null);
  if (missing.length)
    return (
      "补齐" +
      missing.map(([, label]) => label).join("、") +
      "后可查看 3D 体型。"
    );
  const [height, bust, waist, hip] = dimensions.map(([key]) => info![key]!);
  // Limits of this template, independent of the editable profile's validation.
  if (
    ![height, bust, waist, hip].every(Number.isFinite) ||
    height < 120 ||
    height > 230 ||
    [bust, waist, hip].some((n) => n / height < 0.22 || n / height > 0.92)
  ) {
    return "尺寸超出人台模型的适用范围，仅显示原始数据。";
  }
  const weight = info?.weight_kg;
  const cup = info?.cup?.trim().toUpperCase();
  return {
    height,
    bust,
    waist,
    hip,
    ...(weight && weight >= 30 && weight <= 180 ? { weight } : {}),
    ...(cup && /^[A-K]$/.test(cup) ? { cup } : {}),
  };
}
