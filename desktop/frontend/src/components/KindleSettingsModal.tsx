import { useEffect, useState } from "react";
import { Loader2, X } from "lucide-react";
import { bridge } from "../lib/bridge";
import type { BootstrapState, KindleConfig } from "../types";

interface KindleSettingsModalProps {
  open: boolean;
  bootstrap: BootstrapState | null;
  onClose: () => void;
  onSaved: () => void | Promise<void>;
  onNotify: (msg: string, isError?: boolean) => void;
}

const SMTP_PRESETS = [
  { label: "QQ 邮箱", host: "smtp.qq.com", port: 465, security: "tls" },
  { label: "163 邮箱", host: "smtp.163.com", port: 465, security: "tls" },
  { label: "Gmail", host: "smtp.gmail.com", port: 587, security: "starttls" },
  { label: "Outlook", host: "smtp.office365.com", port: 587, security: "starttls" },
  { label: "iCloud", host: "smtp.mail.me.com", port: 587, security: "starttls" },
];

export function KindleSettingsModal({
  open,
  bootstrap,
  onClose,
  onSaved,
  onNotify,
}: KindleSettingsModalProps) {
  const [cfg, setCfg] = useState<KindleConfig>({
    to: "",
    from: "",
    smtp_host: "smtp.qq.com",
    smtp_port: 465,
    smtp_security: "tls",
  });
  const [password, setPassword] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (bootstrap?.kindle?.config) {
      setCfg({
        to: bootstrap.kindle.config.to || "",
        from: bootstrap.kindle.config.from || "",
        smtp_host: bootstrap.kindle.config.smtp_host || "smtp.qq.com",
        smtp_port: bootstrap.kindle.config.smtp_port || 465,
        smtp_security: bootstrap.kindle.config.smtp_security || "tls",
      });
    }
  }, [bootstrap?.kindle, open]);

  if (!open) return null;

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await bridge.saveKindleConfig(cfg, password);
      setPassword("");
      await onSaved();
      onNotify("Kindle 配置已保存");
      onClose();
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Kindle 推送配置"
        className="modal-enter w-full max-w-md rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-7 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <h3 className="font-editorial text-xl font-bold text-[var(--text-primary)]">Kindle 推送配置</h3>
          <button
            type="button"
            aria-label="关闭"
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-[6px] text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="mt-4 flex flex-wrap gap-2">
          {SMTP_PRESETS.map((p) => (
            <button
              key={p.label}
              type="button"
              onClick={() =>
                setCfg((prev) => ({
                  ...prev,
                  smtp_host: p.host,
                  smtp_port: p.port,
                  smtp_security: p.security,
                }))
              }
              className={`rounded-[5px] px-3 py-1.5 text-sm font-semibold transition-colors ${
                cfg.smtp_host === p.host
                  ? "bg-[var(--cta-bg)] text-[var(--cta-fg)]"
                  : "bg-[var(--bg-subtle)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              }`}
            >
              {p.label}
            </button>
          ))}
        </div>

        <form onSubmit={handleSave} className="mt-5 space-y-3.5">
          <div>
            <label className="mb-1 block text-sm font-semibold text-[var(--text-primary)]">
              Kindle 邮箱
            </label>
            <input
              type="email"
              required
              value={cfg.to}
              onChange={(e) => setCfg((p) => ({ ...p, to: e.target.value }))}
              placeholder="name@kindle.com"
              className="h-10 w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
            />
          </div>

          <div>
            <label className="mb-1 block text-sm font-semibold text-[var(--text-primary)]">
              发件邮箱
            </label>
            <input
              type="email"
              required
              value={cfg.from}
              onChange={(e) => setCfg((p) => ({ ...p, from: e.target.value }))}
              placeholder="sender@qq.com"
              className="h-10 w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
            />
          </div>

          <div className="grid grid-cols-12 gap-2.5">
            <input
              type="text"
              required
              value={cfg.smtp_host}
              onChange={(e) => setCfg((p) => ({ ...p, smtp_host: e.target.value }))}
              placeholder="SMTP 服务器"
              className="font-ledger col-span-5 h-10 rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3 text-xs text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            />
            <input
              type="number"
              required
              value={cfg.smtp_port}
              onChange={(e) => setCfg((p) => ({ ...p, smtp_port: Number(e.target.value) }))}
              placeholder="端口"
              className="font-ledger col-span-3 h-10 rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3 text-xs text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            />
            <select
              value={cfg.smtp_security || "tls"}
              onChange={(e) => setCfg((p) => ({ ...p, smtp_security: e.target.value }))}
              className="font-ledger col-span-4 h-10 rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3 text-xs text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            >
              <option value="tls">TLS</option>
              <option value="starttls">STARTTLS</option>
            </select>
          </div>

          <div>
            <label className="mb-1 block text-sm font-semibold text-[var(--text-primary)]">
              SMTP 授权码
            </label>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={bootstrap?.kindle.has_password ? "已保存（留空保持不变）" : "授权码"}
              className="h-10 w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
            />
          </div>

          <button
            type="submit"
            disabled={saving}
            className="mt-2 flex h-10 w-full items-center justify-center gap-2 rounded-[6px] bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)] disabled:opacity-60"
          >
            {saving && <Loader2 className="h-4 w-4 animate-spin" />}
            保存
          </button>
        </form>
      </div>
    </div>
  );
}
