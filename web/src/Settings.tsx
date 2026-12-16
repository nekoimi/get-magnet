import { LoadError, SettingsSkeleton } from "./components/Loading";
import { useEffect, useState } from "react";
import { Autocomplete } from "@base-ui/react/autocomplete";
import {
  RiArrowDownSLine,
  RiRefreshLine,
  RiTranslate2,
  RiCheckLine,
  RiPlugLine,
} from "@remixicon/react";
import { api, message } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { success } from "@/components/ui/toast";

type Status = {
  enabled: boolean;
  base_url: string;
  model: string;
  timeout_seconds: number;
  has_key: boolean;
  key_unavailable: boolean;
  revision: number;
};

import ImageSettings from "./ImageSettings";
export default function Settings() {
  const [tab, select] = useState(
    location.hash === "#settings?tab=images" ? "images" : "translation",
  );
  const [visited, visit] = useState(tab === "images");
  const [seenTranslation, visitTranslation] = useState(tab === "translation");
  return (
    <div className="@container/settings min-w-0">
      <nav aria-label="设置分区" className="flex gap-6 mb-5 border-b">
        {(
          [
            ["translation", "翻译服务"],
            ["images", "图片管理"],
          ] as const
        ).map(([key, title]) => (
          <button
            key={key}
            aria-current={tab === key ? "page" : undefined}
            className={
              "py-3 border-b-2 " +
              (tab === key
                ? "border-primary text-link font-medium"
                : "border-transparent text-muted-foreground hover:text-link")
            }
            onClick={() => {
              select(key);
              if (key === "images") visit(true);
              else visitTranslation(true);
              history.replaceState(
                history.state,
                "",
                key === "images" ? "#settings?tab=images" : "#settings",
              );
            }}
          >
            {title}
          </button>
        ))}
      </nav>
      <div hidden={tab !== "translation"}>
        {seenTranslation && <TranslationSettings />}
      </div>
      {visited && (
        <div hidden={tab !== "images"}>
          <ImageSettings />
        </div>
      )}
    </div>
  );
}
function TranslationSettings() {
  const [status, set] = useState<Status>(),
    [error, warn] = useState("");
  const [tick, retry] = useState(0);
  useEffect(() => {
    const ac = new AbortController();
    warn("");
    api<Status>("/translation", undefined, ac.signal)
      .then((v) => {
        if (!ac.signal.aborted) set(v);
      })
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, [tick]);
  if (error)
    return <LoadError error={error} retry={() => retry((i) => i + 1)} />;
  if (!status)
    return (
      <SettingsSkeleton
        title="翻译服务"
        fields={["接口地址", "API 密钥", "模型名称", "请求超时（秒）"]}
      />
    );
  return <TranslationForm key={status.revision} saved={status} onSave={set} />;
}

function TranslationForm({
  saved,
  onSave,
}: {
  saved: Status;
  onSave: (v: Status) => void;
}) {
  const [enabled, enable] = useState(saved.enabled);
  const [baseURL, setURL] = useState(saved.base_url),
    [model, setModel] = useState(saved.model);
  const [seconds, setSeconds] = useState(String(saved.timeout_seconds));
  const [key, setKey] = useState(""),
    [remove, clear] = useState(false);
  const [busy, pending] = useState<"test" | "save" | "">(""),
    [error, warn] = useState(""),
    [sample, show] = useState("");
  const changedAddress = baseURL.trim().replace(/\/+$/, "") !== saved.base_url;
  const needsKey = saved.key_unavailable || (saved.has_key && changedAddress);
  const [models, setModels] = useState<string[]>(),
    [modelError, report] = useState(""),
    [loading, fetching] = useState(false),
    [attempt, retry] = useState(0),
    [typing, filter] = useState(false);
  const endpoint = baseURL.trim().replace(/\/+$/, "");
  const canLoad =
    /^https?:\/\/[^/]+/i.test(endpoint) &&
    !remove &&
    !!(key.trim() || (!needsKey && saved.has_key)) &&
    Number(seconds) >= 1 &&
    Number(seconds) <= 300;
  useEffect(() => {
    setModels(undefined);
    report("");
    fetching(canLoad);
    if (!canLoad) return;
    const ac = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const result = await api<{ models: string[] }>(
          "/translation/models",
          {
            draft: {
              revision: saved.revision,
              base_url: endpoint,
              timeout_seconds: Number(seconds),
              api_key: key.trim() || undefined,
            },
          },
          ac.signal,
        );
        if (!ac.signal.aborted) setModels(result.models);
      } catch (e) {
        if (!ac.signal.aborted) report(message(e));
      } finally {
        if (!ac.signal.aborted) fetching(false);
      }
    }, 450);
    return () => {
      clearTimeout(timer);
      ac.abort();
    };
  }, [canLoad, endpoint, key, seconds, saved.revision, attempt]);
  const dirty =
    enabled !== saved.enabled ||
    baseURL !== saved.base_url ||
    model !== saved.model ||
    seconds !== String(saved.timeout_seconds) ||
    !!key ||
    remove;
  function resetFeedback() {
    warn("");
    show("");
  }
  async function submit(action: "test" | "save") {
    resetFeedback();
    if (needsKey && !remove && !key.trim()) {
      warn("请为当前接口重新填写 API 密钥，或关闭服务并移除已保存的密钥。");
      return;
    }
    const input = {
      revision: saved.revision,
      enabled,
      base_url: baseURL.trim(),
      model: model.trim(),
      timeout_seconds: Number(seconds),
      api_key: key.trim() || undefined,
      clear_key: remove,
    };
    pending(action);
    try {
      if (action === "test") {
        show(await api<string>("/translation/test", { draft: input }));
        success("翻译服务连接成功");
      } else {
        const updated = await api<Status>(
          "/translation",
          input,
          undefined,
          "PUT",
        );
        onSave(updated);
        success("翻译设置已保存，立即生效");
      }
    } catch (e) {
      warn(message(e));
    } finally {
      pending("");
    }
  }
  return (
    <form
      className="border bg-popover"
      onSubmit={(e) => {
        e.preventDefault();
        void submit("save");
      }}
      onChange={resetFeedback}
    >
      <div className="flex items-center justify-between border-b p-5 gap-3">
        <h2 className="flex items-center gap-2">
          <RiTranslate2 size={20} />
          翻译服务
        </h2>
        <span
          className={
            "text-xs flex items-center gap-2 " +
            (saved.enabled ? "text-success" : "text-muted-foreground")
          }
        >
          <span className="size-1.5 bg-current" />
          {saved.enabled ? "已启用" : "未启用"}
        </span>
      </div>
      <fieldset
        className="grid grid-cols-1 @3xl/settings:grid-cols-2 items-start min-w-0 gap-5 sm:gap-6 p-5 sm:p-6"
        disabled={!!busy}
      >
        <div className="grid gap-1 col-span-full">
          <label className="flex gap-2 items-center font-medium">
            <Checkbox
              checked={enabled}
              disabled={!!busy}
              onCheckedChange={(v) => {
                resetFeedback();
                enable(v);
                if (v) clear(false);
              }}
            />
            启用翻译服务
          </label>
          <p className="hint pl-6">
            平台共用一个 OpenAI
            兼容接口，统一翻译为简体中文。各业务可单独开启自动翻译。
          </p>
        </div>
        <div className="field">
          <label htmlFor="endpoint">接口地址</label>
          <Input
            id="endpoint"
            type="url"
            autoComplete="off"
            spellCheck={false}
            required={enabled}
            maxLength={2048}
            value={baseURL}
            onChange={(e) => {
              setURL(e.target.value);
              setKey("");
            }}
            placeholder="https://api.openai.com/v1"
          />
          <p className="hint">
            填写服务商提供的根地址，系统会自动追加 /chat/completions。
          </p>
        </div>
        <div className="field">
          <div className="flex justify-between items-center gap-2">
            <label htmlFor="api-key">API 密钥</label>
            {(saved.has_key || saved.key_unavailable) && !enabled && (
              <label className="flex items-center gap-2 text-xs">
                <Checkbox
                  checked={remove}
                  disabled={!!busy}
                  onCheckedChange={(v) => {
                    resetFeedback();
                    clear(v);
                    setKey("");
                  }}
                />
                移除已保存的密钥
              </label>
            )}
          </div>
          <Input
            id="api-key"
            autoComplete="new-password"
            type="password"
            maxLength={4096}
            value={key}
            disabled={remove}
            required={enabled && (!saved.has_key || needsKey)}
            onChange={(e) => setKey(e.target.value)}
            placeholder={
              remove
                ? "保存后移除密钥"
                : saved.has_key && !needsKey
                  ? "已配置，留空保留原密钥"
                  : "请输入 API 密钥"
            }
          />
          <p className={needsKey && !remove ? "text-xs text-warning" : "hint"}>
            {remove
              ? "保存后需要重新输入密钥才能启用。"
              : saved.key_unavailable
                ? "无法解密已保存的密钥，请重新填写。"
                : needsKey
                  ? "接口地址已更改，请为新地址重新填写密钥。"
                  : "密钥加密保存，保存后无法查看。"}
          </p>
          {window.isSecureContext === false && !remove && (
            <p className="text-xs text-warning">
              当前管理页面未使用安全连接。请通过 HTTPS
              或本机访问后再输入真实密钥。
            </p>
          )}
        </div>
        <div className="grid col-span-full gap-5 sm:gap-6 sm:grid-cols-2 items-start">
          <div className="field">
            <label htmlFor="translation-model">模型名称</label>
            <div className="flex gap-2">
              <Autocomplete.Root
                items={models || []}
                value={model}
                disabled={!!busy}
                filter={(id, q) =>
                  !typing || id.toLowerCase().includes(q.trim().toLowerCase())
                }
                onOpenChange={(open) => {
                  if (!open) filter(false);
                }}
                onValueChange={(v, details) => {
                  filter(details.reason === "input-change");
                  setModel(v);
                  resetFeedback();
                }}
              >
                <Autocomplete.InputGroup className="flex min-w-0 flex-1 relative">
                  <Autocomplete.Input
                    id="translation-model"
                    data-slot="input"
                    required={enabled}
                    spellCheck={false}
                    maxLength={256}
                    placeholder="搜索或手动输入模型名称"
                    className="w-full min-w-0 border border-input px-2.5 pr-8 dark:bg-input/30 focus-visible:outline-ring"
                  />
                  <Autocomplete.Trigger
                    aria-label="展开模型列表"
                    className="absolute inset-y-0 right-0 px-2"
                  >
                    <RiArrowDownSLine size={16} />
                  </Autocomplete.Trigger>
                </Autocomplete.InputGroup>
                <Autocomplete.Portal>
                  <Autocomplete.Positioner sideOffset={4} className="z-50">
                    <Autocomplete.Popup className="w-[var(--anchor-width)] max-h-[min(16rem,var(--available-height))] overflow-y-auto border bg-popover text-popover-foreground p-1 shadow-md text-xs">
                      <Autocomplete.Empty className="empty:hidden p-2 hint">
                        {loading
                          ? "正在获取模型…"
                          : "没有匹配的模型，可直接手动输入"}
                      </Autocomplete.Empty>
                      <Autocomplete.List>
                        {(id: string) => (
                          <Autocomplete.Item
                            key={id}
                            value={id}
                            className="flex gap-2 p-2 cursor-pointer items-center break-all data-highlighted:bg-selection"
                          >
                            <RiCheckLine
                              className={
                                model === id
                                  ? "size-4 shrink-0 text-link"
                                  : "size-4 shrink-0 invisible"
                              }
                            />
                            {id}
                          </Autocomplete.Item>
                        )}
                      </Autocomplete.List>
                    </Autocomplete.Popup>
                  </Autocomplete.Positioner>
                </Autocomplete.Portal>
              </Autocomplete.Root>
              <Button
                type="button"
                variant="outline"
                aria-label="刷新模型列表"
                title="刷新模型列表"
                disabled={!canLoad || loading}
                onClick={() => retry((i) => i + 1)}
              >
                <RiRefreshLine className={loading ? "animate-spin" : ""} />
              </Button>
            </div>
            <p
              role="status"
              className={modelError ? "text-xs text-warning" : "hint"}
            >
              {loading
                ? "正在获取模型…"
                : modelError
                  ? modelError + "，可重试或手动输入。"
                  : models?.length
                    ? "已获取 " +
                      models.length +
                      " 个模型" +
                      (model && !models.includes(model)
                        ? "，当前模型不在列表中，仍可手动使用。"
                        : "，请测试所选模型是否支持翻译。")
                    : models
                      ? "未返回可用模型，可手动输入。"
                      : "填写接口地址和密钥后自动获取，也可手动输入。"}
            </p>
          </div>
          <label className="field">
            请求超时（秒）
            <Input
              type="number"
              min={1}
              max={300}
              required
              value={seconds}
              onChange={(e) => setSeconds(e.target.value)}
            />
          </label>
        </div>
        <div className="border-t col-span-full pt-5 flex gap-3 items-center flex-wrap">
          <Button
            type="button"
            variant="outline"
            disabled={!!busy || remove}
            onClick={() => submit("test")}
          >
            <RiPlugLine />
            {busy === "test" ? "测试中…" : "测试连接"}
          </Button>
          {sample ? (
            <span
              role="status"
              className="flex gap-2 items-center break-all text-success"
            >
              <RiCheckLine size={16} />
              Hello, world! → {sample}
            </span>
          ) : (
            <p className="hint">
              使用表单中的配置翻译固定短句，可能产生一次调用费用。
            </p>
          )}
        </div>
        {error && (
          <p role="alert" className="col-span-full text-destructive">
            {error}
          </p>
        )}
      </fieldset>
      <div className="form-footer items-center flex-wrap">
        <span className="hint mr-auto">
          {dirty ? "有未保存的更改" : "保存后立即生效"}
        </span>
        <Button type="submit" disabled={!!busy || !dirty}>
          {busy === "save" ? "保存中…" : "保存设置"}
        </Button>
      </div>
    </form>
  );
}
