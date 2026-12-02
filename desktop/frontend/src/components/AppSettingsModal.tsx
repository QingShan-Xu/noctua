import { useEffect, useState } from "react";
import { FolderOpen, Loader2, X } from "lucide-react";
import { bridge, isWailsEnv } from "../lib/bridge";
import type { BootstrapState, DesktopSettings } from "../types";

interface AppSettingsModalProps {
  open: boolean;
  bootstrap: BootstrapState | null;
  onClose: () => void;
  onBootstrapChange: (next: BootstrapState) => void;
  onNotify: (msg: string, isError?: boolean) => void;
}

export function AppSettingsModal({
  open,
  bootstrap,
  onClose,
  onBootstrapChange,
  onNotify,
}: AppSettingsModalProps) {
  const [form, setForm] = useState<DesktopSettings>({
    download_dir: "",
    library_dirs: [],
    name_layout: "title-author",
    color_scheme: "paper",
  });
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (bootstrap?.settings) {
      setForm({
        ...bootstrap.settings,
        library_dirs: bootstrap.settings.library_dirs || [],
        color_scheme: bootstrap.settings.color_scheme || "paper",
      });
    }
  }, [bootstrap?.settings, open]);

  if (!open) return null;

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const next = await bridge.saveSettings({
        ...form,
        theme: form.color_scheme === "graphite" ? "dark" : "light",
      });
      onBootstrapChange(next);
      onNotify("设置已保存");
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
        aria-label="书库与外观设置"
        className="modal-enter w-full max-w-lg rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-7 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <h3 className="text-xl font-bold text-[var(--text-primary)]">书库与外观设置</h3>
          <button
            type="button"
            aria-label="关闭"
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSave} className="mt-5 space-y-4">
          <div>
            <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
              外观主题
            </label>
            <div className="grid grid-cols-2 gap-2 rounded-xl bg-[var(--bg-subtle)] p-1">
              <button
                type="button"
                onClick={() => setForm((p) => ({ ...p, color_scheme: "paper" }))}
                className={`rounded-lg py-2 text-sm font-semibold transition-colors ${
                  (form.color_scheme || "paper") === "paper"
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                }`}
              >
                浅色纸感
              </button>
              <button
                type="button"
                onClick={() => setForm((p) => ({ ...p, color_scheme: "graphite" }))}
                className={`rounded-lg py-2 text-sm font-semibold transition-colors ${
                  form.color_scheme === "graphite"
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                }`}
              >
                深色墨感
              </button>
            </div>
          </div>

          <div>
            <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
              下载与主书库目录
            </label>
            <div className="flex gap-2">
              <input
                type="text"
                value={form.download_dir}
                onChange={(e) => setForm((p) => ({ ...p, download_dir: e.target.value }))}
                className="h-11 flex-1 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-sm text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
              />
              {isWailsEnv() && (
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      const dir = await bridge.pickDirectory(form.download_dir);
                      if (dir) setForm((p) => ({ ...p, download_dir: dir }));
                    } catch (err) {
                      onNotify(err instanceof Error ? err.message : String(err), true);
                    }
                  }}
                  className="inline-flex h-11 items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-4 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                >
                  <FolderOpen className="h-4 w-4" />
                  选择
                </button>
              )}
            </div>
          </div>

          <div>
            <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
              刮削重命名格式
            </label>
            <select
              value={form.name_layout || "title-author"}
              onChange={(e) => setForm((p) => ({ ...p, name_layout: e.target.value }))}
              className="h-11 w-full rounded-xl border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            >
              <option value="title-author">书名 - 作者</option>
              <option value="author-title">作者 - 书名</option>
              <option value="title-paren">书名 (作者)</option>
            </select>
          </div>

          <button
            type="submit"
            disabled={saving}
            className="mt-2 flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)] disabled:opacity-60"
          >
            {saving && <Loader2 className="h-4 w-4 animate-spin" />}
            保存
          </button>
        </form>
      </div>
    </div>
  );
}
