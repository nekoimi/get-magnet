import { lazy, Suspense, useState } from "react";
import {
  RiLockLine,
  RiTranslate2,
  RiLockUnlockLine,
  RiRulerLine,
  RiUser3Line,
} from "@remixicon/react";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import {
  profileProviders,
  api,
  message,
  timestamp,
  type Actor,
  type ActorInfo,
  type ActorDetailData,
} from "@/lib/api";
import { success } from "@/components/ui/toast";
import { MaintenanceCard } from "./Maintenance";
import { measurements } from "./lib/measurements";

const BodyPreview = lazy(() =>
  import("./BodyPreview").then((m) => ({ default: m.BodyPreview })),
);

type Field = {
  key: Exclude<keyof ActorInfo, "locked_fields">;
  label: string;
  unit?: string;
  date?: boolean;
  choices?: string[];
};
const personal: Field[] = [
  { key: "romanized_name", label: "罗马音" },
  { key: "kana", label: "假名" },
  { key: "birthday", label: "出生日期", date: true },
  { key: "birthplace", label: "出生地" },
  { key: "blood_type", label: "血型", choices: ["A", "B", "O", "AB"] },
  { key: "activity", label: "活跃状态", choices: ["活跃", "休业", "引退"] },
  { key: "agency", label: "经纪公司" },
  { key: "debut_date", label: "出道日期", date: true },
  { key: "hobbies", label: "兴趣爱好" },
  { key: "skills", label: "特长" },
];
const body: Field[] = [
  { key: "height_cm", label: "身高", unit: "cm" },
  { key: "weight_kg", label: "体重", unit: "kg" },
  { key: "cup", label: "罩杯" },
  { key: "bust_cm", label: "胸围", unit: "cm" },
  { key: "waist_cm", label: "腰围", unit: "cm" },
  { key: "hip_cm", label: "臀围", unit: "cm" },
];

export const profileFields = [...personal, ...body];
function today() {
  return new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Shanghai" }).format(
    new Date(),
  );
}

function birthdayText(date: string) {
  const [year, month, day] = date.split("-").map(Number);
  const now = today();
  const age =
    Number(now.slice(0, 4)) - year - Number(now.slice(5) < date.slice(5));
  const signs = [
    "摩羯",
    "水瓶",
    "双鱼",
    "白羊",
    "金牛",
    "双子",
    "巨蟹",
    "狮子",
    "处女",
    "天秤",
    "天蝎",
    "射手",
    "摩羯",
  ];
  const start = [20, 19, 21, 20, 21, 22, 23, 23, 23, 24, 23, 22];
  return (
    date +
    " · " +
    age +
    " 岁 · " +
    signs[day < start[month - 1] ? month - 1 : month] +
    "座"
  );
}

export function profileFrom(form: FormData) {
  const fields = profileFields.map(({ key, unit }) => {
    const raw = String(form.get(key) ?? "").trim();
    return [key, unit ? (raw ? Number(raw) : null) : raw];
  });
  return {
    ...Object.fromEntries(fields),
    locked_fields: form.getAll("locked_fields"),
  };
}

