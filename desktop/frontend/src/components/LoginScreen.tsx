import { useState } from "react";
import { ExternalLink, Eye, EyeOff, Loader2 } from "lucide-react";
import { bridge } from "../lib/bridge";
import type { BootstrapState, MirrorHealthStatus } from "../types";
import { AnimGlobeOrbitIcon, AnimSunMoonIcon } from "./AnimatedBookIcons";
import { BookMarkEmblem, InteractiveLoginOwl, type LoginOwlPose } from "./BookMotion";

interface LoginScreenProps {
  bootstrap: BootstrapState;
  mirrorHealth: MirrorHealthStatus | null;
  probingMirror: boolean;
  colorScheme: "paper" | "graphite";
  onToggleColorScheme: () => void;
  onOpenMirror: () => void;
  onLoggedIn: (next: BootstrapState) => void | Promise<void>;
}

export function LoginScreen({
  bootstrap,
  mirrorHealth,
  probingMirror,
  colorScheme,
  onToggleColorScheme,
  onOpenMirror,
  onLoggedIn,
}: LoginScreenProps) {
  const [mode, setMode] = useState<"password" | "cookie">("password");
  const [email, setEmail] = useState(bootstrap.auth.email || "");
  const [password, setPassword] = useState("");
  const [showPwd, setShowPwd] = useState(false);
  const [rawCookies, setRawCookies] = useState("");
  const [focusedField, setFocusedField] = useState<"email" | "secret" | null>(null);
  const [busy, setBusy] = useState(false);
  const [openingReg, setOpeningReg] = useState(false);
  const [error, setError] = useState("");

  const activeDomain = bootstrap.auth.domain || "https://z-lib.gd";
  const domainLabel = activeDomain.replace(/^https?:\/\//, "");
  const effectiveHealth = mirrorHealth || bootstrap.mirror_health || null;
  const isChecking = probingMirror || !effectiveHealth || effectiveHealth.status === "checking";
  const isUnhealthy = !isChecking && effectiveHealth.status === "unhealthy";
  const latencyLabel = isChecking
    ? "检测中"
    : isUnhealthy
      ? "不可用"
      : `${effectiveHealth.latency_ms} ms`;

  const owlPose: LoginOwlPose = busy
    ? "submitting"
    : focusedField === "secret"
      ? mode === "password" && showPwd
        ? "peeking"
        : "shy"
      : focusedField === "email"
        ? "reading"
        : "idle";

  const emailGazeX = Math.min(1, Math.max(-1, (email.length / 26) * 2 - 1));

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const next =
        mode === "password"
          ? await bridge.loginZLib(activeDomain, email, password)
          : await bridge.importCookiesZLib(activeDomain, rawCookies);
      await onLoggedIn(next);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleOpenRegister = async () => {
    if (openingReg) return;
    setOpeningReg(true);
    setError("");
    try {
      await bridge.openRegistrationPage(activeDomain);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setOpeningReg(false);
    }
  };

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-[var(--bg-sidebar)] text-[var(--text-primary)] select-none">
      {/* Draggable macOS Titlebar with quiet mirror & theme controls */}
      <header
        className="flex h-[52px] shrink-0 items-center justify-end pr-5 pl-24"
        style={{ WebkitAppRegion: "drag" } as React.CSSProperties}
      >
        <div
          className="flex items-center gap-2"
          style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}
        >
          <button
            type="button"
            title={`当前原站：${domainLabel} · ${latencyLabel}`}
            onClick={onOpenMirror}
            className={`group inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-sm font-semibold whitespace-nowrap transition-colors ${
              isUnhealthy
                ? "border-rose-500/35 bg-rose-500/12 text-rose-700 hover:bg-rose-500/18 dark:border-rose-500/35 dark:bg-rose-500/15 dark:text-rose-300"
                : "border-emerald-500/35 bg-emerald-500/12 text-emerald-700 hover:bg-emerald-500/18 dark:border-emerald-500/30 dark:bg-emerald-500/15 dark:text-emerald-300"
            }`}
          >
            <AnimGlobeOrbitIcon
              probing={isChecking}
              className={`h-4 w-4 shrink-0 ${
                isUnhealthy
                  ? "text-rose-600 dark:text-rose-400"
                  : "text-emerald-600 dark:text-emerald-400"
              }`}
            />
            <span className="tabular-nums">{latencyLabel}</span>
          </button>

          <button
            type="button"
            title={colorScheme === "paper" ? "切换深色墨感" : "切换浅色纸感"}
            onClick={onToggleColorScheme}
            className="flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <AnimSunMoonIcon scheme={colorScheme} className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Centered Single-Focus Sign In with Perched Night-Owl Guardian */}
      <main className="flex flex-1 flex-col items-center justify-center px-6 pb-8">
        <InteractiveLoginOwl pose={owlPose} gazeX={emailGazeX} />

        <div className="modal-enter w-full max-w-[404px] rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-8 pt-7 pb-8 shadow-sm select-text">
          <div className="flex items-center justify-between gap-3">
            <h1 className="font-editorial text-2xl font-bold text-[var(--text-primary)]">
              {mode === "password" ? "登录 Noctua" : "使用 Cookie 登录"}
            </h1>
            <BookMarkEmblem spinning={probingMirror} className="h-7 w-7 shrink-0" />
          </div>

          <form onSubmit={handleSubmit} className="mt-5 space-y-4">
            {mode === "password" ? (
              <>
                <div>
                  <label className="mb-1.5 block text-sm font-semibold text-[var(--text-primary)]">
                    邮箱
                  </label>
                  <input
                    type="email"
                    required
                    autoFocus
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
                      aria-label={showPwd ? "隐藏密码" : "显示密码"}
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={() => setShowPwd((v) => !v)}
                      className="absolute top-1/2 right-3 -translate-y-1/2 p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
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
                  rows={5}
                  required
                  autoFocus
                  value={rawCookies}
                  onFocus={() => setFocusedField("secret")}
                  onBlur={() => setFocusedField((f) => (f === "secret" ? null : f))}
                  onChange={(e) => setRawCookies(e.target.value)}
                  placeholder="remix_userid=...; remix_userkey=..."
                  className="w-full rounded-xl border border-[var(--border-strong)] bg-[var(--bg-canvas)] p-3.5 text-sm text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
                />
              </div>
            )}

            {error && (
              <div className="space-y-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm font-medium text-rose-600 dark:text-rose-300">
                <div>{error}</div>
                {!error.includes("缺少") &&
                  !error.includes("粘贴") &&
                  !error.includes("请输入") &&
                  !error.includes("解析") && (
                    <button
                      type="button"
                      onClick={onOpenMirror}
                      className="font-semibold underline underline-offset-4 hover:opacity-80"
                    >
                      切换线路或代理
                    </button>
                  )}
              </div>
            )}

            <button
              type="submit"
              disabled={busy}
              className="flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] transition-colors hover:bg-[var(--cta-hover)] disabled:opacity-60"
            >
              {busy && <Loader2 className="h-4 w-4 animate-spin" />}
              登录
            </button>
          </form>

          <div className="my-5 flex items-center gap-3">
            <div className="h-px flex-1 bg-[var(--border-subtle)]" />
            <span className="text-sm font-medium text-[var(--text-muted)]">或</span>
            <div className="h-px flex-1 bg-[var(--border-subtle)]" />
          </div>

          <button
            type="button"
            onClick={() => {
              setMode((m) => (m === "password" ? "cookie" : "password"));
              setFocusedField(null);
              setError("");
            }}
            className="flex h-11 w-full items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-[15px] font-semibold text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-subtle)]"
          >
            {mode === "password" ? "使用 Cookie 登录" : "返回账号密码登录"}
          </button>

          <div className="mt-5 flex items-center justify-center gap-1.5 text-sm text-[var(--text-secondary)]">
            <span>还没有账号？</span>
            <button
              type="button"
              disabled={openingReg}
              onClick={handleOpenRegister}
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
        </div>
      </main>
    </div>
  );
}
