// SPDX-License-Identifier: AGPL-3.0-or-later
// Numbers, amounts and dates, as each language writes them: Persian
// digits and the Persian calendar in Persian.

import type { Lang } from "./i18n";

const locale = (lang: Lang) => (lang === "fa" ? "fa-IR" : "en-GB");

export function number(lang: Lang, n: number, digits = 0): string {
  return new Intl.NumberFormat(locale(lang), { maximumFractionDigits: digits, minimumFractionDigits: digits }).format(n);
}

// bytes is an amount as the server counts it, in powers of 1000.
export function bytes(lang: Lang, n: number): string {
  const units = ["B", "kB", "MB", "GB", "TB", "PB"];
  let i = 0;
  let v = n;
  while (v >= 1000 && i < units.length - 1) {
    v /= 1000;
    i++;
  }
  const digits = i === 0 ? 0 : v < 10 ? 2 : v < 100 ? 1 : 0;
  // 20 GB, not 20.0 GB; 8.2 GB, not 8.20 GB.
  const text = new Intl.NumberFormat(lang === "fa" ? "fa-IR" : "en-GB", { maximumFractionDigits: digits }).format(v);
  return `${text} ${units[i]}`;
}

export function date(lang: Lang, iso: string): string {
  return new Intl.DateTimeFormat(locale(lang), { year: "numeric", month: "long", day: "numeric" }).format(new Date(iso));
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

// quotaInput reads what is typed for a quota: a number alone is GB.
export function quotaInput(s: string): string {
  const t = s.trim().replace(/[۰-۹]/g, (d) => String("۰۱۲۳۴۵۶۷۸۹".indexOf(d))).replace(/\s+/g, "");
  if (t === "") return "";
  return /^\d+(\.\d+)?$/.test(t) ? `${t}GB` : t;
}

export function digitsInput(s: string): string {
  return s.replace(/[۰-۹]/g, (d) => String("۰۱۲۳۴۵۶۷۸۹".indexOf(d))).replace(/[٠-٩]/g, (d) => String("٠١٢٣٤٥٦٧٨٩".indexOf(d)));
}
