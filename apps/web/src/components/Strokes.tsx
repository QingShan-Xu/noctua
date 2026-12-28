import type { CSSProperties } from "react"
import { inkKeys, inks, strokeKeys, strokes, type Ink, type Stroke } from "../lib/optics"

function wave(hex: string, vertical: boolean) {
  const size = vertical ? 'width="6" height="12"' : 'width="12" height="6"'
  const path = vertical ? "M3 0q4 3 0 6t0 6" : "M0 3q3 -4 6 0t6 0"
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" ${size}><path fill="none" stroke="${hex}" stroke-width="1.65" d="${path}"/></svg>`
  return `url("data:image/svg+xml,${encodeURIComponent(svg)}")`
}

export function strokeStyle(color: Ink, mode: Stroke) {
  const hex = inks[color].hex
  return {
    "--mark": hex,
    ...(mode === "wave" && { "--wave": wave(hex, false), "--wave-vertical": wave(hex, true) }),
  } as CSSProperties
}

export function StrokePicker({
  value,
  pick,
}: {
  value?: { color: Ink; mode: Stroke }
  pick: (color: Ink, mode: Stroke) => void
}) {
  return (
    <div className="stroke-picker" role="group" aria-label="笔触与颜色">
      {strokeKeys.map((mode) => (
        <div className="stroke-row" key={mode}>
          <span>{strokes[mode]}</span>
          {inkKeys.map((color) => {
            const label = strokes[mode] + " · " + inks[color].name
            return (
              <button
                key={color}
                type="button"
                aria-label={label}
                title={label}
                style={strokeStyle(color, mode)}
                aria-pressed={value && value.color === color && value.mode === mode}
                onClick={() => pick(color, mode)}
              >
                <i data-stroke={mode} />
              </button>
            )
          })}
        </div>
      ))}
    </div>
  )
}
