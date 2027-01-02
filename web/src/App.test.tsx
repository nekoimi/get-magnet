// @vitest-environment jsdom
import { vi, expect, test, afterEach } from "vitest";
import {
  render,
  screen,
  cleanup,
  waitFor,
  within,
  act,
  fireEvent,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "./App";
const item = {
  id: 5,
  number: "ABC-01",
  title: "沿海公路",
  actors: [{ id: 1, name: "林夏", favorite: false }],
  origin: "JavDB",
  url: "https://example.test",
  links: ["test-link"],
  sources: [
    {
      origin: "JavDB",
      url: "https://example.test",
      title: "沿海公路",
      number: "ABC-01",
      cast: ["林夏"],
      created: "2026-12-12T20:00:00Z",
    },
    {
      origin: "示例站点",
      title: "另一种标题",
      url: "https://sample.test/1",
      number: "abc01",
      cast: ["小夏"],
      created: "2026-12-12T20:00:00Z",
    },
  ],
  created: "2026-12-12T20:00:00Z",
};
function setup(
  runs: object[] = [],
  javdb = false,
  cast = item.actors,
  bookmarked_at: string | null = null,
  seriesUnread = false,
  images = false,
) {
  vi.stubGlobal("PointerEvent", MouseEvent);
  const user = userEvent.setup();
  const categories = [
    { id: 1, name: "示例分类", items: 1, tasks: 0, updated_at: item.created },
  ];
  const groups = [
    {
      id: 7,
      name: "沿途风景",
      studio: "片商甲",
      aliases: ["海边"],
      sources: javdb
        ? [
            {
              source: "javdb",
              external_id: "S1",
              name: "沿途风景",
              url: "https://javdb.com/series/S1",
            },
          ]
        : [],
    },
    { id: 8, name: "旅途来信", studio: "", aliases: [], sources: [] },
  ];
  const followed = new Set<number>(seriesUnread ? [7] : []);
  let manual: number[] | undefined;
  let editedActor = {};
  let pinned = false;
  let imagePolicy = {
    discover_avatars: true,
    discover_covers: true,
    enabled: false,
    cron: "0 3 * * *",
    avatars: true,
    covers: true,
    favorites_only: false,
    limit: 50,
    avatar_days: 30,
    cover_days: 90,
    retry_days: [1, 3, 7],
  };
  let profileStatus = "";
  let profileProvider = "avbase";
  const fetcher = vi.fn(async (path: string, init: RequestInit) => {
    if (
      images &&
      /^\/api\/(actors\/1\/avatar|items\/5\/cover)\?v=/.test(path)
    ) {
      return new Response("image", {
        headers: { "Content-Type": "image/jpeg" },
      });
    }
    if (path === "/api/images/settings") {
      if (init.method === "PUT") imagePolicy = JSON.parse(String(init.body));
      return Response.json({
        data: {
          settings: imagePolicy,
          directory: "data/images",
          browser: true,
          latest: [],
          stats: null,
        },
      });
    }
    if (path === "/api/images/maintenance")
      return Response.json({ data: [25] });
    if (path === "/api/images/stats") {
      const coverage = {
        available: 3,
        total: 4,
        missing: 0,
        never: 1,
        no_source_image: 0,
      };
      const size = { files: 4, bytes: 1024 };
      return Response.json({
        data: {
          checked: item.created,
          actors: coverage,
          items: coverage,
          blocked: 1,
          due: 0,
          retries: 1,
          missing_thumbs: 0,
          storage: {
            avatars: size,
            covers: size,
            thumbs: size,
            unused: { files: 1, bytes: 512 },
          },
        },
      });
    }
    if (path === "/api/images/cleanup")
      return Response.json({
        data: {
          revision: "checked",
          unused: { files: 2, bytes: 4096 },
          removed: { files: 2, bytes: 4096 },
        },
      });
    if (path.includes("?candidate=")) return new Response("jpeg");
    const actor = {
      avatar_version: images ? 8 : 0,
      id: 1,
      name: "林夏",
      favorite: cast.find((a) => a.id === 1)?.favorite,
      aliases: ["Lynn"],
      unread: 1,
      last_unread_id: 5,
      remark: "",
      item_count: 1,
      latest_item_at: item.created,
      created_at: item.created,
      ...editedActor,
      sources: [
        {
          source: "sample",
          external_id: "A1",
          url: "https://example.test/actors/A1",
          name: "林夏",
        },
      ],
    };
    const favorite = path.match(/^\/api\/actors\/(\d+)\/favorite$/);
    if (favorite && init.method === "PATCH") {
      cast = cast.map((a) =>
        a.id === Number(favorite[1])
          ? { ...a, favorite: JSON.parse(String(init.body)).favorite }
          : a,
      );
      return Response.json({ data: true });
    }
    if (path === "/api/series/7/read" && init.method === "POST") {
      seriesUnread = false;
      return Response.json({ data: true });
    }
    if (path === "/api/series/favorite-tasks")
      return Response.json({ data: { created: 1, skipped: 1 } });
    const seriesAction = path.match(/^\/api\/series\/(\d+)\/favorite$/);
    if (seriesAction && init.method === "PATCH") {
      const id = Number(seriesAction[1]);
      if (JSON.parse(String(init.body)).favorite) followed.add(id);
      else {
        followed.delete(id);
        if (id === 7) seriesUnread = false;
      }
      return Response.json({
        data: { favorited_at: followed.has(id) ? item.created : null },
      });
    }
    const summaries = groups.map((g) => ({
      ...g,
      favorited_at: followed.has(g.id) ? item.created : null,
    }));
    const series = summaries.filter((g) => (manual ?? [7]).includes(g.id));
    const film = {
      ...item,
      release_date: "2025-04-21",
      cover_version: images ? 9 : 0,
      actors: cast,
      bookmarked_at,
      series,
      series_locked: manual !== undefined,
    };
    const directory = summaries.map((g) => ({
      ...g,
      unread: g.id === 7 && seriesUnread ? 1 : 0,
      last_unread_id: g.id === 7 && seriesUnread ? 5 : 0,
      item_count: series.includes(g) ? 1 : 0,
      bookmarked_count: series.includes(g) && bookmarked_at ? 1 : 0,
    }));
    if (path.startsWith("/api/series?")) {
      const favorites = directory.filter((g) => g.favorited_at);
      const unread = directory.filter((g) => g.unread);
      const entries = path.includes("unread=true")
        ? unread
        : path.includes("favorite=true")
          ? favorites
          : directory;
      return Response.json({
        data: {
          series: entries,
          total: entries.length,
          all_total: directory.length,
          favorite_total: favorites.length,
          unread_total: unread.length,
        },
      });
    }
    if (path === "/api/series/backfill")
      return Response.json({
        data: init.method === "GET" ? { sample: 3 } : { id: 20, created: true },
      });
    if (path === "/api/series" && init.method === "POST") {
      const group = { id: 9, sources: [], ...JSON.parse(String(init.body)) };
      groups.push(group);
      return Response.json({ data: group.id });
    }
    if (path.startsWith("/api/series/")) {
      const id = Number(path.split("/").pop());
      if (init.method === "PUT") {
        Object.assign(
          groups.find((g) => g.id === id)!,
          JSON.parse(String(init.body)),
        );
        return Response.json({ data: id });
      }
      return Response.json({ data: directory.find((g) => g.id === id) });
    }
    if (path === "/api/items/5/series" && init.method === "PUT") {
      const body = JSON.parse(String(init.body));
      manual = body.auto ? undefined : body.ids;
      return Response.json({ data: true });
    }
    if (path === "/api/items/5/bookmark" && init.method === "PATCH") {
      const req = JSON.parse(String(init.body));
      bookmarked_at = req.bookmarked
        ? (bookmarked_at ?? req.restore_at ?? "2026-12-14T07:30:00Z")
        : null;
      return Response.json({ data: { bookmarked_at } });
    }
    if (
      path === "/api/items/5/cover/selection" ||
      path === "/api/actors/1/avatar/selection"
    ) {
      if (init.method === "PATCH") {
        pinned = JSON.parse(String(init.body)).action === "pin";
        return Response.json({ data: true });
      }
      const automatic = {
        version: 2,
        provider: "javdb",
        width: 320,
        height: 300,
      };
      return Response.json({
        data: {
          automatic,
          candidates: images
            ? [
                { ...automatic, key: "j1", fetched: item.created },
                {
                  ...automatic,
                  provider: "avbase",
                  version: 10,
                  key: "a1",
                  fetched: item.created,
                },
              ]
            : [],
          current: pinned ? { version: 5, provider: "upload" } : automatic,
          revision: pinned ? "pinned" : "free",
          pinned_at: pinned ? item.created : null,
        },
      });
    }
    if (path === "/api/items/5/cover?revision=free" && init.method === "PUT") {
      pinned = true;
      return Response.json({ data: true });
    }
    if (path === "/api/items/covers" || path === "/api/actors/avatars")
      return Response.json({ data: 77 });
    if (path === "/api/items/5") return Response.json({ data: film });
    if (path.startsWith("/api/items?")) {
      const liked = cast.some((a) => a.favorite);
      const group = Number(
        new URL(path, location.origin).searchParams.get("series_id"),
      );
      const match =
        (!path.includes("series_unread=true") ||
          (seriesUnread && group === 7)) &&
        (!path.includes("favorite_series=true") ||
          series.some((g) => g.favorited_at)) &&
        (!group || series.some((g) => g.id === group)) &&
        (!path.includes("favorite_actor=true") || liked);
      const items =
        match && (!path.includes("bookmarked=true") || bookmarked_at)
          ? [film]
          : [];
      return Response.json({
        data: {
          items,
          total: items.length,
          all_total: match ? 1 : 0,
          bookmarked_total: match && bookmarked_at ? 1 : 0,
          has_bookmarks: !!bookmarked_at,
          favorite_total: liked ? items.length : 0,
          has_favorite_series: followed.size > 0,
          has_favorites: liked,
        },
      });
    }
    if (path.startsWith("/api/actors/matches?")) {
      const pair = {
        lo: 1,
        hi: 2,
        left_name: "林夏",
        right_name: "小夏",
        left_sites: ["sample / A1"],
        right_sites: ["other / B2"],
        numbers: ["ABC-01"],
        same_name: false,
        shared: 5,
        solo: 5,
        smaller: 5,
        eligible: true,
      };
      return Response.json({
        data: {
          total: 1,
          automatic: false,
          entries: [
            path.includes("history")
              ? {
                  ...pair,
                  id: 8,
                  created_at: item.created,
                  method: "auto",
                  evidence: pair,
                }
              : pair,
          ],
        },
      });
    }
    if (path.startsWith("/api/actors?"))
      return Response.json({
        data: {
          actors: [
            actor,
            { ...actor, id: 2, name: "陈雨", aliases: [], sources: [] },
          ],
          total: 2,
        },
      });
    if (path === "/api/translation" && init.method === "PUT") {
      const body = JSON.parse(String(init.body));
      return Response.json({
        data: {
          enabled: body.enabled,
          base_url: body.base_url,
          model: body.model,
          timeout_seconds: body.timeout_seconds,
          revision: 3,
          has_key: true,
        },
      });
    }
    if (path === "/api/translation")
      return Response.json({
        data: {
          enabled: true,
          base_url: "https://example.test/v1",
          model: "test-model",
          has_key: true,
          revision: 2,
          timeout_seconds: 60,
        },
      });
    if (path === "/api/translation/models")
      return Response.json({
        data: { models: ["test-model", "chat-lite", "chat-plus"] },
      });
    if (path === "/api/translation/test")
      return Response.json({ data: "你好，世界！" });
    if (path === "/api/actors/maintenance")
      return Response.json({
        data: {
          translation_enabled: true,
          settings: {
            enabled: false,
            cron: "0 3 * * *",
            avbase: true,
            jawiki: false,
            on_discovery: true,
            translate: false,
            favorites_only: false,
            limit: 100,
            favorite_days: 7,
            regular_days: 30,
            incomplete_days: 14,
            missing_days: 30,
            retry_days: 1,
          },
        },
      });
    if (path === "/api/actors/profiles") return Response.json({ data: 16 });
    if (path === "/api/actors/1/profiles") {
      const input = JSON.parse(String(init.body));
      if (init.method === "POST") {
        profileProvider = input.provider;
        profileStatus = "pending";
        if (profileProvider === "jawiki")
          editedActor = { profile: { height_cm: 160, locked_fields: [] } };
      } else if (input.action === "adopt") {
        editedActor = {
          profile: { height_cm: 165, locked_fields: ["height_cm"] },
          profile_origins: { height_cm: "jawiki" },
        };
      } else profileStatus = input.action === "bind" ? "bound" : "";
      return Response.json({ data: 15 });
    }
    if (path === "/api/actors/1" && init.method === "PUT")
      editedActor = JSON.parse(String(init.body));
    if (path === "/api/actors/1")
      return Response.json({
        data:
          init.method === "GET"
            ? {
                ...actor,
                profile_sources: profileStatus
                  ? [
                      {
                        external_id: 42,
                        provider: profileProvider,
                        status: profileStatus,
                        name: "候选演员",
                        aliases: [],
                        url: "https://www.avbase.net/talents/example",
                        common: ["ABC-01"],
                        reason: "共同单人作品不足两部",
                        profile: { height_cm: 165 },
                        fetched_at: item.created,
                      },
                    ]
                  : [],
                bookmarked_count: bookmarked_at ? 1 : 0,
                series: series.map((g) => ({ ...g, item_count: 1 })),
                categories: [{ id: 1, name: "示例分类", item_count: 1 }],
                recent: [film],
              }
            : 1,
      });
    if (path === "/api/actors/favorite-tasks")
      return Response.json({ data: { created: 1, skipped: 2 } });
    if (path === "/api/actors/1/merge") return Response.json({ data: 2 });
    if (path === "/api/actors/backfill")
      return Response.json({
        data: init.method === "GET" ? { sample: 3 } : { id: 19, created: true },
      });
    if (path === "/api/sources")
      return Response.json({
        data: javdb
          ? [
              {
                key: "javdb",
                name: "JavDB",
                auto_category: true,
                series_tasks: true,
                description: "JavDB",
              },
            ]
          : [{ key: "sample", name: "示例来源", description: "采集示例" }],
      });
    if (
      path === "/api/sources/sample/validate" ||
      path === "/api/sources/javdb/validate"
    )
      return Response.json({
        data: {
          kind: String(init.body).includes("/series/")
            ? "series"
            : String(init.body).includes("/actors/")
              ? "actor"
              : String(init.body).includes("/detail")
                ? "detail"
                : "list",
        },
      });
    if (path === "/api/categories" && init.method === "POST") {
      const { name } = JSON.parse(String(init.body));
      categories.push({
        id: 9,
        name,
        items: 0,
        tasks: 0,
        updated_at: item.created,
      });
      return Response.json({ data: 9 });
    }
    if (path === "/api/categories/9" && init.method === "DELETE") {
      categories.pop();
      return Response.json({ data: true });
    }
    if (path === "/api/categories") return Response.json({ data: categories });
    if (path === "/api/tasks/cron-preview")
      return Response.json({ data: [item.created] });
    if (path === "/api/tasks")
      return Response.json({ data: init.method === "POST" ? 10 : [] });
    const data =
      path === "/api/auth/login"
        ? { token: "sample" }
        : path === "/api/v1/me"
          ? { username: "admin" }
          : path === "/api/runs"
            ? {
                runs,
                configured: true,
                active: runs,
                series_updates: seriesUnread ? 1 : 0,
                total: runs.length,
              }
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
  localStorage.clear();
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
test("头像失败记录支持打开演员和单独重试，兼容旧记录", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#runs");
  const { user, fetcher } = setup([
    {
      id: 19,
      kind: "avatar_backfill",
      source: "javdb",
      trigger: "maintenance",
      task_name: "维护演员头像",
      queued_at: item.created,
      started: item.created,
      finished: item.created,
      status: "failed",
      page: 2,
      failed: 2,
      updated_items: 0,
      duplicates: 0,
      errors: [
        "#83 · 演员甲 · JavDB · 图片无效，尺寸 32×32，短边至少 48 像素 · 请手动核对或重试",
        "#207 · 图片无效、过小或超出限制 · 请手动核对或重试",
      ],
    },
  ]);
  await user.click(await screen.findByRole("button", { name: "详情" }));
  expect(
    screen.getByRole("link", { name: "#83 · 演员甲" }).getAttribute("href"),
  ).toBe("#actors/83");
  expect(screen.getByRole("link", { name: "#207" }).getAttribute("href")).toBe(
    "#actors/207",
  );
  expect(screen.getByText(/JavDB · 图片无效，尺寸 32×32/)).toBeTruthy();
  await user.click(screen.getAllByRole("button", { name: "重试头像" })[0]);
  await screen.findByText("已加入队列");
  const req = fetcher.mock.calls.find(([p]) => p === "/api/actors/avatars");
  expect(JSON.parse(String(req?.[1].body))).toEqual({
    scope: "selected",
    ids: [83],
  });
});
test.each([
  ["avatar_backfill", "/api/actors/avatars", "重试全部失败项"],
  ["cover_backfill", "/api/items/covers", "重试失败项"],
])("%s 可以按批次一键重试，不受错误明细条数限制", async (kind, path, label) => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#runs");
  const { user, fetcher } = setup([{
    id: 20,
    kind,
    source: kind === "avatar_backfill" ? "avatars" : "javdb",
    trigger: "manual",
    task_name: "补图",
    queued_at: item.created,
    started: item.created,
    finished: item.created,
    status: "partial",
    page: 103,
    failed: 102,
    updated_items: 1,
    duplicates: 0,
    errors: ["#83 · 来源暂无可用图片"],
  }]);
  if (kind === "avatar_backfill") {
    await user.click(await screen.findByRole("button", { name: "详情" }));
    await screen.findByText(/仅显示部分失败明细/);
  }
  await user.click(await screen.findByRole("button", { name: label }));
  const queued = await screen.findByRole("button", { name: "已入队 #77" });
  expect(queued.hasAttribute("disabled")).toBe(true);
  const calls = fetcher.mock.calls.filter(([u]) => u === path);
  expect(calls).toHaveLength(1);
  expect(JSON.parse(String(calls[0][1].body))).toEqual({
    scope: "failed_run",
    run_id: 20,
  });
});

test("登录并搜索，保留查询条件", async () => {
  const { user, fetcher } = setup();
  expect(screen.getByText("get-magnet")).toBeTruthy();
  await user.type(screen.getByLabelText("用户名"), "admin");
  await user.type(screen.getByLabelText("密码"), "test");
  await user.click(screen.getByText("登录"));
  await user.type(await screen.findByLabelText("搜索资料"), "ABC");
  await screen.findByText("沿海公路");
  expect(document.title).toBe("资料库 · get-magnet");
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
test("影片书签切换视图保留筛选、清空勾选并按收藏条件导出", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(
    null,
    "",
    "/#library?category_id=1&favorite_actor=true&series_id=7",
  );
  const { user, fetcher } = setup([], false, [
    { id: 1, name: "林夏", favorite: true },
  ]);
  await user.click(await screen.findByLabelText("全选本页"));
  await user.click(screen.getByLabelText("收藏影片 ABC-01"));
  expect(await screen.findByLabelText("取消收藏影片 ABC-01")).toBeTruthy();
  await user.click(
    await screen.findByRole("button", {
      name: /^收藏影片.*1$/,
      pressed: false,
    }),
  );
  await screen.findByText("收藏时间");
  expect(await screen.findByText("2026-12-14 15:30")).toBeTruthy();
  expect(location.hash).toContain("bookmarked=true");
  expect(location.hash).toContain("favorite_actor=true");
  expect(screen.queryByText("导出所选")).toBeNull();
  URL.createObjectURL = vi.fn(() => "blob:test");
  URL.revokeObjectURL = vi.fn();
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  await user.click(screen.getByText("导出"));
  await user.click(await screen.findByText("确认导出"));
  const req = fetcher.mock.calls.find(([path]) => path === "/api/items/export");
  expect(JSON.parse(String(req?.[1].body))).toMatchObject({
    bookmarked: true,
    series_id: 7,
    favorite_actor: true,
    category_id: 1,
    ids: [],
  });
  await user.click(screen.getByRole("button", { name: /全部影片/ }));
  await screen.findByText("采集时间");
  expect(location.hash).not.toContain("bookmarked");
  expect(location.hash).toContain("category_id=1");
});
test("收藏影片详情移除最后一部仍能撤销，原时间和列表同步恢复", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#library?bookmarked=1");
  const { user, fetcher } = setup([], false, item.actors, item.created);
  await user.click(await screen.findByText("沿海公路"));
  const panel = within(await screen.findByRole("dialog"));
  await user.click(panel.getByLabelText("取消收藏影片 ABC-01"));
  await screen.findByText("还没有收藏影片");
  expect(panel.getByLabelText("收藏影片 ABC-01")).toBeTruthy();
  await user.click(panel.getByText("撤销"));
  expect(await panel.findByLabelText("取消收藏影片 ABC-01")).toBeTruthy();
  const changes = fetcher.mock.calls.filter(
    ([path]) => path === "/api/items/5/bookmark",
  );
  expect(changes.map(([, init]) => JSON.parse(String(init.body)))).toEqual([
    { bookmarked: false },
    { bookmarked: true, restore_at: item.created },
  ]);
  await user.keyboard("{Escape}");
  await screen.findByText("沿海公路");
  expect(screen.queryByText("撤销")).toBeNull();
});
test("取消收藏的撤销入口保留五秒，过期后不会自动恢复", async () => {
  sessionStorage.setItem("token", "sample");
  const { fetcher } = setup([], false, item.actors, item.created);
  const button = await screen.findByLabelText("取消收藏影片 ABC-01");
  vi.useFakeTimers();
  try {
    await act(async () => {
      fireEvent.click(button);
    });
    await act(async () => vi.advanceTimersByTimeAsync(4999));
    expect(screen.getByText("撤销")).toBeTruthy();
    await act(async () => vi.advanceTimersByTimeAsync(1));
    expect(screen.queryByText("撤销")).toBeNull();
    expect(screen.getByLabelText("收藏影片 ABC-01")).toBeTruthy();
    expect(
      fetcher.mock.calls.filter(([path]) => path === "/api/items/5/bookmark"),
    ).toHaveLength(1);
  } finally {
    vi.useRealTimers();
  }
});
test("收藏视图移除末页最后一部后返回上一页", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#library?bookmarked=true&page=3");
  const { user, fetcher } = setup([], false, item.actors, item.created);
  const original = fetcher.getMockImplementation()!;
  let total = 21;
  fetcher.mockImplementation(async (path, init) => {
    if (path === "/api/items/5/bookmark") total = 20;
    if (!path.startsWith("/api/items?")) return original(path, init);
    const page = Number(
      new URL(path, location.origin).searchParams.get("page"),
    );
    const items =
      page === 3 && total === 20
        ? []
        : [
            {
              ...item,
              bookmarked_at: item.created,
              number: page === 3 ? "LAST-01" : "PREV-01",
            },
          ];
    return Response.json({
      data: {
        items,
        total,
        all_total: 24,
        bookmarked_total: total,
        has_bookmarks: true,
        favorite_total: 0,
        has_favorites: false,
      },
    });
  });
  await user.click(await screen.findByLabelText("取消收藏影片 LAST-01"));
  await screen.findByText("PREV-01");
  expect(location.hash).toContain("page=2");
  expect(location.hash).toContain("bookmarked=true");
});
test("从演员最近新增收藏影片，不改变演员收藏状态", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user } = setup();
  await user.click(await screen.findByText("林夏"));
  await user.click(await screen.findByLabelText("收藏影片 ABC-01"));
  await screen.findByLabelText("取消收藏影片 ABC-01");
  expect(
    within(screen.getByRole("article")).getByLabelText("收藏 林夏"),
  ).toBeTruthy();
});
test("书签保存失败保留原状态，收藏视图区分无收藏和无匹配", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup();
  const save = await screen.findByLabelText("收藏影片 ABC-01");
  fetcher.mockResolvedValueOnce(new Response("收藏保存失败", { status: 500 }));
  await user.click(save);
  await screen.findByText("收藏保存失败");
  expect(save.getAttribute("aria-pressed")).toBe("false");
  await user.click(save);
  await screen.findByLabelText("取消收藏影片 ABC-01");
  await user.click(
    screen.getByRole("button", { name: /^收藏影片/, pressed: false }),
  );
  await screen.findByText("沿海公路");
  await user.click(screen.getByText("含收藏演员"));
  await screen.findByText("还没有收藏演员");
  await user.click(screen.getByText("清空筛选"));
  await user.click(await screen.findByLabelText("取消收藏影片 ABC-01"));
  await user.click(await screen.findByText("浏览全部影片"));
  await screen.findByText("沿海公路");
  expect(location.hash).not.toContain("bookmarked");
});
test("收藏演员优先显示，展开后保留出演顺序，详情与列表同步", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup([], false, [
    { id: 2, name: "周远", favorite: false },
    { id: 3, name: "陈雨", favorite: false },
    { id: 1, name: "林夏", favorite: true },
    { id: 4, name: "沈青", favorite: true },
  ]);
  await user.click(await screen.findByLabelText("列表视图"));
  const more = await screen.findByLabelText("另有 2 位演员，查看资料详情");
  const cell = within(more.closest("td")!);
  expect(cell.getAllByRole("button").map((b) => b.textContent)).toEqual([
    "林夏",
    "沈青",
    "+2",
  ]);
  expect(
    screen.getByLabelText("另有 1 位收藏演员，查看资料详情").textContent,
  ).toBe("+1");
  await user.click(more);
  const actors = within(await screen.findByLabelText("出演演员"));
  expect(
    actors
      .getAllByRole("button", { name: /^(取消)?收藏 / })
      .map((b) => b.getAttribute("aria-label")),
  ).toEqual(["收藏 周远", "收藏 陈雨", "取消收藏 林夏", "取消收藏 沈青"]);
  expect(actors.getByText("已收藏 2 位")).toBeTruthy();
  await user.click(actors.getByLabelText("收藏 周远"));
  expect(await actors.findByText("已收藏 3 位")).toBeTruthy();
  expect(
    fetcher.mock.calls.some(
      ([path, init]) =>
        path === "/api/actors/2/favorite" &&
        init.method === "PATCH" &&
        JSON.parse(String(init.body)).favorite,
    ),
  ).toBe(true);
  await user.keyboard("{Escape}");
  expect(await screen.findAllByLabelText("周远，已收藏演员")).toHaveLength(2);
});
test("收藏筛选可恢复并随分类导出，取消最后一位收藏后仍可在详情恢复", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#library?category_id=1&favorite_actor=1");
  const { user, fetcher } = setup([], false, [
    { id: 1, name: "林夏", favorite: true },
  ]);
  URL.createObjectURL = vi.fn(() => "blob:test");
  URL.revokeObjectURL = vi.fn();
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  const toggle = await screen.findByRole("button", {
    name: /含收藏演员.*1/,
    pressed: true,
  });
  expect(location.hash).toContain("favorite_actor=true");
  await user.click(screen.getByText("导出"));
  await user.click(await screen.findByText("确认导出"));
  const req = fetcher.mock.calls.find(([path]) => path === "/api/items/export");
  expect(JSON.parse(String(req?.[1].body))).toMatchObject({
    favorite_actor: true,
    category_id: 1,
    ids: [],
  });
  await user.click(screen.getByText("沿海公路"));
  await user.click(await screen.findByLabelText("取消收藏 林夏"));
  await screen.findByText("还没有收藏演员");
  expect(screen.getByText("管理收藏演员").getAttribute("href")).toBe("#actors");
  await user.click(screen.getByLabelText("收藏 林夏"));
  await screen.findByText("已收藏 1 位");
  await user.keyboard("{Escape}");
  await screen.findByText("沿海公路");
  await user.click(toggle);
  await screen.findByText("沿海公路");
  expect(location.hash).not.toContain("favorite_actor");
  expect(location.hash).toContain("category_id=1");
});
test("从资料详情进入演员档案，修改收藏后返回原影片", async () => {
  sessionStorage.setItem("token", "sample");
  const { user } = setup();
  await user.click(await screen.findByText("沿海公路"));
  await user.click(
    within(await screen.findByLabelText("出演演员")).getByText("林夏"),
  );
  await user.click(await screen.findByLabelText("收藏 林夏"));
  await screen.findByLabelText("取消收藏 林夏");
  await user.click(screen.getByLabelText("返回资料详情"));
  await screen.findByText("已收藏 1 位");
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
  await user.click(await screen.findByText("临时采集"));
  await user.type(
    await screen.findByLabelText("采集地址"),
    "https://example.test/detail",
  );
  await user.selectOptions(screen.getByLabelText("归属分类"), "1");
  await screen.findByText("已识别为单条详情");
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

test("分类创建后可关闭提示，删除失败不报成功，重试成功后提示并刷新", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#categories");
  const { user, fetcher } = setup();
  await screen.findByText("示例分类");
  await user.click(screen.getByText("新建分类"));
  await user.type(screen.getByLabelText("分类名称"), "待整理");
  await user.click(screen.getByText("保存分类"));
  await screen.findByText("已新建分类「待整理」");
  await user.click(screen.getByLabelText("关闭提示"));
  await waitFor(() =>
    expect(screen.queryByText("已新建分类「待整理」")).toBeNull(),
  );
  await user.click(await screen.findByLabelText("删除 待整理"));
  fetcher.mockResolvedValueOnce(new Response("删除失败", { status: 500 }));
  await user.click(screen.getByText("确认删除"));
  await screen.findByText("删除失败");
  expect(screen.queryByText("已删除分类「待整理」")).toBeNull();
  await user.click(screen.getByText("确认删除"));
  await screen.findByText("已删除分类「待整理」");
  await waitFor(() =>
    expect(screen.queryByLabelText("删除 待整理")).toBeNull(),
  );
});

test("保存带分类和每日定时的任务", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#tasks");
  const { user, fetcher } = setup();
  await screen.findByText("还没有采集任务");
  await waitFor(() =>
    expect(
      (screen.getByText("新建任务").closest("button") as HTMLButtonElement)
        .disabled,
    ).toBe(false),
  );
  await user.click(screen.getByText("新建任务"));
  await user.type(await screen.findByLabelText("任务名称"), "每日更新");
  await user.type(
    screen.getByLabelText("采集地址"),
    "https://example.test/list",
  );
  await user.selectOptions(screen.getByLabelText("归属分类"), "1");
  await user.click(screen.getByRole("switch"));
  await screen.findByText("已识别为列表页");
  await screen.findByText("2026-12-13 04:00");
  await user.click(screen.getByText("保存任务"));
  await screen.findByText("已新建任务「每日更新」");
  await waitFor(() =>
    expect(
      fetcher.mock.calls.some(
        ([url, req]) =>
          url === "/api/tasks" &&
          req.method === "POST" &&
          JSON.parse(String(req.body)).cron === "0 3 * * *" &&
          JSON.parse(String(req.body)).category_id === 1,
      ),
    ).toBe(true),
  );
});
test("按分类查询并移动勾选的资料", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup();
  await screen.findByText("沿海公路");
  await user.selectOptions(screen.getByLabelText("资料分类"), "1");
  await user.click(await screen.findByLabelText("全选本页"));
  await user.click(screen.getByText("移动分类"));
  await user.selectOptions(
    await screen.findByLabelText(/将 1 条资料移至/),
    "1",
  );
  await user.click(screen.getByText("确认移动"));
  await waitFor(() =>
    expect(
      fetcher.mock.calls.some(
        ([url, req]) =>
          url === "/api/items/move" &&
          JSON.parse(String(req.body)).ids[0] === 5,
      ),
    ).toBe(true),
  );
  expect(
    fetcher.mock.calls.some(([url]) => url.includes("category_id=1")),
  ).toBe(true);
});

