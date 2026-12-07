import { useId, useState } from "react";

interface BookMarkEmblemProps {
  spinning?: boolean;
  className?: string;
}

/**
 * Noctua Brand Mark — Ex Libris Copperplate Night Cat ("版画夜猫"):
 * Monochrome engraved cat silhouette peeking over a double-ruled book ledge,
 * with printmaker inner-ear hatching and expressive woodcut eyes.
 */
export function BookMarkEmblem({
  spinning = false,
  className = "h-5 w-5",
}: BookMarkEmblemProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      className={className}
      aria-hidden="true"
    >
      <g className="owl-mark-head">
        {/* Engraved night-cat head silhouette peeking above double ledger line */}
        <path
          d="M4.8 18.2C3.7 14.8 4 8.7 5.2 5.2c.4-.9 2.3.8 4 2.8q2.8-.7 5.6 0c1.7-2 3.6-3.7 4-2.8 1.2 3.5 1.5 9.6.4 13H4.8Z"
          fill="var(--cat-ink)"
          stroke="var(--cat-ink)"
          strokeWidth={1.3}
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        {/* Copperplate fine inner-ear hatching strokes */}
        <path
          d="M6.2 9.2 6 6.8l1.7 1.6M17.8 9.2l.2-2.4-1.7 1.6"
          stroke="var(--cat-paper)"
          strokeWidth={0.95}
          strokeLinecap="round"
          strokeLinejoin="round"
          opacity={0.78}
        />

        {/* Woodcut paper-cut eyes */}
        <ellipse cx="9.2" cy="13.4" rx="2.3" ry="1.95" fill="var(--cat-paper)" />
        <ellipse cx="14.8" cy="13.4" rx="2.3" ry="1.95" fill="var(--cat-paper)" />

        {/* Blinking / scanning pupils + fine catchlights */}
        <g className={spinning ? "owl-mark-pupils-scan" : "owl-mark-pupils-idle"}>
          <circle cx="9.3" cy="13.4" r="1.25" fill="var(--cat-ink)" />
          <circle cx="14.7" cy="13.4" r="1.25" fill="var(--cat-ink)" />
          <circle cx="9.8" cy="12.9" r="0.45" fill="var(--cat-paper)" />
          <circle cx="15.2" cy="12.9" r="0.45" fill="var(--cat-paper)" />
        </g>

        {/* Fine printmaker whisker hairlines */}
        <path
          d="M2.2 14.6h2.2M2.5 16.1h1.9M19.6 14.6h2.2M19.6 16.1h1.9"
          stroke="var(--cat-ink)"
          strokeWidth={0.95}
          strokeLinecap="round"
          opacity={0.65}
        />
      </g>

      {/* Double-ruled folio book ledge */}
      <path
        d="M2.4 18.2h19.2M3.6 20.1h16.8"
        stroke="var(--cat-ink)"
        strokeWidth={1.35}
        strokeLinecap="round"
      />

      {/* Two engraved paws resting over the top rule */}
      <path
        d="M5.1 18.4c0-1 .8-1.6 1.7-1.6s1.7.6 1.7 1.6v.4H5.1v-.4ZM15.5 18.4c0-1 .8-1.6 1.7-1.6s1.7.6 1.7 1.6v.4h-3.4v-.4Z"
        fill="var(--cat-ink)"
        stroke="var(--cat-paper)"
        strokeWidth={0.75}
      />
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
 * Interactive Copperplate Ex Libris Night Cat ("藏书票版画夜猫") atop the Login / Auth folio:
 * - `idle`: grips folio card border with engraved paws, blinks & twitches ear under etched moon
 * - `reading`: tilts head subtly and tracks copperplate pupils across email input
 * - `shy`: lifts both engraved paws cleanly from card border to cover both eyes
 * - `peeking`: lowers right paw back onto card border so one amber-rimmed eye peeks out
 * - `submitting`: taps paws & bobs quietly while signing in
 */
export function InteractiveLoginOwl({ pose, gazeX = 0 }: InteractiveLoginOwlProps) {
  const [bounced, setBounced] = useState(false);
  const clipId = useId();

  const clampedX = Math.max(-1, Math.min(1, gazeX));
  const pupilDx = pose === "reading" ? clampedX * 3.1 : 0;
  const pupilDy = pose === "reading" ? 1.8 : pose === "peeking" ? 0.7 : 0;

  return (
    <div
      onClick={() => {
        setBounced(true);
        window.setTimeout(() => setBounced(false), 520);
      }}
      title="Noctua 藏书夜猫"
      className="relative z-10 -mb-3.5 flex cursor-pointer items-center justify-center select-none"
    >
      <svg
        viewBox="0 0 180 116"
        fill="none"
        className="h-[108px] w-[168px] overflow-visible"
        aria-hidden="true"
      >
        <defs>
          {/* Clips resting forearms cleanly right below the folio card lip (y=107.5) */}
          <clipPath id={clipId}>
            <rect x="0" y="-12" width="180" height="119.5" />
          </clipPath>
        </defs>

        {/* Etched celestial crescent moon & copperplate crosshair stars */}
        <g className="owl-moon-float">
          <path
            d="M148 13a9.2 9.2 0 1 0 9.2 12.8 7.5 7.5 0 0 1-9.2-12.8Z"
            fill="var(--cat-amber)"
            fillOpacity="0.22"
            stroke="var(--cat-amber)"
            strokeWidth="1.35"
            strokeLinejoin="round"
          />
          <path
            d="M144.8 18.2a6.4 6.4 0 0 0 5.5 7.2"
            stroke="var(--cat-amber)"
            strokeWidth="0.9"
            strokeLinecap="round"
            opacity="0.7"
          />
        </g>

        <path
          d="M36 22v5.4M33.3 24.7h5.4"
          stroke="var(--cat-ink)"
          strokeWidth="1.25"
          strokeLinecap="round"
          className="owl-star-1"
        />
        <path
          d="M50 13.5v4.6M47.7 15.8h4.6M48.5 14.3l3 3M51.5 14.3l-3 3"
          stroke="var(--cat-amber)"
          strokeWidth="1.15"
          strokeLinecap="round"
          className="owl-star-2"
        />
        <circle cx="153.5" cy="41.5" r="1.3" fill="var(--cat-ink)" className="owl-star-3" />

        <g clipPath={`url(#${clipId})`}>
          {/* Copperplate Night Cat head + etched facial linework */}
          <g
            className={`owl-guardian-body ${
              pose === "reading"
                ? "owl-pose-reading"
                : pose === "submitting"
                  ? "owl-pose-submitting"
                  : ""
            } ${bounced ? "owl-pose-hoot" : ""}`}
          >
            {/* Outer engraving frame shadow contour */}
            <path
              d="M47.5 102C40 83 41.5 49 48.5 27.5c2.2-5.2 11.8 4.4 20.5 14.4q21-4.2 42 0c8.7-10 18.3-19.6 20.5-14.4 7 21.5 8.5 55.5 1 74.5H47.5Z"
              fill="var(--cat-ink)"
              stroke="var(--cat-ink)"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />

            {/* Copperplate inner ear etching strokes (left static, right twitches) */}
            <path
              d="M52.5 47.5c-.8-6.2-.7-10.6.7-11.2 1.8-.1 7.2 5 10.6 9.2"
              stroke="var(--cat-paper)"
              strokeWidth="1.15"
              strokeLinecap="round"
              strokeLinejoin="round"
              opacity="0.72"
            />
            <path
              d="M55.2 45.2l-.3-4.6M58 45.1l.4-3.3"
              stroke="var(--cat-paper)"
              strokeWidth="0.9"
              strokeLinecap="round"
              opacity="0.52"
            />
            <g className="cat-ear-twitch">
              <path
                d="M127.5 47.5c.8-6.2.7-10.6-.7-11.2-1.8-.1-7.2 5-10.6 9.2"
                stroke="var(--cat-paper)"
                strokeWidth="1.15"
                strokeLinecap="round"
                strokeLinejoin="round"
                opacity="0.72"
              />
              <path
                d="M124.8 45.2l.3-4.6M122 45.1l-.4-3.3"
                stroke="var(--cat-paper)"
                strokeWidth="0.9"
                strokeLinecap="round"
                opacity="0.52"
              />
            </g>

            {/* Subtle forehead & cheek printmaker hatching */}
            <path
              d="M84.5 47.5v5.5M90 46.2v7.6M95.5 47.5v5.5"
              stroke="var(--cat-paper)"
              strokeWidth="1.05"
              strokeLinecap="round"
              opacity="0.38"
            />
            <path
              d="M50.5 64.5c2.2 1 4.5 1.3 6.8 1M129.5 64.5c-2.2 1-4.5 1.3-6.8 1"
              stroke="var(--cat-paper)"
              strokeWidth="0.95"
              strokeLinecap="round"
              opacity="0.36"
            />

            {/* Crisp engraved whiskers */}
            <path
              d="M28 75.5q7.5.6 15.5 2.4M30 82.5q6.8-.2 13-.8M32 89q6-.7 11-1.6M152 75.5q-7.5.6-15.5 2.4M150 82.5q-6.8-.2-13-.8M148 89q-6-.7-11-1.6"
              stroke="var(--cat-ink)"
              strokeWidth="1.35"
              strokeLinecap="round"
              opacity="0.82"
            />

            {/* Woodcut luminous eyes with antique amber iris arc */}
            <g className={pose === "idle" ? "owl-eyes-blink" : ""}>
              {/* Left eye */}
              <g
                style={{
                  opacity: pose === "shy" || pose === "peeking" ? 0 : 1,
                  transition: "opacity 180ms ease",
                }}
              >
                <ellipse
                  cx="72"
                  cy="73.5"
                  rx="11.2"
                  ry="9.8"
                  fill="var(--cat-paper)"
                  stroke="var(--cat-ink)"
                  strokeWidth="1.6"
                />
                <g
                  style={{
                    transform: `translate(${pupilDx.toFixed(2)}px, ${pupilDy.toFixed(2)}px)`,
                    transition: "transform 160ms cubic-bezier(0.22, 1, 0.36, 1)",
                  }}
                >
                  <circle cx="72.6" cy="73.8" r="7.1" fill="var(--cat-ink)" />
                  <path
                    d="M68 77a5 5 0 0 0 9.2 0"
                    stroke="var(--cat-amber)"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                    opacity="0.9"
                  />
                  <circle cx="75.2" cy="70.5" r="2.2" fill="var(--cat-paper)" />
                </g>
              </g>

              {/* Right eye */}
              <g
                style={{
                  opacity: pose === "shy" ? 0 : 1,
                  transition: "opacity 180ms ease",
                }}
              >
                <ellipse
                  cx="108"
                  cy="73.5"
                  rx="11.2"
                  ry="9.8"
                  fill="var(--cat-paper)"
                  stroke="var(--cat-ink)"
                  strokeWidth="1.6"
                />
                <g
                  style={{
                    transform: `translate(${pupilDx.toFixed(2)}px, ${pupilDy.toFixed(2)}px)`,
                    transition: "transform 160ms cubic-bezier(0.22, 1, 0.36, 1)",
                  }}
                >
                  <circle cx="107.4" cy="73.8" r="7.1" fill="var(--cat-ink)" />
                  <path
                    d="M102.8 77a5 5 0 0 0 9.2 0"
                    stroke="var(--cat-amber)"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                    opacity="0.9"
                  />
                  <circle cx="110" cy="70.5" r="2.2" fill="var(--cat-paper)" />
                </g>
              </g>
            </g>

            {/* Etched triangular woodcut nose & fine calligraphy muzzle */}
            <path
              d="M87.6 81.8h4.8l-2.4 2.7-2.4-2.7Z"
              fill="var(--cat-paper)"
              opacity="0.88"
            />
            <path
              d="M90 84.5v2.2M85.2 88.2q2.4 2.1 4.8-.6 2.4 2.7 4.8.6"
              stroke="var(--cat-paper)"
              strokeWidth="1.25"
              strokeLinecap="round"
              strokeLinejoin="round"
              opacity="0.8"
            />
          </g>

          {/* Left Engraved Woodcut Cat Paw */}
          <g
            className={`cat-paw-left ${
              pose === "shy" || pose === "peeking"
                ? "cat-paw-left-cover"
                : pose === "submitting"
                  ? "cat-paw-left-tap"
                  : ""
            }`}
          >
            <path
              d="M48 109c0-8.6 5.2-14 14-14s14 5.4 14 14v22H48v-22Z"
              fill="var(--cat-ink)"
              stroke="var(--cat-paper)"
              strokeWidth="1.6"
              strokeLinejoin="round"
            />
            <path
              d="M57.5 96.2v5.4M66.5 96.2v5.4M53.5 107.5h17"
              stroke="var(--cat-paper)"
              strokeWidth="1.25"
              strokeLinecap="round"
              opacity="0.72"
            />
          </g>

          {/* Right Engraved Woodcut Cat Paw */}
          <g
            className={`cat-paw-right ${
              pose === "shy"
                ? "cat-paw-right-cover"
                : pose === "peeking"
                  ? "cat-paw-right-peek"
                  : pose === "submitting"
                    ? "cat-paw-right-tap"
                    : ""
            }`}
          >
            <path
              d="M104 109c0-8.6 5.2-14 14-14s14 5.4 14 14v22h-28v-22Z"
              fill="var(--cat-ink)"
              stroke="var(--cat-paper)"
              strokeWidth="1.6"
              strokeLinejoin="round"
            />
            <path
              d="M113.5 96.2v5.4M122.5 96.2v5.4M109.5 107.5h17"
              stroke="var(--cat-paper)"
              strokeWidth="1.25"
              strokeLinecap="round"
              opacity="0.72"
            />
          </g>
        </g>
      </svg>
    </div>
  );
}

/**
 * Hand-drawn editorial loading vignette: open hardcover desk book with two
 * staggered pages arcing over the spine while an engraved night cat watches under the moon.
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
        <ellipse cx="56" cy="72" rx="36" ry="5.5" fill="var(--accent-soft)" />

        <path
          d="M84 12a6.4 6.4 0 1 0 6.4 9A5.2 5.2 0 0 1 84 12Z"
          fill="var(--cat-amber)"
          fillOpacity="0.25"
          stroke="var(--cat-amber)"
          strokeWidth="1.3"
          className="owl-moon-float"
        />

        <path
          d="M16 72c26-1 54-1 80 0"
          stroke="var(--border-strong)"
          strokeWidth="1.4"
          strokeLinecap="round"
        />

        {/* Engraved night cat behind the left page watching pages turn */}
        <g className="owl-reader-nod">
          <path
            d="M30 40c-.8-5.5-.6-11.5.4-13.2 1-.4 3.4 1.8 4.8 3.2q3.8-.8 7.6 0c1.4-1.4 3.8-3.6 4.8-3.2 1 1.7 1.2 7.7.4 13.2H30Z"
            fill="var(--cat-ink)"
            stroke="var(--cat-ink)"
            strokeWidth="1.4"
            strokeLinejoin="round"
          />
          <ellipse cx="35.8" cy="34.2" rx="2.4" ry="2" fill="var(--cat-paper)" />
          <ellipse cx="42.2" cy="34.2" rx="2.4" ry="2" fill="var(--cat-paper)" />
          <circle cx="36.2" cy="34.3" r="1.3" fill="var(--cat-ink)" />
          <circle cx="42.6" cy="34.3" r="1.3" fill="var(--cat-ink)" />
          <circle cx="36.7" cy="33.7" r="0.5" fill="var(--cat-paper)" />
          <circle cx="43.1" cy="33.7" r="0.5" fill="var(--cat-paper)" />
        </g>

        {/* Open hardcover book cradle */}
        <path
          d="M25 64c8-3 22-3 31 1.5C65 61 79 61 87 64V40c-8-3.5-22-3.5-31 1-9-4.5-23-4.5-31-1v24Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <ellipse cx="33" cy="39.2" rx="2" ry="1.2" fill="var(--cat-ink)" stroke="var(--cat-paper)" strokeWidth="0.9" />
        <ellipse cx="45" cy="39.6" rx="2" ry="1.2" fill="var(--cat-ink)" stroke="var(--cat-paper)" strokeWidth="0.9" />

        <path
          d="M56 41v24.5"
          stroke="var(--text-primary)"
          strokeWidth="1.5"
          strokeLinecap="round"
        />

        <path
          d="M56 41.5c7-4.5 18-4.5 25-1.5v20.5c-7-3-18-3-25 1"
          fill="var(--bg-surface)"
          stroke="var(--accent)"
          strokeWidth="1.6"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="desk-page-1"
        />
        <path
          d="M56 42.5c6-3.5 15-3.5 21-1v18.5c-6-2.5-15-2.5-21 1"
          fill="var(--bg-surface)"
          stroke="var(--text-secondary)"
          strokeWidth="1.4"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="desk-page-2"
        />

        <circle cx="54" cy="24" r="1.4" fill="var(--accent)" className="mote-1" />
        <path
          d="M68 21v3.6M66.2 22.8h3.6"
          stroke="var(--accent)"
          strokeWidth="1.4"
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
 * An engraved night cat resting on a stack of books beside midnight tea.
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
        <ellipse cx="68" cy="86" rx="46" ry="5.5" fill="var(--accent-soft)" />

        <path
          d="M104 14a6.4 6.4 0 1 0 6.4 9A5.2 5.2 0 0 1 104 14Z"
          fill="var(--cat-amber)"
          fillOpacity="0.25"
          stroke="var(--cat-amber)"
          strokeWidth="1.3"
          className="owl-moon-float"
        />

        <g className="owl-doze-breathe">
          <path
            d="M38 45c-1-6.8-.8-14.2.5-16.4 1.2-.5 4.2 2.4 6 4q4.5-1 9 0c1.8-1.6 4.8-4.5 6-4 1.3 2.2 1.5 9.6.5 16.4H38Z"
            fill="var(--cat-ink)"
            stroke="var(--cat-ink)"
            strokeWidth="1.5"
            strokeLinejoin="round"
          />
          <path
            d="M42.5 37.8q2.2 2 4.4 0M51.1 37.8q2.2 2 4.4 0"
            stroke="var(--cat-paper)"
            strokeWidth="1.5"
            strokeLinecap="round"
          />
          <path
            d="M47.8 40.4h2.4l-1.2 1.4-1.2-1.4Z"
            fill="var(--cat-paper)"
            opacity="0.85"
          />
        </g>

        <rect
          x="28"
          y="70"
          width="78"
          height="13"
          rx="2"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
        />
        <path d="M37 76.5h50" stroke="var(--border-strong)" strokeWidth="1.4" strokeLinecap="round" />

        <rect
          x="33"
          y="57"
          width="72"
          height="13"
          rx="2"
          fill="var(--accent-soft)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
        />
        <path d="M64 63.5h30" stroke="var(--text-secondary)" strokeWidth="1.4" strokeLinecap="round" />

        <rect
          x="30"
          y="45"
          width="68"
          height="12"
          rx="2"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
        />
        <path d="M38 51h36" stroke="var(--border-strong)" strokeWidth="1.4" strokeLinecap="round" />

        <ellipse cx="41.5" cy="45.2" rx="2.4" ry="1.4" fill="var(--cat-ink)" stroke="var(--cat-paper)" strokeWidth="0.95" />
        <ellipse cx="56.5" cy="45.2" rx="2.4" ry="1.4" fill="var(--cat-ink)" stroke="var(--cat-paper)" strokeWidth="0.95" />

        <g className="tassel-pendulum">
          <path d="M44 57v19l-3-2.5L38 76V57Z" fill="var(--accent)" />
        </g>

        <text
          x="62"
          y="25"
          fill="var(--accent)"
          fontSize="10"
          fontWeight="600"
          fontFamily="var(--font-mono)"
          className="mote-1"
        >
          z
        </text>

        <path
          d="M74 45h17l-1.5-10.5c-.2-1-1-1.5-2-1.5H77.5c-1 0-1.8.5-2 1.5L74 45Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
          strokeLinejoin="round"
        />
        <path
          d="M90.5 36.5h2.3a2.7 2.7 0 0 1 0 5.4h-2.6"
          stroke="var(--text-primary)"
          strokeWidth="1.5"
          strokeLinecap="round"
        />

        <path
          d="M79 29c-2.5-3 2.5-6 0-9.5"
          pathLength={100}
          stroke="var(--accent)"
          strokeWidth="1.5"
          strokeLinecap="round"
          className="steam-wisp-1"
        />
        <path
          d="M85.5 28c2.2-2.8-2.2-5.6 0-9"
          pathLength={100}
          stroke="var(--text-secondary)"
          strokeWidth="1.4"
          strokeLinecap="round"
          className="steam-wisp-2"
        />
      </svg>

      <p className="font-editorial text-lg font-bold text-[var(--text-primary)]">{label}</p>
    </div>
  );
}

