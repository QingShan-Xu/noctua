import { apple, douban, openlibrary, weread } from "./catalogs";
import { ituring, nyt, syosetu } from "./services";
import { booksTW, dangdang, jjwxc, pragmatic, qidian } from "./html";
import { fanqie, goodreads } from "./embedded";
export const adapters = [
  weread,
  apple,
  openlibrary,
  douban,
  qidian,
  jjwxc,
  dangdang,
  syosetu,
  goodreads,
  ituring,
  pragmatic,
  nyt,
  booksTW,
  fanqie,
];
export const builtin = (id: string) => adapters.find((s) => s.id === id);