test("独立主页提交 AVBase 地址，核对绑定后可解绑", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors/1");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("补全档案"));
  await user.type(
    screen.getByLabelText(/AVBase 演员主页/),
    "https://www.avbase.net/talents/example",
  );
  await user.click(screen.getByText("加入队列"));
  await screen.findByText("AVBase 待确认");
  expect(
    screen.getByText("档案补全 #15 · 查看执行记录").getAttribute("href"),
  ).toBe("#runs");
  await screen.findByText(/共同单人作品 ABC-01/);
  await user.click(screen.getByText("核对并绑定"));
  const patches = () =>
    fetcher.mock.calls.filter(
      ([path, r]) => path === "/api/actors/1/profiles" && r.method === "PATCH",
    );
  expect(patches()).toHaveLength(0);
  await user.click(screen.getByRole("button", { name: "确认绑定" }));
  await screen.findByText("AVBase 已绑定");
  expect(JSON.parse(String(patches()[0][1].body))).toEqual({
    action: "bind",
    provider: "avbase",
    fetched_at: item.created,
    external_id: 42,
  });
  await user.click(screen.getByText("解除绑定"));
  await user.click(
    within(screen.getByRole("dialog", { name: "解除绑定" })).getByRole(
      "button",
      { name: "解除绑定" },
    ),
  );
  await waitFor(() => expect(screen.queryByText("AVBase 已绑定")).toBeNull());
});

