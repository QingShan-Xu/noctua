interface IconProps {
  className?: string;
}

/**
 * 1. Compass: needle swings and settles when button/row is hovered.
 */
export function AnimCompassIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9.5" />
      <polygon
        points="15.8 8.2 13.7 13.7 8.2 15.8 10.3 10.3 15.8 8.2"
        className="svg-compass-needle"
      />
    </svg>
  );
}

/**
 * 2. Bookmark: ribbon body stretches gently while inner star spins.
 */
export function AnimBookmarkIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <path
        d="M6.5 4.5A2 2 0 0 1 8.5 2.5h7a2 2 0 0 1 2 2V21l-5.5-3.6L6.5 21V4.5Z"
        className="svg-bookmark-body"
      />
      <path
        d="M12 8.2v4.8M9.6 10.6h4.8"
        strokeWidth={1.7}
        className="svg-bookmark-star"
      />
    </svg>
  );
}

/**
 * 3. History Clock: hand sweeps backwards as the outer arrow nudges.
 */
export function AnimHistoryClockIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <g className="svg-clock-arc">
        <path d="M3.5 12a8.5 8.5 0 1 0 2.5-6L3.5 8.5" />
        <path d="M3.5 4v4.5H8" />
      </g>
      <path d="M12 7.5V12l3 1.8" className="svg-clock-hand" />
    </svg>
  );
}

/**
 * 4. Bookshelf: leaning book tips upright against neighbors.
 */
export function AnimBookshelfIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <path d="M4 5v14.5M8.2 5v14.5M12 6.5v13" />
      <path d="M15.2 6l4.2 13" className="svg-book-lean" />
      <path d="M2.5 19.5h19" />
    </svg>
  );
}

/**
 * 5. Magnifying Loupe: shifts curiosly side to side on hover/focus.
 */
export function AnimLoupeIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <g className="svg-loupe">
        <circle cx="10.8" cy="10.8" r="6.8" />
        <path d="M16 16l4.5 4.5" />
      </g>
    </svg>
  );
}

/**
 * 6. Download to Book: arrow drops softly into open book cradle.
 */
export function AnimDownloadBookIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <g className="svg-dl-arrow">
        <path d="M12 3.5v9" />
        <path d="M8.5 9.5 12 13l3.5-3.5" />
      </g>
      <path
        d="M4 15.5v3A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5v-3"
        className="svg-dl-book"
      />
    </svg>
  );
}

/**
 * 7. Origami Paper Plane: glides upward-right leaving wind trails.
 */
export function AnimPaperPlaneIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <path
        d="M3.5 19.5c2-1.8 4-3.4 6-4.5"
        pathLength={100}
        className="svg-plane-trail"
      />
      <g className="svg-plane">
        <path d="M21 3 10 14" />
        <path d="M21 3 14.5 20.5 10 14 3.5 9.5 21 3Z" />
      </g>
    </svg>
  );
}

/**
 * 8. Quill & Ink Sparkle: nib scribbles while star twinkles.
 */
export function AnimQuillIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <g className="svg-quill">
        <path d="M20.2 3.8a4.2 4.2 0 0 0-5.9 0L5.5 12.6 4 20l7.4-1.5 8.8-8.8a4.2 4.2 0 0 0 0-5.9Z" />
        <path d="M13 6l5 5" />
      </g>
      <path
        d="M6.5 4.5v3M5 6h3"
        strokeWidth={1.7}
        className="svg-twinkle"
      />
    </svg>
  );
}

/**
 * 9. Queue Stack: staggered wave bars on hover or when transfers run.
 */
export function AnimQueueStackIcon({
  running = false,
  className = "h-4 w-4",
}: IconProps & { running?: boolean }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={`${className} ${running ? "svg-queue-running" : ""}`}
      aria-hidden="true"
    >
      <path d="M5 7h14" className="svg-queue-1" />
      <path d="M5 12h11" className="svg-queue-2" />
      <path d="M5 17h14" className="svg-queue-3" />
    </svg>
  );
}

/**
 * 10. Sun / Moon Theme Toggle: rocking crescent moon or rotating sun rays.
 */
export function AnimSunMoonIcon({
  scheme,
  className = "h-4 w-4",
}: IconProps & { scheme: "paper" | "graphite" }) {
  if (scheme === "paper") {
    return (
      <svg
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={1.9}
        strokeLinecap="round"
        strokeLinejoin="round"
        className={className}
        aria-hidden="true"
      >
        <path
          d="M20.4 14.5A8.5 8.5 0 1 1 9.5 3.6a6.7 6.7 0 0 0 10.9 10.9Z"
          className="svg-moon"
        />
      </svg>
    );
  }
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="4" />
      <g className="svg-sun-rays">
        <path d="M12 2.5v2M12 19.5v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2.5 12h2M19.5 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
      </g>
    </svg>
  );
}

/**
 * 11. Settings Gear: smooth 60-degree spring ratchet on hover.
 */
export function AnimSettingsGearIcon({ className = "h-4 w-4" }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      <g className="svg-gear">
        <circle cx="12" cy="12" r="3" />
        <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.85 1 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
      </g>
    </svg>
  );
}

/**
 * 12. Globe Orbit: meridian spins smoothly on hover or while mirror probing.
 */
export function AnimGlobeOrbitIcon({
  probing = false,
  className = "h-4 w-4",
}: IconProps & { probing?: boolean }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={`${className} ${probing ? "svg-globe-probing" : ""}`}
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9" />
      <path d="M3.5 12h17" />
      <ellipse cx="12" cy="12" rx="4" ry="9" className="svg-globe-ring" />
    </svg>
  );
}
