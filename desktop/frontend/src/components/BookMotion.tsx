import { useState } from "react";

interface BookMarkEmblemProps {
  spinning?: boolean;
  className?: string;
}

/**
 * Noctua Night-Owl Brand Mark:
 * Perched owl silhouette atop an open-book cradle. Blinks calmly at rest,
 * perks its ear tufts on hover inside `.group`, and scans its eyes when `spinning`.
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
      strokeWidth={1.8}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      {/* Owl head + ear tufts silhouette */}
      <path
        d="M5.2 15.8C4.1 13.8 4 11 4.9 8.8L3.8 4.3l4.3 2c2.5-.8 5.3-.8 7.8 0l4.3-2-1.1 4.5c.9 2.2.8 5-.3 7"
        className="owl-mark-head"
      />
      {/* Left & right spectacle eye rings */}
      <circle cx="8.9" cy="11.2" r="2.45" />
      <circle cx="15.1" cy="11.2" r="2.45" />
      {/* Blinking / scanning pupils */}
      <g className={spinning ? "owl-mark-pupils-scan" : "owl-mark-pupils-idle"}>
        <circle cx="8.9" cy="11.2" r="0.95" fill="var(--owl-gleam, currentColor)" stroke="none" />
        <circle cx="15.1" cy="11.2" r="0.95" fill="var(--owl-gleam, currentColor)" stroke="none" />
      </g>
      {/* Diamond beak */}
      <path d="M12 12.5l-1.1 1.4L12 15.2l1.1-1.3-1.1-1.4Z" fill="currentColor" stroke="none" />
      {/* Open-book perch base */}
      <path d="M3.2 19.2c2.8-1.4 6-1.2 8.8.6 2.8-1.8 6-2 8.8-.6" />
    </svg>
  );
}

export type LoginOwlPose = "idle" | "reading" | "shy" | "peeking" | "submitting";

interface InteractiveLoginOwlProps {
  pose: LoginOwlPose;
  /** Normalized horizontal gaze from -1 (left) to +1 (right) while typing email */
  gazeX?: number;
}

/**
 * Interactive Night-Owl Guardian perched atop the Login / Auth card:
 * - `idle`: breathes gently, blinks naturally, crescent moon & stars twinkle behind
 * - `reading`: tilts head curiously and tracks pupils left-to-right across input
 * - `shy`: raises both feathered wings over its eyes while entering password/cookie
 * - `peeking`: lowers one wing slightly so one eye peeks out when "show password" is on
 * - `submitting`: flutters wings excitedly while signing in
 */