test("切换补全来源清空旧地址，核对维基差异后逐字段采纳", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors/1");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("补全档案"));
  await user.type(
    screen.getByLabelText(/AVBase 演员主页/),
    "https://www.avbase.net/talents/a",
  );
  await user.selectOptions(screen.getByLabelText("档案来源"), "jawiki");
  expect(
    (screen.getByLabelText(/日文维基百科 人物词条/) as HTMLInputElement).value,
  ).toBe("");
  await user.click(screen.getByText("加入队列"));
  await screen.findByText("日文维基百科 待确认");
  await screen.findByText("1 项与本地不同");
  expect(screen.queryByText("采纳")).toBeNull();
  await user.click(screen.getByText("核对并绑定"));
  await user.click(screen.getByRole("button", { name: "确认绑定" }));
  await screen.findByText("日文维基百科 已绑定");
  await user.click(screen.getByText("查看来源资料"));
  await user.click(
    screen.getByRole("button", { name: "采纳日文维基百科的身高" }),
  );
  await user.click(screen.getByRole("button", { name: "采纳并锁定" }));
  await screen.findByText("已采纳来源值并锁定字段");
  await waitFor(() => expect(screen.queryByText("采纳")).toBeNull());
  const calls = fetcher.mock.calls.filter(
    ([url]) => url === "/api/actors/1/profiles",
  );
  expect(JSON.parse(String(calls[2][1].body))).toEqual({
    action: "adopt",
    provider: "jawiki",
    external_id: 42,
    field: "height_cm",
    fetched_at: item.created,
  });
});

