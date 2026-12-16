// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { render, screen, cleanup, waitFor, act } from "@testing-library/react";
import { createResources, Resources, useResource } from "./resources";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
function Test({ path }: { path: string }) {
  const { data } = useResource<string>(path, 0);
  return <span>{data || "waiting"}</span>;
}
test("共享读取，最后一个订阅者退出才取消。迟到的结果不会覆盖新查询", async () => {
  const cache = createResources();
  const pending: Record<string, (r: Response) => void> = {};
  const fetcher = vi.fn(
    (path: string, _init: RequestInit) =>
      new Promise<Response>((resolve) => {
        pending[path] = resolve;
      }),
  );
  vi.stubGlobal("fetch", fetcher);
  const tree = (path: string, two = false) => (
    <Resources.Provider value={cache}>
      <Test path={path} />
      {two && <Test path={path} />}
    </Resources.Provider>
  );
  const view = render(tree("/first", true));
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1));
  const signal = fetcher.mock.calls[0][1].signal;
  view.rerender(tree("/first"));
  expect(signal?.aborted).toBe(false);
  view.rerender(tree("/second"));
  expect(signal?.aborted).toBe(true);
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2));
  pending["/api/second"](Response.json({ data: "new" }));
  await screen.findByText("new");
  await act(async () => pending["/api/first"](Response.json({ data: "old" })));
  expect(screen.getByText("new")).toBeTruthy();
  expect(cache.read("/first")).toBeUndefined();
  expect(cache.read("/second")).toBe("new");
  expect(createResources().read("/second")).toBeUndefined();
});