export function InteractiveLoginOwl({ pose, gazeX = 0 }: InteractiveLoginOwlProps) {
  const [hooted, setHooted] = useState(false);

  const clampedX = Math.max(-1, Math.min(1, gazeX));
  const pupilDx = pose === "reading" ? clampedX * 3.2 : 0;
  const pupilDy = pose === "reading" ? 1.7 : pose === "peeking" ? 0.6 : 0;

  return (
    <div
      onClick={() => {
        setHooted(true);
        window.setTimeout(() => setHooted(false), 520);
      }}
      title="Noctua 夜猫子"
      className="relative z-10 -mb-3.5 flex cursor-pointer items-center justify-center select-none"
    >
      <svg
        viewBox="0 0 180 116"
        fill="none"
        className="h-[108px] w-[168px] overflow-visible"
        aria-hidden="true"
      >
        {/* Crescent moon & midnight stars */}
        <g className="owl-moon-float">
          <path
            d="M140 16a11 11 0 1 0 11 15.5A9 9 0 0 1 140 16Z"
            fill="#F5B942"
            fillOpacity="0.9"
          />
        </g>
        <circle cx="36" cy="24" r="1.8" fill="var(--accent)" className="owl-star-1" />
        <path
          d="M48 13v4.4M45.8 15.2h4.4"
          stroke="#F5B942"
          strokeWidth="1.6"
          strokeLinecap="round"
          className="owl-star-2"
        />
        <circle cx="154" cy="44" r="1.5" fill="var(--accent)" className="owl-star-3" />

        {/* Owl body + head group */}
        <g
          className={`owl-guardian-body ${
            pose === "reading"
              ? "owl-pose-reading"
              : pose === "submitting"
                ? "owl-pose-submitting"
                : ""
          } ${hooted ? "owl-pose-hoot" : ""}`}
        >
          {/* Main owl silhouette with ear tufts */}
          <path
            d="M60 102c-8-11-10-28-6-44l-5-19 16 7.5c8-3.4 17.5-4.5 25-4.5s17 1.1 25 4.5l16-7.5-5 19c4 16 2 33-6 44H60Z"
            fill="var(--bg-surface)"
            stroke="var(--text-primary)"
            strokeWidth="2.1"
            strokeLinecap="round"
            strokeLinejoin="round"
          />

          {/* Soft feathered belly patch */}
          <path
            d="M70 102c0-13 8.5-22 20-22s20 9 20 22"
            fill="var(--accent-soft)"
          />
          <path
            d="M81 89c2.2 2 5.8 2 8 0M91 89c2.2 2 5.8 2 8 0M86 95c2.2 2 5.8 2 8 0"
            stroke="var(--border-strong)"
            strokeWidth="1.6"
            strokeLinecap="round"
          />

          {/* Facial disc / spectacle rings */}
          <circle
            cx="76"
            cy="62"
            r="12.5"
            fill="var(--bg-canvas)"
            stroke="var(--text-primary)"
            strokeWidth="2"
          />
          <circle
            cx="104"
            cy="62"
            r="12.5"
            fill="var(--bg-canvas)"
            stroke="var(--text-primary)"
            strokeWidth="2"
          />
          {/* Bridge between spectacles */}
          <path
            d="M88.5 62h3"
            stroke="var(--text-primary)"
            strokeWidth="2"
            strokeLinecap="round"
          />

          {/* Expressive irises & tracking pupils */}
          <g
            className={pose === "idle" ? "owl-eyes-blink" : ""}
            style={{
              transform: `translate(${pupilDx.toFixed(2)}px, ${pupilDy.toFixed(2)}px)`,
              transition: "transform 160ms cubic-bezier(0.22, 1, 0.36, 1)",
            }}
          >
            {/* Left eye */}
            <circle cx="76" cy="62" r="6.2" fill="var(--text-primary)" />
            <circle cx="76" cy="62" r="5.2" fill="var(--owl-iris, #2B59C3)" fillOpacity="0.28" />
            <circle cx="74" cy="59.8" r="2.1" fill="#FFFFFF" />
            <circle cx="78.2" cy="64.2" r="1" fill="#F5B942" />

            {/* Right eye */}
            <circle cx="104" cy="62" r="6.2" fill="var(--text-primary)" />
            <circle cx="104" cy="62" r="5.2" fill="var(--owl-iris, #2B59C3)" fillOpacity="0.28" />
            <circle cx="102" cy="59.8" r="2.1" fill="#FFFFFF" />
            <circle cx="106.2" cy="64.2" r="1" fill="#F5B942" />
          </g>

          {/* Golden diamond beak */}
          <path
            d="M90 67.5l-4.2 5.2L90 77.5l4.2-4.8-4.2-5.2Z"
            fill="#F5B942"
            stroke="var(--text-primary)"
            strokeWidth="1.7"
            strokeLinejoin="round"
          />

          {/* Articulated Left Wing (covers left eye in both `shy` and `peeking`) */}
          <g
            className={`owl-wing-left ${
              pose === "shy" || pose === "peeking"
                ? "owl-wing-left-cover"
                : pose === "submitting"
                  ? "owl-wing-left-flap"
                  : ""
            }`}
          >
            <path
              d="M54 71c-8 6-10 19-3 28 7 3.5 16 0 19-8 2.5-7 0-16-16-20Z"
              fill="var(--bg-surface)"
              stroke="var(--text-primary)"
              strokeWidth="2"
              strokeLinejoin="round"
            />
            <path
              d="M55 82c3.5 1.8 7 1.8 10 0"
              stroke="var(--border-strong)"
              strokeWidth="1.5"
              strokeLinecap="round"
            />
          </g>

          {/* Articulated Right Wing (covers right eye in `shy`, lowers completely to peek in `peeking`) */}
          <g
            className={`owl-wing-right ${
              pose === "shy"
                ? "owl-wing-right-cover"
                : pose === "peeking"
                  ? "owl-wing-right-peek"
                  : pose === "submitting"
                    ? "owl-wing-right-flap"
                    : ""
            }`}
          >
            <path
              d="M126 71c8 6 10 19 3 28-7 3.5-16 0-19-8-2.5-7 0-16 16-20Z"
              fill="var(--bg-surface)"
              stroke="var(--text-primary)"
              strokeWidth="2"
              strokeLinejoin="round"
            />
            <path
              d="M125 82c-3.5 1.8-7 1.8-10 0"
              stroke="var(--border-strong)"
              strokeWidth="1.5"
              strokeLinecap="round"
            />
          </g>
        </g>

        {/* Little talons gripping the top border of the Login Card */}
        <g stroke="#D99B26" strokeWidth="2.2" strokeLinecap="round">
          <path d="M72 100v6M76 100v6.5M80 100v6" />
          <path d="M100 100v6M104 100v6.5M108 100v6" />
        </g>
      </svg>
    </div>
  );
}