test("筛选待确认演员并批量补全收藏档案", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("档案待确认"));
  await waitFor(() =>
    expect(
      fetcher.mock.calls.some(([u]) => u.includes("pending_profile=1")),
    ).toBe(true),
  );
  await user.click(screen.getByText("补全档案"));
  await user.selectOptions(screen.getByLabelText("档案来源"), "jawiki");
  await user.selectOptions(screen.getByLabelText("补全范围"), "favorites");
  await user.click(screen.getByText("加入队列"));
  await screen.findByText("历史记录");
  expect(
    fetcher.mock.calls.some(
      ([u, r]) =>
        u === "/api/actors/profiles" &&
        JSON.parse(String(r.body)).provider === "jawiki" &&
        JSON.parse(String(r.body)).scope === "favorites",
    ),
  ).toBe(true);
});

test("可批量复核已保存的待确认档案", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("补全档案"));
  await user.selectOptions(screen.getByLabelText("补全范围"), "pending");
  await screen.findByText(/不重新抓取档案/);
  await user.click(screen.getByText("加入队列"));
  await screen.findByText("历史记录");
  const req = fetcher.mock.calls.find(([u]) => u === "/api/actors/profiles");
  expect(JSON.parse(String(req?.[1].body))).toEqual({
    provider: "avbase",
    scope: "pending",
  });
});

test("演员主页可直接打开、修改个人资料、设置字段锁并清空尺寸", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors/1");
  const { user, fetcher } = setup();
  await screen.findByRole("heading", { name: "林夏" });
  await user.click(screen.getByText("编辑档案"));
  await user.type(screen.getByLabelText("经纪公司"), "示例事务所");
  fireEvent.change(screen.getByLabelText("出生日期"), {
    target: { value: "1998-11-05" },
  });
  await user.type(
    screen.getByLabelText(/身高/, { selector: "input" }),
    "162.5",
  );
  await user.type(screen.getByLabelText("简介"), "示例介绍");
  await user.click(screen.getByLabelText("解锁经纪公司"));
  await user.click(screen.getByText("保存演员"));
  await screen.findByText("示例事务所", { selector: "dd" });
  await screen.findByText(/1998-11-05 .*天蝎座/);
  await screen.findByText("示例介绍");
  const req = fetcher.mock.calls.find(
    ([p, r]) => p === "/api/actors/1" && r.method === "PUT",
  );
  const profile = JSON.parse(String(req?.[1].body)).profile;
  expect(profile).toMatchObject({
    height_cm: 162.5,
    weight_kg: null,
    agency: "示例事务所",
  });
  expect(profile.locked_fields.sort()).toEqual([
    "biography",
    "birthday",
    "height_cm",
  ]);
  await user.click(screen.getByText("编辑档案"));
  await screen.findByLabelText("解锁身高");
  await user.clear(screen.getByDisplayValue("162.5"));
  await user.click(screen.getByLabelText("解锁身高"));
  await user.click(screen.getByText("保存演员"));
  await screen.findByText(/尚未填写身体数据/);
  await user.click(screen.getByText("所属系列"));
  expect(location.hash).toBe("#actors/1?tab=series");
  expect((await screen.findByText("沿途风景")).closest("a")?.hash).toBe(
    "#library?actor_id=1&series_id=7",
  );
  await user.click(screen.getByText("出演影片"));
  await screen.findByText("沿海公路");
  await user.click(screen.getByText("资料来源"));
  await screen.findByText("查看作品列表");
  expect(screen.queryByText("刷新档案")).toBeNull();
});

