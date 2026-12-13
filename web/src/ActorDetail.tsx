import { useEffect, useState } from "react";
import {
  RiExternalLinkLine,
  RiArrowRightLine,
  RiEditLine,
} from "@remixicon/react";
import { Sheet, SheetTitle, SheetContent } from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import {
  api,
  message,
  timestamp,
  type ActorDetailData,
  type Source,
} from "@/lib/api";
import { ActorEditor } from "./ActorEditor";

export function ActorDetail({
  id,
  close,
  sources,
  changed,
}: {
  id: number;
  close: () => void;
  sources: Source[];
  changed: () => void;
}) {
  const [actor, set] = useState<ActorDetailData>(),
    [error, warn] = useState(""),
    [editing, edit] = useState(false),
    [version, reload] = useState(0);
  useEffect(() => {
    const ac = new AbortController();
    warn("");
    api<ActorDetailData>("/actors/" + id, undefined, ac.signal)
      .then((v) => {
        if (!ac.signal.aborted) set(v);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [id, version]);
  const target = "#library?actor_id=" + id;
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v) close();
      }}
    >
      <SheetContent>
        <SheetTitle>演员详情</SheetTitle>
        {error ? (
          <p className="p-6 text-destructive" role="alert">
            {error}
          </p>
        ) : !actor ? (
          <p className="p-6 hint">正在读取…</p>
        ) : (
          <div className="divide-y px-6 overflow-auto flex-1 break-words">
            <div className="py-6 grid gap-4">
              <div className="flex items-center gap-4">
                <span className="size-14 bg-selection text-link text-2xl font-semibold grid place-items-center shrink-0">
                  {Array.from(actor.name)[0]}
                </span>
                <div className="min-w-0 flex-1">
                  <h2>{actor.name}</h2>
                  <div className="hint">
                    #{actor.id} · 创建于 {timestamp(actor.created_at)}
                  </div>
                </div>
                <Button variant="outline" size="sm" onClick={() => edit(true)}>
                  <RiEditLine />
                  编辑
                </Button>
              </div>
              <p>
                <span className="text-muted-foreground mr-4">别名</span>
                {actor.aliases.join("、") || "—"}
              </p>
              {actor.remark && (
                <p className="whitespace-pre-wrap bg-muted p-3">
                  {actor.remark}
                </p>
              )}
            </div>
            <section className="py-5 grid gap-3">
              <div className="flex items-center justify-between">
                <strong>关联资料 · {actor.item_count}</strong>
                <a
                  className="inline-flex gap-1 text-link items-center"
                  href={target}
                  onClick={close}
                >
                  查看全部
                  <RiArrowRightLine size={15} />
                </a>
              </div>
              {actor.categories.map((c) => (
                <a
                  className="flex justify-between hover:text-link"
                  key={c.id}
                  onClick={close}
                  href={target + "&category_id=" + c.id}
                >
                  {c.name}
                  <span className="font-mono">{c.item_count}</span>
                </a>
              ))}
              {!actor.item_count && <p className="hint">暂无关联资料</p>}
            </section>
            <section className="py-5 grid gap-3">
              <strong>站点身份</strong>
              {actor.sources.map((s) => (
                <div
                  className="flex gap-2 items-center justify-between"
                  key={s.source}
                >
                  <div>
                    {sources.find((v) => v.key === s.source)?.name || s.source}{" "}
                    · {s.name}
                    <div className="hint font-mono">{s.external_id}</div>
                  </div>
                  <a
                    href={s.url}
                    target="_blank"
                    rel="noreferrer"
                    className="text-link inline-flex items-center gap-1"
                  >
                    访问主页
                    <RiExternalLinkLine size={14} />
                  </a>
                </div>
              ))}
              {!actor.sources.length && (
                <p className="hint">尚未关联站点身份</p>
              )}
            </section>
            {actor.recent.length > 0 && (
              <section className="py-5 grid gap-3">
                <strong>最近新增</strong>
                {actor.recent.map((it) => (
                  <a
                    key={it.id}
                    href={target + "&q=" + encodeURIComponent(it.number)}
                    onClick={close}
                    className="flex gap-3 items-center hover:text-link min-w-0"
                  >
                    <div className="truncate flex-1">
                      <span className="font-mono text-link">{it.number}</span>
                      <div className="hint truncate">{it.title}</div>
                    </div>
                    <time className="hint">
                      {timestamp(it.created).slice(0, 10)}
                    </time>
                  </a>
                ))}
              </section>
            )}
          </div>
        )}
        {editing && actor && (
          <ActorEditor
            actor={actor}
            close={() => edit(false)}
            saved={() => {
              reload((v) => v + 1);
              changed();
            }}
          />
        )}
      </SheetContent>
    </Sheet>
  );
}