/**
 * Hand-drawn editorial loading vignette: open hardcover desk book with two
 * staggered pages arcing over the spine while a tiny night owl watches under a crescent moon.
 */
export function PageTurnLoader({ label }: { label?: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-12 text-[var(--text-secondary)]">
      <svg
        viewBox="0 0 112 88"
        fill="none"
        className="h-22 w-28"
        aria-hidden="true"
      >
        {/* Soft watercolor desk ground */}
        <ellipse cx="56" cy="72" rx="36" ry="6" fill="var(--accent-soft)" />

        {/* Crescent moon in upper right */}
        <path
          d="M84 12a6.5 6.5 0 1 0 6.5 9.2A5.3 5.3 0 0 1 84 12Z"
          fill="#F5B942"
          className="owl-moon-float"
        />

        {/* Desk baseline */}
        <path
          d="M16 72c26-1 54-1 80 0"
          stroke="var(--border-strong)"
          strokeWidth="1.6"
          strokeLinecap="round"
        />

        {/* Tiny night owl perched on left page watching pages turn */}
        <g className="owl-reader-nod">
          <path
            d="M31 40c-2.5-3.5-2.5-8.5-.8-12l-1.4-4.5 4.2 1.8c2.6-.9 5.4-.9 8 0l4.2-1.8-1.4 4.5c1.7 3.5 1.7 8.5-.8 12H31Z"
            fill="var(--bg-surface)"
            stroke="var(--text-primary)"
            strokeWidth="1.7"
            strokeLinejoin="round"
          />
          <circle cx="34.5" cy="31.5" r="2.2" fill="var(--text-primary)" />
          <circle cx="39.5" cy="31.5" r="2.2" fill="var(--text-primary)" />
          <circle cx="34.1" cy="31" r="0.8" fill="#FFFFFF" />
          <circle cx="39.1" cy="31" r="0.8" fill="#FFFFFF" />
          <path d="M37 33.2l-1 1.3 1 1.1 1-1.1-1-1.3Z" fill="#F5B942" />
        </g>

        {/* Open hardcover book cradle */}
        <path
          d="M25 64c8-3 22-3 31 1.5C65 61 79 61 87 64V40c-8-3.5-22-3.5-31 1-9-4.5-23-4.5-31-1v24Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <path
          d="M56 41v24.5"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
          strokeLinecap="round"
        />

        {/* Two staggered turning pages */}
        <path
          d="M56 41.5c7-4.5 18-4.5 25-1.5v20.5c-7-3-18-3-25 1"
          fill="var(--bg-surface)"
          stroke="var(--accent)"
          strokeWidth="1.7"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="desk-page-1"
        />
        <path
          d="M56 42.5c6-3.5 15-3.5 21-1v18.5c-6-2.5-15-2.5-21 1"
          fill="var(--bg-surface)"
          stroke="var(--text-secondary)"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="desk-page-2"
        />

        {/* Floating ink motes */}
        <circle cx="52" cy="24" r="1.6" fill="var(--accent)" className="mote-1" />
        <path
          d="M67 21v3.6M65.2 22.8h3.6"
          stroke="var(--accent)"
          strokeWidth="1.5"
          strokeLinecap="round"
          className="mote-2"
        />
      </svg>

      {label && <span className="text-[15px] font-medium">{label}</span>}
    </div>
  );
}

