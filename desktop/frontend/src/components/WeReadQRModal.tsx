import { useEffect, useState } from "react";
import { CheckCircle2, Loader2, LogOut, RefreshCw, X } from "lucide-react";
import { bridge, onEvent } from "../lib/bridge";
import type { WeReadQREvent, WeReadState } from "../types";

interface WeReadQRModalProps {
  open: boolean;
  weread?: WeReadState;
  onClose: () => void;
  onConnected: () => void;
}

export function WeReadQRModal({ open, weread, onClose, onConnected }: WeReadQRModalProps) {
  const [qrImg, setQrImg] = useState("");
  const [uuid, setUuid] = useState("");
  const [status, setStatus] = useState<WeReadQREvent["state"]>("waiting");
  const [detail, setDetail] = useState("微信扫一扫");
  const [loading, setLoading] = useState(false);

  const startLogin = async () => {
    setLoading(true);
    setStatus("waiting");
    setDetail("加载二维码…");
    try {
      const res = await bridge.startWeReadQRLogin();
      setUuid(res.uuid);
      setQrImg(res.qr_image_data);
      setDetail("请用微信扫码");
    } catch (err) {
      setStatus("error");
      setDetail(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    startLogin();
    const unsub = onEvent<WeReadQREvent>("weread:qr", (ev) => {
      if (uuid && ev.uuid && ev.uuid !== uuid) return;
      setStatus(ev.state);
      switch (ev.state) {
        case "waiting":
          setDetail("请用微信扫码");
          break;
        case "scanned":
          setDetail("已扫码，请在手机确认");
          break;
        case "confirmed":
          setDetail(ev.name ? `已绑定：${ev.name}` : "绑定成功");
          onConnected();
          setTimeout(onClose, 700);
          break;
        case "expired":
        case "declined":
        case "error":
          setDetail(ev.detail || "登录失败");
          break;
      }
    });
    return () => {
      unsub();
      bridge.cancelWeReadQRLogin().catch(() => {});
    };
  }, [open]);

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="微信读书"
        className="modal-enter w-full max-w-sm rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-7 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <h3 className="font-editorial text-xl font-bold text-[var(--text-primary)]">微信读书</h3>
          <button
            type="button"
            aria-label="关闭"
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-[6px] text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {weread?.logged_in && (
          <div className="mt-4 flex items-center justify-between rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-4 py-2.5 text-sm">
            <span className="font-semibold text-[var(--status-ok)]">
              当前：{weread.name || "已绑定"}
            </span>
            <button
              type="button"
              onClick={async () => {
                await bridge.logoutWeRead();
                onConnected();
              }}
              className="inline-flex items-center gap-1 text-sm font-semibold text-[var(--status-err)] hover:underline"
            >
              <LogOut className="h-4 w-4" />
              解绑
            </button>
          </div>
        )}

        <div className="mt-6 flex flex-col items-center">
          <div className="flex h-56 w-56 items-center justify-center overflow-hidden rounded-[8px] border border-[var(--border-subtle)] bg-white p-3">
            {loading ? (
              <Loader2 className="h-8 w-8 animate-spin text-[#252116]" />
            ) : status === "confirmed" ? (
              <CheckCircle2 className="h-14 w-14 text-[var(--status-ok)]" />
            ) : qrImg ? (
              <img src={qrImg} alt="微信读书登录二维码" className="h-full w-full object-contain" />
            ) : null}
          </div>

          <p
            className={`mt-5 text-center text-[15px] font-semibold ${
              status === "error" || status === "expired" || status === "declined"
                ? "text-[var(--status-err)]"
                : status === "confirmed" || status === "scanned"
                  ? "text-[var(--status-ok)]"
                  : "text-[var(--text-primary)]"
            }`}
          >
            {detail}
          </p>

          {(status === "expired" || status === "declined" || status === "error") && (
            <button
              type="button"
              onClick={startLogin}
              className="mt-4 inline-flex h-10 items-center gap-2 rounded-[6px] bg-[var(--cta-bg)] px-5 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)]"
            >
              <RefreshCw className="h-4 w-4" />
              刷新二维码
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
