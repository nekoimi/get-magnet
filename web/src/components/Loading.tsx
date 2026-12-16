import { type ReactNode, useState, useEffect } from "react";
import { Button } from "./ui/button";

function Skeleton({ className }: { className: string }) {
  return <div className={"bg-muted motion-safe:animate-pulse " + className} />;
}
export function Loading({
  children,
  label = "正在读取数据",
}: {
  children: ReactNode;
  label?: string;
}) {
  const [ready, show] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => show(true), 150);
    return () => clearTimeout(timer);
  }, []);
  return (
    <div
      role="status"
      aria-busy="true"
      aria-label={label}
      className={ready ? "" : "invisible"}
    >
      {children}
    </div>
  );
}
export function Refreshing() {
  return (
    <div className="relative">
      <Loading label="正在更新">
        <span className="absolute inset-x-0 top-0 h-0.5 bg-primary/50 motion-safe:animate-pulse" />
      </Loading>
    </div>
  );
}
export function LoadError({
  error,
  retry,
}: {
  error: string;
  retry: () => void;
}) {
  return (
    <div className="py-3 text-destructive" role="alert">
      {error}{" "}
      <Button variant="link" onClick={retry}>
        重试
      </Button>
    </div>
  );
}
export function Rows({ count = 5 }: { count?: number }) {
  return (
    <Loading>
      <div className="divide-y">
        {Array.from({ length: count }, (_, i) => (
          <div key={i} className="flex items-center gap-6 p-4">
            <Skeleton className="w-1/3 h-4" />
            <Skeleton className="h-4 w-1/4" />
            <Skeleton className="h-4 w-1/6 ml-auto" />
          </div>
        ))}
      </div>
    </Loading>
  );
}
export function Cards({
  actor = false,
  small = false,
}: {
  actor?: boolean;
  small?: boolean;
}) {
  return (
    <Loading>
      {!actor && !small && <div className="h-8" />}
      <div
        className={
          actor
            ? "grid sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4 gap-px"
            : small
              ? "grid grid-cols-[repeat(auto-fill,minmax(min(100%,205px),1fr))] gap-3"
              : "grid grid-cols-[repeat(auto-fill,minmax(min(100%,265px),1fr))] gap-4"
        }
      >
        {Array.from({ length: 8 }, (_, i) => (
          <div
            key={i}
            className={actor ? "p-4 ring-1 ring-border" : "border bg-popover"}
          >
            {actor ? (
              <div className="flex items-center gap-3">
                <Skeleton className="rounded-full size-20" />
                <Skeleton className="w-1/3 h-4" />
              </div>
            ) : (
              <Skeleton className="aspect-[3/2] w-full" />
            )}
            <div className="p-4 grid gap-3">
              <Skeleton className="w-1/3 h-3" />
              <Skeleton className="w-5/6 h-4" />
              {!small && !actor && <Skeleton className="w-1/2 h-4" />}
            </div>
          </div>
        ))}
      </div>
    </Loading>
  );
}
export function SettingsSkeleton({
  title,
  fields,
}: {
  title: string;
  fields: string[];
}) {
  return (
    <section className="border bg-popover">
      <h2 className="border-b p-5">{title}</h2>
      <Loading>
        <div className="grid sm:grid-cols-2 p-6 gap-6">
          {fields.map((label) => (
            <div key={label} className="grid gap-2">
              {label}
              <Skeleton className="h-9 w-full" />
            </div>
          ))}
        </div>
      </Loading>
    </section>
  );
}
export function ProfileSkeleton() {
  return (
    <div className="border bg-popover">
      <Loading>
        <div className="p-6 flex items-center gap-6">
          <Skeleton className="size-28 rounded-full" />
          <div className="grid gap-4 flex-1">
            <Skeleton className="h-6 w-1/3" />
            <Skeleton className="h-4 w-2/3" />
          </div>
        </div>
      </Loading>
      <Rows count={3} />
    </div>
  );
}
