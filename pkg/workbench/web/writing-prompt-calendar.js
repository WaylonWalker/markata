(function (global) {
  'use strict';
/**
 * Pure calendar context and natural temporal language for prompt synthesis.
 *
 * Everything here derives from an injected Date (local device time, matching
 * the existing prompt ranking convention) so generation stays deterministic,
 * offline-capable, and testable. No network, no AI, no runtime state.
 */

const MONTH_NAMES = Object.freeze([
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
]);

// Approximate astronomical season anchors, preserving the existing prompt
// ranking intent (Mar 20, Jun 20, Sep 22, Dec 21).
const SEASON_STARTS = Object.freeze([
  { month: 2, day: 20, name: 'spring' },
  { month: 5, day: 20, name: 'summer' },
  { month: 8, day: 22, name: 'fall' },
  { month: 11, day: 21, name: 'winter' },
]);

const DAY_MS = 86400000;

function dayNumber(year, month, date) {
  return Math.round(Date.UTC(year, month, date) / DAY_MS);
}

function capitalize(value) {
  return value ? value.charAt(0).toUpperCase() + value.slice(1) : value;
}

function seasonLabel(name, year) {
  return `${capitalize(name)} ${year}`;
}

function monthDayLabel(year, month, date) {
  return `${MONTH_NAMES[month]} ${date}`;
}

/**
 * Compact range label that stays readable across month and year crossings:
 * `September 14–20`, `September 28 – October 4`,
 * `December 29, 2026 – January 3, 2027`.
 */
function dateRangeLabel(start, end) {
  const sameMonth = start.getFullYear() === end.getFullYear() && start.getMonth() === end.getMonth();
  if (sameMonth) return `${MONTH_NAMES[start.getMonth()]} ${start.getDate()}–${end.getDate()}`;
  const left = monthDayLabel(start.getFullYear(), start.getMonth(), start.getDate());
  const right = monthDayLabel(end.getFullYear(), end.getMonth(), end.getDate());
  if (start.getFullYear() === end.getFullYear()) return `${left} – ${right}`;
  return `${left}, ${start.getFullYear()} – ${right}, ${end.getFullYear()}`;
}

function mondayOf(date) {
  const shifted = new Date(date.getFullYear(), date.getMonth(), date.getDate());
  shifted.setDate(shifted.getDate() - ((shifted.getDay() + 6) % 7));
  return shifted;
}

/**
 * Describe the exact temporal situation around `now`. Weeks run Monday to
 * Sunday; seasons follow the long-standing prompt anchors.
 */
function resolveCalendarContext(value = new Date()) {
  const now = value instanceof Date ? value : new Date(value);
  const year = now.getFullYear();
  const month = now.getMonth();
  const date = now.getDate();
  const hour = now.getHours();
  const weekday = now.getDay();
  const lastDayOfMonth = new Date(year, month + 1, 0).getDate();
  const today = dayNumber(year, month, date);

  const quarter = Math.floor(month / 3);
  const quarterStart = new Date(year, quarter * 3, 1);
  const quarterEnd = new Date(year, quarter * 3 + 3, 0);
  const nextQuarter = (quarter + 1) % 4;
  const nextQuarterYear = quarter === 3 ? year + 1 : year;

  const yearEnd = new Date(year, 11, 31);

  const seasonIndex = (() => {
    let current = 3;
    for (let index = 0; index < SEASON_STARTS.length; index++) {
      const start = SEASON_STARTS[index];
      if (month > start.month || (month === start.month && date >= start.day)) current = index;
    }
    return current;
  })();
  const season = SEASON_STARTS[seasonIndex].name;
  const previousSeason = SEASON_STARTS[(seasonIndex + 3) % 4].name;
  const nextSeason = SEASON_STARTS[(seasonIndex + 1) % 4].name;
  const nextStart = SEASON_STARTS[(seasonIndex + 1) % 4];
  const nextChangeThisYear = nextStart.month > month || (nextStart.month === month && nextStart.day >= date);
  const nextChangeYear = nextChangeThisYear ? year : year + 1;
  const nextChange = new Date(nextChangeYear, nextStart.month, nextStart.day);
  const daysUntilSeasonChange = Math.max(0, dayNumber(nextChange.getFullYear(), nextChange.getMonth(), nextChange.getDate()) - today);
  const seasonBeginning = SEASON_STARTS[seasonIndex];
  const startedThisYear = month > seasonBeginning.month || (month === seasonBeginning.month && date >= seasonBeginning.day);
  const seasonStart = new Date(startedThisYear ? year : year - 1, seasonBeginning.month, seasonBeginning.day);
  const daysSinceSeasonChange = Math.max(0, today - dayNumber(seasonStart.getFullYear(), seasonStart.getMonth(), seasonStart.getDate()));

  const weekStart = mondayOf(now);
  const weekEnd = new Date(weekStart.getFullYear(), weekStart.getMonth(), weekStart.getDate() + 6);
  const previousWeekStart = new Date(weekStart.getFullYear(), weekStart.getMonth(), weekStart.getDate() - 7);
  const previousWeekEnd = new Date(weekStart.getFullYear(), weekStart.getMonth(), weekStart.getDate() - 1);

  return Object.freeze({
    now,
    year,
    yearLabel: String(year),
    nextYear: year + 1,
    daysUntilYearEnd: Math.max(0, dayNumber(year, 11, 31) - today),
    daysSinceYearStart: Math.max(0, today - dayNumber(year, 0, 1)),
    month,
    monthName: MONTH_NAMES[month],
    monthLabel: `${MONTH_NAMES[month]} ${year}`,
    previousMonthName: MONTH_NAMES[(month + 11) % 12],
    nextMonthName: MONTH_NAMES[(month + 1) % 12],
    nextMonthLabel: month === 11 ? `January ${year + 1}` : `${MONTH_NAMES[month + 1]} ${year}`,
    dayOfMonth: date,
    daysUntilMonthEnd: Math.max(0, lastDayOfMonth - date),
    daysIntoMonth: Math.max(0, date - 1),
    quarter: `Q${quarter + 1}`,
    quarterLabel: `Q${quarter + 1} ${year}`,
    nextQuarter: `Q${nextQuarter + 1}`,
    nextQuarterLabel: `Q${nextQuarter + 1} ${nextQuarterYear}`,
    quarterStart,
    quarterEnd,
    daysIntoQuarter: Math.max(0, today - dayNumber(quarterStart.getFullYear(), quarterStart.getMonth(), quarterStart.getDate())),
    daysUntilQuarterEnd: Math.max(0, dayNumber(quarterEnd.getFullYear(), quarterEnd.getMonth(), quarterEnd.getDate()) - today),
    season,
    seasonName: season,
    seasonLabel: seasonLabel(season, year),
    previousSeason,
    previousSeasonLabel: seasonLabel(previousSeason, startedThisYear ? year : year - 1),
    nextSeason,
    nextSeasonLabel: seasonLabel(nextSeason, nextChangeYear),
    seasonStart,
    nextSeasonChange: nextChange,
    daysUntilSeasonChange,
    daysSinceSeasonChange,
    weekStart,
    weekEnd,
    weekLabel: dateRangeLabel(weekStart, weekEnd),
    previousWeekStart,
    previousWeekEnd,
    previousWeekLabel: dateRangeLabel(previousWeekStart, previousWeekEnd),
    weekday,
    hour,
    yearEnd,
  });
}

function pluralize(count, singular) {
  return `${count} ${singular}${count === 1 ? '' : 's'}`;
}

/** Forward-looking countdowns: `tomorrow`, `in 2 days`, `next week`, … */
function daysUntilText(count) {
  const days = Math.max(0, Math.round(count));
  if (days <= 0) return 'today';
  if (days === 1) return 'tomorrow';
  if (days <= 6) return `in ${pluralize(days, 'day')}`;
  if (days === 7) return 'next week';
  if (days <= 13) return `in ${pluralize(days, 'day')}`;
  if (days <= 17) return 'in a couple of weeks';
  if (days <= 26) return 'in about three weeks';
  if (days <= 34) return 'in a few weeks';
  if (days <= 70) return 'in about a month';
  return 'in a few months';
}

/** Backward-looking distances: `yesterday`, `4 days ago`, `last week`, … */
function daysAgoText(count) {
  const days = Math.max(0, Math.round(count));
  if (days <= 0) return 'today';
  if (days === 1) return 'yesterday';
  if (days <= 6) return `${pluralize(days, 'day')} ago`;
  if (days === 7) return 'last week';
  if (days <= 13) return `${pluralize(days, 'day')} ago`;
  if (days <= 17) return 'a couple of weeks ago';
  if (days <= 26) return 'about three weeks ago';
  if (days <= 34) return 'a few weeks ago';
  if (days <= 70) return 'about a month ago';
  return 'a few months ago';
}
  global.MarkataPromptCalendar = Object.freeze({
    MONTH_NAMES, seasonLabel, dateRangeLabel, resolveCalendarContext, daysUntilText, daysAgoText,
  });
})(typeof window !== 'undefined' ? window : globalThis);
