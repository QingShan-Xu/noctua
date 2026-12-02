interface BookMarkEmblemProps {
  spinning?: boolean;
  className?: string;
}

/**
 * Living open-book mark: subtle breathing reading spark at rest,
 * page turns on hover inside `.group`, and loops calmly when `spinning`.
 */
export function BookMarkEmblem({
  spinning = false,
  className = "h-5 w-5",
}: BookMarkEmblemProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.85}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      {/* Left & right open covers */}
      <path d="M2.5 6A2.2 2.2 0 0 1 4.7 3.8H12v16a2 2 0 0 0-2-2H2.5V6Z" />
      <path d="M21.5 6A2.2 2.2 0 0 0 19.3 3.8H12v16a2 2 0 0 1 2-2h7.5V6Z" />
      {/* Turning upper page leaf */}
      <path
        d="M12 4.8c2-.9 4.5-.9 6.6-.2v10.8c-2-.6-4.5-.6-6.6.2"
        className={`page-leaf ${spinning ? "page-leaf-spinning" : "page-leaf-hover"}`}
      />
      {/* Breathing 4-point reading spark above spine */}
      <path
        d="M12 1.8v2.8M10.6 3.2h2.8"
        strokeWidth={1.6}
        className="emblem-spark-idle"
      />
    </svg>
  );
}

/**
 * Hand-drawn editorial loading vignette: open hardcover desk book with two
 * staggered pages arcing over the spine and ink motes drifting upward.
 */
export function PageTurnLoader({ label }: { label?: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-12 text-[var(--text-secondary)]">
      <svg
        viewBox="0 0 104 80"
        fill="none"
        className="h-20 w-26"
        aria-hidden="true"
      >
        {/* Soft watercolor desk ground */}
        <ellipse cx="52" cy="64" rx="34" ry="6" fill="var(--accent-soft)" />

        {/* Desk baseline */}
        <path
          d="M14 64c24-1 52-1 76 0"
          stroke="var(--border-strong)"
          strokeWidth="1.6"
          strokeLinecap="round"
        />

        {/* Open hardcover book cradle */}
        <path
          d="M21 56c8-3 22-3 31 1.5C61 53 75 53 83 56V32c-8-3.5-22-3.5-31 1-9-4.5-23-4.5-31-1v24Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        {/* Spine crease */}
        <path
          d="M52 33v24.5"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
          strokeLinecap="round"
        />

        {/* Two staggered turning pages */}
        <path
          d="M52 33.5c7-4.5 18-4.5 25-1.5v20.5c-7-3-18-3-25 1"
          fill="var(--bg-surface)"
          stroke="var(--accent)"
          strokeWidth="1.7"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="desk-page-1"
        />
        <path
          d="M52 34.5c6-3.5 15-3.5 21-1v18.5c-6-2.5-15-2.5-21 1"
          fill="var(--bg-surface)"
          stroke="var(--text-secondary)"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="desk-page-2"
        />

        {/* Floating ink motes */}
        <circle cx="43" cy="22" r="1.8" fill="var(--accent)" className="mote-1" />
        <path
          d="M61 17v4M59 19h4"
          stroke="var(--accent)"
          strokeWidth="1.6"
          strokeLinecap="round"
          className="mote-2"
        />
      </svg>

      {label && <span className="text-[15px] font-medium">{label}</span>}
    </div>
  );
}

/**
 * Claude-style hand-sketched ink-and-wash empty state vignette:
 * a calm stack of books with a swinging tassel and a steaming teacup on top.
 */
export function SteamingTeaBooksVignette({ label }: { label: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-14 text-center">
      <svg
        viewBox="0 0 128 96"
        fill="none"
        className="h-24 w-32"
        aria-hidden="true"
      >
        {/* Offset soft wash ground */}
        <ellipse cx="64" cy="83" rx="44" ry="6" fill="var(--accent-soft)" />

        {/* Bottom book */}
        <rect
          x="26"
          y="67"
          width="74"
          height="13"
          rx="3"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M35 73.5h48" stroke="var(--border-strong)" strokeWidth="1.5" strokeLinecap="round" />

        {/* Middle book with accent wash */}
        <rect
          x="31"
          y="54"
          width="68"
          height="13"
          rx="3"
          fill="var(--accent-soft)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M62 60.5h28" stroke="var(--text-secondary)" strokeWidth="1.5" strokeLinecap="round" />

        {/* Top book */}
        <rect
          x="28"
          y="42"
          width="64"
          height="12"
          rx="3"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M36 48h34" stroke="var(--border-strong)" strokeWidth="1.5" strokeLinecap="round" />

        {/* Gently swinging swallowtail bookmark tassel */}
        <g className="tassel-pendulum">
          <path
            d="M42 54v19l-3-2.5L36 73V54Z"
            fill="var(--accent)"
          />
        </g>

        {/* Teacup resting on top book */}
        <path
          d="M66 42h17l-1.5-10.5c-.2-1-1-1.5-2-1.5H69.5c-1 0-1.8.5-2 1.5L66 42Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
          strokeLinejoin="round"
        />
        <path
          d="M82.5 33.5h2.3a2.7 2.7 0 0 1 0 5.4h-2.6"
          stroke="var(--text-primary)"
          strokeWidth="1.7"
          strokeLinecap="round"
        />

        {/* Continuously curling warm steam wisps */}
        <path
          d="M71 26c-2.5-3 2.5-6 0-9.5"
          pathLength={100}
          stroke="var(--accent)"
          strokeWidth="1.7"
          strokeLinecap="round"
          className="steam-wisp-1"
        />
        <path
          d="M77.5 25c2.2-2.8-2.2-5.6 0-9"
          pathLength={100}
          stroke="var(--text-secondary)"
          strokeWidth="1.6"
          strokeLinecap="round"
          className="steam-wisp-2"
        />
      </svg>

      <p className="font-editorial text-lg font-bold text-[var(--text-primary)]">{label}</p>
    </div>
  );
}