/**
 * Editorial empty-state vignette:
 * A sleepy night owl dozing on a stack of books beside a steaming cup of midnight tea.
 */
export function SteamingTeaBooksVignette({ label }: { label: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-14 text-center">
      <svg
        viewBox="0 0 136 100"
        fill="none"
        className="h-25 w-34"
        aria-hidden="true"
      >
        {/* Offset soft wash ground */}
        <ellipse cx="68" cy="86" rx="46" ry="6" fill="var(--accent-soft)" />

        {/* Crescent moon */}
        <path
          d="M104 14a6.5 6.5 0 1 0 6.5 9.2A5.3 5.3 0 0 1 104 14Z"
          fill="#F5B942"
          fillOpacity="0.85"
          className="owl-moon-float"
        />

        {/* Bottom book */}
        <rect
          x="28"
          y="70"
          width="78"
          height="13"
          rx="3"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M37 76.5h50" stroke="var(--border-strong)" strokeWidth="1.5" strokeLinecap="round" />

        {/* Middle book with accent wash */}
        <rect
          x="33"
          y="57"
          width="72"
          height="13"
          rx="3"
          fill="var(--accent-soft)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M64 63.5h30" stroke="var(--text-secondary)" strokeWidth="1.5" strokeLinecap="round" />

        {/* Top book */}
        <rect
          x="30"
          y="45"
          width="68"
          height="12"
          rx="3"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M38 51h36" stroke="var(--border-strong)" strokeWidth="1.5" strokeLinecap="round" />

        {/* Gently swinging swallowtail bookmark tassel */}
        <g className="tassel-pendulum">
          <path d="M44 57v19l-3-2.5L38 76V57Z" fill="var(--accent)" />
        </g>

        {/* Cozy dozing night owl perched on the left of the top book */}
        <g className="owl-doze-breathe">
          <path
            d="M41 45c-3-4.2-3-10.5-1-15l-1.6-5.2 5 2.2c3-1 6.2-1 9.2 0l5-2.2-1.6 5.2c2 4.5 2 10.8-1 15H41Z"
            fill="var(--bg-surface)"
            stroke="var(--text-primary)"
            strokeWidth="1.8"
            strokeLinejoin="round"
          />
          {/* Closed peaceful sleeping eyes */}
          <path
            d="M43.2 34.5c1.1 1.4 2.9 1.4 4 0M50.8 34.5c1.1 1.4 2.9 1.4 4 0"
            stroke="var(--text-primary)"
            strokeWidth="1.7"
            strokeLinecap="round"
          />
          <path d="M49 36.5l-1.1 1.4L49 39.2l1.1-1.3L49 36.5Z" fill="#F5B942" />
        </g>
        {/* Floating 'z' sleep note */}
        <text
          x="60"
          y="24"
          fill="var(--accent)"
          fontSize="10"
          fontWeight="700"
          className="mote-1"
        >
          z
        </text>

        {/* Teacup resting on right side of top book */}
        <path
          d="M74 45h17l-1.5-10.5c-.2-1-1-1.5-2-1.5H77.5c-1 0-1.8.5-2 1.5L74 45Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
          strokeLinejoin="round"
        />
        <path
          d="M90.5 36.5h2.3a2.7 2.7 0 0 1 0 5.4h-2.6"
          stroke="var(--text-primary)"
          strokeWidth="1.7"
          strokeLinecap="round"
        />

        {/* Continuously curling warm steam wisps */}
        <path
          d="M79 29c-2.5-3 2.5-6 0-9.5"
          pathLength={100}
          stroke="var(--accent)"
          strokeWidth="1.7"
          strokeLinecap="round"
          className="steam-wisp-1"
        />
        <path
          d="M85.5 28c2.2-2.8-2.2-5.6 0-9"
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
 * Detective night-owl empty search/filter vignette:
 * Curious night owl perched atop book spines while a magnifying loupe patrols the shelf.
 */
export function ScanningLoupeBooksVignette({ label }: { label: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-14 text-center">
      <svg
        viewBox="0 0 132 100"
        fill="none"
        className="h-25 w-33"
        aria-hidden="true"
      >
        <ellipse cx="66" cy="85" rx="44" ry="5.5" fill="var(--accent-soft)" />
        <path
          d="M24 83h84"
          stroke="var(--border-strong)"
          strokeWidth="1.8"
          strokeLinecap="round"
        />

        {/* Curious little owl peeking above the middle spine */}
        <g className="owl-reader-nod">
          <path
            d="M47 29c-1.8-3-1.8-7-.5-9.8l-1.2-3.8 3.6 1.6c2.2-.7 4.6-.7 6.8 0l3.6-1.6-1.2 3.8c1.3 2.8 1.3 6.8-.5 9.8H47Z"
            fill="var(--bg-surface)"
            stroke="var(--text-primary)"
            strokeWidth="1.7"
            strokeLinejoin="round"
          />
          <circle cx="50" cy="22" r="2" fill="var(--text-primary)" />
          <circle cx="54.6" cy="22" r="2" fill="var(--text-primary)" />
          <circle cx="49.6" cy="21.5" r="0.75" fill="#FFFFFF" />
          <circle cx="54.2" cy="21.5" r="0.75" fill="#FFFFFF" />
          <path d="M52.3 23.4l-.9 1.2.9 1 .9-1-.9-1.2Z" fill="#F5B942" />
        </g>

        {/* Standing book spines */}
        <rect
          x="33"
          y="37"
          width="13"
          height="46"
          rx="2.5"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M36.5 45h6" stroke="var(--accent)" strokeWidth="1.8" strokeLinecap="round" />

        <rect
          x="46"
          y="29"
          width="15"
          height="54"
          rx="2.5"
          fill="var(--accent-soft)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />
        <path d="M50 39h7M50 73h7" stroke="var(--text-secondary)" strokeWidth="1.5" strokeLinecap="round" />

        <rect
          x="61"
          y="41"
          width="12"
          height="42"
          rx="2.5"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
        />

        {/* Leaning end book */}
        <path
          d="M77 35l12-3 9 48-12 3-9-48Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.8"
          strokeLinejoin="round"
        />

        {/* Smoothly patrolling magnifying glass */}
        <g className="loupe-shelf-patrol">
          <circle
            cx="66"
            cy="48"
            r="13"
            fill="var(--bg-surface)"
            fillOpacity="0.82"
            stroke="var(--accent)"
            strokeWidth="2.2"
          />
          <path
            d="M61 45c2-2.5 5-3.2 8-2"
            stroke="var(--accent)"
            strokeWidth="1.6"
            strokeLinecap="round"
          />
          <path
            d="M75.5 57.5 85 67"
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
