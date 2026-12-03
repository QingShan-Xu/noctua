import { useEffect, useState } from "react";
import { ArrowLeft, ExternalLink, Eye, EyeOff, Loader2, LogOut, RefreshCw, ShieldCheck, X } from "lucide-react";
import { bridge } from "../lib/bridge";
import type { BootstrapState } from "../types";
import { InteractiveLoginOwl, type LoginOwlPose } from "./BookMotion";

interface AuthModalProps {
  open: boolean;
  bootstrap: BootstrapState | null;
  onClose: () => void;
  onUpdated: (state: BootstrapState) => void;
}

export function AuthModal({ open, bootstrap, onClose, onUpdated }: AuthModalProps) {
  const [mode, setMode] = useState<"password" | "cookie">("password");
  const [switchingAccount, setSwitchingAccount] = useState(false);
  const [domain, setDomain] = useState(
    bootstrap?.auth.domain || bootstrap?.known_domains?.[0] || "https://z-lib.gd",
  );
  const [email, setEmail] = useState(bootstrap?.auth.email || "");
  const [password, setPassword] = useState("");
  const [showPwd, setShowPwd] = useState(false);
  const [rawCookies, setRawCookies] = useState("");
  const [focusedField, setFocusedField] = useState<"email" | "secret" | null>(null);
  const [busy, setBusy] = useState(false);
  const [openingReg, setOpeningReg] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setSwitchingAccount(false);
    setError("");
    setDomain(bootstrap?.auth.domain || bootstrap?.known_domains?.[0] || "https://z-lib.gd");
    setEmail(bootstrap?.auth.email || "");
  }, [open, bootstrap?.auth.domain, bootstrap?.auth.email, bootstrap?.known_domains]);

  if (!open) return null;

  const isLoggedIn = Boolean(bootstrap?.auth.logged_in);
  const profile = bootstrap?.auth.profile;
  const domainLabel = (bootstrap?.auth.domain || "").replace(/^https?:\/\//, "");
  const domains = bootstrap?.known_domains?.length
    ? bootstrap.known_domains
    : ["https://z-lib.gd", "https://z-lib.gl", "https://zlib.bz", "https://z-library.ec"];

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const next =
        mode === "password"
          ? await bridge.loginZLib(domain, email, password)
          : await bridge.importCookiesZLib(domain, rawCookies);
      onUpdated(next);
      setPassword("");
      setRawCookies("");
      setSwitchingAccount(false);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleLogout = async () => {
    setBusy(true);
    setError("");
    try {
      const next = await bridge.logoutZLib();
      onUpdated(next);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleRefreshQuota = async () => {
    if (!bootstrap) return;
    setRefreshing(true);
    setError("");
    try {
      const freshProfile = await bridge.refreshProfile();
      onUpdated({
        ...bootstrap,
        auth: {
          ...bootstrap.auth,
          profile: freshProfile,
        },
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setRefreshing(false);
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
        aria-label="Z-Library 账号"
        className="modal-enter w-full max-w-md rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-7 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <h3 className="text-xl font-bold text-[var(--text-primary)]">Z-Library 账号</h3>
          <button
            type="button"
            aria-label="关闭"
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {isLoggedIn && !switchingAccount ? (
          <div className="mt-5 space-y-4">
            <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4">
              <div className="flex min-w-0 items-center gap-3">
                <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-[var(--cta-bg)] text-base font-bold text-[var(--cta-fg)]">
                  {(profile?.name || bootstrap?.auth.email || "U").slice(0, 1).toUpperCase()}
                </div>
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <span className="truncate text-base font-bold text-[var(--text-primary)]">
                      {profile?.name || bootstrap?.auth.email || "已登录"}
                    </span>
                    <ShieldCheck className="h-4 w-4 shrink-0 text-emerald-500" />
                  </div>
                  <div className="truncate text-sm text-[var(--text-secondary)]">
                    {[profile?.email || bootstrap?.auth.email, domainLabel]
                      .filter(Boolean)
                      .join(" · ")}
                  </div>
                </div>
              </div>
            </div>

            {profile?.quota_known && (
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4">
                <div className="flex items-center justify-between text-sm">
                  <span className="font-semibold text-[var(--text-secondary)]">今日下载额度</span>
                  <div className="flex items-center gap-2">
                    <span className="font-bold text-[var(--text-primary)]">
                      余 {profile.daily_remaining} / {profile.daily_allowed}
                    </span>
                    <button
                      type="button"
                      disabled={refreshing}
                      onClick={handleRefreshQuota}
                      title="刷新额度"
                      className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
                    >
                      <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? "animate-spin" : ""}`} />
                    </button>
                  </div>
                </div>
                <div className="mt-2.5 h-2 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                  <div
                    className="h-full rounded-full bg-[var(--accent)] transition-all duration-300"
                    style={{
                      width: `${
                        profile.daily_allowed > 0
                          ? Math.max(
                              4,
                              Math.min(
                                100,
                                (profile.daily_remaining / profile.daily_allowed) * 100,
                              ),
                            )
                          : 100
                      }%`,
                    }}
                  />
                </div>
              </div>
            )}

            {error && (
              <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm font-medium text-rose-600 dark:text-rose-300">
                {error}
              </div>
            )}

            <div className="grid grid-cols-2 gap-2.5 pt-1">
              <button
                type="button"
                onClick={() => {
                  setSwitchingAccount(true);
                  setError("");
                }}
                className="flex h-10 items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-subtle)]"
              >
                切换账号
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={handleLogout}
                className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 text-sm font-semibold text-rose-600 hover:bg-rose-500/18 dark:text-rose-400"
              >
                {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <LogOut className="h-4 w-4" />}
                退出登录
              </button>
            </div>
          </div>
        ) : (
          <>
            {isLoggedIn && (
              <button
                type="button"
                onClick={() => {
                  setSwitchingAccount(false);
                  setError("");
                }}
                className="mt-4 inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              >
                <ArrowLeft className="h-4 w-4" />
                返回当前账号
              </button>
            )}

            <div className="mt-2 flex justify-center">
              <InteractiveLoginOwl
                pose={
                  (busy
                    ? "submitting"
                    : focusedField === "secret"
                      ? mode === "password" && showPwd
                        ? "peeking"
                        : "shy"
                      : focusedField === "email"
                        ? "reading"
                        : "idle") as LoginOwlPose
                }
                gazeX={Math.min(1, Math.max(-1, (email.length / 26) * 2 - 1))}
              />
            </div>

            <div className="mt-3 grid grid-cols-2 gap-1 rounded-xl bg-[var(--bg-subtle)] p-1">
              <button
                type="button"
                onClick={() => {
                  setMode("password");
                  setError("");
                }}
                className={`rounded-lg py-2 text-sm font-semibold transition-colors ${
                  mode === "password"
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                }`}
              >
                账号密码
              </button>
              <button
                type="button"
                onClick={() => {
                  setMode("cookie");
                  setError("");
                }}
                className={`rounded-lg py-2 text-sm font-semibold transition-colors ${
                  mode === "cookie"
                    ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                    : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                }`}
              >
                导入 Cookie
              </button>
            </div>

            <form onSubmit={handleSubmit} className="mt-5 space-y-4">
              <div>
                <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
                  节点
                </label>
                <select
                  value={domain}
                  onChange={(e) => setDomain(e.target.value)}
                  className="h-11 w-full rounded-xl border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
                >
                  {domains.map((d) => (
                    <option key={d} value={d}>
                      {d.replace(/^https?:\/\//, "")}
                    </option>
                  ))}
                </select>
              </div>

              {mode === "password" ? (
                <>
                  <div>
                    <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
                      邮箱
                    </label>
                    <input
                      type="email"
                      required
                      value={email}
                      onFocus={() => setFocusedField("email")}
                      onBlur={() => setFocusedField((f) => (f === "email" ? null : f))}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="name@example.com"
                      className="h-11 w-full rounded-xl border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
                    />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
                      密码
                    </label>
                    <div className="relative">
                      <input
                        type={showPwd ? "text" : "password"}
                        required
                        value={password}
                        onFocus={() => setFocusedField("secret")}
                        onBlur={() => setFocusedField((f) => (f === "secret" ? null : f))}
                        onChange={(e) => setPassword(e.target.value)}
                        placeholder="••••••••"
                        className="h-11 w-full rounded-xl border border-[var(--border-strong)] bg-[var(--bg-canvas)] pr-11 pl-3.5 text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
                      />
                      <button
                        type="button"
                        onMouseDown={(e) => e.preventDefault()}
                        onClick={() => setShowPwd((v) => !v)}
                        className="absolute top-1/2 right-3 -translate-y-1/2 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                      >
                        {showPwd ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                      </button>
                    </div>
                  </div>
                </>
              ) : (
                <div>
                  <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
                    Cookie
                  </label>
                  <textarea
                    rows={4}
                    required
                    value={rawCookies}
                    onFocus={() => setFocusedField("secret")}
                    onBlur={() => setFocusedField((f) => (f === "secret" ? null : f))}
                    onChange={(e) => setRawCookies(e.target.value)}
                    placeholder="remix_userid=...; remix_userkey=..."
                    className="w-full rounded-xl border border-[var(--border-strong)] bg-[var(--bg-canvas)] p-3 text-sm text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
                  />
                </div>
              )}

              {error && (
                <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm font-medium text-rose-600 dark:text-rose-300">
                  {error}
                </div>
              )}

              <button
                type="submit"
                disabled={busy}
                className="flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] transition-colors hover:bg-[var(--cta-hover)] disabled:opacity-60"
              >
                {busy && <Loader2 className="h-4 w-4 animate-spin" />}
                {mode === "password" ? "登录" : "导入并登录"}
              </button>

              <div className="flex items-center justify-center gap-1.5 pt-1 text-sm text-[var(--text-secondary)]">
                <span>还没有账号？</span>
                <button
                  type="button"
                  disabled={openingReg}
                  onClick={async () => {
                    if (openingReg) return;
                    setOpeningReg(true);
                    setError("");
                    try {
                      await bridge.openRegistrationPage(domain);
                    } catch (err) {
                      setError(err instanceof Error ? err.message : String(err));
                    } finally {
                      setOpeningReg(false);
                    }
                  }}
                  className="inline-flex items-center gap-1 font-semibold text-[var(--accent)] underline-offset-4 hover:underline disabled:opacity-60"
                >
                  {openingReg ? (
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  ) : (
                    <ExternalLink className="h-3.5 w-3.5" />
                  )}
                  <span>前往可用官网注册</span>
                </button>
              </div>
            </form>
          </>
        )}
      </div>
    </div>
  );
}
