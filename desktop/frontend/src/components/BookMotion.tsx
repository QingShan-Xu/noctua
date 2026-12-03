import { useId, useState } from "react";

interface BookMarkEmblemProps {
  spinning?: boolean;
  className?: string;
}

/**
 * Noctua Brand Mark — Peeking Little Black Cat ("扒边小黑猫"):
 * Hand-drawn plump little black cat head peeking over a book ledge with two
 * chubby paws and big, round, sparkling kitten eyes.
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
        {/* Hand-drawn plump little black cat head peeking above the ledge */}
        <path
          d="M4.8 18.4C3.5 15 3.7 8.8 5 5.4 5.5 4.3 7.5 6.2 9.2 8.2q2.8-.7 5.6 0c1.7-2 3.7-3.9 4.2-2.8 1.3 3.4 1.5 9.6.2 13H4.8Z"
          fill="var(--cat-fur)"
          stroke="var(--cat-outline)"
          strokeWidth={1.5}
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        {/* Warm coral inner-ear accents */}
        <path d="M6.1 8.9 5.8 6.9l1.8 1.5Z" fill="#FCA5A5" fillOpacity={0.75} />
        <path d="M17.9 8.9l.3-2-1.8 1.5Z" fill="#FCA5A5" fillOpacity={0.75} />

        {/* Big adorable round cream-white eyes */}
        <circle cx="9.1" cy="13.6" r="2.4" fill="#FFFDF8" />
        <circle cx="14.9" cy="13.6" r="2.4" fill="#FFFDF8" />

        {/* Blinking / scanning round pupils + bubble catchlights */}
        <g className={spinning ? "owl-mark-pupils-scan" : "owl-mark-pupils-idle"}>
          <circle cx="9.3" cy="13.7" r="1.5" fill="#14151A" />
          <circle cx="14.7" cy="13.7" r="1.5" fill="#14151A" />
          <circle cx="9.85" cy="13.05" r="0.6" fill="#FFFFFF" />
          <circle cx="15.25" cy="13.05" r="0.6" fill="#FFFFFF" />
        </g>
      </g>

      {/* Hand-drawn book/window ledge */}
      <path
        d="M2.6 18.4h18.8"
        stroke="var(--cat-outline)"
        strokeWidth={1.65}
        strokeLinecap="round"
      />

      {/* Two chubby little black paws gripping the ledge */}
      <ellipse
        cx="6.7"
        cy="18.6"
        rx="2"
        ry="1.3"
        fill="var(--cat-fur)"
        stroke="var(--cat-outline)"
        strokeWidth={1.25}
      />
      <ellipse
        cx="17.3"
        cy="18.6"
        rx="2"
        ry="1.3"
        fill="var(--cat-fur)"
        stroke="var(--cat-outline)"
        strokeWidth={1.25}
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
 * Interactive Peeking Little Black Cat ("扒边小黑猫") atop the Login / Auth card:
 * - `idle`: grips card border with two 3-bean marshmallow paws, blinks & twitches ear under moon
 * - `reading`: tilts head curiously and tracks big round glossy pupils across email input
 * - `shy`: slides both chubby paws up from the card border to cover both eyes completely
 * - `peeking`: lowers right paw back onto the card border so one big cute eye peeks out
 * - `submitting`: taps paws & bobs happily while signing in
 */
