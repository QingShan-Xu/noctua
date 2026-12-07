import { useEffect, useState } from "react";
import {
  CheckCircle2,
  Download,
  ExternalLink,
  FolderOpen,
  Loader2,
  RefreshCw,
  ShieldCheck,
  X,
} from "lucide-react";
import { bridge, formatBytes, isWailsEnv } from "../lib/bridge";
import type { BootstrapState, DesktopSettings, UpdateStatus } from "../types";

interface AppSettingsModalProps {
  open: boolean;
  bootstrap: BootstrapState | null;
  updateStatus: UpdateStatus | null;
  onClose: () => void;
  onBootstrapChange: (next: BootstrapState) => void;
  onUpdateStatusChange: (next: UpdateStatus) => void;
  onNotify: (msg: string, isError?: boolean) => void;
}

const DEFAULT_RELEASES_URL = "https://github.com/QingShan-Xu/noctua/releases/latest";

export function AppSettingsModal({
  open,
  bootstrap,
  updateStatus,
  onClose,
  onBootstrapChange,
  onUpdateStatusChange,
  onNotify,
}: AppSettingsModalProps) {
  const [form, setForm] = useState<DesktopSettings>({
    download_dir: "",
    library_dirs: [],
    name_layout: "title-author",
    color_scheme: "paper",
  });
  const [saving, setSaving] = useState(false);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [startingDownload, setStartingDownload] = useState(false);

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

  const st = updateStatus || bootstrap?.update_status || null;
  const currentVersion = st?.current_version || bootstrap?.app_version || "v0.1.0";
  const releaseURL = st?.release_url || DEFAULT_RELEASES_URL;
  const isBusyChecking = checkingUpdate || st?.state === "checking";
  const isDownloading =
    st?.state === "downloading" || st?.state === "verifying" || st?.state === "installing";

  const openExternal = async (url: string) => {
    if (!url) return;
    if (!isWailsEnv()) {
      window.open(url, "_blank", "noopener,noreferrer");
      return;
    }
    try {
      await bridge.openExternalURL(url);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true);
    try {
      const next = await bridge.checkForUpdate();
      onUpdateStatusChange(next);
      if (next.has_update && next.latest_version) {
        onNotify(`发现新版本 ${next.latest_version}`);
      } else if (next.state === "up_to_date") {
        onNotify(`当前已是最新版本 ${next.current_version}`);
      }
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleDownloadUpdate = async () => {
    setStartingDownload(true);
    try {
      const next = await bridge.downloadAndInstallUpdate();
      onUpdateStatusChange(next);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    } finally {
      setStartingDownload(false);
    }
  };

  const handleCancelDownload = async () => {
    try {
      const next = await bridge.cancelUpdateDownload();
      onUpdateStatusChange(next);
      onNotify("已取消更新下载");
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleInstallUpdate = async () => {
    try {
      const mode = await bridge.installDownloadedUpdate();
      if (mode === "restarting") {
        onNotify("正在自动替换新版本并重启…");
      } else {
        onNotify("当前目录无直接写入权限，已为你打开安装包完成覆盖");
      }
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleRevealUpdate = async () => {
    try {
      await bridge.revealUpdateFile();
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleIgnoreVersion = async (ver: string) => {
    try {
      const next = await bridge.ignoreUpdateVersion(ver);
      onBootstrapChange(next);
      if (next.update_status) onUpdateStatusChange(next.update_status);
      onNotify(`已忽略版本 ${ver} 提醒`);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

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
        className="modal-enter scroll-pane max-h-[88vh] w-full max-w-lg rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] py-7 pl-7 pr-5 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <h3 className="font-editorial text-xl font-bold text-[var(--text-primary)]">书库与外观设置</h3>
          <button
            type="button"
            aria-label="关闭"
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-[6px] text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSave} className="mt-5 space-y-4">
          <div>
            <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
              外观主题
            </label>
            <div className="grid grid-cols-2 gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-1">
              <button
                type="button"
                onClick={() => setForm((p) => ({ ...p, color_scheme: "paper" }))}
                className={`rounded-[4px] py-2 text-sm font-semibold transition-colors ${
                  (form.color_scheme || "paper") === "paper"
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-2xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                }`}
              >
                浅色绵纸
              </button>
              <button
                type="button"
                onClick={() => setForm((p) => ({ ...p, color_scheme: "graphite" }))}
                className={`rounded-[4px] py-2 text-sm font-semibold transition-colors ${
                  form.color_scheme === "graphite"
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-2xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                }`}
              >
                深色书斋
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
                className="font-ledger h-10 flex-1 rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-xs text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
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
                  className="inline-flex h-10 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-4 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                >
                  <FolderOpen className="h-4 w-4" />
                  选择
                </button>
              )}
            </div>
          </div>

          <div>
            <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
              整理重命名格式
            </label>
            <select
              value={form.name_layout || "title-author"}
              onChange={(e) => setForm((p) => ({ ...p, name_layout: e.target.value }))}
              className="h-10 w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            >
              <option value="title-author">书名 - 作者</option>
              <option value="author-title">作者 - 书名</option>
              <option value="title-paren">书名 (作者)</option>
            </select>
          </div>

          <button
            type="submit"
            disabled={saving}
            className="mt-2 flex h-10 w-full items-center justify-center gap-2 rounded-[6px] bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)] disabled:opacity-60"
          >
            {saving && <Loader2 className="h-4 w-4 animate-spin" />}
            保存设置
          </button>
        </form>

        {/* Version & In-App Update Section */}
        <div className="mt-6 border-t border-[var(--border-subtle)] pt-5">
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <h4 className="font-editorial text-base font-bold text-[var(--text-primary)]">软件版本与更新</h4>
              <span className="font-ledger rounded-[4px] bg-[var(--bg-subtle)] px-2 py-0.5 text-xs font-semibold text-[var(--text-secondary)]">
                {currentVersion}
              </span>
            </div>

            <button
              type="button"
              disabled={isBusyChecking || isDownloading}
              onClick={handleCheckUpdate}
              className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 text-sm font-semibold text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)] disabled:opacity-60"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${isBusyChecking ? "animate-spin" : ""}`} />
              <span>{isBusyChecking ? "检查中…" : "检查更新"}</span>
            </button>
          </div>

          <div className="mt-3 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4">
            {isBusyChecking ? (
              <div className="flex items-center gap-2 text-sm text-[var(--text-secondary)]">
                <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />
                <span>正在检测 GitHub 最新版本…</span>
              </div>
            ) : st?.state === "downloading" ||
              st?.state === "verifying" ||
              st?.state === "installing" ? (
              <div className="space-y-2.5">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
                    <Loader2 className="h-4 w-4 shrink-0 animate-spin text-[var(--accent)]" />
                    <span className="truncate">
                      {st.state === "installing"
                        ? "SHA-256 校验通过，正在自动替换新版本并重启…"
                        : st.state === "verifying"
                          ? "正在校验 SHA-256 完整性…"
                          : `正在下载 ${st.asset_name || st.latest_version}`}
                    </span>
                  </div>
                  <span className="shrink-0 text-sm font-semibold tabular-nums text-[var(--accent)]">
                    {Math.round(st.percent || 0)}%
                  </span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                  <div
                    className="h-full rounded-full bg-[var(--accent)] transition-all duration-200"
                    style={{ width: `${Math.max(4, Math.min(100, st.percent || 0))}%` }}
                  />
                </div>
                <div className="flex items-center justify-between gap-2 text-sm text-[var(--text-secondary)]">
                  <span className="tabular-nums">
                    {st.total
                      ? `${formatBytes(st.downloaded || 0)} / ${formatBytes(st.total)}`
                      : formatBytes(st.downloaded || 0)}
                  </span>
                  {st.state !== "installing" && (
                    <button
                      type="button"
                      onClick={handleCancelDownload}
                      className="font-semibold text-[var(--text-secondary)] hover:text-rose-500"
                    >
                      取消下载
                    </button>
                  )}
                </div>
              </div>
            ) : st?.state === "ready" ? (
              <div className="space-y-3">
                <div className="flex items-start gap-2.5">
                  <ShieldCheck className="mt-0.5 h-5 w-5 shrink-0 text-[var(--status-ok)]" />
                  <div className="min-w-0 flex-1">
                    <div className="text-sm font-semibold text-[var(--status-ok)]">
                      {st.latest_version} 安装包已就绪
                      {st.sha256_verified ? "（SHA-256 校验通过）" : ""}
                    </div>
                    {st.asset_name && (
                      <div className="font-ledger mt-0.5 truncate text-xs text-[var(--text-secondary)]">
                        {st.asset_name}
                      </div>
                    )}
                    {st.error && (
                      <div className="mt-1 text-sm font-medium text-[var(--status-err)]">
                        {st.error}
                      </div>
                    )}
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    onClick={handleInstallUpdate}
                    className="inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--cta-bg)] px-3.5 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)]"
                  >
                    <RefreshCw className="h-4 w-4" />
                    立即更新并重启
                  </button>
                  <button
                    type="button"
                    onClick={handleRevealUpdate}
                    className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                  >
                    <FolderOpen className="h-4 w-4" />
                    定位文件
                  </button>
                </div>
              </div>
            ) : st?.has_update && st.latest_version ? (
              <div className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <span className="h-2 w-2 rounded-full bg-[var(--accent)]" />
                    <span className="text-[15px] font-bold text-[var(--text-primary)]">
                      发现新版本 {st.latest_version}
                    </span>
                  </div>
                  {st.asset_size ? (
                    <span className="font-ledger text-xs text-[var(--text-muted)]">
                      {formatBytes(st.asset_size)}
                    </span>
                  ) : null}
                </div>

                {st.asset_name && (
                  <div className="truncate text-sm text-[var(--text-secondary)]">
                    安装包：{st.asset_name}
                  </div>
                )}

                {st.release_notes && (
                  <div className="scroll-pane max-h-28 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] py-2 pl-3 pr-1 text-sm leading-relaxed whitespace-pre-wrap text-[var(--text-secondary)]">
                    {st.release_notes}
                  </div>
                )}

                {st.state === "error" && st.error && (
                  <div className="text-sm font-medium text-[var(--status-err)]">
                    {st.error}
                  </div>
                )}

                <div className="flex flex-wrap items-center gap-2">
                  {st.asset_url && (
                    <button
                      type="button"
                      disabled={startingDownload}
                      onClick={handleDownloadUpdate}
                      className="inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--cta-bg)] px-3.5 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)] disabled:opacity-60"
                    >
                      {startingDownload ? (
                        <Loader2 className="h-4 w-4 animate-spin" />
                      ) : (
                        <Download className="h-4 w-4" />
                      )}
                      立即更新并重启
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => openExternal(releaseURL)}
                    className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                  >
                    <ExternalLink className="h-4 w-4" />
                    发布页
                  </button>
                  {!st.ignored && (
                    <button
                      type="button"
                      onClick={() => handleIgnoreVersion(st.latest_version!)}
                      className="h-9 rounded-[6px] px-2.5 text-sm font-medium text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                    >
                      忽略此版本
                    </button>
                  )}
                </div>
              </div>
            ) : st?.state === "error" ? (
              <div className="space-y-2.5">
                <div className="text-sm font-medium text-[var(--status-err)]">
                  {st.error || "检测更新失败"}
                </div>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={handleCheckUpdate}
                    className="h-9 rounded-[6px] bg-[var(--cta-bg)] px-3.5 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)]"
                  >
                    重试
                  </button>
                  <button
                    type="button"
                    onClick={() => openExternal(releaseURL)}
                    className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                  >
                    <ExternalLink className="h-4 w-4" />
                    前往 Releases
                  </button>
                </div>
              </div>
            ) : (
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-sm text-[var(--text-secondary)]">
                  <CheckCircle2 className="h-4 w-4 shrink-0 text-[var(--status-ok)]" />
                  <span>
                    {st?.state === "up_to_date"
                      ? `已是最新版本（${currentVersion}）`
                      : `当前版本 ${currentVersion}`}
                  </span>
                </div>
                <button
                  type="button"
                  onClick={() => openExternal(releaseURL)}
                  className="inline-flex items-center gap-1 text-sm font-semibold text-[var(--accent)] hover:underline"
                >
                  <span>Releases</span>
                  <ExternalLink className="h-3.5 w-3.5" />
                </button>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