test("从演员独立页返回后保留目录筛选和搜索", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user } = setup();
  await user.click(await screen.findByText("我的收藏"));
  await user.type(screen.getByLabelText("搜索演员"), "林");
  await user.click(await screen.findByText("林夏"));
  await screen.findByRole("heading", { name: "林夏" });
  expect(location.hash).toBe("#actors/1");
  await user.click(screen.getByText("返回演员管理"));
  await screen.findByDisplayValue("林");
  expect(screen.getByText("我的收藏").getAttribute("aria-pressed")).toBe(
    "true",
  );
});

test("演员详情可同时按演员和分类筛选资料", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("林夏"));
  await screen.findByText("演员详情");
  await user.click(await screen.findByText("示例分类"));
  await screen.findByText("沿海公路");
  expect(
    fetcher.mock.calls.some(
      ([p]) =>
        p.includes("/items?") &&
        p.includes("actor_id=1") &&
        p.includes("category_id=1"),
    ),
  ).toBe(true);
});
test("演员管理可编辑别名并手动补全身份", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByLabelText("编辑 林夏"));
  await user.type(await screen.findByDisplayValue("Lynn"), "，小夏");
  await user.click(screen.getByText("保存演员"));
  await screen.findByText("已更新演员「林夏」");
  await waitFor(() =>
    expect(
      fetcher.mock.calls.some(
        ([p, r]) =>
          p === "/api/actors/1" &&
          r.method === "PUT" &&
          JSON.parse(String(r.body)).aliases[1] === "小夏",
      ),
    ).toBe(true),
  );
  await user.click(screen.getByText("补全身份"));
  await screen.findByText("待补全 3 条资料");
  await user.click(screen.getByText("加入队列"));
  await screen.findByText("历史记录");
  expect(
    fetcher.mock.calls.some(
      ([p, r]) =>
        p === "/api/actors/backfill" &&
        r.method === "POST" &&
        JSON.parse(String(r.body)).source === "sample",
    ),
  ).toBe(true);
});
test("资料详情可以增减和排序演员", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("沿海公路"));
  await user.click(await screen.findByText("调整演员"));
  await user.click(await screen.findByText("陈雨"));
  await user.click(screen.getByLabelText("前移 陈雨"));
  await user.click(screen.getByText("保存关联"));
  await screen.findByText("已更新「ABC-01」的关联演员");
  await waitFor(() =>
    expect(
      fetcher.mock.calls.some(
        ([p, r]) =>
          p === "/api/items/5/actors" &&
          r.method === "PUT" &&
          JSON.parse(String(r.body)).actor_ids.join(",") === "2,1",
      ),
    ).toBe(true),
  );
});

test("从演员档案创建定向任务，默认仅手动执行", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("林夏"));
  await user.click(await screen.findByText("创建采集任务"));
  await screen.findByText("已识别为演员作品列表");
  await user.click(screen.getByText("新建分类"));
  await user.type(screen.getByLabelText("分类名称"), "演员精选");
  await user.click(screen.getByText("保存分类"));
  await screen.findByText("已新建分类「演员精选」");
  await screen.findByDisplayValue("演员精选");
  expect(screen.queryByText("任务列表已更新，前往查看。")).toBeNull();
  await user.click(screen.getByText("保存任务"));
  await screen.findByText("任务列表已更新，前往查看。");
  const save = fetcher.mock.calls.find(
    ([url, req]) => url === "/api/tasks" && req.method === "POST",
  );
  expect(JSON.parse(String(save?.[1].body))).toMatchObject({
    entry_url: "https://example.test/actors/A1",
    category_id: 9,
    source: "sample",
    schedule_enabled: false,
  });
});
test("卡片收藏与批量创建收藏任务", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  expect(await screen.findByLabelText("列表视图")).toBeTruthy();
  await user.click(await screen.findByLabelText("收藏 林夏"));
  expect(
    fetcher.mock.calls.some(
      ([url, req]) =>
        url === "/api/actors/1/favorite" &&
        req.method === "PATCH" &&
        JSON.parse(String(req.body)).favorite,
    ),
  ).toBe(true);
  await user.click(screen.getByText("我的收藏"));
  await waitFor(() =>
    expect(fetcher.mock.calls.some(([url]) => url.includes("favorite=1"))).toBe(
      true,
    ),
  );
  await user.click(screen.getByText("收藏建任务"));
  await user.selectOptions(await screen.findByLabelText("归属分类"), "1");
  await user.click(screen.getByText("批量创建"));
  await screen.findByText(/已创建 1 个任务，跳过 2 位演员/);
});
test("仅在二次确认时将来源合并到选中的档案", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("林夏"));
  await user.click(await screen.findByText("合并档案"));
  await user.click(
    await screen.findByRole("button", { name: /陈雨.*无站点身份/ }),
  );
  const request = () =>
    fetcher.mock.calls.find(([url]) => url === "/api/actors/1/merge");
  expect(request()).toBeUndefined();
  expect(
    fetcher.mock.calls.some(([url]) => url.includes("suggest_for=1")),
  ).toBe(true);
  await user.click(screen.getByText("确认合并"));
  expect(JSON.parse(String(request()?.[1].body))).toEqual({ target_id: 2 });
});
test("未读入口只查询当前演员的未读资料", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("林夏"));
  await user.click(await screen.findByText("1 条未读资料"));
  await screen.findByText("沿海公路");
  expect(
    fetcher.mock.calls.some(
      ([url]) =>
        url.includes("/items?") &&
        url.includes("unread=true") &&
        url.includes("actor_id=1"),
    ),
  ).toBe(true);
});

test("智能整理默认仅推荐，确认后才开启自动合并", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("智能整理"));
  await screen.findByText("符合高可信规则");
  await user.click(screen.getByText("查看共同作品"));
  await screen.findByText("ABC-01");
  await user.click(screen.getByText("开启自动合并"));
  const settings = () =>
    fetcher.mock.calls.find(([url]) => url === "/api/actors/matches/settings");
  expect(settings()).toBeUndefined();
  await user.click(await screen.findByText("确认"));
  expect(JSON.parse(String(settings()?.[1].body))).toEqual({ automatic: true });
});
test("批量合并仅提交主动选择的候选", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("智能整理"));
  await user.click(await screen.findByLabelText("选择此组"));
  await user.click(screen.getByText("批量合并"));
  await user.click(await screen.findByText("确认"));
  const r = fetcher.mock.calls.find(
    ([url]) => url === "/api/actors/matches/merge",
  );
  expect(JSON.parse(String(r?.[1].body))).toEqual({ pairs: [[1, 2]] });
});
test("合并历史需二次确认才可撤销", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("智能整理"));
  await user.click(await screen.findByText("合并历史"));
  await user.click(await screen.findByText("撤销合并"));
  const undo = () =>
    fetcher.mock.calls.find(([url]) => url === "/api/actors/merges/8/undo");
  expect(undo()).toBeUndefined();
  await user.click(await screen.findByText("确认"));
  expect(undo()?.[1].method).toBe("POST");
});
test("资料详情保留跨站原始编号和标题", async () => {
  sessionStorage.setItem("token", "sample");
  const { user } = setup();
  await user.click(await screen.findByText("沿海公路"));
  await screen.findByText("示例站点");
  await screen.findByText("另一种标题");
  await screen.findByText("abc01");
});

test("JavDB 预置入口使用自动分类，也可切换到自定义分类", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#tasks");
  const { user, fetcher } = setup([], true);
  await screen.findByText("还没有采集任务");
  await user.click(screen.getByText("新建任务"));
  await user.type(await screen.findByLabelText("任务名称"), "每日磁力");
  await user.click(screen.getByRole("button", { name: "LTX" }));
  expect(screen.getByDisplayValue("https://javdb.com/censored?vft=7")).toBeTruthy();
  await screen.findByText("来自 LTX 列表或链接标有 LTX");
  await user.click(screen.getByRole("button", { name: "有码磁力" }));
  await screen.findByText("已识别为列表页");
  expect(screen.queryByLabelText("归属分类")).toBeNull();
  await user.selectOptions(screen.getByLabelText("分类方式"), "fixed");
  await user.selectOptions(screen.getByLabelText("归属分类"), "1");
  await user.selectOptions(screen.getByLabelText("分类方式"), "auto");
  await user.click(screen.getByText("保存任务"));
  const save = fetcher.mock.calls.find(
    ([path, r]) => path === "/api/tasks" && r.method === "POST",
  );
  expect(JSON.parse(String(save?.[1].body))).toMatchObject({
    category_id: 0,
    category_mode: "auto",
    entry_url: "https://javdb.com/censored?vft=1&vst=2",
  });
});

test("历史资料综合补全提交独立的分批范围", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup([], true);
  await screen.findByText("沿海公路");
  await user.click(screen.getByText("磁力补全"));
  await user.selectOptions(
    await screen.findByRole("combobox", { name: /检查范围/ }),
    "history",
  );
  await screen.findByText(/仅处理导入后尚未核验/);
  await user.click(screen.getByText("开始检查"));
  await screen.findByText("历史记录");
  const req = fetcher.mock.calls.find(
    ([path]) => path === "/api/items/magnets",
  );
  expect(JSON.parse(String(req?.[1].body))).toEqual({
    source: "javdb",
    scope: "history",
    ids: [],
  });
});

test("单条刷新只提交选中的资料 ID", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup([], true);
  await user.click(await screen.findByText("沿海公路"));
  await user.click(await screen.findByText("重新获取磁力"));
  await user.click(await screen.findByText("开始检查"));
  await screen.findByText("历史记录");
  const req = fetcher.mock.calls.find(
    ([path]) => path === "/api/items/magnets",
  );
  expect(JSON.parse(String(req?.[1].body))).toEqual({
    source: "javdb",
    scope: "selected",
    ids: [5],
  });
});

