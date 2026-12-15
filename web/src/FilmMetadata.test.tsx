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
    <FilmMetadata item={{ id: 4 } as Item} refresh={() => {}} version="1" />,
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
