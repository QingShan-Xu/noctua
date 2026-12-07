import type { ReactNode } from "react";
import { LayoutGroup, motion } from "motion/react";
import { DESKTOP_EASE, PILL_SPRING } from "../lib/motion";

export interface SegmentedOption<T extends string> {
  id: T;
  label: ReactNode;
  count?: number | null;
  title?: string;
  ariaLabel?: string;
}

interface SlidingSegmentedControlProps<T extends string> {
  layoutId: string;
  value: T;
  options: readonly SegmentedOption<T>[];
  onChange: (next: T) => void;
  variant?: "cta" | "subtle" | "chips";
  containerClassName?: string;
  buttonClassName?: string;
}

export function SlidingSegmentedControl<T extends string>({
  layoutId,
  value,
  options,
  onChange,
  variant = "cta",
  containerClassName = "flex flex-wrap items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1",
  buttonClassName = "inline-flex items-center gap-1.5 rounded-[4px] px-3.5 py-1 text-sm font-semibold transition-colors",
}: SlidingSegmentedControlProps<T>) {
  const pillFillClass =
    variant === "subtle" ? "bg-[var(--bg-subtle)]" : "bg-[var(--cta-bg)]";
  const activeTextClass =
    variant === "subtle"
      ? "text-[var(--text-primary)]"
      : "text-[var(--cta-fg)]";
  const inactiveTextClass =
    variant === "subtle"
      ? "text-[var(--text-muted)] hover:text-[var(--text-primary)]"
      : variant === "chips"
        ? "bg-[var(--bg-subtle)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
        : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]";

  return (
    <LayoutGroup id={layoutId}>
      <div className={containerClassName}>
        {options.map((opt) => {
          const active = opt.id === value;
          return (
            <button
              key={opt.id || "__ALL__"}
              type="button"
              title={opt.title}
              aria-label={opt.ariaLabel}
              aria-pressed={active}
              onClick={() => onChange(opt.id)}
              className={`relative z-10 cursor-pointer ${buttonClassName} ${
                active ? activeTextClass : inactiveTextClass
              }`}
            >
              {active && (
                <motion.span
                  layoutId={layoutId}
                  transition={PILL_SPRING}
                  aria-hidden="true"
                  className="pointer-events-none absolute inset-0 -z-10 rounded-[inherit]"
                >
                  <motion.span
                    key={String(value)}
                    initial={{ scaleY: 1 }}
                    animate={{ scaleY: [1, 0.88, 1] }}
                    transition={{
                      duration: 0.24,
                      times: [0, 0.45, 1],
                      ease: DESKTOP_EASE,
                    }}
                    className={`block h-full w-full rounded-[inherit] ${pillFillClass}`}
                  />
                </motion.span>
              )}
              <span>{opt.label}</span>
              {opt.count !== undefined && opt.count !== null && (
                <span
                  className={`tabular-nums ${
                    active ? "opacity-80" : "text-[var(--text-muted)]"
                  }`}
                >
                  {opt.count}
                </span>
              )}
            </button>
          );
        })}
      </div>
    </LayoutGroup>
  );
}
