const $ = (s) => document.querySelector(s);
const icon = (name) => '<i aria-hidden="true" class="ri-' + name + '"></i>';
const btn = (a, label, i = "", cls = "", attr = "") =>
  '<button data-a="' +
  a +
  '" class="' +
  cls +
  '" ' +
  attr +
  ">" +
  (i ? icon(i) : "") +
  label +
  "</button>";
const esc = (v) =>
  String(v)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
const badge = (s, c) => '<span class="badge ' + c + '">' + s + "</span>";
const date = new Date();
function day(n = 0) {
  const d = new Date(date);
  d.setDate(d.getDate() - n);
  return [
    d.getFullYear(),
    String(d.getMonth() + 1).padStart(2, "0"),
    String(d.getDate()).padStart(2, "0"),
  ].join("-");
}
const names = [
  "沿海公路的最后一站",
  "雨后的东京，电车驶向海边",
  "深夜书店与未寄出的信",
  "冬日手记 · 札幌初雪",
  "在月亮升起之前",
  "周末的厨房与两人份晚餐",
  "南风吹过的七月",
  "偶然遇见的蓝色时刻",
  "没有时刻表的慢车",
  "星空下的露营日记",
  "穿过森林的旧铁路",
  "在河边的房子里",
  "山谷里的夏日音乐节",
  "台风过境后的清晨",
  "岛上来信",
  "星期四的咖啡馆",
  "第九次日落",
  "秋天的第一班渡轮",
  "记忆中的蓝色自行车",
  "走过海岸线的四季",
  "花火大会结束后的长街",
  "在春天重逢",
  "独自去看海",
  "凌晨三点的电台",
  "晚风吹过旧站台",
  "六月的明信片",
];
const actors = [
  "林夏",
  "松本晴",
  "森川葵",
  "小野遥",
  "山下澪",
  "安藤唯",
  "林夏",
  "川岛优",
  "中村绫",
  "青木遥",
];
function item(id, title, run, stamp) {
  const code = ["ARC", "FLM", "LUM", "WAV", "NTH"][id % 5] + "-" + (628 - id);
  const links = Array.from(
    { length: [3, 2, 4, 1, 2][id % 5] },
    (_, j) => "magnet:?xt=urn:btih:DEMO-" + code + "-0" + (j + 1),
  );
  return { id, title, code, run, stamp, links, actor: actors[id % 10] };
}
const entries = names.map((name, i) =>
  item(
    i,
    name,
    i < 10 ? 3 : i < 17 ? 2 : 1,
    day(i < 10 ? 0 : i < 17 ? 1 : 2) +
      " " +
      (i < 10 ? "14:" : "09:") +
      String(55 - i * 2).padStart(2, "0"),
  ),
);
let runs = [
  {
    id: 3,
    stamp: day() + " 14:36",
    add: 10,
    dup: 16,
    err: 0,
    duration: "19:12",
  },
  {
    id: 2,
    stamp: day(1) + " 09:20",
    add: 7,
    dup: 12,
    err: 2,
    duration: "04:32",
  },
  {
    id: 1,
    stamp: day(2) + " 09:00",
    add: 9,
    dup: 20,
    err: 0,
    duration: "05:47",
  },
];
let selected = new Set(),
  page = 1,
  size = 10,
  from = "",
  until = "",
  runId = 0,
  shown = [],
  currentRows = [],
  active = null,
  toastTimer,
  timer;
const dialog = $("#modal"),
  toast = $("#toast");