export function ProfileEditor({ actor }: { actor?: Actor }) {
  const [zhLocked, lockZh] = useState(!!actor?.chinese?.locked);
  const [edited, mark] = useState(false);
  const [locks, set] = useState(() => new Set(actor?.profile?.locked_fields));
  function change(key: string, locked: boolean) {
    set((prev) => {
      const next = new Set(prev);
      if (locked) next.add(key);
      else next.delete(key);
      return next;
    });
  }
  function toggle(key: string, label: string) {
    const on = locks.has(key);
    const title = (on ? "解锁" : "锁定") + label;
    return (
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label={title}
        title={title}
        className={on ? "text-link bg-selection" : "text-muted-foreground"}
        onClick={() => change(key, !on)}
      >
        {on ? <RiLockLine /> : <RiLockUnlockLine />}
      </Button>
    );
  }
  function input({ key, label, unit, date, choices }: Field) {
    const value = actor?.profile?.[key] ?? "";
    const props = {
      name: key,
      id: "profile-" + key,
      defaultValue: value,
      onChange: () => change(key, true),
    };
    return (
      <div className="grid gap-1.5 min-w-0" key={key}>
        <label htmlFor={props.id}>
          {label}
          {unit && <span className="hint ml-1">{unit}</span>}
        </label>
        <div className="flex items-center gap-1">
          {choices ? (
            <select {...props} className="w-full">
              <option value="">未填写</option>
              {choices.map((x) => (
                <option key={x}>{x}</option>
              ))}
            </select>
          ) : unit ? (
            <Input
              {...props}
              type="number"
              min="0.1"
              max="999.9"
              step="0.1"
              inputMode="decimal"
            />
          ) : date ? (
            <Input {...props} type="date" max={today()} />
          ) : (
            <Input {...props} maxLength={key === "cup" ? 8 : 120} />
          )}
          {toggle(key, label)}
        </div>
      </div>
    );
  }
  return (
    <>
      {[...locks].map((k) => (
        <input type="hidden" name="locked_fields" value={k} key={k} />
      ))}
      <fieldset className="border-t pt-4 min-w-0">
        <strong>个人资料</strong>
        <p className="hint mt-1 mb-4">
          手动填写后自动锁定，站点刷新时保留。点击锁图标可解除保护，仍可手动修改。
        </p>
        <div className="grid sm:grid-cols-2 gap-4">{personal.map(input)}</div>
      </fieldset>
      <fieldset className="border-t pt-4 min-w-0">
        <strong>身体数据</strong>
        <div className="grid grid-cols-2 sm:grid-cols-3 gap-4 mt-4">
          {body.map(input)}
        </div>
      </fieldset>
      <div className="grid gap-1">
        <div className="flex items-center justify-between">
          <label htmlFor="profile-biography">简介</label>
          {toggle("biography", "简介")}
        </div>
        <textarea
          id="profile-biography"
          name="biography"
          className="min-h-24 resize-y border border-input p-3"
          maxLength={2000}
          onChange={() => change("biography", true)}
          defaultValue={actor?.biography}
        />
      </div>
      <div className="grid gap-1">
        <div className="flex items-center justify-between">
          <label htmlFor="profile-zh">中文简介</label>
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            className={
              zhLocked ? "text-link bg-selection" : "text-muted-foreground"
            }
            aria-label={zhLocked ? "解锁中文简介" : "锁定中文简介"}
            disabled={edited}
            onClick={() => lockZh(!zhLocked)}
          >
            {zhLocked ? <RiLockLine /> : <RiLockUnlockLine />}
          </Button>
        </div>
        {zhLocked && <input type="hidden" name="zh_locked" value="1" />}
        <textarea
          id="profile-zh"
          name="biography_zh"
          className="min-h-24 resize-y border border-input p-3"
          maxLength={4000}
          defaultValue={actor?.chinese?.text}
          onChange={() => {
            lockZh(true);
            mark(true);
          }}
        />
        <span className="hint">
          手动修改后自动锁定。保存后可再次编辑并解锁，允许翻译服务更新内容。
        </span>
      </div>
    </>
  );
}