/**
 * Hand-sketched empty search/filter vignette: standing & tilted book spines
 * being scanned smoothly by a patrolling magnifying loupe.
 */
export function ScanningLoupeBooksVignette({ label }: { label: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-14 text-center">
      <svg
        viewBox="0 0 128 96"
        fill="none"
        className="h-24 w-32"
        aria-hidden="true"
      >
        <ellipse cx="64" cy="81" rx="44" ry="5.5" fill="var(--accent-soft)" />
        <path
          d="M22 79h84"
          stroke="var(--border-strong)"
          strokeWidth="1.8"
          strokeLinecap="round"
        />

        {/* Standing book spines */}
        <rect
          x="32"
          y="33"
          width="13"
          height="46"
          rx="2.5"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M35.5 41h6" stroke="var(--accent)" strokeWidth="1.8" strokeLinecap="round" />

        <rect
          x="45"
          y="25"
          width="15"
          height="54"
          rx="2.5"
          fill="var(--accent-soft)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M49 35h7M49 69h7" stroke="var(--text-secondary)" strokeWidth="1.5" strokeLinecap="round" />

        <rect
          x="60"
          y="37"
          width="12"
          height="42"
          rx="2.5"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />

        {/* Leaning end book */}
        <path
          d="M76 31l12-3 9 48-12 3-9-48Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
          strokeLinejoin="round"
        />

        {/* Smoothly patrolling magnifying glass */}
        <g className="loupe-shelf-patrol">
          <circle
            cx="64"
            cy="44"
            r="13"
            fill="var(--bg-surface)"
            fillOpacity="0.82"
            stroke="var(--accent)"
            strokeWidth="2.2"
          />
          <path
            d="M59 41c2-2.5 5-3.2 8-2"
            stroke="var(--accent)"
            strokeWidth="1.6"
            strokeLinecap="round"
          />
          <path
            d="M73.5 53.5 83 63"
            stroke="var(--text-primary)"
            strokeWidth="2.8"
            strokeLinecap="round"
          />
        </g>
      </svg>

      <p className="font-editorial text-lg font-bold text-[var(--text-primary)]">{label}</p>
    </div>
  );
}

/**
 * Hand-drawn ex-libris bookplate inside the empty-state '+' shelf book.
 * Hovering lifts open-book pages and spins the '+' emblem 90deg.
 */
export function PlusBookplateIllustration() {
  return (
    <svg
      viewBox="0 0 76 76"
      fill="none"
      className="h-20 w-20"
      aria-hidden="true"
    >
      {/* Offset wash medallion */}
      <circle cx="38" cy="39" r="26" fill="var(--accent-soft)" />

      {/* Four editorial corner ticks */}
      <path
        d="M12 18v-6h6M58 12h6v6M64 58v6h-6M18 64h-6v-6"
        stroke="var(--border-strong)"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />

      {/* Crisp '+' mark floating above book spine */}
      <g className="bookplate-plus-cross">
        <circle
          cx="38"
          cy="25"
          r="10"
          fill="var(--bg-surface)"
          stroke="var(--accent)"
          strokeWidth="1.8"
        />
        <path
          d="M38 20.5v9M33.5 25h9"
          stroke="var(--accent)"
          strokeWidth="2.1"
          strokeLinecap="round"
        />
      </g>

      {/* Hand-drawn open book base */}
      <g className="bookplate-pages">
        <path
          d="M17 55c5.5-2.5 14-2.5 21 1 7-3.5 15.5-3.5 21-1V40c-5.5-2.5-14-2.5-21 1-7-3.5-15.5-3.5-21-1v15Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
          strokeLinejoin="round"
        />
        <path
          d="M38 41v15"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
          strokeLinecap="round"
        />
        <path
          d="M23 45.5c3-1 6.5-1 9.5 0M43.5 45.5c3-1 6.5-1 9.5 0"
          stroke="var(--border-strong)"
          strokeWidth="1.5"
          strokeLinecap="round"
        />
      </g>
    </svg>
  );
}

export function BookmarkRibbon() {
  return (
    <svg
      viewBox="0 0 16 26"
      className="bookmark-ribbon pointer-events-none absolute top-0 right-3 z-10 h-7 w-4 drop-shadow-sm"
      aria-hidden="true"
    >
      <path d="M0 0h16v26l-8-5.5L0 26V0z" fill="var(--accent)" />
    </svg>
  );
}
