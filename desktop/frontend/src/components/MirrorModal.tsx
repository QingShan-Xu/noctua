import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, Check, Loader2, Plus, Trash2, X } from "lucide-react";
import { bridge, onEvent } from "../lib/bridge";
import {
  type CachedMirrorProbeState,
  queryKeys,
} from "../lib/queryClient";
import type { BootstrapState, MirrorCheckResult, MirrorHealthStatus } from "../types";

interface MirrorModalProps {
  open: boolean;
  bootstrap: BootstrapState | null;
  mirrorHealth: MirrorHealthStatus | null;
  onClose: () => void;
  onBootstrapChange: (next: BootstrapState) => void;
  onMirrorHealthChange: (health: MirrorHealthStatus) => void;
  onNotify: (msg: string, isError?: boolean) => void;
}

const EMPTY_PROBE_STATE: CachedMirrorProbeState = {
  results: [],
  probeMap: {},
  updatedAt: 0,
};

export function MirrorModal({
  open,
  bootstrap,
  mirrorHealth,
  onClose,
  onBootstrapChange,
  onMirrorHealthChange,
  onNotify,
}: MirrorModalProps) {
  const queryClient = useQueryClient();
  const [probing, setProbing] = useState(false);
  const [mirrorMode, setMirrorMode] = useState<"auto" | "manual">("auto");
  const [newMirror, setNewMirror] = useState("");
  const [proxyInput, setProxyInput] = useState("");
  const [savingProxy, setSavingProxy] = useState(false);

  const probeCacheQuery = useQuery({
    queryKey: queryKeys.mirrorProbe,
    queryFn: () =>
      queryClient.getQueryData<CachedMirrorProbeState>(queryKeys.mirrorProbe) ??
      EMPTY_PROBE_STATE,
    staleTime: 10 * 60 * 1000,
    enabled: false,
  });

  const cachedProbe = probeCacheQuery.data ?? EMPTY_PROBE_STATE;
  const probeMap = cachedProbe.probeMap;
  const sortedResults = cachedProbe.results;

  useEffect(() => {
    setProxyInput(bootstrap?.settings.proxy_url || "");
    setMirrorMode(bootstrap?.settings.mirror_mode === "manual" ? "manual" : "auto");
  }, [bootstrap?.settings.proxy_url, bootstrap?.settings.mirror_mode, open]);

  useEffect(() => {
    const unsub = onEvent<MirrorCheckResult>("mirror:probe", (item) => {
      queryClient.setQueryData<CachedMirrorProbeState>(
        queryKeys.mirrorProbe,
        (prev) => {
          const base = prev ?? EMPTY_PROBE_STATE;
          return {
            ...base,
            probeMap: { ...base.probeMap, [item.domain]: item },
            updatedAt: Date.now(),
          };
        },
      );
    });
    return unsub;
  }, [queryClient]);

  if (!open) return null;

  const activeDomain = bootstrap?.auth.domain || "https://z-lib.gd";
  const activeDomainLabel = activeDomain.replace(/^https?:\/\//, "");
  const effectiveHealth = mirrorHealth || bootstrap?.mirror_health || null;
  const activeChecking = !effectiveHealth || effectiveHealth.status === "checking";
  const activeUnhealthy = !activeChecking && effectiveHealth.status === "unhealthy";

  const knownDomains = bootstrap?.known_domains || [];
  const knownSet = new Set(knownDomains);
  const keptSorted = sortedResults.filter((m) => knownSet.has(m.domain));
  const sortedSet = new Set(keptSorted.map((m) => m.domain));
  const unsampledDomains: MirrorCheckResult[] = knownDomains
    .filter((dom) => !sortedSet.has(dom))
    .map(
      (dom) =>
        probeMap[dom] || {
          domain: dom,
          status: "pending",
          zlib_eapi: false,
          latency_ms: 0,
          recommended: false,
        },
    );
  const displayMirrors: MirrorCheckResult[] =
    keptSorted.length > 0 ? [...unsampledDomains, ...keptSorted] : unsampledDomains;

  const handleModeChange = async (nextMode: "auto" | "manual") => {
    setMirrorMode(nextMode);
    try {
      const updated = await bridge.setMirrorMode(nextMode);
      onBootstrapChange(updated);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleProbeAndApply = async () => {
    setProbing(true);
    queryClient.setQueryData<CachedMirrorProbeState>(queryKeys.mirrorProbe, {
      results: [],
      probeMap: {},
      updatedAt: Date.now(),
    });
    try {
      const res = await bridge.probeAndApplyMirrors(mirrorMode === "auto");
      const nextResults = res.results || [];
      const nextMap: Record<string, MirrorCheckResult> = {};
      for (const item of nextResults) {
        nextMap[item.domain] = item;
      }
      queryClient.setQueryData<CachedMirrorProbeState>(queryKeys.mirrorProbe, {
        results: nextResults,
        probeMap: nextMap,
        updatedAt: Date.now(),
      });
      onBootstrapChange(res.bootstrap);
      if (res.bootstrap?.mirror_health) {
        onMirrorHealthChange(res.bootstrap.mirror_health);
      }
      const appliedLabel = (res.applied_domain || activeDomain).replace(/^https?:\/\//, "");
      const latency = res.bootstrap?.mirror_health?.latency_ms || 0;
      if (mirrorMode === "auto") {
        if (res.bootstrap?.mirror_health?.online) {
          onNotify(
            res.auto_switched
              ? `已自动切换至最快线路 ${appliedLabel} (${latency} ms)`
              : `当前已是延迟最低线路 ${appliedLabel} (${latency} ms)`,
          );
        } else {
          onNotify("测速完成，暂未发现可用线路", true);
        }
      } else {
        onNotify(`测速完成，当前线路 ${appliedLabel}`);
      }
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    } finally {
      setProbing(false);
    }
  };

  const handleSwitch = async (domain: string) => {
    try {
      setMirrorMode("manual");
      await bridge.setMirrorMode("manual").catch(() => {});
      const next = await bridge.switchDomain(domain);
      onBootstrapChange(next);
      if (next.mirror_health) {
        onMirrorHealthChange(next.mirror_health);
      }
      onNotify(`已切换至 ${domain.replace(/^https?:\/\//, "")}`);
      onClose();
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleAddMirror = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newMirror.trim()) return;
    try {
      await bridge.addUserMirror(newMirror.trim());
      setNewMirror("");
      const next = await bridge.getBootstrapState();
      onBootstrapChange(next);
      onNotify("已添加个人域名");
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleSaveProxy = async () => {
    if (!bootstrap?.settings) return;
    setSavingProxy(true);
    try {
      const next = await bridge.saveSettings({
        ...bootstrap.settings,
        proxy_url: proxyInput.trim(),
      });
      onBootstrapChange(next);
      onNotify("代理已更新");
    } catch (err) {
      onNotify(err instanceof Error ? err.message : String(err), true);
    } finally {
      setSavingProxy(false);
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
        aria-label="线路与代理"
        className="modal-enter flex max-h-[85vh] w-full max-w-lg flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-6 py-4">
          <h3 className="text-xl font-bold text-[var(--text-primary)]">线路与代理</h3>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={probing}
              onClick={handleProbeAndApply}
              className="inline-flex h-9 items-center gap-1.5 rounded-lg bg-[var(--cta-bg)] px-4 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)] disabled:opacity-60"
            >
              {probing ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Activity className="h-4 w-4" />
              )}
              {probing ? "测速中" : "测速并应用"}
            </button>
            <button
              type="button"
              aria-label="关闭"
              onClick={onClose}
              className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
            >
              <X className="h-5 w-5" />
            </button>
          </div>
        </div>

        {/* Active Mirror Summary + Auto / Manual Selection Mode */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-6 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <span
              className={`h-2.5 w-2.5 shrink-0 rounded-full ${
                activeChecking
                  ? "animate-pulse bg-emerald-500"
                  : activeUnhealthy
                    ? "bg-rose-500"
                    : "bg-emerald-500"
              }`}
            />
            <span className="truncate text-sm font-semibold text-[var(--text-primary)]">
              {activeDomainLabel}
            </span>
            <span
              className={`shrink-0 rounded-md px-2 py-0.5 text-sm font-semibold tabular-nums ${
                activeUnhealthy
                  ? "bg-rose-500/15 text-rose-600 dark:text-rose-300"
                  : "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
              }`}
            >
              {activeChecking
                ? "检测中"
                : activeUnhealthy
                  ? "不可用"
                  : `${effectiveHealth.latency_ms} ms`}
            </span>
          </div>

          <div className="flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-0.5">
            <button
              type="button"
              onClick={() => handleModeChange("auto")}
              className={`rounded-md px-3 py-1 text-sm font-semibold transition-colors ${
                mirrorMode === "auto"
                  ? "bg-[var(--cta-bg)] text-[var(--cta-fg)]"
                  : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              }`}
            >
              自动
            </button>
            <button
              type="button"
              onClick={() => handleModeChange("manual")}
              className={`rounded-md px-3 py-1 text-sm font-semibold transition-colors ${
                mirrorMode === "manual"
                  ? "bg-[var(--cta-bg)] text-[var(--cta-fg)]"
                  : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              }`}
            >
              手动
            </button>
          </div>
        </div>

        {/* Mirror List */}
        <div className="flex-1 space-y-1.5 overflow-y-auto p-4">
          {displayMirrors.map((m) => {
            const isCurrent = activeDomain === m.domain;
            const isCustom = bootstrap?.user_mirrors?.includes(m.domain);
            return (
              <div
                key={m.domain}
                onClick={() => handleSwitch(m.domain)}
                className={`flex cursor-pointer items-center justify-between gap-3 rounded-xl border px-4 py-3 transition-colors ${
                  isCurrent
                    ? "border-[var(--accent)] bg-[var(--accent-soft)]"
                    : "border-transparent hover:bg-[var(--bg-subtle)]"
                }`}
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span
                    className={`h-2.5 w-2.5 shrink-0 rounded-full ${
                      m.recommended
                        ? "bg-emerald-500"
                        : m.status === "pending"
                          ? "bg-[var(--border-strong)]"
                          : m.status === "healthy"
                            ? "bg-amber-400"
                            : "bg-rose-500"
                    }`}
                  />
                  <div className="min-w-0">
                    <div
                      className={`truncate text-[15px] font-bold ${
                        isCurrent ? "text-[var(--accent)]" : "text-[var(--text-primary)]"
                      }`}
                    >
                      {m.domain.replace(/^https?:\/\//, "")}
                    </div>
                    <div className="text-sm text-[var(--text-secondary)]">
                      {m.recommended
                        ? `可用 · ${m.latency_ms} ms`
                        : m.status === "pending"
                          ? isCurrent
                            ? "当前节点"
                            : "点击切换"
                          : `不可用${m.latency_ms > 0 ? ` · ${m.latency_ms} ms` : ""}`}
                    </div>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-2">
                  {isCurrent && <Check className="h-5 w-5 text-[var(--accent)]" />}
                  {isCustom && (
                    <button
                      type="button"
                      aria-label={`删除 ${m.domain}`}
                      onClick={async (e) => {
                        e.stopPropagation();
                        await bridge.removeUserMirror(m.domain);
                        queryClient.setQueryData<CachedMirrorProbeState>(
                          queryKeys.mirrorProbe,
                          (prev) => {
                            if (!prev) return EMPTY_PROBE_STATE;
                            const nextMap = { ...prev.probeMap };
                            delete nextMap[m.domain];
                            return {
                              results: prev.results.filter((x) => x.domain !== m.domain),
                              probeMap: nextMap,
                              updatedAt: Date.now(),
                            };
                          },
                        );
                        onBootstrapChange(await bridge.getBootstrapState());
                        onNotify("已移除个人域名");
                      }}
                      className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-rose-500"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  )}
                </div>
              </div>
            );
          })}
        </div>

        {/* Custom Mirror + Proxy Footer */}
        <div className="space-y-3 border-t border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4">
          <form onSubmit={handleAddMirror} className="flex gap-2">
            <input
              type="text"
              value={newMirror}
              onChange={(e) => setNewMirror(e.target.value)}
              placeholder="添加个人域名 (https://...)"
              className="h-10 flex-1 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3.5 text-sm text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
            />
            <button
              type="submit"
              className="inline-flex h-10 items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-subtle)]"
            >
              <Plus className="h-4 w-4" />
              添加
            </button>
          </form>

          <div className="flex gap-2">
            <input
              type="text"
              value={proxyInput}
              onChange={(e) => setProxyInput(e.target.value)}
              placeholder="代理 (如 http://127.0.0.1:7890)"
              className="h-10 flex-1 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3.5 text-sm text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none focus:border-[var(--accent)]"
            />
            <button
              type="button"
              disabled={savingProxy}
              onClick={handleSaveProxy}
              className="h-10 rounded-xl bg-[var(--cta-bg)] px-5 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)]"
            >
              {savingProxy ? "保存中" : "保存代理"}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