export function ProfileOverview({
  actor,
  refresh,
}: {
  actor: ActorDetailData;
  refresh?: () => void;
}) {
  const [busy, pending] = useState(false),
    [error, warn] = useState("");
  const zh = actor.chinese;
  const info = actor.profile;
  const shape = measurements(info);
  function origin(key: string) {
    const source = actor.profile_origins?.[key];
    return source ? (
      <span className="hint block mt-1">{profileProviders[source]}</span>
    ) : null;
  }
  function lock(key: string) {
    return info?.locked_fields.includes(key) ? (
      <RiLockLine
        size={13}
        aria-label="已锁定"
        className="text-muted-foreground"
      />
    ) : null;
  }
  const filled = (field: Field) =>
    !!info?.[field.key] || info?.locked_fields.includes(field.key);
  const personalCard = (
    <section className="border bg-popover p-5 min-w-0">
      <h2 className="flex items-center gap-2 text-base">
        <RiUser3Line size={18} />
        个人资料
      </h2>
      {personal.some(filled) ? (
        <dl className="grid grid-cols-2 gap-x-5 gap-y-5 mt-5">
          {personal.map(({ key, label }) => {
            const value = info?.[key];
            return (
              <div
                key={key}
                className={
                  "min-w-0 " + (key === "birthday" ? "max-sm:col-span-2" : "")
                }
              >
                <dt className="hint flex gap-1 items-center">
                  {label}
                  {lock(key)}
                </dt>
                <dd className="mt-1">
                  {key === "birthday" && info?.birthday
                    ? birthdayText(info.birthday)
                    : value || "—"}
                  {origin(key)}
                </dd>
              </div>
            );
          })}
        </dl>
      ) : (
        <p className="hint mt-4">
          暂无个人资料。可在编辑档案中填写出生日期、经纪公司、兴趣爱好等信息。
        </p>
      )}
    </section>
  );
  const bodyCard = (
    <section className="border bg-popover p-5">
      <h2 className="flex items-center gap-2 text-base">
        <RiRulerLine size={18} />
        身体数据
      </h2>
      {body.some(filled) ? (
        <dl className="mt-5 grid grid-cols-3 gap-y-5 gap-x-2">
          {body.map(({ key, label, unit }) => (
            <div key={key}>
              <dt className="hint flex gap-1 items-center">
                {label}
                {lock(key)}
              </dt>
              <dd className="text-xl font-medium tabular-nums mt-1">
                {info?.[key] || "—"}{" "}
                {info?.[key] && unit && <span className="hint">{unit}</span>}
                {origin(key)}
              </dd>
            </div>
          ))}
        </dl>
      ) : (
        <p className="hint mt-4">尚未填写身体数据，可在编辑档案中补充。</p>
      )}
      {typeof shape === "string" && <p className="hint mt-4">{shape}</p>}
    </section>
  );
  const biographyCard = (
    <section className="border bg-popover p-5">
      <div className="flex items-center gap-2 justify-between flex-wrap">
        <h2 className="flex gap-2 items-center text-base">
          <RiTranslate2 size={18} />
          中文简介
          {zh?.locked && <RiLockLine size={14} aria-label="中文简介已锁定" />}
        </h2>
        {actor.translation_enabled &&
          actor.biography &&
          !zh?.locked &&
          (!zh?.text || zh.stale) && (
            <Button
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={async () => {
                pending(true);
                warn("");
                try {
                  const id = await api<number>(
                    "/actors/" + actor.id + "/translate",
                    {},
                  );
                  success("翻译任务已加入队列 #" + id);
                  refresh?.();
                } catch (e) {
                  warn(message(e));
                } finally {
                  pending(false);
                }
              }}
            >
              {zh?.text ? "更新译文" : "翻译为中文"}
            </Button>
          )}
      </div>
      <p className="mt-3 whitespace-pre-wrap leading-7 wrap-anywhere">
        {zh?.text || (
          <span className="hint">
            {!actor.biography ? (
              "没有原文，可手动填写中文简介。"
            ) : zh?.locked ? (
              "已锁定，暂不翻译。"
            ) : actor.translation_enabled ? (
              "尚未翻译。"
            ) : (
              <>
                可手动填写或启用
                <a href="#translation" className="text-link">
                  翻译服务
                </a>
                。
              </>
            )}
          </span>
        )}
      </p>
      {zh?.text && (
        <p className="hint mt-2">
          {zh.model ? "机器翻译 · " + zh.model : "手动填写"}
          {zh.updated_at && " · " + timestamp(zh.updated_at)}
          {zh.stale && (
            <span className="block text-warning">
              当前中文简介与原文版本不一致
            </span>
          )}
        </p>
      )}
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      <h2 className="mt-4 pt-4 border-t flex items-center gap-2 text-base">
        个人简介 · 原文{lock("biography")}
      </h2>
      <p className="whitespace-pre-wrap leading-7 mt-3">
        {actor.biography || <span className="hint">暂无简介</span>}
        {origin("biography")}
      </p>
      {actor.remark && (
        <p className="mt-4 border-t pt-4 whitespace-pre-wrap">
          <span className="hint block mb-1">备注</span>
          {actor.remark}
        </p>
      )}
    </section>
  );
  return (
    <div className="@container">
      <div className="grid grid-cols-1 gap-5 @min-[780px]:grid-cols-[1.2fr_1fr] items-start">
        <div className="grid grid-cols-1 gap-5 min-w-0">
          {personalCard}
          {typeof shape !== "string" && bodyCard}
          {refresh && <MaintenanceCard actor={actor} refresh={refresh} />}
        </div>
        <div className="grid grid-cols-1 gap-5 min-w-0">
          {typeof shape === "string" ? (
            bodyCard
          ) : (
            <Suspense fallback={<p className="hint p-5">正在生成体型示意…</p>}>
              <BodyPreview data={shape} />
            </Suspense>
          )}
          {biographyCard}
        </div>
      </div>
    </div>
  );
}