const historyPage = () => location.hash === "#runs";
function notify(text) {
  clearTimeout(toastTimer);
  (dialog.open ? dialog : document.body).append(toast);
  toast.textContent = text;
  toast.hidden = false;
  toastTimer = setTimeout(() => (toast.hidden = true), 2300);
}
function pop(title, body, actions = "", drawer = false) {
  toast.hidden = true;
  document.body.append(toast);
  dialog.className = drawer ? "drawer" : "";
  dialog.innerHTML =
    '<div class="dhead"><h2 id="dialog-title">' +
    title +
    "</h2>" +
    btn("close", "", "close-line", "icon", 'aria-label="关闭"') +
    '</div><div class="content">' +
    body +
    "</div>" +
    (actions ? '<div class="dfoot">' + actions + "</div>" : "");
  if (!dialog.open) dialog.showModal();
  dialog.querySelector("[autofocus]")?.focus();
}
dialog.onclose = () => {
  toast.hidden = true;
  document.body.append(toast);
};
function render() {
  const h = historyPage(),
    title = h ? "采集记录" : "资料库";
  document.title = title + " · get-magnet";
  $("#current").textContent = $("#title").textContent = title;
  $(h ? "#library" : "#runs").removeAttribute("aria-current");
  $(h ? "#runs" : "#library").setAttribute("aria-current", "page");
  $("#history").hidden = !h;
  $("#records").hidden = h;
  $("#primary").innerHTML = active
    ? h
      ? btn("stop", "停止采集", "stop-circle-line", "danger")
      : btn("running", "查看当前采集", "loader-4-line", "primary")
    : btn("new", "发起采集", "add-line", "primary");
  const last = runs[0];
  $("#status").innerHTML =
    '<div class="status">' +
    (h
      ? "查看每次采集的进度、结果和失败原因。"
      : active
        ? "正在采集 · 已处理 " + (active.add + active.dup) + " 条"
        : runId
          ? "仅显示采集 #" +
            runId +
            " 新增的资料 " +
            btn("all", "查看全部", "", "text")
          : "最近启动 <time>" +
            last.stamp +
            '</time><span class="divider"></span>新增 <strong class="mono">' +
            last.add +
            "</strong> 条 " +
            btn(
              "running",
              "查看记录 " + icon("arrow-right-line"),
              "",
              "text",
            )) +
    "</div>";
  if (h) renderRuns();
  else list();
}
function reset() {
  page = 1;
  selected.clear();
  list();
}
function list() {
  const term = $("#q").value.trim().toLowerCase();
  shown = entries.filter(
    (e) =>
      (!runId || e.run === runId) &&
      (!from || e.stamp.slice(0, 10) >= from) &&
      (!until || e.stamp.slice(0, 10) <= until) &&
      [e.code, e.actor, e.title].join(" ").toLowerCase().includes(term),
  );
  const total = shown.length,
    max = Math.max(1, Math.ceil(total / size));
  page = Math.min(page, max);
  currentRows = shown.slice((page - 1) * size, page * size);
  $("#date span").textContent = from || until ? "已选日期" : "采集日期";
  $("#date").title =
    from || until ? (from || "不限") + " 至 " + (until || "不限") : "采集日期";
  $("#date").classList.toggle("active", !!(from || until));
  $("#batch").className = selected.size ? "selected" : "";
  $("#batch").innerHTML = selected.size
    ? btn(
        "clear",
        "已选 " + selected.size + " 条 " + icon("close-line"),
        "",
        "text",
      ) +
      btn("batch", "复制优选", "file-copy-line") +
      btn("export", "导出所选", "download-2-line")
    : btn(
        "export",
        "导出 " + icon("arrow-down-s-line"),
        "download-2-line",
        "",
        total ? "" : "disabled",
      );
  const cols =
    '<colgroup><col style="width:48px"><col class="codecol" style="width:15%"><col><col class="actors" style="width:13%"><col class="linkscol" style="width:90px"><col class="datecol" style="width:190px"><col style="width:106px"></colgroup>';
  const head =
    '<thead><tr><th><input aria-label="全选本页" id="selectAll" type="checkbox"></th><th class="codecol">编号</th><th>标题</th><th class="actors">演员</th><th class="num linkscol">链接数</th><th class="datecol">采集时间 ' +
    icon("arrow-down-line") +
    "</th><th>操作</th></tr></thead>";
  const rows = currentRows
    .map(
      (e) =>
        '<tr class="' +
        (selected.has(e.id) ? "sel" : "") +
        '"><td><input aria-label="选择 ' +
        e.code +
        '" type="checkbox" data-id="' +
        e.id +
        '" ' +
        (selected.has(e.id) ? "checked" : "") +
        '></td><td class="codecol">' +
        btn("detail:" + e.id, e.code, "", "text mono") +
        '</td><td class="title"><span class="mobile mono">' +
        e.code +
        "</span>" +
        btn(
          "detail:" + e.id,
          esc(e.title),
          "",
          "text",
          'title="' + esc(e.title) + '"',
        ) +
        '</td><td class="actors">' +
        e.actor +
        '</td><td class="num linkscol">' +
        e.links.length +
        '</td><td class="datecol"><time>' +
        e.stamp +
        "</time></td><td>" +
        btn(
          "copy:" + e.id,
          "复制",
          "file-copy-line",
          "plain",
          'title="复制优选链接"',
        ) +
        "</td></tr>",
    )
    .join("");
  const foot =
    '<div class="foot"><span>共 <span class="mono">' +
    total +
    '</span> 条资料</span><div class="page"><select id="size" aria-label="每页条数">' +
    [10, 20, 50]
      .map(
        (n) =>
          '<option value="' +
          n +
          '" ' +
          (n === size ? "selected" : "") +
          ">" +
          n +
          " 条 / 页</option>",
      )
      .join("") +
    "</select>" +
    btn(
      "prev",
      "",
      "arrow-left-s-line",
      "icon",
      'aria-label="上一页" ' + (page === 1 ? "disabled" : ""),
    ) +
    '<span class="mono">' +
    page +
    " / " +
    max +
    "</span>" +
    btn(
      "next",
      "",
      "arrow-right-s-line",
      "icon",
      'aria-label="下一页" ' + (page >= max ? "disabled" : ""),
    ) +
    "</div></div>";
  $("#items").innerHTML =
    '<div class="frame data">' +
    (total
      ? '<table aria-label="资料库">' +
        cols +
        head +
        "<tbody>" +
        rows +
        "</tbody></table>" +
        foot
      : '<div class="empty">' +
        icon("search-line") +
        "<h3>没有匹配的资料</h3>" +
        btn("all", "清空筛选") +
        "</div>") +
    "</div>";
  if (total) {
    $("#selectAll").checked = selected.size === currentRows.length;
    $("#selectAll").indeterminate =
      selected.size > 0 && selected.size < currentRows.length;
  }
}
const meta = (label, value) =>
  '<div class="meta"><span>' + label + "</span><div>" + value + "</div></div>";
