import { Gfriends } from "./Gfriends";
import { useEffect, useRef, useState } from "react";
import {
  RiExternalLinkLine,
  RiImageEditLine,
  RiImageLine,
  RiLockLine,
  RiLockUnlockLine,
  RiUpload2Line,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { success } from "@/components/ui/toast";
import { api, message, timestamp } from "./lib/api";
import { ImageJob, Picture, Preview } from "./Images";

type ImageInfo = {
  version: number;
  provider: string;
  url?: string;
  width?: number;
  height?: number;
  legacy?: boolean;
};
type Candidate = ImageInfo & {
  similar?: string;
  key: string;
  fetched?: string;
  error?: string;
};
type Selection = {
  candidates?: Candidate[];
  current: ImageInfo;
  automatic: ImageInfo;
  pinned_at: string | null;
  revision: string;
};
function Source({ info }: { info: ImageInfo }) {
  const provider = info.provider;
  const label =
    provider === "upload"
      ? "手动上传"
      : provider === "avbase"
        ? "AVBase"
        : provider === "gfriends"
          ? "Gfriends"
          : provider === "javdb"
            ? "JavDB（历史头像）"
            : provider;
  return (
    <div className="hint flex flex-wrap items-center justify-center gap-x-2">
      {info.url?.startsWith("https://") ? (
        <a
          className="inline-flex items-center gap-1 text-link hover:underline"
          href={info.url}
          target="_blank"
          rel="noreferrer"
          title={info.url}
        >
          {label}
          <RiExternalLinkLine size={13} />
        </a>
      ) : (
        <span>{label || "暂无图片"}</span>
      )}
      {!!info.width && (
        <span>
          {info.width} × {info.height}
        </span>
      )}
      {info.legacy && <span>旧版头像</span>}
    </div>
  );
}
export function ImageManager({
  id,
  avatar = false,
  locked,
  configured,
  refresh,
}: {
  id: number;
  avatar?: boolean;
  locked?: boolean;
  configured: boolean;
  refresh: () => void;
}) {
  const [expand, showSimilar] = useState(false);
  const [open, show] = useState(false);
  const [busy, pending] = useState(false);
  const [error, warn] = useState("");
  const [state, set] = useState<Selection>();
  const [file, choose] = useState<File>();
  const [preview, display] = useState("");
  const [restore, confirmRestore] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const noun = avatar ? "头像" : "封面";
  const path = avatar ? "/actors/" + id + "/avatar" : "/items/" + id + "/cover";
  const pinned = !!state?.pinned_at;
  useEffect(() => {
    if (!open) return;
    const ac = new AbortController();
    api<Selection>(path + "/selection", undefined, ac.signal)
      .then((data) => {
        if (!ac.signal.aborted) set(data);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [open, path]);
  useEffect(() => {
    if (!file) return;
    const url = URL.createObjectURL(file);
    display(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);
  function pick(f?: File) {
    warn("");
    display("");
    choose(undefined);
    if (!f) return;
    if (!["image/jpeg", "image/png", "image/webp"].includes(f.type)) {
      warn("请选择 JPG、PNG 或 WebP 图片");
    } else if (f.size > 8 * 1024 * 1024) {
      warn("图片不能超过 8 MB");
    } else choose(f);
  }
  function close() {
    show(false);
    choose(undefined);
    display("");
    confirmRestore(false);
  }
  async function save(
    action: "upload" | "auto" | "pin" | "candidate",
    candidate?: string,
  ) {
    if (!state || busy) return;
    warn("");
    pending(true);
    try {
      const revision = state.revision;
      if (action === "upload") {
        if (!file) return;
        await api(
          path + "?revision=" + encodeURIComponent(revision),
          file,
          undefined,
          "PUT",
        );
      } else {
        await api(
          path + "/selection",
          { action, revision, candidate },
          undefined,
          "PATCH",
        );
      }
      success(
        action === "auto"
          ? noun + "已恢复自动选图"
          : action === "pin"
            ? "已锁定当前" + noun
            : action === "candidate"
              ? noun + "来源已切换并锁定"
              : noun + "已上传并锁定",
      );
      close();
      refresh();
    } catch (e) {
      warn(message(e));
    } finally {
      pending(false);
    }
  }
  const size = avatar
    ? "w-full max-w-32 aspect-square mx-auto"
    : "w-full aspect-[3/2] max-h-[28dvh]";
  function picture(info: ImageInfo, automatic = false) {
    const alt = (automatic ? "自动选图" : "当前") + noun;
    return (
      <figure className="grid gap-2 grid-cols-1 min-w-0 content-start">
        <Picture
          path={
            info.version
              ? path + "?v=" + info.version + (automatic ? "&auto=1" : "")
              : undefined
          }
          alt={alt}
          className={
            size + " bg-muted text-muted-foreground grid-rows-1 grid-cols-1"
          }
        >
          <RiImageLine size={28} />
        </Picture>
        <figcaption className="text-center text-xs">
          <div className="font-medium mb-1">
            {automatic ? "恢复后" : "当前" + noun}
          </div>
          <Source info={info} />
        </figcaption>
      </figure>
    );
  }
  return (
    <>
      <Button
        size="sm"
        variant="link"
        onClick={() => {
          warn("");
          set(undefined);
          show(true);
        }}
      >
        {locked ? <RiLockLine aria-label="已锁定" /> : <RiImageEditLine />}
        管理{noun}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(v) => {
          if (!v && !busy) close();
        }}
      >
        <DialogContent showCloseButton={!busy} className="grid-cols-1">
          <DialogTitle>管理{noun}</DialogTitle>
          <div className="p-4 sm:p-5 grid gap-4 grid-cols-1">
            {!state && !error && <p className="hint">正在读取图片信息…</p>}
            {state && (
              <>
                <div className="flex items-center justify-between gap-2 flex-wrap">
                  <span className="inline-flex items-center gap-1 text-xs font-medium px-2 py-1 bg-selection text-link">
                    {pinned ? (
                      <>
                        <RiLockLine size={14} />
                        已锁定
                      </>
                    ) : (
                      "自动选图"
                    )}
                  </span>
                  {state.pinned_at && (
                    <span className="hint">
                      锁定于 {timestamp(state.pinned_at)}
                    </span>
                  )}
                </div>
                <div
                  className={file || restore ? "grid gap-3 grid-cols-2" : ""}
                >
                  {picture(state.current)}
                  {restore && picture(state.automatic, true)}
                  {file && (
                    <figure className="grid gap-2 grid-cols-1 min-w-0 content-start">
                      <div className={size + " bg-muted overflow-hidden"}>
                        {preview && (
                          <img
                            src={preview}
                            alt={"新" + noun + "预览"}
                            onError={() => {
                              pick();
                              warn("无法预览，请选择有效的图片");
                            }}
                            className={
                              "size-full " +
                              (avatar ? "object-cover" : "object-contain")
                            }
                          />
                        )}
                      </div>
                      <figcaption className="text-center text-xs min-w-0">
                        <div className="font-medium mb-1">上传后</div>
                        <p className="hint truncate" title={file.name}>
                          {file.name}
                        </p>
                      </figcaption>
                    </figure>
                  )}
                </div>
                {restore ? (
                  <p className="bg-muted px-3 py-2 text-sm">
                    {state.automatic.version
                      ? "恢复后将跟随采集结果更新。"
                      : "暂无自动采集的图片。恢复后将显示占位图，直到补全成功。"}
                    {state.current.provider === "upload" &&
                      "如需再次使用当前图片，请重新上传。"}
                  </p>
                ) : (
                  <>
                    <div className="grid gap-2">
                      <input
                        hidden
                        type="file"
                        ref={input}
                        aria-label={"上传" + noun}
                        accept="image/jpeg,image/png,image/webp"
                        onChange={(e) => {
                          const f = e.target.files?.[0];
                          e.target.value = "";
                          if (f) pick(f);
                        }}
                      />
                      <Button
                        variant="outline"
                        disabled={busy}
                        onClick={() => input.current?.click()}
                      >
                        <RiUpload2Line />
                        {file ? "重新选择" : "选择本地图片"}
                      </Button>
                      <p className="hint">
                        支持 JPG、PNG、WebP，最大 8 MB。
                        {avatar
                          ? "头像将居中裁为正方形。"
                          : "封面保留原始比例。"}
                        上传后自动锁定，采集不会覆盖。
                      </p>
                    </div>
                    {avatar && !file && (
                      <Gfriends
                        path={path}
                        update={() => {
                          api<Selection>(path + "/selection")
                            .then(set)
                            .catch((e) => warn(message(e)));
                          refresh();
                        }}
                      />
                    )}
                    {!file && !!state.candidates?.length && (
                      <section
                        className="grid gap-3 border-t pt-4"
                        aria-label="候选图片"
                      >
                        <div className="flex justify-between gap-2 items-baseline">
                          <strong>候选图片 · {state.candidates.length}</strong>
                          <span className="hint">选择后锁定此图</span>
                        </div>
                        <div className="grid grid-cols-2 gap-3">
                          {avatar &&
                            state.candidates.some((c) => c.similar) && (
                              <Button
                                size="sm"
                                variant="link"
                                className="col-span-2"
                                onClick={() => showSimilar(!expand)}
                              >
                                {expand ? "折叠相似图片" : "展开相似图片"}
                              </Button>
                            )}
                          {state.candidates
                            .filter(
                              (c) =>
                                expand ||
                                !c.similar ||
                                c.version === state.current.version,
                            )
                            .map((c, i) => {
                              const src = path + "?candidate=" + c.key;
                              const current =
                                state.current.version === c.version &&
                                state.current.provider === c.provider &&
                                state.current.url === c.url;
                              return (
                                <div
                                  key={c.key}
                                  className={
                                    "border p-2 grid grid-cols-1 content-start gap-2 " +
                                    (current ? "border-primary" : "")
                                  }
                                >
                                  <Preview
                                    path={src}
                                    label={noun + "候选图 " + (i + 1)}
                                    className="w-full block cursor-zoom-in!"
                                  >
                                    <Picture
                                      path={src + (avatar ? "" : "&size=thumb")}
                                      alt={noun + "候选图 " + (i + 1)}
                                      className="w-full aspect-[3/2] bg-muted text-muted-foreground grid-rows-1 grid-cols-1"
                                    >
                                      <RiImageLine size={22} />
                                    </Picture>
                                  </Preview>
                                  <Source info={c} />
                                  {c.fetched && (
                                    <time className="hint text-center">
                                      {timestamp(c.fetched)}
                                    </time>
                                  )}
                                  {c.error && (
                                    <span className="text-warning text-xs break-words">
                                      上次刷新失败 · {c.error}
                                    </span>
                                  )}
                                  <Button
                                    size="sm"
                                    variant="outline"
                                    disabled={busy || current}
                                    onClick={() => save("candidate", c.key)}
                                  >
                                    {current ? "当前使用" : "使用此图"}
                                  </Button>
                                </div>
                              );
                            })}
                        </div>
                      </section>
                    )}
                    {!file && (
                      <p className="hint">
                        在「重新获取{noun}」中勾选所有可用来源，可补充候选图。
                      </p>
                    )}
                    {!file && (
                      <div className="border-t pt-3 flex justify-between items-center flex-wrap gap-1">
                        <ImageJob
                          single
                          avatar={avatar}
                          ids={[id]}
                          configured={configured}
                          refresh={() => {
                            close();
                            refresh();
                          }}
                        />
                        {pinned ? (
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={() => {
                              warn("");
                              confirmRestore(true);
                            }}
                          >
                            <RiLockUnlockLine />
                            恢复自动选图
                          </Button>
                        ) : (
                          state.current.version > 0 && (
                            <Button
                              variant="outline"
                              size="sm"
                              onClick={() => save("pin")}
                              disabled={busy}
                            >
                              <RiLockLine />
                              锁定当前{noun}
                            </Button>
                          )
                        )}
                      </div>
                    )}
                  </>
                )}
              </>
            )}
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
          </div>
          {(file || restore) && (
            <div className="form-footer flex-wrap sticky bottom-0 bg-popover">
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => {
                  pick();
                  confirmRestore(false);
                }}
              >
                取消
              </Button>
              <Button
                disabled={busy || (!!file && !preview)}
                onClick={() => save(restore ? "auto" : "upload")}
              >
                {busy ? "正在保存…" : restore ? "确认恢复" : "上传并锁定"}
              </Button>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}
