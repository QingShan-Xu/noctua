import { useState } from "react";
import { ExternalLink, Eye, EyeOff, Loader2 } from "lucide-react";
import { bridge } from "../lib/bridge";
import type { BootstrapState, MirrorHealthStatus } from "../types";
import { AnimSunMoonIcon } from "./AnimatedBookIcons";
import { InteractiveLoginOwl, type LoginOwlPose } from "./BookMotion";
import { QuietMirrorStatusButton } from "./TopBar";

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
  const effectiveHealth = mirrorHealth || bootstrap.mirror_health || null;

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
          <QuietMirrorStatusButton
            domain={activeDomain}
            mirrorHealth={effectiveHealth}
            probingMirror={probingMirror}
            onClick={onOpenMirror}
          />

          <button
            type="button"
            title={colorScheme === "paper" ? "切换深色书斋" : "切换浅色绵纸"}
            onClick={onToggleColorScheme}
            className="flex h-8 w-8 items-center justify-center rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <AnimSunMoonIcon scheme={colorScheme} className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Centered Book Title-Page Sign In with Copperplate Ex Libris Guardian */}
      <main className="flex flex-1 flex-col items-center justify-center px-6 pb-8">
        <InteractiveLoginOwl pose={owlPose} gazeX={emailGazeX} />

        <div className="modal-enter w-full max-w-[416px] rounded-[8px] border border-[var(--border-strong)] bg-[var(--bg-surface)] p-2 shadow-sm select-text">
          <div className="rounded-[5px] border border-[var(--border-subtle)] px-7 pt-6 pb-7">
            <div className="border-b border-[var(--border-subtle)] pb-3.5 text-center">
              <div className="font-ledger text-[11px] font-medium tracking-[0.2em] uppercase text-[var(--text-muted)]">
                EX LIBRIS · NOCTUA
              </div>
              <h1 className="font-editorial mt-1.5 text-2xl font-bold text-[var(--text-primary)]">
                {mode === "password" ? "登录 Noctua" : "使用 Cookie 登录"}
              </h1>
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
                      className="h-10 w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3.5 text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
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
                        className="h-10 w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] pr-11 pl-3.5 text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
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
                    className="font-ledger w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-canvas)] p-3.5 text-xs leading-relaxed text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
                  />
                </div>
              )}

              {error && (
                <div className="space-y-1.5 rounded-[6px] border border-[var(--status-err)]/35 bg-[var(--status-err-soft)] px-4 py-3 text-sm font-medium text-[var(--status-err)]">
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
                        切换线路
                      </button>
                    )}
                </div>
              )}

              <button
                type="submit"
                disabled={busy}
                className="flex h-10 w-full items-center justify-center gap-2 rounded-[6px] bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] transition-colors hover:bg-[var(--cta-hover)] disabled:opacity-60"
              >
                {busy && <Loader2 className="h-4 w-4 animate-spin" />}
                登录
              </button>
            </form>

            <div className="my-5 flex items-center gap-3">
              <div className="h-px flex-1 bg-[var(--border-subtle)]" />
              <span className="text-xs font-medium text-[var(--text-muted)]">或</span>
              <div className="h-px flex-1 bg-[var(--border-subtle)]" />
            </div>

            <button
              type="button"
              onClick={() => {
                setMode((m) => (m === "password" ? "cookie" : "password"));
                setFocusedField(null);
                setError("");
              }}
              className="flex h-10 w-full items-center justify-center rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm font-semibold text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-subtle)]"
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
        </div>
      </main>
    </div>
  );
}
