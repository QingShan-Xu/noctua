import { type RefObject, useEffect, useLayoutEffect, useState } from "react";
import { motion } from "motion/react";
import { DESKTOP_EASE } from "../lib/motion";
import { BookCover } from "./BookCard";

export interface RectBox {
  left: number;
  top: number;
  width: number;
  height: number;
}

export interface CoverFlightState {
  id: number;
  direction: "open" | "close";
  coverKey: string;
  coverSrc?: string;
  title: string;
  authors?: string[];
  fromRect: RectBox;
  toRect?: RectBox;
  duration: number;
}

export function measureCoverRect(
  attr: "data-shelf-cover" | "data-drawer-cover",
  coverKey: string,
): RectBox | null {
  if (typeof document === "undefined" || !coverKey) return null;
  const selector = `[${attr}="${CSS.escape(coverKey)}"]`;
  const el = document.querySelector(selector);
  if (!el) return null;
  const rect = el.getBoundingClientRect();
  if (rect.width <= 0 || rect.height <= 0) return null;
  if (
    rect.bottom <= 48 ||
    rect.top >= window.innerHeight ||
    rect.right <= 0 ||
    rect.left >= window.innerWidth
  ) {
    return null;
  }
  return {
    left: rect.left,
    top: rect.top,
    width: rect.width,
    height: rect.height,
  };
}

interface CoverFlightOverlayProps {
  flight: CoverFlightState | null;
  flightElRef: RefObject<HTMLDivElement | null>;
  onComplete: (flightId: number) => void;
}

export function CoverFlightOverlay({
  flight,
  flightElRef,
  onComplete,
}: CoverFlightOverlayProps) {
  const [measured, setMeasured] = useState<{ id: number; rect: RectBox } | null>(
    null,
  );

  useLayoutEffect(() => {
    if (!flight) {
      setMeasured(null);
      return;
    }
    if (flight.toRect) {
      setMeasured({ id: flight.id, rect: flight.toRect });
      return;
    }
    const target = measureCoverRect("data-drawer-cover", flight.coverKey);
    if (!target) {
      onComplete(flight.id);
      return;
    }
    setMeasured({ id: flight.id, rect: target });
  }, [flight, onComplete]);

  useEffect(() => {
    if (!flight) return;
    const timer = setTimeout(() => {
      onComplete(flight.id);
    }, Math.round(flight.duration * 1000) + 160);
    return () => clearTimeout(timer);
  }, [flight, onComplete]);

  if (!flight) return null;

  const toRect =
    flight.toRect ?? (measured?.id === flight.id ? measured.rect : null);
  if (!toRect) return null;

  const dx = flight.fromRect.left - toRect.left;
  const dy = flight.fromRect.top - toRect.top;
  const sx = flight.fromRect.width / toRect.width;
  const sy = flight.fromRect.height / toRect.height;

  return (
    <div className="pointer-events-none fixed inset-0 z-50">
      <motion.div
        key={flight.id}
        ref={flightElRef}
        data-cover-flight-id={flight.id}
        style={{
          position: "fixed",
          left: toRect.left,
          top: toRect.top,
          width: toRect.width,
          height: toRect.height,
          transformOrigin: "top left",
          willChange: "transform",
        }}
        initial={{
          x: dx,
          y: dy,
          scaleX: sx,
          scaleY: sy,
          opacity: 1,
        }}
        animate={{
          x: 0,
          y: 0,
          scaleX: 1,
          scaleY: 1,
          opacity: 1,
        }}
        transition={{
          duration: flight.duration,
          ease: DESKTOP_EASE,
        }}
        onAnimationComplete={() => onComplete(flight.id)}
      >
        <BookCover
          eager
          src={flight.coverSrc}
          title={flight.title}
          authors={flight.authors}
          className="h-full w-full shadow-2xl"
        />
      </motion.div>
    </div>
  );
}
