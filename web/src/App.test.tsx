// @vitest-environment jsdom
import { vi, expect, test, afterEach } from "vitest";
import { render, screen, cleanup, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "./App";
const item = {
  id: 5,
  number: "ABC-01",
  title: "沿海公路",
  actors: "林夏",
  origin: "JavDB",
  url: "https://example.test",
  links: ["test-link"],
  created: "2026-12-12T20:00:00Z",
};
function setup(runs: object[] = []) {
  vi.stubGlobal("PointerEvent", MouseEvent);
  const user = userEvent.setup();
  const fetcher = vi.fn(async (path: string, init: RequestInit) => {
    const data =
      path === "/api/auth/login"
        ? { token: "sample" }
        : path === "/api/v1/me"
          ? { username: "admin" }
          : path === "/api/runs"
            ? {
                runs,
                configured: true,
                presets: [
                  "https://javdb.com/censored?vst=2",
                  "https://javdb.com/censored?vst=1",
                ],
              }
            : path.startsWith("/api/items?")
              ? { items: [item], total: 1 }
              : null;
    if (path === "/api/items/export" && init.body)
      return new Response("sample");
    return Response.json({ data });
  });
  vi.stubGlobal("fetch", fetcher);
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
      unobserve() {}
    },
  );
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }));
  vi.stubGlobal("scrollTo", vi.fn());
  render(<App />);
  return { user, fetcher };
}
afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
});
test("等待年龄确认时保留停止操作和继续提示", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#runs");
  const { user, fetcher } = setup([
    {
      id: 12,
      status: "waiting_age",
      started: new Date().toISOString(),
      entry: "https://javdb.com/censored",
      added: 0,
      duplicates: 0,
      failed: 0,
    },
  ]);
  expect(await screen.findByText(/完成年龄确认后采集会自动继续/)).toBeTruthy();
  expect(screen.queryByText("发起采集")).toBeNull();
  await user.click(screen.getByText("停止采集"));
  expect(fetcher.mock.calls.some(([url]) => url === "/api/runs/12/stop")).toBe(
    true,
  );
});
test("登录并搜索，保留查询条件", async () => {
  const { user, fetcher } = setup();
  await user.type(screen.getByLabelText("用户名"), "admin");
  await user.type(screen.getByLabelText("密码"), "test");
  await user.click(screen.getByText("登录"));
  await user.type(await screen.findByLabelText("搜索资料"), "ABC");
  await screen.findByText("沿海公路");
  expect(location.hash).toContain("q=ABC");
  expect(fetcher.mock.calls.at(-1)?.[1].headers).toMatchObject({
    Authorization: "sample",
  });
  await user.click(screen.getByText("沿海公路"));
  expect(await screen.findByText("资料详情")).toBeTruthy();
});
test("行内复制优选链接，剪贴板不可用时支持手动复制", async () => {
  sessionStorage.setItem("token", "sample");
  const { user } = setup();
  const copy = await screen.findByTitle("复制优选链接");
  await user.click(copy);
  expect(await navigator.clipboard.readText()).toBe("test-link");
  vi.spyOn(navigator.clipboard, "writeText").mockRejectedValueOnce(
    new Error("permission denied"),
  );
  await user.click(copy);
  expect(await screen.findByText("手动复制")).toBeTruthy();
  expect(screen.getByDisplayValue("test-link")).toBeTruthy();
});
test("只导出本页勾选结果", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup();
  URL.createObjectURL = vi.fn(() => "blob:test");
  URL.revokeObjectURL = vi.fn();
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  await user.click(await screen.findByLabelText("全选本页"));
  await user.click(await screen.findByText("导出所选"));
  await user.click(await screen.findByText("确认导出"));
  await waitFor(() =>
    expect(
      fetcher.mock.calls.some(
        ([path, init]) =>
          path === "/api/items/export" &&
          JSON.parse(String(init.body)).ids[0] === 5,
      ),
    ).toBe(true),
  );
});
test("单条详情不显示页数，提交后进入采集记录", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("发起采集"));
  await user.click(await screen.findByText("备用列表"));
  const address = screen.getByLabelText("JavDB 地址") as HTMLInputElement;
  expect(address.value).toBe("https://javdb.com/censored?vst=1");
  await user.clear(address);
  await user.type(
    await screen.findByPlaceholderText("留空使用默认列表"),
    "https://javdb.com/v/demo",
  );
  expect(
    (screen.getByPlaceholderText("留空使用默认列表") as HTMLInputElement).value,
  ).toEqual("https://javdb.com/v/demo");
  expect(screen.queryByText("最多采集页数")).toBeNull();
  await user.click(screen.getByText("开始采集"));
  await screen.findByText("历史记录");
  expect(
    fetcher.mock.calls.some(
      ([p, i]) =>
        p === "/api/runs" &&
        i.method === "POST" &&
        JSON.parse(String(i.body)).pages === 1,
    ),
  ).toBe(true);
});
