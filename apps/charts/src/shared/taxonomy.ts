export const ChartKinds = ["popular", "recommended", "newest", "rating"] as const;
export const Channels = ["publish", "webnovel"] as const;
export const Regions = ["cn", "tw", "jp", "global"] as const;
export const StandardCategories = [
  "文学",
  "小说",
  "科幻",
  "悬疑",
  "历史",
  "社科",
  "哲学",
  "技术",
  "设计",
  "玄幻",
  "仙侠",
  "都市",
  "轻小说",
] as const;
export const chartNames = { popular: "热门", recommended: "推荐", newest: "新书", rating: "口碑" };
export const isChart = (s: unknown): s is (typeof ChartKinds)[number] => ChartKinds.some((c) => c === s);
export function inferCategory(label: string) {
  for (const category of [...StandardCategories.slice(2), "文学", "小说"]) {
    if (label.includes(category)) return category;
  }
  if (/奇幻|ファンタジー|fantasy/i.test(label)) return "玄幻";
  if (/推理|惊悚|mystery/i.test(label)) return "悬疑";
  if (/计算机|编程|科学|programming/i.test(label)) return "技术";
  if (/社会|经济|心理|政治/.test(label)) return "社科";
  if (/fiction/i.test(label)) return "小说";
  return "";
}