test("在资料详情调整多个系列并恢复自动归属", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("沿海公路"));
  await user.click(await screen.findByText("修改系列"));
  await user.click(await screen.findByText("旅途来信"));
  await user.click(screen.getByText("保存归属"));
  expect(await screen.findByText("已锁定")).toBeTruthy();
  const section = () => within(screen.getByLabelText("所属系列"));
  await user.click(section().getByText("旅途来信"));
  expect(await screen.findByText("库内 1 部 · 已收藏 0 部影片")).toBeTruthy();
  await user.click(screen.getByLabelText("返回资料详情"));
  await user.click(await screen.findByText("修改系列"));
  await user.click(await screen.findByText("恢复自动关联"));
  await waitFor(() => expect(section().queryByText("旅途来信")).toBeNull());
  expect(section().getByText("沿途风景")).toBeTruthy();
  expect(
    fetcher.mock.calls
      .filter(([path]) => path === "/api/items/5/series")
      .map(([, init]) => JSON.parse(String(init.body))),
  ).toEqual([{ ids: [7, 8] }, { auto: true }]);
});
test("系列详情可收藏单部影片并跳转资料库筛选", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#series");
  const { user } = setup();
  await user.click(await screen.findByText("沿途风景"));
  await user.click(await screen.findByLabelText("收藏影片 ABC-01"));
  expect(await screen.findByText("库内 1 部 · 已收藏 1 部影片")).toBeTruthy();
  await user.click(screen.getByText("在资料库查看本系列"));
  await screen.findByText("沿海公路");
  expect(location.hash).toContain("series_id=7");
  await user.click(screen.getByLabelText("清除系列筛选"));
  expect(location.hash).not.toContain("series_id");
  await user.click(screen.getByText("全部系列"));
  const dialog = within(await screen.findByRole("dialog"));
  await user.click(await dialog.findByText("旅途来信"));
  expect(location.hash).toContain("series_id=8");
});
test("新建、编辑系列并提交历史补全", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#series");
  const { user, fetcher } = setup();
  await user.click(screen.getByText("新建系列"));
  await user.type(screen.getByLabelText("系列名称"), "春日");
  await user.click(screen.getByText("保存系列"));
  await screen.findByText("已新建系列「春日」");
  await user.click(await screen.findByText("编辑"));
  await user.type(screen.getByLabelText("系列别名"), "海岸，风景");
  await user.click(screen.getByText("保存系列"));
  await screen.findByText("已更新系列「春日」");
  await screen.findByText("海岸、风景");
  await user.keyboard("{Escape}");
  await user.click(await screen.findByRole("button", { name: "补全系列" }));
  await screen.findByText("待补全 3 条来源记录");
  await user.click(screen.getByText("加入队列"));
  const req = fetcher.mock.calls.find(
    ([path, init]) => path === "/api/series/backfill" && init.method === "POST",
  );
  expect(JSON.parse(String(req?.[1].body))).toEqual({ source: "sample" });
});

test("系列收藏独立于影片，切换视图后在详情取消最后一个收藏", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#series");
  const { user, fetcher } = setup([], false, item.actors, item.created);
  await user.click(await screen.findByLabelText("收藏系列 沿途风景"));
  const tabs = within(screen.getByRole("group", { name: "系列视图" }));
  await user.click(await tabs.findByRole("button", { name: /收藏系列.*1/ }));
  await user.click(await screen.findByText("沿途风景"));
  expect(screen.queryByText("旅途来信")).toBeNull();
  const detail = within(await screen.findByRole("dialog"));
  expect(await detail.findByText("库内 1 部 · 已收藏 1 部影片")).toBeTruthy();
  await user.click(detail.getByLabelText("取消收藏系列 沿途风景"));
  await detail.findByLabelText("收藏系列 沿途风景");
  expect(detail.getByLabelText("取消收藏影片 ABC-01")).toBeTruthy();
  await user.keyboard("{Escape}");
  await screen.findByText(/还没有收藏系列/);
  expect(
    fetcher.mock.calls
      .filter(([p]) => p === "/api/series/7/favorite")
      .map(([, init]) => JSON.parse(String(init.body))),
  ).toEqual([{ favorite: true }, { favorite: false }]);
  expect(fetcher.mock.calls.some(([p]) => p.endsWith("/bookmark"))).toBe(false);
});
test("影片详情收藏次要系列后优先显示，系列筛选和导出沿用收藏影片条件", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#library?bookmarked=true&category_id=1");
  const { user, fetcher } = setup([], false, item.actors, item.created);
  await user.click(await screen.findByText("沿海公路"));
  await user.click(await screen.findByText("修改系列"));
  await user.click(await screen.findByText("旅途来信"));
  await user.click(screen.getByText("保存归属"));
  await user.click(await screen.findByLabelText("收藏系列 旅途来信"));
  await screen.findByLabelText("取消收藏系列 旅途来信");
  await user.keyboard("{Escape}");
  await screen.findByTitle("已收藏系列 · 旅途来信");
  await user.click(screen.getByText("全部系列"));
  await user.click(await screen.findByText("已收藏系列的影片"));
  await screen.findByText("沿海公路");
  expect(location.hash).toContain("favorite_series=true");
  URL.createObjectURL = vi.fn(() => "blob:test");
  URL.revokeObjectURL = vi.fn();
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  await user.click(screen.getByText("导出"));
  await user.click(await screen.findByText("确认导出"));
  const req = fetcher.mock.calls.find(([p]) => p === "/api/items/export");
  expect(JSON.parse(String(req?.[1].body))).toMatchObject({
    favorite_series: true,
    series_id: 0,
    bookmarked: true,
    category_id: 1,
  });
  await user.click(await screen.findByText("沿海公路"));
  await user.click(await screen.findByLabelText("取消收藏系列 旅途来信"));
  await screen.findByText("还没有收藏系列");
  expect(
    within(screen.getByLabelText("所属系列")).getByLabelText(
      "收藏系列 旅途来信",
    ),
  ).toBeTruthy();
});
test("系列收藏失败时保持原状态并可重试", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#series");
  const { user, fetcher } = setup();
  const button = await screen.findByLabelText("收藏系列 沿途风景");
  fetcher.mockResolvedValueOnce(new Response("系列保存失败", { status: 500 }));
  await user.click(button);
  await screen.findByText("系列保存失败");
  expect(button.getAttribute("aria-pressed")).toBe("false");
  await user.click(button);
  await screen.findByLabelText("取消收藏系列 沿途风景");
  await user.click(screen.getByText("查看已收藏系列的影片"));
  await screen.findByText("沿海公路");
  expect(location.hash).toContain("favorite_series=true");
});

test("系列未读视图、资料库筛选和标记已读同步更新", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#series");
  const { user, fetcher } = setup([], true, item.actors, null, true);
  expect((await screen.findByTitle("有新资料的收藏系列")).textContent).toBe(
    "1",
  );
  await user.click(await screen.findByRole("button", { name: /有新资料.*1/ }));
  await user.click(await screen.findByText("1 条未读"));
  expect(screen.queryByText("旅途来信")).toBeNull();
  await user.click(await screen.findByText("1 条未读资料"));
  await screen.findByText("沿海公路");
  expect(location.hash).toContain("series_unread=true");
  expect(location.hash).toContain("series_id=7");
  expect(
    fetcher.mock.calls.some(
      ([path]) => path.includes("/series?") && path.includes("unread=true"),
    ),
  ).toBe(true);
  await user.click(screen.getByText("查看系列并管理提醒"));
  await user.click(await screen.findByText("全部标为已读"));
  const req = fetcher.mock.calls.find(
    ([path]) => path === "/api/series/7/read",
  );
  expect(JSON.parse(String(req?.[1].body))).toEqual({ through: 5 });
  await waitFor(() =>
    expect(screen.queryByTitle("有新资料的收藏系列")).toBeNull(),
  );
  await user.keyboard("{Escape}");
  await screen.findByText("没有匹配的资料");
  await user.click(screen.getByText("显示系列全部影片"));
  await screen.findByText("沿海公路");
  expect(location.hash).not.toContain("series_unread");
  expect(location.hash).toContain("series_id=7");
});
test("系列主页建任务可设置定时，收藏批量建任务只提交来源、分类和页数", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#series");
  const { user, fetcher } = setup([], true, item.actors, null, true);
  await user.click(await screen.findByText("沿途风景"));
  await user.click(await screen.findByText("创建采集任务"));
  await screen.findByText("已识别为系列主页");
  expect(screen.getByDisplayValue("https://javdb.com/series/S1")).toBeTruthy();
  await user.click(screen.getByRole("switch", { name: "定时执行" }));
  await user.click(screen.getByText("保存任务"));
  await screen.findByText("任务列表已更新，前往查看。");
  const save = fetcher.mock.calls.find(
    ([p, r]) => p === "/api/tasks" && r.method === "POST",
  );
  expect(JSON.parse(String(save?.[1].body))).toMatchObject({
    entry_url: "https://javdb.com/series/S1",
    source: "javdb",
    name: "系列 · 沿途风景",
    category_mode: "auto",
    max_pages: 3,
    schedule_enabled: true,
    cron: "0 3 * * *",
  });
  await user.keyboard("{Escape}");
  await user.click(await screen.findByRole("button", { name: "收藏建任务" }));
  await screen.findByText("为收藏系列创建任务");
  await user.click(screen.getByText("批量创建"));
  await screen.findByText(/已创建 1 个任务，跳过 1 个系列/);
  const batch = fetcher.mock.calls.find(
    ([p]) => p === "/api/series/favorite-tasks",
  );
  expect(JSON.parse(String(batch?.[1].body))).toEqual({
    source: "javdb",
    category_mode: "auto",
    category_id: 0,
    pages: 3,
  });
});
test("中文简介允许无原文手填并自动上锁", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors/1");
  const { user, fetcher } = setup();
  await screen.findByText("没有原文，可手动填写中文简介。");
  expect(screen.queryByText("翻译为中文")).toBeNull();
  await user.click(screen.getByText("编辑档案"));
  await user.type(screen.getByLabelText("中文简介"), "手填介绍");
  await user.click(screen.getByText("保存演员"));
  await screen.findByText("手填介绍");
  const request = fetcher.mock.calls.find(
    ([path, r]) => path === "/api/actors/1" && r.method === "PUT",
  );
  expect(JSON.parse(String(request?.[1].body)).chinese).toEqual({
    text: "手填介绍",
    locked: true,
  });
  expect(fetcher.mock.calls.some(([path]) => path.endsWith("/translate"))).toBe(
    false,
  );
});

