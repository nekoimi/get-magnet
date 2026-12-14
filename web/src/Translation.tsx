import { useState, useEffect } from "react";
import { RiTranslate2, RiCheckLine, RiArrowRightLine } from "@remixicon/react";
import { api, message } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { success } from "@/components/ui/toast";

type Status = {
  enabled: boolean;
  base_url: string;
  model: string;
  timeout_seconds: number;
};
export default function Translation() {
  const [data, set] = useState<Status>(),
    [error, warn] = useState(""),
    [busy, pending] = useState(false),
    [sample, show] = useState("");
  useEffect(() => {
    const ac = new AbortController();
    api<Status>("/translation", undefined, ac.signal)
      .then(set)
      .catch((e) => {
        if (!ac.signal.aborted) warn(message(e));
      });
    return () => ac.abort();
  }, []);
  return (
    <div className="grid gap-5 max-w-4xl">
      <p className="hint">
        平台共用一个 OpenAI 兼容接口。各业务可单独选择是否自动翻译。
      </p>
      {data && (
        <>
          <section className="border bg-popover">
            <div className="p-5 flex items-center justify-between gap-3 border-b">
              <h2 className="flex gap-2 items-center">
                <RiTranslate2 size={19} />
                模型连接
              </h2>
              <span
                className={
                  data.enabled ? "text-success" : "text-muted-foreground"
                }
              >
                {data.enabled ? "已启用" : "未启用"}
              </span>
            </div>
            <dl className="grid gap-4 p-5 sm:grid-cols-2">
              {[
                ["接口地址", data.base_url || "未启用"],
                ["模型", data.model || "未配置"],
                ["目标语言", "简体中文"],
                ["请求超时", data.timeout_seconds + " 秒"],
              ].map(([label, value]) => (
                <div key={label} className="min-w-0">
                  <dt className="hint">{label}</dt>
                  <dd className="mt-1 break-all">{value}</dd>
                </div>
              ))}
            </dl>
            <div className="flex items-center gap-4 flex-wrap px-5 py-4 border-t">
              <Button
                variant="outline"
                disabled={!data.enabled || busy}
                onClick={async () => {
                  pending(true);
                  warn("");
                  show("");
                  try {
                    show(await api<string>("/translation/test", {}));
                    success("翻译服务连接成功");
                  } catch (e) {
                    warn(message(e));
                  } finally {
                    pending(false);
                  }
                }}
              >
                {busy ? "测试中…" : "测试连接"}
              </Button>
              {sample ? (
                <span className="flex items-center gap-2 break-all">
                  <RiCheckLine className="text-success" size={16} />
                  Hello, world! → {sample}
                </span>
              ) : (
                <p className="hint">
                  仅发送固定测试短句，可能产生一次调用费用。
                </p>
              )}
            </div>
          </section>
        </>
      )}
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      <section className="border bg-popover p-5 grid gap-3">
        <h2>服务端配置</h2>
        <p className="hint">
          在环境变量或 YAML 的 translation
          节点中配置，重启服务后生效。密钥仅保存在服务端。
        </p>
        <pre className="bg-muted p-4 text-xs leading-6 whitespace-pre-wrap break-all">
          {[
            "TRANSLATION_ENABLED=true",
            "TRANSLATION_BASE_URL=https://api.openai.com/v1",
            "TRANSLATION_MODEL=你的模型名称",
            "TRANSLATION_API_KEY=你的服务密钥",
            "TRANSLATION_TIMEOUT_SECONDS=60",
          ].join("\n")}
        </pre>
        <p className="hint">
          地址填到接口根路径，服务会自动追加
          /chat/completions。请使用可信的模型服务。
        </p>
      </section>
      <a
        href="#actors?maintenance=1"
        className="border bg-popover p-5 flex items-center justify-between gap-4 hover:bg-muted"
      >
        <div>
          <strong>演员中文简介</strong>
          <p className="hint mt-1">
            在自动维护中设置翻译范围。仅发送已有简介，手填内容默认锁定。
          </p>
        </div>
        <RiArrowRightLine size={18} />
      </a>
    </div>
  );
}