function detail(e) {
  pop(
    "资料详情",
    '<div class="mono live">' +
      e.code +
      "</div><h2>" +
      esc(e.title) +
      "</h2>" +
      meta("演员", e.actor) +
      meta("来源", "JavDB") +
      meta("采集时间", "<time>" + e.stamp + "</time>") +
      '<div class="row"><h3>磁力链接 (' +
      e.links.length +
      ')</h3><div class="grow"></div>' +
      btn("copy:" + e.id + ":all", "复制全部", "file-copy-line", "plain") +
      "</div>" +
      e.links
        .map(
          (v, j) =>
            '<div class="linkrow"><div class="row">链接 0' +
            (j + 1) +
            (j === 0 ? badge("优选", "live") : "") +
            '<div class="grow"></div>' +
            btn("copy:" + e.id + ":" + j, "复制", "file-copy-line", "plain") +
            '</div><div class="mono">' +
            v +
            "</div></div>",
        )
        .join("") +
      "<small>演示链接仅供试用复制与导出。</small>",
    btn("close", "关闭") +
      btn("copy:" + e.id, "复制优选", "file-copy-line", "primary"),
    true,
  );
}
async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    notify("已复制 " + text.split("\n").length + " 条链接");
  } catch {
    pop(
      "手动复制",
      "<p>浏览器未允许自动复制，请选中下方文本复制。</p><textarea readonly>" +
        esc(text) +
        "</textarea>",
      btn("close", "完成"),
    );
    $("textarea").select();
  }
}
const chosen = () => shown.filter((e) => !selected.size || selected.has(e.id));
function downloadFile() {
  const data = chosen(),
    csv = $("#csv").checked;
  const quote = (v) =>
    '"' +
    String(v)
      .replace(/^[=+@-]/, "'$&")
      .replaceAll('"', '""') +
    '"';
  const text = csv
    ? "\ufeff" +
      [
        ["编号", "标题", "演员", "来源", "采集时间", "优选链接", "全部链接"],
        ...data.map((e) => [
          e.code,
          e.title,
          e.actor,
          "JavDB",
          e.stamp,
          e.links[0],
          e.links.join("\n"),
        ]),
      ]
        .map((row) => row.map(quote).join(","))
        .join("\r\n")
    : data.map((e) => e.links[0]).join("\r\n");
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([text], {
      type: csv ? "text/csv;charset=utf-8" : "text/plain;charset=utf-8",
    }),
  );
  a.download = "get-magnet-" + day() + (csv ? ".csv" : ".txt");
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 2000);
  dialog.close();
}
function runStatus(r) {
  return r.stopped
    ? badge("已停止", "sub")
    : r.err
      ? badge("部分失败", "warn")
      : badge("已完成", "good");
}
function renderRuns() {
  const box = active
    ? '<div class="run"><div class="row">' +
      badge("正在采集", "live") +
      "<strong>JavDB · " +
      active.kind +
      '</strong><div class="grow"></div><time>' +
      active.stamp +
      "</time></div><h3>已处理 " +
      (active.add + active.dup) +
      " / " +
      active.count +
      ' 条</h3><div class="sub">新增 ' +
      active.add +
      "　重复 " +
      active.dup +
      "　失败 0</div></div>"
    : "";
  $("#history").innerHTML =
    box +
    '<h2>历史记录</h2><div class="frame runlist"><table><thead><tr><th style="width:28%">开始时间</th><th class="hide-xs">类型</th><th style="width:23%">状态</th><th class="num">新增</th><th class="num hide-xs">重复</th><th class="num hide-xs">失败</th><th class="hide-xs">耗时</th><th>操作</th></tr></thead><tbody>' +
    runs
      .map(
        (r) =>
          '<tr><td><time><span class="hide-xs">' +
          r.stamp.slice(0, 5) +
          "</span>" +
          r.stamp.slice(5).replace(" ", "<wbr> ") +
          '</time></td><td class="hide-xs">' +
          (r.kind || "列表") +
          "</td><td>" +
          runStatus(r) +
          '</td><td class="num">' +
          r.add +
          '</td><td class="num hide-xs">' +
          r.dup +
          '</td><td class="num hide-xs">' +
          r.err +
          '</td><td class="hide-xs mono">' +
          r.duration +
          "</td><td>" +
          btn("run:" + r.id, "详情", "", "text") +
          "</td></tr>",
      )
      .join("") +
    "</tbody></table></div>";
}
function finish(stopped) {
  if (!active) return;
  clearInterval(timer);
  active.stopped = stopped;
  active.duration = "00:" + String(active.add + active.dup).padStart(2, "0");
  runs.unshift(active);
  active = null;
  selected.clear();
  render();
  notify(stopped ? "演示采集已停止" : "演示采集已完成");
}
function start() {
  if (active) return;
  selected.clear();
  const url = $("#url").value.trim();
  if (
    url &&
    !/^https:\/\/javdb\.com\/(v\/[a-z0-9_-]+|censored\/?)(\?[^ #]*)?$/i.test(
      url,
    )
  ) {
    $("#error").textContent =
      "请使用 https://javdb.com/ 下的列表或详情地址，或留空使用默认列表。";
    $("#url").focus();
    return;
  }
  const single = url.includes("/v/");
  const stamp = day() + " " + new Date().toTimeString().slice(0, 5);
  active = {
    id: runs[0].id + 1,
    stamp,
    kind: single ? "详情" : "列表",
    count: single ? 1 : Number($("#pages").value) * 4,
    dup: 0,
    add: 0,
    err: 0,
  };
  dialog.close();
  location.hash = "runs";
  render();
  timer = setInterval(() => {
    const idx = active.add + active.dup;
    if (idx % 4 === 3) active.dup++;
    else {
      entries.unshift(
        item(
          entries.length,
          "示例资料 · 第 " + active.id + " 批 / " + (idx + 1),
          active.id,
          stamp,
        ),
      );
      active.add++;
    }
    if (idx + 1 === active.count) finish(false);
    else if (historyPage()) renderRuns();
    else
      $("#status .status").textContent =
        "正在采集 · 已处理 " + (active.add + active.dup) + " 条";
  }, 1000);
}
function all() {
  from = until = "";
  runId = 0;
  $("#q").value = "";
  reset();
  render();
}
function fold() {
  document.body.classList.toggle("fold");
  $("#fold i").className = document.body.classList.contains("fold")
    ? "ri-sidebar-unfold-line"
    : "ri-sidebar-fold-line";
}
const cancel = btn("close", "取消");
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-a]");
  if (e.target.closest("nav a") && matchMedia("(max-width:900px)").matches)
    fold();
  if (!b) return;
  const [a, id, k] = b.dataset.a.split(":");
  const record = entries.find((v) => v.id === Number(id));
  switch (a) {
    case "fold":
      fold();
      break;
    case "theme":
      b.firstChild.className = document.documentElement.classList.toggle("dark")
        ? "ri-sun-line"
        : "ri-moon-line";
      break;
    case "account":
      pop(
        "演示账号",
        meta("用户名", "admin") +
          '<p class="sub">当前为离线设计样板，所有采集均为模拟操作，刷新后恢复示例数据。</p>',
        btn("close", "关闭"),
      );
      break;
    case "prev":
    case "next":
      selected.clear();
      page += a === "next" ? 1 : -1;
      list();
      break;
    case "all":
      all();
      break;
    case "clear":
      selected.clear();
      list();
      break;
    case "detail":
      detail(record);
      break;
    case "batch":
      copy(
        chosen()
          .map((e) => e.links[0])
          .join("\n"),
      );
      break;
    case "copy":
      copy(
        k === "all" ? record.links.join("\n") : record.links[Number(k) || 0],
      );
      break;
    case "export":
      pop(
        "导出资料",
        "<p>" +
          (selected.size
            ? "已选中 " + selected.size + " 条资料"
            : "全部匹配的 " +
              shown.length +
              " 条资料" +
              (shown.length > size ? "，包含其他分页" : "")) +
          '</p><fieldset><label class="row"><input name="format" type="radio" checked id="csv">CSV · 全部字段和候选链接</label><label class="row"><input name="format" type="radio">TXT · 每行一条优选链接</label></fieldset>',
        cancel + btn("save", "确认导出", "download-2-line", "primary"),
      );
      break;
    case "save":
      downloadFile();
      break;
    case "date":
      pop(
        "采集日期",
        '<label>开始日期<input type="date" id="from" value="' +
          from +
          '"></label><label>结束日期<input type="date" id="until" value="' +
          until +
          '"></label><p role="alert" class="bad" id="error"></p>',
        btn("clearDate", "清除日期", "", "text") +
          '<div class="grow"></div>' +
          cancel +
          btn("apply", "应用", "", "primary"),
      );
      break;
    case "clearDate":
      from = until = "";
      dialog.close();
      reset();
      break;
    case "apply":
      if (
        $("#from").value &&
        $("#until").value &&
        $("#from").value > $("#until").value
      ) {
        $("#error").textContent = "结束日期不能早于开始日期。";
        break;
      }
      from = $("#from").value;
      until = $("#until").value;
      dialog.close();
      reset();
      break;
    case "new":
      pop(
        "发起采集",
        '<label>JavDB 地址<input id="url" placeholder="留空使用默认列表" type="url" autofocus><small>可粘贴列表或单条详情地址。</small><span id="error" role="alert" class="bad"></span></label><label id="pageLabel">最多采集页数<select id="pages">' +
          [1, 2, 3, 4, 5]
            .map(
              (n) =>
                '<option value="' +
                n +
                '" ' +
                (n === 3 ? "selected" : "") +
                ">" +
                n +
                " 页</option>",
            )
            .join("") +
          '</select></label><p class="sub">仅在本页模拟采集，不访问站点或数据库。</p>',
        cancel + btn("start", "开始采集", "play-line", "primary"),
      );
      $("#url").oninput = () => {
        const single = $("#url").value.includes("/v/");
        $("#pageLabel").hidden = single;
        $("#error").textContent = "";
        $("#url+small").textContent = single
          ? "已识别为单条详情地址。"
          : "可粘贴列表或单条详情地址。";
      };
      break;
    case "start":
      start();
      break;
    case "stop":
      finish(true);
      break;
    case "running":
      location.hash = "runs";
      break;
    case "run": {
      const r = runs.find((v) => v.id === Number(id));
      pop(
        "采集记录 #" + id,
        runStatus(r) +
          meta("开始时间", r.stamp) +
          meta("采集入口", "JavDB · " + (r.kind || "列表")) +
          meta("耗时", r.duration) +
          meta(
            "结果",
            "新增 " + r.add + "　重复 " + r.dup + "　失败 " + r.err,
          ) +
          (r.err
            ? "<h3>失败原因</h3><p>第 2 页 · 1 条详情加载超时，1 条详情缺少标题。可重新发起采集，已收录的资料将自动跳过。</p>"
            : ""),
        btn("close", "关闭") +
          (r.add ? btn("added:" + id, "查看本次新增", "", "primary") : ""),
        true,
      );
      break;
    }
    case "added":
      dialog.close();
      all();
      runId = Number(id);
      location.hash = "library";
      break;
    case "close":
      dialog.close();
  }
});
$("#q").oninput = reset;
$("#scrim").onclick = fold;
$("#items").onchange = (e) => {
  const c = e.target;
  if (c.id === "size") {
    size = Number(c.value);
    reset();
    return;
  }
  if (c.id === "selectAll")
    selected = new Set(c.checked ? currentRows.map((v) => v.id) : []);
  else if (c.dataset.id)
    c.checked
      ? selected.add(Number(c.dataset.id))
      : selected.delete(Number(c.dataset.id));
  list();
  $(c.id ? "#selectAll" : '[data-id="' + c.dataset.id + '"]')?.focus({
    preventScroll: true,
  });
};
document.onkeydown = (e) => {
  if (
    e.key === "Escape" &&
    !dialog.open &&
    matchMedia("(max-width:900px)").matches &&
    document.body.classList.contains("fold")
  )
    fold();
  if (
    e.key === "/" &&
    !dialog.open &&
    !historyPage() &&
    e.target.tagName !== "INPUT"
  ) {
    e.preventDefault();
    $("#q").focus();
  }
};
window.onhashchange = () => {
  if (dialog.open) dialog.close();
  render();
  scrollTo(0, 0);
};
render();
