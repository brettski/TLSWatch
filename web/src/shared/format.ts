// SPDX-License-Identifier: AGPL-3.0-only

import type { Name } from "./result";

const dateFormat = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});

/** For example "6 January 2027". */
export function formatDate(date: Date): string {
  return dateFormat.format(date);
}

/** Whole days from one time to a later one, rounded up. */
export function daysBetween(from: Date, to: Date): number {
  return Math.ceil((to.getTime() - from.getTime()) / 86_400_000);
}

/** For example "1 day" or "9 days". */
export function formatDays(days: number): string {
  return days === 1 ? "1 day" : `${days} days`;
}

/** For example "a, b and c". */
export function joinWords(words: readonly string[]): string {
  return words.length < 2
    ? words.join("")
    : `${words.slice(0, -1).join(", ")} and ${words.at(-1)}`;
}

/** The organization, unless the common name repeats it, and the common name. */
export function formatName(name: Name): string {
  return name.common_name.startsWith(name.organization)
    ? name.common_name
    : `${name.organization} ${name.common_name}`.trim();
}
