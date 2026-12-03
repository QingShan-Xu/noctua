export const DESKTOP_EASE: [number, number, number, number] = [0.32, 0.72, 0, 1];

export const PILL_SPRING = {
  type: "spring" as const,
  stiffness: 520,
  damping: 36,
  mass: 0.75,
};

export const COVER_FLIGHT_POINTER = {
  duration: 0.28,
  ease: DESKTOP_EASE,
};

export const COVER_FLIGHT_KEYBOARD = {
  duration: 0.2,
  ease: DESKTOP_EASE,
};

export function bookCoverLayoutId(kind: "online" | "local", key: string): string {
  return `book-cover-${kind}-${key}`;
}
