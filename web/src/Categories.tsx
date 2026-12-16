import { Rows } from "./components/Loading";
import { useState } from "react";
import { RiDeleteBinLine, RiEditLine } from "@remixicon/react";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { api, message, timestamp, type Category } from "@/lib/api";

export function CategoryLabel({ category }: { category?: Category }) {
  return (
    <span className="inline-flex items-center gap-2 max-w-full">
      <i
        className="size-2 shrink-0 bg-muted-foreground"
        style={{ backgroundColor: category?.color }}
      />
      <span className="truncate">{category?.name || "—"}</span>
    </span>
  );
}

export function CategoryEditor({
  category,
  close,
  saved,
}: {
  category?: Category;
  close: () => void;
  saved: (id: number) => void;
}) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogTitle>{category ? "编辑分类" : "新建分类"}</DialogTitle>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            const fields = Object.fromEntries(new FormData(e.currentTarget));
            setBusy(true);
            try {
              const id = await api<number>(
                category ? "/categories/" + category.id : "/categories",
                { ...fields, sort_order: Number(fields.sort_order) },
                undefined,
                category ? "PUT" : "POST",
              );
              const name = String(fields.name).trim();
              success(`已${category ? "更新" : "新建"}分类「${name}」`);
              saved(id);
              close();
            } catch (e) {
              setError(message(e));
            } finally {
              setBusy(false);
            }
          }}
        >
          <div className="p-6 grid gap-5">
            <label className="field">
              分类名称
              <Input
                name="name"
                defaultValue={category?.name}
                required
                maxLength={50}
                autoFocus
              />
            </label>
            <div className="grid grid-cols-2 gap-4">
              <label className="field">
                显示颜色
                <input
                  type="color"
                  className="h-10 w-full border p-1 cursor-pointer"
                  name="color"
                  defaultValue={category?.color || "#0062ff"}
                />
              </label>
              <label className="field">
                排序
                <Input
                  type="number"
                  min={0}
                  max={99999}
                  name="sort_order"
                  required
                  defaultValue={category?.sort_order ?? 10}
                />
              </label>
            </div>
            <label className="field">
              描述
              <Input
                name="description"
                maxLength={500}
                defaultValue={category?.description}
              />
            </label>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
          </div>
          <div className="form-footer">
            <Button variant="outline" type="button" onClick={close}>
              取消
            </Button>
            <Button type="submit" disabled={busy}>
              保存分类
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function Categories({
  loading,
  categories,
  refresh,
}: {
  loading: boolean;
  categories: Category[];
  refresh: () => void;
}) {
  const [editing, edit] = useState<Category>(),
    [removing, remove] = useState<Category>(),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  return (
    <>
      <p className="page-intro">
        管理采集任务的归属分类。点击数量可查看对应任务和资料。
      </p>
      <div className="border bg-popover">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="hidden sm:table-cell">排序</TableHead>
              <TableHead>分类名称</TableHead>
              <TableHead className="text-right">任务</TableHead>
              <TableHead className="text-right">资料</TableHead>
              <TableHead className="hidden xl:table-cell">更新时间</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {categories.map((c) => (
              <TableRow key={c.id}>
                <TableCell className="hidden sm:table-cell font-mono">
                  {c.sort_order}
                </TableCell>
                <TableCell className="max-w-[36vw]">
                  <CategoryLabel category={c} />
                  {c.description && (
                    <div className="hint truncate" title={c.description}>
                      {c.description}
                    </div>
                  )}
                </TableCell>
                {(["tasks", "library"] as const).map((k) => (
                  <TableCell key={k} className="text-right">
                    <a
                      className="text-link font-mono hover:underline"
                      href={"#" + k + "?category_id=" + c.id}
                    >
                      {(k === "tasks" ? c.tasks : c.items).toLocaleString()}
                    </a>
                  </TableCell>
                ))}
                <TableCell className="hidden xl:table-cell font-mono text-xs">
                  {timestamp(c.updated_at)}
                </TableCell>
                <TableCell className="text-right">
                  {c.code || c.is_system ? (
                    <span className="hint">
                      {c.is_system ? "系统分类" : "自动分类"}
                    </span>
                  ) : (
                    <>
                      <Button
                        size="icon-sm"
                        variant="ghost"
                        aria-label={"编辑 " + c.name}
                        onClick={() => edit(c)}
                      >
                        <RiEditLine />
                      </Button>
                      <Button
                        size="icon-sm"
                        variant="ghost"
                        aria-label={"删除 " + c.name}
                        onClick={() => {
                          remove(c);
                          setError("");
                        }}
                      >
                        <RiDeleteBinLine />
                      </Button>
                    </>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {loading && <Rows />}
      </div>
      {editing && (
        <CategoryEditor
          category={editing}
          close={() => edit(undefined)}
          saved={refresh}
        />
      )}
      {removing && (
        <Dialog
          open
          onOpenChange={(v) => {
            if (!v) remove(undefined);
          }}
        >
          <DialogContent>
            <DialogTitle>删除分类</DialogTitle>
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                const target = Number(
                  new FormData(e.currentTarget).get("target"),
                );
                setBusy(true);
                try {
                  const path = "/categories/" + removing.id;
                  if (removing.items)
                    await api(path + "/move", { category_id: target });
                  else await api(path, undefined, undefined, "DELETE");
                  success(
                    removing.items
                      ? `已迁移资料并删除分类「${removing.name}」`
                      : `已删除分类「${removing.name}」`,
                  );
                  remove(undefined);
                  refresh();
                } catch (e) {
                  setError(message(e));
                } finally {
                  setBusy(false);
                }
              }}
            >
              <div className="p-6 grid gap-4">
                <p className="break-all">
                  「{removing.name}」
                  {removing.tasks
                    ? "仍有关联任务，请先更改这些任务的分类。"
                    : removing.items
                      ? "中的 " +
                        removing.items +
                        " 条资料将移至所选分类，随后删除原分类。"
                      : "是空分类，确认删除？"}
                </p>
                {!removing.tasks && removing.items > 0 && (
                  <select
                    aria-label="目标分类"
                    required
                    name="target"
                    defaultValue=""
                  >
                    <option value="">选择目标分类</option>
                    {categories
                      .filter((c) => c.id !== removing.id)
                      .map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.name}
                        </option>
                      ))}
                  </select>
                )}
                {error && (
                  <p className="text-destructive" role="alert">
                    {error}
                  </p>
                )}
              </div>
              <div className="form-footer">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => remove(undefined)}
                >
                  取消
                </Button>
                {!removing.tasks && (
                  <Button type="submit" disabled={busy} variant="destructive">
                    {removing.items ? "迁移并删除" : "确认删除"}
                  </Button>
                )}
              </div>
            </form>
          </DialogContent>
        </Dialog>
      )}
    </>
  );
}