export function InteractiveLoginOwl({ pose, gazeX = 0 }: InteractiveLoginOwlProps) {
  const [bounced, setBounced] = useState(false);
  const clipId = useId();

  const clampedX = Math.max(-1, Math.min(1, gazeX));
  const pupilDx = pose === "reading" ? clampedX * 3.1 : 0;
  const pupilDy = pose === "reading" ? 1.9 : pose === "peeking" ? 0.8 : 0;

  return (
    <div
      onClick={() => {
        setBounced(true);
        window.setTimeout(() => setBounced(false), 520);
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
        <defs>
          {/* Clips resting forearms cleanly right below the card lip (y=107.5) */}
          <clipPath id={clipId}>
            <rect x="0" y="-12" width="180" height="119.5" />
          </clipPath>
        </defs>

        {/* Crescent moon & midnight stars */}
        <g className="owl-moon-float">
          <path
            d="M148 13a9.5 9.5 0 1 0 9.5 13.4A7.8 7.8 0 0 1 148 13Z"
            fill="#F5B942"
            fillOpacity="0.92"
          />
        </g>
        <circle cx="37" cy="26" r="1.8" fill="var(--accent)" className="owl-star-1" />
        <path
          d="M49 15v4.4M46.8 17.2h4.4"
          stroke="#F5B942"
          strokeWidth="1.6"
          strokeLinecap="round"
          className="owl-star-2"
        />
        <circle cx="153" cy="43" r="1.5" fill="var(--accent)" className="owl-star-3" />

        <g clipPath={`url(#${clipId})`}>
          {/* Peeking Little Black Cat head + face */}
          <g
            className={`owl-guardian-body ${
              pose === "reading"
                ? "owl-pose-reading"
                : pose === "submitting"
                  ? "owl-pose-submitting"
                  : ""
            } ${bounced ? "owl-pose-hoot" : ""}`}
          >
            {/* Plump hand-drawn black cat head ("包子脸小黑猫") flush with card top at y=102 */}
            <path
              d="M48 102C40 84 41 50 48 29c2.5-5.5 12 4 21 14q21-4 42 0c9-10 18.5-19.5 21-14 7 21 8 55 0 73H48Z"
              fill="var(--cat-fur)"
              stroke="var(--cat-outline)"
              strokeWidth="2.2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />

            {/* Soft warm coral inner ears (right ear twitches periodically) */}
            <path
              d="M51.5 46.5c-1-6.5-1-11 .6-11.6 2-.2 7.8 5.2 11.4 9.8l-12 1.8Z"
              fill="#FCA5A5"
              fillOpacity="0.68"
            />
            <g className="cat-ear-twitch">
              <path
                d="M128.5 46.5c1-6.5 1-11-.6-11.6-2-.2-7.8 5.2-11.4 9.8l12 1.8Z"
                fill="#FCA5A5"
                fillOpacity="0.68"
              />
            </g>

            {/* Hand-drawn curved whiskers */}
            <path
              d="M31 77q6.5.5 12.5 2.2M32.5 85.5q6-.3 11.5-.8M149 77q-6.5.5-12.5 2.2M147.5 85.5q-6-.3-11.5-.8"
              stroke="var(--cat-outline)"
              strokeWidth="2"
              strokeLinecap="round"
            />

            {/* Big, round, super-cute luminous eyes (Luo-Xiaohei / Jiji inspired) */}
            <g className={pose === "idle" ? "owl-eyes-blink" : ""}>
              {/* Left eye (closes snugly behind left paw in `shy` and `peeking`) */}
              <g
                style={{
                  opacity: pose === "shy" || pose === "peeking" ? 0 : 1,
                  transition: "opacity 180ms ease",
                }}
              >
                <ellipse
                  cx="72"
                  cy="74"
                  rx="11.4"
                  ry="10.8"
                  fill="#FFFDF8"
                  stroke="#14151A"
                  strokeWidth="1.8"
                />
                <g
                  style={{
                    transform: `translate(${pupilDx.toFixed(2)}px, ${pupilDy.toFixed(2)}px)`,
                    transition: "transform 160ms cubic-bezier(0.22, 1, 0.36, 1)",
                  }}
                >
                  <circle cx="72.8" cy="74.3" r="7.7" fill="#14151A" />
                  <path
                    d="M67.8 77.6a5.5 5.5 0 0 0 10 0"
                    stroke="#F5B942"
                    strokeWidth="2"
                    strokeLinecap="round"
                    opacity="0.82"
                  />
                  <circle cx="75.5" cy="70.6" r="2.8" fill="#FFFFFF" />
                  <circle cx="69.6" cy="77.2" r="1.25" fill="#FFFFFF" />
                </g>
              </g>

              {/* Right eye (closes behind right paw in `shy`, pops wide open in `peeking`!) */}
              <g
                style={{
                  opacity: pose === "shy" ? 0 : 1,
                  transition: "opacity 180ms ease",
                }}
              >
                <ellipse
                  cx="108"
                  cy="74"
                  rx="11.4"
                  ry="10.8"
                  fill="#FFFDF8"
                  stroke="#14151A"
                  strokeWidth="1.8"
                />
                <g
                  style={{
                    transform: `translate(${pupilDx.toFixed(2)}px, ${pupilDy.toFixed(2)}px)`,
                    transition: "transform 160ms cubic-bezier(0.22, 1, 0.36, 1)",
                  }}
                >
                  <circle cx="107.2" cy="74.3" r="7.7" fill="#14151A" />
                  <path
                    d="M102.2 77.6a5.5 5.5 0 0 0 10 0"
                    stroke="#F5B942"
                    strokeWidth="2"
                    strokeLinecap="round"
                    opacity="0.82"
                  />
                  <circle cx="109.9" cy="70.6" r="2.8" fill="#FFFFFF" />
                  <circle cx="104" cy="77.2" r="1.25" fill="#FFFFFF" />
                </g>
              </g>
            </g>

            {/* Soft rosy cheek blush ovals */}
            <ellipse cx="55.5" cy="83.5" rx="4.8" ry="2.5" fill="#FDA4AF" fillOpacity="0.34" />
            <ellipse cx="124.5" cy="83.5" rx="4.8" ry="2.5" fill="#FDA4AF" fillOpacity="0.34" />

            {/* Tiny cute coral-pink nose & petite ω mouth */}
            <ellipse cx="90" cy="83" rx="2.6" ry="1.8" fill="#FCA5A5" />
            <path
              d="M84.8 87.2q2.6 2.8 5.2 0 2.6 2.8 5.2 0"
              stroke="#FCA5A5"
              strokeOpacity="0.82"
              strokeWidth="1.85"
              strokeLinecap="round"
            />
          </g>

          {/* Left Chubby 3-Toe Cat Paw (grips card lip at rest, lifts to cover left eye in shy/peeking) */}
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
              d="M47 109c0-9 5.5-14.5 15-14.5S77 100 77 109v22H47v-22Z"
              fill="var(--cat-fur)"
              stroke="var(--cat-paw-rim)"
              strokeWidth="2"
              strokeLinejoin="round"
            />
            {/* Three marshmallow toe-bean dividers */}
            <path
              d="M57 95.8v5.2M67 95.8v5.2"
              stroke="var(--cat-paw-rim)"
              strokeWidth="1.6"
              strokeLinecap="round"
            />
            {/* Soft pink paw pad visible when lifted */}
            <ellipse cx="62" cy="109" rx="5.2" ry="3.6" fill="#FCA5A5" fillOpacity="0.45" />
          </g>

          {/* Right Chubby 3-Toe Cat Paw (grips card lip at rest, covers right eye in shy, drops down to peek!) */}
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
              d="M103 109c0-9 5.5-14.5 15-14.5s15 5.5 15 14.5v22h-30v-22Z"
              fill="var(--cat-fur)"
              stroke="var(--cat-paw-rim)"
              strokeWidth="2"
              strokeLinejoin="round"
            />
            <path
              d="M113 95.8v5.2M123 95.8v5.2"
              stroke="var(--cat-paw-rim)"
              strokeWidth="1.6"
              strokeLinecap="round"
            />
            <ellipse cx="118" cy="109" rx="5.2" ry="3.6" fill="#FCA5A5" fillOpacity="0.45" />
          </g>
        </g>
      </svg>
    </div>
  );
}

/**
 * Hand-drawn editorial loading vignette: open hardcover desk book with two
 * staggered pages arcing over the spine while a peeking little black cat watches under the moon.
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

        {/* Peeking little black cat behind the left page watching pages turn */}
        <g className="owl-reader-nod">
          <path
            d="M30 40c-.8-5.5-.6-11.5.4-13.2 1-.4 3.4 1.8 4.8 3.2q3.8-.8 7.6 0c1.4-1.4 3.8-3.6 4.8-3.2 1 1.7 1.2 7.7.4 13.2H30Z"
            fill="var(--cat-fur)"
            stroke="var(--cat-outline)"
            strokeWidth="1.6"
            strokeLinejoin="round"
          />
          <circle cx="35.8" cy="34.2" r="2.6" fill="#FFFDF8" />
          <circle cx="42.2" cy="34.2" r="2.6" fill="#FFFDF8" />
          <circle cx="36.2" cy="34.3" r="1.6" fill="#14151A" />
          <circle cx="42.6" cy="34.3" r="1.6" fill="#14151A" />
          <circle cx="36.8" cy="33.6" r="0.65" fill="#FFFFFF" />
          <circle cx="43.2" cy="33.6" r="0.65" fill="#FFFFFF" />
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
        {/* Two tiny black paws gripping the top edge of the left page */}
        <ellipse cx="33" cy="39.2" rx="2.1" ry="1.3" fill="var(--cat-fur)" stroke="var(--cat-outline)" strokeWidth="1.2" />
        <ellipse cx="45" cy="39.6" rx="2.1" ry="1.3" fill="var(--cat-fur)" stroke="var(--cat-outline)" strokeWidth="1.2" />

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
        <circle cx="54" cy="24" r="1.6" fill="var(--accent)" className="mote-1" />
        <path
          d="M68 21v3.6M66.2 22.8h3.6"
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
 * A sleepy little black cat resting its chin & paws on a stack of books beside midnight tea.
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

        {/* Cozy sleepy little black cat peeking/dozing on top of the book stack */}
        <g className="owl-doze-breathe">
          <path
            d="M38 45c-1-6.8-.8-14.2.5-16.4 1.2-.5 4.2 2.4 6 4q4.5-1 9 0c1.8-1.6 4.8-4.5 6-4 1.3 2.2 1.5 9.6.5 16.4H38Z"
            fill="var(--cat-fur)"
            stroke="var(--cat-outline)"
            strokeWidth="1.7"
            strokeLinejoin="round"
          />
          {/* Peaceful curved sleeping eyes in warm cream */}
          <path
            d="M42.5 37.8q2.2 2.2 4.4 0M51.1 37.8q2.2 2.2 4.4 0"
            stroke="#FFFDF8"
            strokeWidth="1.8"
            strokeLinecap="round"
          />
          <ellipse cx="49" cy="40.6" rx="1.3" ry="0.9" fill="#FCA5A5" />
        </g>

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

        {/* Little black cat paws resting over the edge of the top book */}
        <ellipse cx="41.5" cy="45.2" rx="2.5" ry="1.5" fill="var(--cat-fur)" stroke="var(--cat-outline)" strokeWidth="1.3" />
        <ellipse cx="56.5" cy="45.2" rx="2.5" ry="1.5" fill="var(--cat-fur)" stroke="var(--cat-outline)" strokeWidth="1.3" />

        {/* Gently swinging swallowtail bookmark tassel */}
        <g className="tassel-pendulum">
          <path d="M44 57v19l-3-2.5L38 76V57Z" fill="var(--accent)" />
        </g>

        {/* Floating 'z' sleep note */}
        <text
          x="62"
          y="25"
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
 * Detective night-cat empty search/filter vignette:
 * Curious little black cat peeking over the book spines while a magnifying loupe patrols the shelf.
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

        {/* Curious little black cat peeking above the middle spine */}
        <g className="owl-reader-nod">
          <path
            d="M45.5 29c-.7-5-.6-10.5.4-12 1-.4 3.1 1.7 4.4 2.9q3.2-.6 6.4 0c1.3-1.2 3.4-3.3 4.4-2.9 1 1.5 1.1 7 .4 12h-16Z"
            fill="var(--cat-fur)"
            stroke="var(--cat-outline)"
            strokeWidth="1.6"
            strokeLinejoin="round"
          />
          <circle cx="50.6" cy="23.6" r="2.4" fill="#FFFDF8" />
          <circle cx="56.4" cy="23.6" r="2.4" fill="#FFFDF8" />
          <circle cx="50.9" cy="23.7" r="1.5" fill="#14151A" />
          <circle cx="56.7" cy="23.7" r="1.5" fill="#14151A" />
          <circle cx="51.5" cy="23.1" r="0.6" fill="#FFFFFF" />
          <circle cx="57.3" cy="23.1" r="0.6" fill="#FFFFFF" />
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
        {/* Tiny paws gripping top of middle spine */}
        <ellipse cx="48.5" cy="29.1" rx="2" ry="1.2" fill="var(--cat-fur)" stroke="var(--cat-outline)" strokeWidth="1.2" />
        <ellipse cx="58.5" cy="29.1" rx="2" ry="1.2" fill="var(--cat-fur)" stroke="var(--cat-outline)" strokeWidth="1.2" />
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