test("平台连接测试与演员自动翻译独立配置", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#settings");
  const { user, fetcher } = setup();
  await screen.findByRole("combobox", { name: "模型名称" });
  expect(screen.queryByText("演员中文简介")).toBeNull();
  expect(screen.queryByText("服务端配置")).toBeNull();
  expect(screen.queryByRole("link", { name: "翻译服务" })).toBeNull();
  await user.clear(screen.getByLabelText("模型名称"));
  await user.type(screen.getByLabelText("模型名称"), "new-model");
  await user.click(screen.getByText("测试连接"));
  await screen.findByText(/你好，世界/);
  const draft = fetcher.mock.calls.find(([p]) => p === "/api/translation/test");
  expect(JSON.parse(String(draft?.[1].body)).draft.model).toBe("new-model");
  await user.click(screen.getByText("保存设置"));
  await screen.findByText("翻译设置已保存，立即生效");
  const update = fetcher.mock.calls.find(
    ([path, r]) => path === "/api/translation" && r.method === "PUT",
  );
  expect(JSON.parse(String(update?.[1].body))).not.toHaveProperty("api_key");
  await user.click(screen.getByRole("link", { name: "演员管理" }));
  await user.click(await screen.findByRole("button", { name: "自动维护" }));
  await user.click(await screen.findByLabelText("启用演员档案维护"));
  expect((screen.getByLabelText("档案来源") as HTMLSelectElement).value).toBe("avbase");
  await user.click(screen.getByLabelText("自动翻译中文简介"));
  await user.selectOptions(screen.getByLabelText("维护范围"), "favorites");
  await user.click(screen.getByText("保存设置"));
  await screen.findByText("已保存自动维护设置");
  const req = fetcher.mock.calls.find(
    ([path, r]) => path === "/api/actors/maintenance" && r.method === "PUT",
  );
  expect(JSON.parse(String(req?.[1].body))).toMatchObject({
    enabled: true,
    favorites_only: true,
    avbase: true,
    translate: true,
    limit: 100,
  });
});

test("资料默认显示卡片，选择和视图偏好保留，可批量刷新所选封面", async () => {
  sessionStorage.setItem("token", "sample");
  const { user, fetcher } = setup([], true);
  const title = await screen.findByText("沿海公路");
  expect(title.closest("article")).toBeTruthy();
  const release = screen.getByText("发行 2025-04-21");
  expect(release.closest("article")).toBe(title.closest("article"));
  expect(release.getAttribute("datetime")).toBe("2025-04-21");
  expect(screen.getByTitle("采集时间").closest("article")).toBe(
    title.closest("article"),
  );
  await user.click(await screen.findByLabelText("选择 ABC-01"));
  await user.click(screen.getByLabelText("列表视图"));
  expect(localStorage.libraryView).toBe("list");
  expect(screen.getByText("沿海公路").closest("td")).toBeTruthy();
  await user.click(screen.getByText("刷新所选封面"));
  await user.click(await screen.findByText("加入队列"));
  await screen.findByText("封面补全任务 #77 已加入队列");
  const req = fetcher.mock.calls.find(([path]) => path === "/api/items/covers");
  expect(JSON.parse(String(req?.[1].body))).toEqual({
    scope: "selected",
    ids: [5],
  });
});
test("演员默认卡片展示，补全头像只提交当前筛选条件", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors");
  const { user, fetcher } = setup();
  expect((await screen.findByText("林夏")).closest("article")).toBeTruthy();
  await user.click(screen.getByText("我的收藏"));
  await user.click(screen.getByText("补全头像"));
  await user.selectOptions(await screen.findByLabelText("补全范围"), "current");
  await user.click(screen.getByText("加入队列"));
  await screen.findByText("头像补全任务 #77 已加入队列");
  const req = fetcher.mock.calls.find(
    ([path]) => path === "/api/actors/avatars",
  );
  expect(JSON.parse(String(req?.[1].body))).toMatchObject({
    scope: "current",
    actors: { favorite: true },
  });
});

test("封面上传先预览再锁定，恢复自动选图需要确认", async () => {
  sessionStorage.setItem("token", "sample");
  URL.createObjectURL = vi.fn(() => "blob:sample");
  URL.revokeObjectURL = vi.fn();
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("沿海公路"));
  await user.click(await screen.findByText("管理封面"));
  const input = await screen.findByLabelText("上传封面");
  const f = new File(["bytes"], "new.png", { type: "image/png" });
  await user.upload(input, f);
  await screen.findByAltText("新封面预览");
  expect(fetcher.mock.calls.some(([p]) => p.includes("revision="))).toBe(false);
  await user.click(screen.getByText("上传并锁定"));
  await screen.findByText("封面已上传并锁定");
  const call = fetcher.mock.calls.find(
    ([p]) => p === "/api/items/5/cover?revision=free",
  );
  expect(call?.[1].method).toBe("PUT");
  expect(call?.[1].body).toBe(f);
  await user.click(await screen.findByRole("button", { name: "管理封面" }));
  await screen.findByText("手动上传");
  await user.click(screen.getByText("恢复自动选图"));
  await screen.findByText("恢复后");
  await user.click(screen.getByText("确认恢复"));
  await screen.findByText("封面已恢复自动选图");
  const reset = fetcher.mock.calls.find(
    ([p, r]) => p.endsWith("/cover/selection") && r.method === "PATCH",
  );
  expect(JSON.parse(String(reset?.[1].body))).toEqual({
    action: "auto",
    revision: "pinned",
  });
});
test("演员头像可以直接锁定，错误格式不会提交", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#actors/1");
  URL.createObjectURL = vi.fn(() => "blob:sample");
  URL.revokeObjectURL = vi.fn();
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("管理头像"));
  const input = await screen.findByLabelText("上传头像");
  fireEvent.change(input, {
    target: { files: [new File(["x"], "a.txt", { type: "text/plain" })] },
  });
  await screen.findByText("请选择 JPG、PNG 或 WebP 图片");
  expect(fetcher.mock.calls.some(([p]) => p.includes("revision="))).toBe(false);
  await user.click(screen.getByText("锁定当前头像"));
  await screen.findByText("已锁定当前头像");
  const lock = fetcher.mock.calls.find(
    ([p, r]) => p.endsWith("/avatar/selection") && r.method === "PATCH",
  );
  expect(JSON.parse(String(lock?.[1].body))).toEqual({
    action: "pin",
    revision: "free",
  });
});

function imageSetup(route: string) {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/" + route);
  URL.createObjectURL = vi.fn(() => "blob:preview");
  URL.revokeObjectURL = vi.fn();
  return setup([], true, item.actors, null, false, true);
}
test("演员最近新增和出演影片共用封面，预览按需请求原图并支持缩放和关闭", async () => {
  const { user, fetcher } = imageSetup("#actors/1");
  await screen.findByAltText("ABC-01 封面");
  const original = "/api/items/5/cover?v=9";
  expect(
    fetcher.mock.calls.some(([path]) => path === original + "&size=thumb"),
  ).toBe(true);
  expect(fetcher.mock.calls.some(([path]) => path === original)).toBe(false);
  await user.click(screen.getByLabelText("预览ABC-01 封面"));
  const img = await screen.findByAltText("ABC-01 封面大图");
  Object.defineProperties(img, {
    naturalWidth: { value: 800 },
    naturalHeight: { value: 600 },
  });
  fireEvent.load(img);
  expect(
    fetcher.mock.calls.find(([path]) => path === original)?.[1].headers,
  ).toMatchObject({ Authorization: "sample" });
  await user.click(screen.getByLabelText("放大"));
  expect(screen.getByLabelText("缩小").hasAttribute("disabled")).toBe(false);
  await user.click(screen.getByText("适应窗口"));
  expect(screen.getByLabelText("缩小").hasAttribute("disabled")).toBe(true);
  await user.keyboard("{Escape}");
  await waitFor(() =>
    expect(screen.queryByAltText("ABC-01 封面大图")).toBeNull(),
  );
  await user.click(screen.getByLabelText("预览林夏 头像"));
  await screen.findByAltText("林夏 头像大图");
  await user.click(screen.getByLabelText("关闭大图预览"));
  await user.click(screen.getByText("出演影片"));
  await screen.findByText("在资料库中筛选和导出 ↗");
  await screen.findByAltText("ABC-01 封面");
  expect(location.hash).toContain("tab=films");
});
test("系列详情内预览封面，关闭后仍可收藏同系列影片", async () => {
  const { user } = imageSetup("#series");
  await user.click(await screen.findByText("沿途风景"));
  await user.click(await screen.findByLabelText("预览ABC-01 封面"));
  await screen.findByAltText("ABC-01 封面大图");
  await user.keyboard("{Escape}");
  await user.click(await screen.findByLabelText("收藏影片 ABC-01"));
  await screen.findByText("库内 1 部 · 已收藏 1 部影片");
  expect(location.hash).toBe("#series");
});
test("网格大图预览不跳转，详情内重试坏图时保留勾选和详情", async () => {
  const { user } = imageSetup("#library");
  await user.click(await screen.findByLabelText("选择 ABC-01"));
  await user.click(await screen.findByLabelText("预览ABC-01 封面"));
  await screen.findByAltText("ABC-01 封面大图");
  expect(screen.queryByText("资料详情")).toBeNull();
  await user.click(screen.getByLabelText("关闭大图预览"));
  await user.click(screen.getByLabelText("查看封面和详情 ABC-01"));
  const dialog = within(
    await screen.findByRole("dialog", { name: "资料详情" }),
  );
  await user.click(dialog.getByLabelText("预览ABC-01 封面"));
  fireEvent.error(await screen.findByAltText("ABC-01 封面大图"));
  await user.click(await screen.findByText("重新加载"));
  await screen.findByAltText("ABC-01 封面大图");
  await user.keyboard("{Escape}");
  await screen.findByText("资料详情");
  await user.keyboard("{Escape}");
  await screen.findByText("导出所选");
});