/**
 * Detective night-cat empty search/filter vignette:
 * Engraved night cat peeking over book spines while a brass loupe patrols the shelf.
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
        <ellipse cx="66" cy="85" rx="44" ry="5" fill="var(--accent-soft)" />
        <path
          d="M24 83h84"
          stroke="var(--border-strong)"
          strokeWidth="1.6"
          strokeLinecap="round"
        />

        <g className="owl-reader-nod">
          <path
            d="M45.5 29c-.7-5-.6-10.5.4-12 1-.4 3.1 1.7 4.4 2.9q3.2-.6 6.4 0c1.3-1.2 3.4-3.3 4.4-2.9 1 1.5 1.1 7 .4 12h-16Z"
            fill="var(--cat-ink)"
            stroke="var(--cat-ink)"
            strokeWidth="1.4"
            strokeLinejoin="round"
          />
          <ellipse cx="50.6" cy="23.6" rx="2.2" ry="1.8" fill="var(--cat-paper)" />
          <ellipse cx="56.4" cy="23.6" rx="2.2" ry="1.8" fill="var(--cat-paper)" />
          <circle cx="50.9" cy="23.7" r="1.2" fill="var(--cat-ink)" />
          <circle cx="56.7" cy="23.7" r="1.2" fill="var(--cat-ink)" />
          <circle cx="51.4" cy="23.2" r="0.45" fill="var(--cat-paper)" />
          <circle cx="57.2" cy="23.2" r="0.45" fill="var(--cat-paper)" />
        </g>

        <rect
          x="33"
          y="37"
          width="13"
          height="46"
          rx="1.5"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
        />
        <path d="M36.5 45h6" stroke="var(--accent)" strokeWidth="1.6" strokeLinecap="round" />

        <rect
          x="46"
          y="29"
          width="15"
          height="54"
          rx="1.5"
          fill="var(--accent-soft)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
        />
        <ellipse cx="48.5" cy="29.1" rx="1.9" ry="1.15" fill="var(--cat-ink)" stroke="var(--cat-paper)" strokeWidth="0.9" />
        <ellipse cx="58.5" cy="29.1" rx="1.9" ry="1.15" fill="var(--cat-ink)" stroke="var(--cat-paper)" strokeWidth="0.9" />
        <path d="M50 39h7M50 73h7" stroke="var(--text-secondary)" strokeWidth="1.4" strokeLinecap="round" />

        <rect
          x="61"
          y="41"
          width="12"
          height="42"
          rx="1.5"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
        />

        <path
          d="M77 35l12-3 9 48-12 3-9-48Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
          strokeLinejoin="round"
        />

        <g className="loupe-shelf-patrol">
          <circle
            cx="66"
            cy="48"
            r="13"
            fill="var(--bg-surface)"
            fillOpacity="0.82"
            stroke="var(--accent)"
            strokeWidth="2"
          />
          <path
            d="M61 45c2-2.5 5-3.2 8-2"
            stroke="var(--accent)"
            strokeWidth="1.5"
            strokeLinecap="round"
          />
          <path
            d="M75.5 57.5 85 67"
            stroke="var(--text-primary)"
            strokeWidth="2.5"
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
 */
