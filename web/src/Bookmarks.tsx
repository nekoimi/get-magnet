import { useEffect, useState } from "react";
import {
  RiBookmarkFill,
  RiBookmarkLine,
  RiFilmLine,
  RiNotification3Line,
  RiStackLine,
  RiStackFill,
} from "@remixicon/react";
import { Button } from "@/components/ui/button";
import { api, message, type Item } from "@/lib/api";

type Film = Pick<Item, "id" | "number" | "bookmarked_at">;
type Feedback = { text: string; error?: boolean; undo?: Film };

export function useBookmarks(changed?: (film: Film) => void) {
  const [busy, setBusy] = useState(false);
  const [feedback, notify] = useState<Feedback>();
  const [revision, reload] = useState(0);
  useEffect(() => {
    if (!feedback) return;
    const timer = setTimeout(
      () => notify(undefined),
      feedback.undo || feedback.error ? 5000 : 2000,
    );
    return () => clearTimeout(timer);
  }, [feedback]);

  async function update(film: Film, undo = false) {
    if (busy) return;
    setBusy(true);
    const save = undo || !film.bookmarked_at;
    try {
      const { bookmarked_at } = await api<Pick<Film, "bookmarked_at">>(
        "/items/" + film.id + "/bookmark",
        { bookmarked: save, restore_at: undo ? film.bookmarked_at : undefined },
        undefined,
        "PATCH",
      );
      changed?.({ ...film, bookmarked_at });
      reload((v) => v + 1);
      notify({
        text:
          film.number +
          (undo ? " 已恢复收藏" : save ? " 已收藏" : " 已取消收藏"),
        undo: save ? undefined : film,
      });
    } catch (e) {
      notify({ text: message(e), error: true });
    } finally {
      setBusy(false);
    }
  }

  function button(film: Film, label = false) {
    const saved = !!film.bookmarked_at;
    const action = saved ? "取消收藏影片" : "收藏影片";
    return (
      <Button
        variant={label ? "outline" : "ghost"}
        size={label ? "default" : "icon"}
        aria-label={action + " " + film.number}
        aria-pressed={saved}
        title={action}
        disabled={busy}
        className={
          saved
            ? label
              ? "bg-selection border-transparent text-link hover:text-link"
              : "text-link hover:text-link"
            : "text-muted-foreground hover:text-link"
        }
        onClick={() => update(film)}
      >
        {saved ? (
          <RiBookmarkFill className="size-[19px]" aria-hidden />
        ) : (
          <RiBookmarkLine className="size-[19px]" aria-hidden />
        )}
        {label && (saved ? "已收藏" : "收藏影片")}
      </Button>
    );
  }
  const removed = feedback?.undo;
  const toast = feedback && (
    <div
      role={feedback.error ? "alert" : "status"}
      className="fixed bottom-6 [[data-slot=sheet-content]_&]:bottom-24 left-1/2 -translate-x-1/2 z-[60] flex items-center gap-4 bg-foreground text-background shadow-lg px-4 py-3 text-sm w-max max-w-[calc(100%-2rem)]"
    >
      <span className="break-all">{feedback.text}</span>
      {removed && (
        <button
          className="underline underline-offset-4 font-semibold shrink-0"
          disabled={busy}
          onClick={() => update(removed, true)}
        >
          撤销
        </button>
      )}
    </div>
  );
  return { button, toast, revision };
}

type View = "all" | "saved" | "unread";
export function CollectionViews({
  className = "mb-4 border-b",
  series = false,
  view,
  allCount,
  savedCount,
  unreadCount,
  change,
}: {
  className?: string;
  series?: boolean;
  view: View;
  allCount?: number;
  savedCount?: number;
  unreadCount?: number;
  change: (v: View) => void;
}) {
  const tabs: [View, typeof RiStackLine, string, number | undefined][] = series
    ? [
        ["all", RiStackLine, "全部系列", allCount],
        ["saved", RiStackFill, "收藏系列", savedCount],
        ["unread", RiNotification3Line, "有新资料", unreadCount],
      ]
    : [
        ["all", RiFilmLine, "全部影片", allCount],
        ["saved", RiBookmarkLine, "收藏影片", savedCount],
      ];
  return (
    <div
      className={"flex gap-3 sm:gap-7 flex-wrap " + className}
      role="group"
      aria-label={series ? "系列视图" : "影片视图"}
    >
      {tabs.map(([key, Icon, label, count]) => (
        <button
          key={key}
          aria-pressed={view === key}
          onClick={() => {
            if (key !== view) change(key);
          }}
          className={
            "flex items-center gap-1 sm:gap-2 py-3 border-b-2 -mb-px hover:text-link " +
            (view === key
              ? "text-link border-primary font-medium"
              : "text-muted-foreground border-transparent")
          }
        >
          <Icon
            size={18}
            aria-hidden
            className={series ? "max-sm:hidden" : ""}
          />
          {label}
          <span className="font-mono text-xs tabular-nums">{count ?? "—"}</span>
        </button>
      ))}
    </div>
  );
}