test("图片设置保存定时计划和退避间隔，清理必须确认预览版本", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#settings");
  const { user, fetcher } = setup();
  await user.click(await screen.findByText("图片管理"));
  await screen.findByText("3 KB");
  await screen.findByText("1 个文件 · 512 B");
  await user.click(screen.getByLabelText("定时执行"));
  await user.click(screen.getByRole("checkbox", { name: "仅收藏" }));
  const delays = screen.getByLabelText("失败重试间隔（天）");
  await user.clear(delays);
  await user.type(delays, "2，5");
  expect(screen.getByText("立即维护").hasAttribute("disabled")).toBe(true);
  await user.click(screen.getByRole("button", { name: "保存设置" }));
  await screen.findByText("图片设置已保存，立即生效");
  const save = fetcher.mock.calls.find(
    ([p, r]) => p === "/api/images/settings" && r.method === "PUT",
  );
  expect(JSON.parse(String(save?.[1].body))).toMatchObject({
    enabled: true,
    favorites_only: true,
    retry_days: [2, 5],
  });
  await user.click(screen.getByText("立即维护"));
  await screen.findAllByText(/图片维护已加入队列/);
  const deletion = () =>
    fetcher.mock.calls.find(
      ([p, r]) => p === "/api/images/cleanup" && r.method === "POST",
    );
  await user.click(screen.getByText("预览清理"));
  await screen.findByText("确认删除");
  expect(deletion()).toBeUndefined();
  await user.click(screen.getByText("取消"));
  expect(deletion()).toBeUndefined();
  await user.click(screen.getByText("预览清理"));
  await user.click(await screen.findByText("确认删除"));
  await screen.findByText("已清理 2 个文件，释放 4 KB");
  expect(JSON.parse(String(deletion()?.[1].body))).toEqual({
    revision: "checked",
  });
});
test("从绑定来源切换头像并锁定，只提交当前记录的候选标识", async () => {
  const { user, fetcher } = imageSetup("#actors/1");
  await user.click(await screen.findByText("管理头像"));
  await user.click(await screen.findByText("使用此图"));
  await screen.findByText("头像来源已切换并锁定");
  const save = fetcher.mock.calls.find(
    ([p, r]) => p === "/api/actors/1/avatar/selection" && r.method === "PATCH",
  );
  expect(JSON.parse(String(save?.[1].body))).toEqual({
    action: "candidate",
    candidate: "a1",
    revision: "free",
  });
});
test("刷新全部候选图片限定当前记录", async () => {
  const { user, fetcher } = imageSetup("#actors/1");
  await user.click(await screen.findByText("管理头像"));
  await user.click(await screen.findByText("重新获取头像"));
  await user.click(await screen.findByLabelText("获取所有可用来源的候选图"));
  await user.click(screen.getByText("加入队列"));
  const req = fetcher.mock.calls.find(([p]) => p === "/api/actors/avatars");
  expect(JSON.parse(String(req?.[1].body))).toEqual({
    scope: "candidates",
    ids: [1],
  });
});

test("复用已存密钥获取模型，搜索选择后仍需保存，更换地址清除候选", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#settings");
  const { user, fetcher } = setup();
  await screen.findByText(/已获取 3 个模型/);
  const req = fetcher.mock.calls.find(([p]) => p === "/api/translation/models");
  expect(JSON.parse(String(req?.[1].body)).draft).not.toHaveProperty("api_key");
  const input = screen.getByLabelText("模型名称");
  await user.clear(input);
  await user.type(input, "lite");
  await user.click(await screen.findByRole("option", { name: "chat-lite" }));
  expect((input as HTMLInputElement).value).toBe("chat-lite");
  await user.type(screen.getByLabelText("接口地址"), "x");
  expect(screen.queryByText(/已获取 3 个模型/)).toBeNull();
  expect(screen.getByLabelText("刷新模型列表").hasAttribute("disabled")).toBe(
    true,
  );
});

test("切换菜单不重取全局数据，返回资料库保留查询和结果，刷新失败不清空", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#library?q=ABC");
  const { user, fetcher } = setup();
  await screen.findByText("ABC-01");
  const original = fetcher.getMockImplementation()!;
  await user.click(screen.getByRole("link", { name: "分类管理" }));
  await screen.findByText("示例分类");
  fetcher.mockImplementation(async (path, init) =>
    path.startsWith("/api/items?")
      ? new Response("暫时不可用", { status: 503 })
      : original(path, init),
  );
  await user.click(screen.getByRole("link", { name: "资料库" }));
  await screen.findByText(/当前显示上次结果/);
  expect((screen.getByLabelText("搜索资料") as HTMLInputElement).value).toBe(
    "ABC",
  );
  expect(screen.getByText("ABC-01")).toBeTruthy();
  for (const url of [
    "/api/v1/me",
    "/api/runs",
    "/api/tasks",
    "/api/categories",
    "/api/sources",
  ]) {
    expect(fetcher.mock.calls.filter(([p]) => p === url)).toHaveLength(1);
  }
});
test("基础数据未返回时保留表头，不提前提示远程浏览器未配置或列表为空", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#tasks");
  const { fetcher } = setup();
  fetcher.mockImplementation(() => new Promise(() => {}));
  expect(screen.getByText("任务名称 / 采集源")).toBeTruthy();
  expect(screen.queryByText("还没有采集任务")).toBeNull();
  expect(screen.queryByText(/请在服务端配置远程浏览器/)).toBeNull();
  expect(screen.queryByText("正在加载…")).toBeNull();
});
test("模型接口不可用时保留模型允许手填，刷新改用草稿密钥", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#settings");
  const { fetcher, user } = setup();
  const original = fetcher.getMockImplementation()!;
  fetcher.mockImplementation((path, init) =>
    path === "/api/translation/models"
      ? Promise.resolve(new Response("不支持模型接口", { status: 400 }))
      : original(path, init),
  );
  await screen.findByText(/不支持模型接口/);
  const input = screen.getByLabelText("模型名称") as HTMLInputElement;
  expect(input.value).toBe("test-model");
  await user.clear(input);
  await user.type(input, "custom");
  await user.type(screen.getByLabelText("API 密钥"), "draft-key");
  await screen.findByText(/不支持模型接口/);
  const requests = fetcher.mock.calls.filter(
    ([path]) => path === "/api/translation/models",
  );
  expect(JSON.parse(String(requests.at(-1)?.[1].body)).draft.api_key).toBe(
    "draft-key",
  );
  expect(input.value).toBe("custom");
  expect(fetcher.mock.calls.some(([, init]) => init.method === "PUT")).toBe(
    false,
  );
});

test("发行日期和采集日期可以叠加，排序同步到列表、地址和导出", async () => {
  sessionStorage.setItem("token", "sample");
  history.replaceState(null, "", "/#library?from=2026-01-01&sort=release_desc");
  const { user, fetcher } = setup();
  expect(await screen.findByText("发行 2025-04-21")).toBeTruthy();
  const sort = screen.getByLabelText("影片排序") as HTMLSelectElement;
  expect(sort.value).toBe("release_desc");
  await user.click(screen.getByText("日期筛选"));
  const start = await screen.findByLabelText("发行开始日期");
  const end = screen.getByLabelText("发行结束日期");
  fireEvent.change(start, { target: { value: "2025-04-21" } });
  fireEvent.change(end, { target: { value: "2025-04-20" } });
  await user.click(screen.getByText("应用"));
  await screen.findByText("发行结束日期不能早于开始日期");
  fireEvent.change(end, { target: { value: "2025-04-30" } });
  await user.click(screen.getByText("应用"));
  await user.selectOptions(sort, "release_asc");
  await screen.findByText("发行 2025-04-21");
  expect(location.hash).toContain("sort=release_asc");
  expect(location.hash).toContain("from=2026-01-01");
  expect(location.hash).toContain("release_from=2025-04-21");
  expect(location.hash).toContain("release_until=2025-04-30");
  expect(
    fetcher.mock.calls.some(
      ([path]) =>
        path.startsWith("/api/items?") &&
        path.includes("release_until=2025-04-30") &&
        path.includes("sort=release_asc"),
    ),
  ).toBe(true);
  await user.click(screen.getByLabelText("列表视图"));
  expect(screen.getByText("发行日期")).toBeTruthy();
  URL.createObjectURL = vi.fn(() => "blob:test");
  URL.revokeObjectURL = vi.fn();
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  await user.click(screen.getByText("导出"));
  await user.click(await screen.findByText("确认导出"));
  const exported = fetcher.mock.calls.find(
    ([path]) => path === "/api/items/export",
  );
  expect(JSON.parse(String(exported?.[1].body))).toMatchObject({
    sort: "release_asc",
    from: "2026-01-01",
    release_from: "2025-04-21",
    release_until: "2025-04-30",
  });
  await user.click(screen.getByLabelText("清除发行日期"));
  await waitFor(() => expect(location.hash).not.toContain("release_from"));
  expect(location.hash).toContain("from=2026-01-01");
  expect(sort.value).toBe("release_asc");
});