export function PlusBookplateIllustration() {
  return (
    <svg
      viewBox="0 0 76 76"
      fill="none"
      className="h-20 w-20"
      aria-hidden="true"
    >
      <circle cx="38" cy="39" r="26" fill="var(--accent-soft)" />

      <path
        d="M12 18v-6h6M58 12h6v6M64 58v6h-6M18 64h-6v-6"
        stroke="var(--border-strong)"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />

      <g className="bookplate-plus-cross">
        <circle
          cx="38"
          cy="25"
          r="10"
          fill="var(--bg-surface)"
          stroke="var(--accent)"
          strokeWidth="1.6"
        />
        <path
          d="M38 20.5v9M33.5 25h9"
          stroke="var(--accent)"
          strokeWidth="1.9"
          strokeLinecap="round"
        />
      </g>

      <g className="bookplate-pages">
        <path
          d="M17 55c5.5-2.5 14-2.5 21 1 7-3.5 15.5-3.5 21-1V40c-5.5-2.5-14-2.5-21 1-7-3.5-15.5-3.5-21-1v15Z"
          fill="var(--bg-surface)"
          stroke="var(--text-primary)"
          strokeWidth="1.6"
          strokeLinejoin="round"
        />
        <path
          d="M38 41v15"
          stroke="var(--text-primary)"
          strokeWidth="1.5"
          strokeLinecap="round"
        />
        <path
          d="M23 45.5c3-1 6.5-1 9.5 0M43.5 45.5c3-1 6.5-1 9.5 0"
          stroke="var(--border-strong)"
          strokeWidth="1.4"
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
      className="bookmark-ribbon pointer-events-none absolute top-0 right-3 z-10 h-6.5 w-3.5 drop-shadow-sm"
      aria-hidden="true"
    >
      <path d="M0 0h16v26l-8-5.5L0 26V0z" fill="var(--accent)" />
    </svg>
  );
}
