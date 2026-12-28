import type { CSSProperties } from "react"

// IDs are saved in IndexedDB. Palette order can change without reinterpreting old preferences.
export const papers = [
  {
    id: 0,
    key: "pure_paper",
    name: "晴空纸",
    en: "Pure Paper",
    bg: "#FDFDFB",
    ink: "#1A1A1A",
    sub: "#717175",
  },
  {
    id: 1,
    key: "soft_ivory",
    name: "象牙纸",
    en: "Soft Ivory",
    bg: "#F5F1E8",
    ink: "#23201B",
    sub: "#717175",
  },
  {
    id: 4,
    key: "sage_mist",
    name: "松烟绿",
    en: "Sage Mist",
    bg: "#E3F0E3",
    ink: "#1E2A20",
    sub: "#4A5E4E",
  },
  {
    id: 2,
    key: "quiet_slate",
    name: "静谧灰",
    en: "Quiet Slate",
    bg: "#252629",
    ink: "#CFCFD4",
    sub: "#A4A4AA",
  },
  {
    id: 3,
    key: "true_night",
    name: "深邃黑",
    en: "True Night",
    bg: "#000000",
    ink: "#C4C4C8",
    sub: "#A4A4AA",
  },
]
export const cardPapers = papers.filter((p) => ["pure_paper", "sage_mist", "true_night"].includes(p.key))
export const surface = (id: number) => papers.find((p) => p.id === id) ?? papers[0]
export function paperProps(id: number) {
  const p = surface(id)
  return {
    "data-paper": p.id,
    "data-surface": p.key,
    style: { "--paper": p.bg, "--print": p.ink, "--sub": p.sub } as CSSProperties,
  }
}

export const inks = {
  amber: { name: "琥珀", hex: "#E7B84D" },
  coral: { name: "珊瑚", hex: "#DE887B" },
  sage: { name: "松绿", hex: "#78AD90" },
  sky: { name: "雾蓝", hex: "#7DA8D6" },
  plum: { name: "暮紫", hex: "#AD8CBE" },
}
export const strokes = {
  multiply: "马克笔底色",
  underline: "实线下划线",
  wave: "波浪线",
}
export type Ink = keyof typeof inks
export type Stroke = keyof typeof strokes
export const inkKeys = Object.keys(inks) as Ink[]
export const strokeKeys = Object.keys(strokes) as Stroke[]
export function annotationStyle(color?: string, mode?: string): { color: Ink; mode: Stroke } {
  return {
    color: inkKeys.find((key) => key === color) ?? (color === "rose" ? "coral" : "amber"),
    mode: strokeKeys.find((key) => key === mode) ?? "multiply",
  }
}
