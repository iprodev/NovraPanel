// SPDX-License-Identifier: AGPL-3.0-or-later
// Numbers, amounts and dates, as each language writes them: Persian
// digits, words for units and the Persian calendar in Persian.

import type { Lang } from "./i18n";

const locale = (lang: Lang) => (lang === "fa" ? "fa-IR" : "en-GB");

export function number(lang: Lang, n: number, digits = 0): string {
  return new Intl.NumberFormat(locale(lang), { maximumFractionDigits: digits, minimumFractionDigits: digits }).format(n);
}

// plain is a number as it is typed: no grouping, no trailing zeros.
export function plain(lang: Lang, n: number, digits = 0): string {
  return new Intl.NumberFormat(locale(lang), { maximumFractionDigits: digits, useGrouping: false }).format(n);
}

const units: Record<Lang, string[]> = {
  en: ["B", "kB", "MB", "GB", "TB", "PB"],
  fa: ["بایت", "کیلوبایت", "مگابایت", "گیگابایت", "ترابایت", "پتابایت"],
};

// scale is an amount in its unit: powers of 1000, as servers count it.
function scale(n: number): [number, number] {
  let i = 0;
  let v = n;
  while (v >= 1000 && i < 5) {
    v /= 1000;
    i++;
  }
  return [v, i];
}

function amount(lang: Lang, v: number, i: number): string {
  const digits = i === 0 ? 0 : v < 10 ? 2 : v < 100 ? 1 : 0;
  return new Intl.NumberFormat(locale(lang), { maximumFractionDigits: digits }).format(v);
}

// bytes is an amount with its unit: 8.2 GB, ۸٫۲ گیگابایت.
export function bytes(lang: Lang, n: number): string {
  const [v, i] = scale(n);
  return `${amount(lang, v, i)} ${units[lang][i]}`;
}

// pair is so much of so much, the unit said once where it is the same:
// "38 of 100 GB", "500 MB of 100 GB".
export function pair(lang: Lang, used: number, of: number, word: string): string {
  const [u, ui] = scale(used);
  const [o, oi] = scale(of);
  const first = ui === oi ? amount(lang, u, ui) : `${amount(lang, u, ui)} ${units[lang][ui]}`;
  return `${first} ${word} ${amount(lang, o, oi)} ${units[lang][oi]}`;
}

// rate is an amount a second.
export function rate(lang: Lang, n: number): string {
  return lang === "fa" ? `${bytes(lang, n)} در ثانیه` : `${bytes(lang, n)}/s`;
}

export function date(lang: Lang, iso: string | Date): string {
  return new Intl.DateTimeFormat(locale(lang), { year: "numeric", month: "long", day: "numeric" }).format(new Date(iso));
}

// dayMonth is a day of this year or the next, without the year: ۱۲ دی.
export function dayMonth(lang: Lang, d: Date): string {
  const sameYear = Math.abs(d.getTime() - Date.now()) < 300 * 86400000;
  return new Intl.DateTimeFormat(locale(lang), sameYear ? { month: "long", day: "numeric" } : { year: "numeric", month: "long", day: "numeric" }).format(d);
}

export function time(lang: Lang, d: Date): string {
  return new Intl.DateTimeFormat(locale(lang), { hour: "2-digit", minute: "2-digit" }).format(d);
}

// daysLeft is how many days are left until iso, a part of one counted as
// one: 7 days given a moment ago are 7 left. Below zero, it has passed.
export function daysLeft(iso: string, now = Date.now()): number {
  const ms = new Date(iso).getTime() - now;
  return ms <= 0 ? -1 : Math.ceil(ms / 86400000);
}

export function digitsInput(s: string): string {
  return s.replace(/[۰-۹]/g, (d) => String("۰۱۲۳۴۵۶۷۸۹".indexOf(d))).replace(/[٠-٩]/g, (d) => String("٠١٢٣٤٥٦٧٨٩".indexOf(d)));
}

// parseNumber reads a number as typed in either language's digits; empty
// is null, what is not a number NaN.
export function parseNumber(s: string): number | null {
  const t = digitsInput(s).replace(/[٫,]/g, ".").replace(/[٬\s]/g, "");
  if (t === "") return null;
  if (!/^\d*\.?\d*$/.test(t) || t === ".") return NaN;
  return parseFloat(t);
}

// quotaInput reads what is typed for a quota: a number alone is GB.
export function quotaInput(s: string): string {
  const t = digitsInput(s).trim().replace(/\s+/g, "");
  if (t === "") return "";
  return /^\d+(\.\d+)?$/.test(t) ? `${t}GB` : t;
}

// uptime is how long something has run, in its two largest units.
export function uptime(seconds: number): { d: number; h: number; m: number } {
  return { d: Math.floor(seconds / 86400), h: Math.floor((seconds % 86400) / 3600), m: Math.floor((seconds % 3600) / 60) };
}
