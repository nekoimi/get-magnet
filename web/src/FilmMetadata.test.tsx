// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import {
  render,
  screen,
  cleanup,
  fireEvent,
  waitFor,
} from "@testing-library/react";
import { FilmHeading, filmTitle, FilmMetadata } from "./FilmMetadata";
import { type Item } from "./lib/api";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
test("资料库与侧栏优先中文，原标题只出现一次", () => {
  const item = { title: "雨上がりの駅", title_zh: " 雨后的车站 " };
  expect(filmTitle(item)).toBe("雨后的车站");
  const view = render(<FilmHeading item={item} />);
  expect(screen.getByRole("heading").textContent).toBe("雨后的车站");
  expect(screen.getByText(item.title).tagName).toBe("P");
  for (const title_zh of [undefined, "", " ", item.title]) {
    view.rerender(<FilmHeading item={{ ...item, title_zh }} />);
    expect(screen.getByRole("heading").textContent).toBe(item.title);
    expect(view.container.querySelector("p")).toBeNull();
  }
});
test("没有简介时仍可单独翻译标题", async () => {
  const requests: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init: RequestInit) => {
      if (init.body) requests.push(JSON.parse(String(init.body)));
      const data = path.endsWith("/jobs")
        ? { id: 32, total: 1 }
        : { revision: 1, fields: {}, origins: {}, locks: {}, stale: {} };
      return new Response(JSON.stringify({ data }));
    }),
  );
  render(
    <FilmMetadata
      item={{ id: 4, title: "Test" } as Item}
      refresh={() => {}}
      version="1"
    />,
  );
  const title = await screen.findByRole("button", { name: "翻译标题" });
  expect(
    screen.getByRole("button", { name: "翻译简介" }).hasAttribute("disabled"),
  ).toBe(true);
  fireEvent.click(title);
  await waitFor(() =>
    expect(requests).toEqual([
      { provider: "title_zh", mode: "refresh", filter: { ids: [4] } },
    ]),
  );
});

test("单片重复补全使用主动刷新，打开详情恢复任务并在结束后解除禁用", async () => {
  let active = true;
  const requests: object[] = [];
  const job = { id: 82, provider: "javdb", status: "running" };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init: RequestInit) => {
      const data = path.endsWith("/settings")
        ? {}
        : path.includes("preview")
          ? {
              total: active ? 0 : 1,
              active_job: active ? job : null,
              last_check: { status: "ok", checked_at: "2026-12-16T01:00:00Z" },
            }
          : path.endsWith("/jobs")
            ? { id: 83, total: 1 }
            : path.includes("/runs/")
              ? { status: active ? "running" : "completed" }
              : {
                  revision: 1,
                  fields: {},
                  origins: {},
                  locks: {},
                  stale: {},
                  active_jobs: active ? [job] : [],
                };
      if (path.endsWith("/jobs")) requests.push(JSON.parse(String(init.body)));
      return new Response(JSON.stringify({ data }));
    }),
  );
  render(
    <FilmMetadata
      item={{ id: 4, title: "test" } as Item}
      refresh={() => {}}
      version="1"
    />,
  );
  await screen.findByText(/#82 · 执行中/);
  fireEvent.click(screen.getByRole("button", { name: "资料补全" }));
  expect(
    (await screen.findByRole("button", { name: "执行中" })).hasAttribute(
      "disabled",
    ),
  ).toBe(true);
  active = false;
  const again = await screen.findByRole(
    "button",
    { name: "重新补全" },
    { timeout: 4500 },
  );
  fireEvent.click(again);
  await waitFor(() =>
    expect(requests).toEqual([
      { provider: "javdb", mode: "refresh", filter: { ids: [4] } },
    ]),
  );
});
