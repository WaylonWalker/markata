(function (global) {
  'use strict';
  const { resolveCalendarContext } = global.MarkataPromptCalendar;
  const { enumerateFamilyVariants, familyVariantId, PROMPT_FAMILIES } = global.MarkataPromptFamilies;
/**
 * Local writing prompt library, discovery, contextual ranking, and history.
 *
 * Prompts remain ordinary Markdown. `#prompt` is the durable semantic marker;
 * `!!! prompt` is only the preferred presentation inserted by the UI.
 * Ranking is deterministic and offline. Browser history stores selected
 * prompt questions only; it never reads or writes a draft.
 */


const p = (id, text, options = {}) => Object.freeze({
  id,
  text,
  topics: options.topics || [],
  directions: options.directions || ['timeless'],
  cadence: options.cadence || 'evergreen',
  repeatable: options.repeatable ?? false,
  time: options.time || [],
  base: options.base ?? 1,
});

const PROMPT_LIBRARY = Object.freeze([
  p('greatest-week', 'What was the greatest thing that happened to you this week?', { topics: ['weekly', 'positive', 'memory'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'], base: 1.4 }),
  p('remember-today', 'What happened today that you want to remember?', { topics: ['daily', 'memory'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'], base: 1.35 }),
  p('today-surprise', 'What surprised you today?', { topics: ['daily', 'memory'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'] }),
  p('today-smile', 'What made you smile today?', { topics: ['daily', 'positive'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'] }),
  p('today-learned', 'What did you learn today?', { topics: ['daily', 'learning'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'] }),
  p('today-made', 'What did you make, fix, or improve today?', { topics: ['daily', 'making'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'] }),
  p('today-hard', 'What was harder than it needed to be today?', { topics: ['daily', 'struggle'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'] }),
  p('today-easy', 'What felt easier today than it used to?', { topics: ['daily', 'change'], directions: ['back', 'compare'], cadence: 'daily', repeatable: true }),
  p('today-conversation', 'What conversation from today is still on your mind?', { topics: ['daily', 'people'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'] }),
  p('today-ordinary', 'What ordinary moment from today would be worth remembering?', { topics: ['daily', 'tiny-things', 'memory'], directions: ['back'], cadence: 'daily', repeatable: true, time: ['evening'] }),
  p('today-looking-forward', 'What are you looking forward to today?', { topics: ['daily', 'future'], directions: ['forward'], cadence: 'daily', repeatable: true, time: ['morning'] }),
  p('today-worthwhile', 'What would make today feel worthwhile?', { topics: ['daily', 'future'], directions: ['forward'], cadence: 'daily', repeatable: true, time: ['morning'] }),
  p('today-one-thing', 'What is the one thing you most want to make progress on today?', { topics: ['daily', 'future', 'making'], directions: ['forward'], cadence: 'daily', repeatable: true, time: ['morning'] }),
  p('today-kindness', 'Who could you make today a little better for?', { topics: ['daily', 'people'], directions: ['forward'], cadence: 'daily', repeatable: true, time: ['morning'] }),
  p('week-proud', 'What are you proud of from this week?', { topics: ['weekly', 'positive'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-learned', 'What did this week teach you?', { topics: ['weekly', 'learning'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-unexpected', 'What happened this week that you did not expect?', { topics: ['weekly', 'memory'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-funny', 'What was the funniest thing that happened this week?', { topics: ['weekly', 'funny'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-person', 'Who made your week noticeably better?', { topics: ['weekly', 'people', 'positive'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-drain', 'What drained more energy than it deserved this week?', { topics: ['weekly', 'struggle'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-avoid', 'What did you keep avoiding this week?', { topics: ['weekly', 'struggle'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-carry', 'What do you want to carry forward from this week?', { topics: ['weekly', 'change'], directions: ['back', 'forward'], cadence: 'weekly', repeatable: true, time: ['week-end'] }),
  p('week-next-excited', 'What are you most looking forward to next week?', { topics: ['weekly', 'future'], directions: ['forward'], cadence: 'weekly', repeatable: true, time: ['week-end', 'week-start'] }),
  p('week-friday-finish', 'What would you love to have finished by the end of this week?', { topics: ['weekly', 'future'], directions: ['forward'], cadence: 'weekly', repeatable: true, time: ['week-start'] }),
  p('week-last-mind', 'What from last week is still on your mind?', { topics: ['weekly', 'memory'], directions: ['back'], cadence: 'weekly', repeatable: true, time: ['week-start'] }),
  p('week-try', 'What is one thing you want to try differently this week?', { topics: ['weekly', 'future', 'change'], directions: ['forward'], cadence: 'weekly', repeatable: true, time: ['week-start'] }),
  p('month-changed', 'What changed for you this month?', { topics: ['monthly', 'change'], directions: ['back', 'compare'], cadence: 'monthly', repeatable: true, time: ['month-end'] }),
  p('month-best', 'What was the best part of this month?', { topics: ['monthly', 'positive'], directions: ['back'], cadence: 'monthly', repeatable: true, time: ['month-end'] }),
  p('month-pattern', 'What pattern did you notice in your life this month?', { topics: ['monthly', 'change'], directions: ['back'], cadence: 'monthly', repeatable: true, time: ['month-end'] }),
  p('month-next', 'What do you want more of next month?', { topics: ['monthly', 'future'], directions: ['forward'], cadence: 'monthly', repeatable: true, time: ['month-start', 'month-end'] }),
  p('month-less', 'What do you want less of next month?', { topics: ['monthly', 'future'], directions: ['forward'], cadence: 'monthly', repeatable: true, time: ['month-start', 'month-end'] }),
  p('month-favorite', 'What was your favorite discovery this month?', { topics: ['monthly', 'favorites'], directions: ['back'], cadence: 'monthly', repeatable: true, time: ['month-end'] }),
  p('quarter-proud', 'What are you most proud of from the last three months?', { topics: ['quarter', 'positive'], directions: ['back'], cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'], base: 1.15 }),
  p('quarter-changed', 'What is different now than it was three months ago?', { topics: ['quarter', 'change'], directions: ['compare'], cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'], base: 1.15 }),
  p('quarter-stop', 'What should you stop carrying into the next three months?', { topics: ['quarter', 'change'], directions: ['forward'], cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'], base: 1.15 }),
  p('quarter-bet', 'What deserves a bigger bet from you next quarter?', { topics: ['quarter', 'future'], directions: ['forward'], cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'] }),
  p('quarter-unfinished', 'What important thing is still unfinished from this quarter?', { topics: ['quarter', 'making'], directions: ['back', 'forward'], cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'] }),
  p('season-different', 'What has started to feel different as the season changes?', { topics: ['season', 'change'], directions: ['present'], cadence: 'seasonal', repeatable: true, time: ['season-boundary'], base: 1.15 }),
  p('season-looking-forward', 'What are you looking forward to in the next few months?', { topics: ['season', 'future'], directions: ['forward'], cadence: 'seasonal', repeatable: true, time: ['season-boundary'] }),
  p('season-routine', 'What part of your daily routine has changed lately?', { topics: ['season', 'change', 'tiny-things'], directions: ['present', 'compare'], cadence: 'seasonal', repeatable: true, time: ['season-boundary'] }),
  p('season-last', 'What will you remember most about the season that is ending?', { topics: ['season', 'memory'], directions: ['back'], cadence: 'seasonal', repeatable: true, time: ['season-boundary'] }),
  p('season-sense', 'What sight, sound, smell, or feeling tells you the season is changing?', { topics: ['season', 'tiny-things'], directions: ['present'], cadence: 'seasonal', repeatable: true, time: ['season-boundary'] }),
  p('year-proud', 'What are you surprisingly proud of from this year?', { topics: ['year', 'positive'], directions: ['back'], cadence: 'yearly', repeatable: true, time: ['year-boundary'], base: 1.2 }),
  p('year-more', 'What do you want more of in the coming year?', { topics: ['year', 'future'], directions: ['forward'], cadence: 'yearly', repeatable: true, time: ['year-boundary'], base: 1.2 }),
  p('year-less', 'What do you want to leave behind with this year?', { topics: ['year', 'change'], directions: ['forward'], cadence: 'yearly', repeatable: true, time: ['year-boundary'] }),
  p('year-changed-mind', 'What did you change your mind about this year?', { topics: ['year', 'change', 'learning'], directions: ['back'], cadence: 'yearly', repeatable: true, time: ['year-boundary'] }),
  p('year-people', 'Who mattered most to your year, and why?', { topics: ['year', 'people'], directions: ['back'], cadence: 'yearly', repeatable: true, time: ['year-boundary'] }),
  p('year-story', 'What story from this year do you most want to keep?', { topics: ['year', 'memory'], directions: ['back'], cadence: 'yearly', repeatable: true, time: ['year-boundary'] }),
  p('year-predict', 'What do you think will be different one year from now?', { topics: ['year', 'future'], directions: ['forward'], cadence: 'yearly', repeatable: true, time: ['year-boundary'] }),
  p('childhood-bedroom', 'What do you remember about your childhood bedroom?', { topics: ['childhood', 'place', 'memory'], directions: ['back'] }),
  p('childhood-normal', 'What did your family do growing up that you assumed everyone did?', { topics: ['childhood', 'family', 'memory'], directions: ['back'] }),
  p('childhood-adult', 'What did you think adulthood would be like when you were a kid?', { topics: ['childhood', 'change'], directions: ['back', 'compare'] }),
  p('childhood-game', 'What game could you play for hours as a kid?', { topics: ['childhood', 'favorites'], directions: ['back'] }),
  p('childhood-place', 'Where did you go when you wanted to be by yourself as a kid?', { topics: ['childhood', 'place'], directions: ['back'] }),
  p('childhood-smell', 'What smell instantly takes you back to childhood?', { topics: ['childhood', 'tiny-things', 'memory'], directions: ['back'] }),
  p('childhood-school', 'What is a school-day moment you can still picture clearly?', { topics: ['childhood', 'memory'], directions: ['back'] }),
  p('first-job', 'What do you remember about your first job?', { topics: ['firsts', 'work', 'memory'], directions: ['back'] }),
  p('first-alone', 'What is the first thing you remember doing completely on your own?', { topics: ['firsts', 'memory'], directions: ['back'] }),
  p('first-proud', 'What is the first thing you remember being genuinely proud of?', { topics: ['firsts', 'positive'], directions: ['back'] }),
  p('person-kindness', 'What is a small kindness someone showed you that you still remember?', { topics: ['people', 'memory', 'positive'], directions: ['back'] }),
  p('person-miss', 'Who do you miss talking to?', { topics: ['people'], directions: ['present'] }),
  p('person-taught', 'Who taught you something you still use all the time?', { topics: ['people', 'learning'], directions: ['back'] }),
  p('person-laugh', 'Who can reliably make you laugh?', { topics: ['people', 'funny'], directions: ['present'] }),
  p('person-thank', 'Who deserves a thank-you you have not given them yet?', { topics: ['people', 'gratitude'], directions: ['forward'] }),
  p('conversation-changed', 'What conversation changed the way you think about something?', { topics: ['people', 'change'], directions: ['back'] }),
  p('family-tradition', 'What family tradition would you hate to lose?', { topics: ['family', 'memory'], directions: ['present'] }),
  p('family-story', 'What family story gets told over and over?', { topics: ['family', 'story'], directions: ['back'] }),
  p('family-funny', 'What is one of the funniest things your family still talks about?', { topics: ['family', 'funny'], directions: ['back'] }),
  p('family-ordinary', 'What ordinary family routine do you think you will miss someday?', { topics: ['family', 'tiny-things'], directions: ['present', 'forward'] }),
  p('making-fix', 'What problem did you finally fix recently?', { topics: ['making', 'positive'], directions: ['back'] }),
  p('making-proud', 'What have you made recently that you are proud of?', { topics: ['making', 'positive'], directions: ['back'] }),
  p('making-next', 'What do you want to build, make, or learn next?', { topics: ['making', 'future'], directions: ['forward'] }),
  p('making-lesson', 'What did a recent project teach you the hard way?', { topics: ['making', 'learning'], directions: ['back'] }),
  p('making-abandoned', 'What unfinished project do you still think about?', { topics: ['making', 'memory'], directions: ['back', 'present'] }),
  p('work-satisfying', 'What part of your work has felt unusually satisfying lately?', { topics: ['work', 'positive'], directions: ['present'] }),
  p('work-friction', 'What recurring bit of friction at work would you most like to remove?', { topics: ['work', 'struggle'], directions: ['present', 'forward'] }),
  p('work-better', 'What are you much better at now than a year ago?', { topics: ['work', 'change'], directions: ['compare'] }),
  p('work-invisible', 'What useful work did you do recently that nobody else is likely to notice?', { topics: ['work', 'memory'], directions: ['back'] }),
  p('favorite-current', 'What are you currently obsessed with?', { topics: ['favorites', 'present'], directions: ['present'] }),
  p('favorite-food', 'What did you eat recently that was surprisingly good?', { topics: ['favorites', 'tiny-things'], directions: ['back'] }),
  p('favorite-song', 'What song have you kept coming back to lately?', { topics: ['favorites'], directions: ['present'] }),
  p('favorite-watch', 'What is the best thing you watched recently?', { topics: ['favorites'], directions: ['back'] }),
  p('favorite-read', 'What is something you read recently that stuck with you?', { topics: ['favorites', 'learning'], directions: ['back'] }),
  p('favorite-buy', 'What purchase has made everyday life noticeably better?', { topics: ['favorites', 'tiny-things'], directions: ['back'] }),
  p('tiny-desk', 'What is sitting on your desk right now, and why is it there?', { topics: ['tiny-things', 'place'], directions: ['present'] }),
  p('tiny-house-sound', 'What did your home sound like today?', { topics: ['tiny-things', 'memory'], directions: ['present'] }),
  p('tiny-easier', 'What tiny thing has made life easier lately?', { topics: ['tiny-things', 'positive'], directions: ['present'] }),
  p('tiny-view', 'What can you see from the nearest window right now?', { topics: ['tiny-things', 'place'], directions: ['present'] }),
  p('tiny-pocket', 'What do you carry with you almost every day?', { topics: ['tiny-things'], directions: ['present'] }),
  p('tiny-worn', 'What object around you shows the most signs of being well used?', { topics: ['tiny-things', 'story'], directions: ['present'] }),
  p('object-keep', 'What do you own that is worth almost nothing but you would hate to lose?', { topics: ['story', 'memory'], directions: ['present'] }),
  p('object-old', 'What is something you have owned much longer than you expected?', { topics: ['story', 'tiny-things'], directions: ['present'] }),
  p('place-comfort', 'What place makes you feel comfortable almost immediately?', { topics: ['place', 'positive'], directions: ['present'] }),
  p('place-changed', 'What familiar place has changed the most since you first knew it?', { topics: ['place', 'change'], directions: ['compare'] }),
  p('place-return', 'Where would you happily return tomorrow?', { topics: ['place', 'favorites'], directions: ['forward'] }),
  p('change-now', 'What feels normal now that would have surprised you five years ago?', { topics: ['change'], directions: ['compare'] }),
  p('change-outgrown', 'What have you quietly outgrown?', { topics: ['change'], directions: ['present'] }),
  p('change-started', 'What have you started doing lately that you hope sticks?', { topics: ['change', 'future'], directions: ['present', 'forward'] }),
  p('decision-right', 'What decision are you especially glad you made?', { topics: ['decisions', 'positive'], directions: ['back'] }),
  p('decision-small', 'What small decision ended up mattering much more than you expected?', { topics: ['decisions', 'story'], directions: ['back'] }),
  p('mistake-funny', 'What mistake can you laugh about now?', { topics: ['funny', 'learning'], directions: ['back'] }),
  p('mistake-useful', 'What recent mistake taught you something useful?', { topics: ['learning', 'struggle'], directions: ['back'] }),
  p('gratitude-specific', 'What is something very specific you are grateful for right now?', { topics: ['gratitude', 'positive'], directions: ['present'], cadence: 'weekly', repeatable: true }),
  p('gratitude-unexpected', 'What went unexpectedly well lately, and why?', { topics: ['gratitude', 'positive'], directions: ['back'], cadence: 'weekly', repeatable: true }),
  p('gratitude-person', 'Who made something easier for you recently?', { topics: ['gratitude', 'people'], directions: ['back'], cadence: 'weekly', repeatable: true }),
  p('future-near', 'What are you genuinely excited about in the next few weeks?', { topics: ['future'], directions: ['forward'] }),
  p('future-year', 'What would you love your ordinary day to look like a year from now?', { topics: ['future', 'tiny-things'], directions: ['forward'] }),
  p('future-someday', 'What is something you keep saying you will do someday?', { topics: ['future'], directions: ['forward'] }),
  p('future-teach', 'What would you like to be able to teach someone else a year from now?', { topics: ['future', 'learning'], directions: ['forward'] }),
  p('story-broken', 'Tell the story of something you broke and what happened next.', { topics: ['story', 'funny'], directions: ['back'] }),
  p('story-lost', 'Tell the story of a time you got completely lost.', { topics: ['story'], directions: ['back'] }),
  p('story-lucky', 'Tell the story of a time you got unexpectedly lucky.', { topics: ['story', 'positive'], directions: ['back'] }),
  p('story-weather', 'Tell the story of a day when the weather changed your plans.', { topics: ['story', 'season'], directions: ['back'] }),
  p('story-stranger', 'Tell the story of a memorable interaction with a stranger.', { topics: ['story', 'people'], directions: ['back'] }),
]);

function normalizePromptText(value = '') {
  return String(value)
    .replace(/\s*<!--\s*#prompt\s*-->\s*$/iu, '')
    .replace(/\s+#prompt\b/giu, '')
    .replace(/^\s*(?:[-*+]\s+|>\s*)+/u, '')
    .replace(/[*_`~]/g, '')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/[.?!]+$/u, '')
    .toLocaleLowerCase();
}

function promptFingerprint(value = '') {
  const normalized = normalizePromptText(value);
  let hash = 2166136261;
  for (let index = 0; index < normalized.length; index++) {
    hash ^= normalized.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return `prompt:${normalized.length}:${hash >>> 0}`;
}

function stripPromptLine(line = '') {
  return String(line)
    .replace(/^\s{0,4}(?:[-*+]\s+|>\s*)?/u, '')
    .replace(/\s*<!--\s*#prompt\s*-->\s*$/iu, '')
    .replace(/\s+#prompt\b.*$/iu, '')
    .trim();
}

/** Discover #prompt markers without treating fenced-code examples as prompts. */
function extractPromptOccurrences(source = '', { path = '', date = null } = {}) {
  const lines = String(source).split(/\r?\n/);
  const occurrences = [];
  let fence = null;
  for (let index = 0; index < lines.length; index++) {
    const line = lines[index];
    const fenceMatch = line.match(/^\s{0,3}(```+|~~~+)/u);
    if (fenceMatch) {
      const marker = fenceMatch[1][0];
      if (!fence) fence = marker;
      else if (fence === marker) fence = null;
      continue;
    }
    if (fence || !/(?:^|\s)#prompt\b/iu.test(line)) continue;
    const text = stripPromptLine(line);
    if (!text) continue;
    occurrences.push({
      fingerprint: promptFingerprint(text), text, path, line: index + 1, date,
      canonical: /^\s{4,}/u.test(line) && index > 0 && /^\s{0,3}!!!\s+prompt\b/iu.test(lines[index - 1]),
    });
  }
  return occurrences;
}

function promptMarkdown(prompt) {
  const text = typeof prompt === 'string' ? prompt : prompt?.text;
  return `> **Writing prompt**\n>\n> ${String(text || '').trim()} <!-- #prompt -->`;
}

const PROMPT_HISTORY_KEY = 'markata-writing-prompt-history-v1';
const PROMPT_HISTORY_LIMIT = 90;

/** Read only selected prompt text and dates; storage failures do not block writing. */
function promptHistory() {
  try {
    const raw = global.localStorage?.getItem(PROMPT_HISTORY_KEY);
    const value = raw ? JSON.parse(raw) : [];
    if (!Array.isArray(value)) return [];
    return value.filter(item => item && typeof item.text === 'string' && item.text.trim() && item.date)
      .slice(-PROMPT_HISTORY_LIMIT);
  } catch {
    return [];
  }
}

/** Remember a selected prompt without storing the writer's document or answer. */
function rememberPrompt(prompt, now = new Date()) {
  const text = String(typeof prompt === 'string' ? prompt : prompt?.text || '').trim();
  if (!text) return false;
  try {
    const date = now instanceof Date ? now.toISOString() : new Date(now).toISOString();
    const fingerprint = promptFingerprint(text);
    const next = promptHistory().filter(item => promptFingerprint(item.text) !== fingerprint);
    next.push({ text, date });
    const storage = global.localStorage;
    if (!storage) return false;
    storage.setItem(PROMPT_HISTORY_KEY, JSON.stringify(next.slice(-PROMPT_HISTORY_LIMIT)));
    return true;
  } catch {
    return false;
  }
}

function dayDiff(left, right) {
  return Math.abs(left.getTime() - right.getTime()) / 86400000;
}

function dateOnly(value) {
  if (!value) return null;
  const date = value instanceof Date ? value : new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

function calendarSignals(now) {
  const hour = now.getHours();
  const day = now.getDay(); // Sunday = 0
  const date = now.getDate();
  const month = now.getMonth();
  const lastDay = new Date(now.getFullYear(), month + 1, 0).getDate();
  const quarterMonth = month % 3;
  const daysFromQuarterEdge = Math.min(
    quarterMonth * 31 + date - 1,
    (2 - quarterMonth) * 31 + (lastDay - date),
  );
  const seasonAnchors = [
    new Date(now.getFullYear(), 2, 20),
    new Date(now.getFullYear(), 5, 20),
    new Date(now.getFullYear(), 8, 22),
    new Date(now.getFullYear(), 11, 21),
  ];
  return {
    morning: hour < 11,
    evening: hour >= 17,
    weekStart: day === 1 || day === 2,
    weekEnd: day === 0 || day === 5 || day === 6,
    monthStart: date <= 4,
    monthEnd: lastDay - date <= 4,
    quarterBoundary: daysFromQuarterEdge <= 8,
    seasonBoundary: Math.min(...seasonAnchors.map(anchor => dayDiff(now, anchor))) <= 15,
    yearBoundary: (month === 11 && date >= 10) || (month === 0 && date <= 14),
  };
}

function temporalBoost(prompt, signals) {
  let score = 0;
  const tags = new Set(prompt.time);
  const weight = (tag, active, bonus, penalty) => {
    if (!tags.has(tag)) return;
    score += active ? bonus : -penalty;
  };
  weight('morning', signals.morning, 3.2, 2.5);
  weight('evening', signals.evening, 3.2, 2.5);
  weight('week-start', signals.weekStart, 3.5, 2);
  weight('week-end', signals.weekEnd, 3.5, 2);
  weight('month-start', signals.monthStart, 3.8, 2.5);
  weight('month-end', signals.monthEnd, 4, 2.5);
  weight('quarter-boundary', signals.quarterBoundary, 5.5, 3);
  weight('season-boundary', signals.seasonBoundary, 4.8, 3);
  weight('year-boundary', signals.yearBoundary, 7, 4);
  return score;
}

function recurrenceDays(cadence) {
  return ({ daily: 1, weekly: 7, monthly: 28, quarterly: 80, seasonal: 80, yearly: 330 })[cadence] || Infinity;
}

/** Order-independent deterministic jitter in [0, 1): reseeds cleanly, never shifts when the catalog grows. */
function hashJitter(value) {
  let hash = 2166136261;
  for (let index = 0; index < value.length; index++) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0) / 4294967296;
}

// A recently answered family suppresses its siblings even when another frame
// could produce unseen text. Evergreen families cool off quickly; calendar
// families rest for roughly one recurrence window.
function familyCooldownDays(cadence) {
  return ({ daily: 2, weekly: 7, monthly: 21, quarterly: 60, seasonal: 60, yearly: 300, evergreen: 7 })[cadence] || 30;
}

/** Build generated candidates for this exact moment (deterministic, total). */
function generatedCandidates(ctx) {
  const out = [];
  for (const family of PROMPT_FAMILIES) {
    for (const variant of enumerateFamilyVariants(family, ctx)) {
      out.push(Object.freeze({
        id: familyVariantId(family, variant),
        familyId: family.id,
        text: variant.text,
        topics: variant.topics || family.topics,
        directions: variant.directions || family.directions,
        cadence: family.cadence,
        repeatable: family.repeatable,
        time: family.time,
        base: family.base + (variant.boost || 0),
        generated: true,
      }));
    }
  }
  return out;
}

/**
 * Attribute a past occurrence to a generated family by re-rendering that
 * family's variants for the occurrence date. Exact-text matches are handled
 * separately; this catches paraphrase siblings (same family, other frame).
 * Renderings persist in a capped module cache so repeated picker opens on
 * the same history stay instant.
 */
const FAMILY_FINGERPRINTS = new Map();
const FAMILY_FINGERPRINT_LIMIT = 64;
const MAX_FAMILY_COOLDOWN = 300;

function attributeFamilyOccurrence(family, occurrence, at) {
  // Timeless families render identically every day: one cached entry serves
  // all dates. Calendar families still key by date.
  const timeless = family.timeless === true;
  const cacheKey = timeless ? `${family.id}|timeless` : `${family.id}|${at.getFullYear()}-${at.getMonth()}-${at.getDate()}`;
  let fingerprints = FAMILY_FINGERPRINTS.get(cacheKey);
  if (!fingerprints) {
    fingerprints = new Set();
    for (const variant of enumerateFamilyVariants(family, resolveCalendarContext(at))) {
      fingerprints.add(promptFingerprint(variant.text));
    }
    if (!timeless && FAMILY_FINGERPRINTS.size >= FAMILY_FINGERPRINT_LIMIT) {
      const oldest = FAMILY_FINGERPRINTS.keys().next().value;
      if (!oldest.endsWith('|timeless')) FAMILY_FINGERPRINTS.delete(oldest);
    }
    FAMILY_FINGERPRINTS.set(cacheKey, fingerprints);
  }
  return fingerprints.has(occurrence.fingerprint)
    || fingerprints.has(promptFingerprint(occurrence.text || ''));
}

function scorePrompt(prompt, entry, occurrenceIndex, now, signals, scoreContext) {
  const fingerprint = entry.fingerprint;
  const matches = occurrenceIndex.filter(item => item.fingerprint === fingerprint || item.normalized === entry.normalized);
  const dated = matches.map(item => dateOnly(item.date)).filter(Boolean).sort((a, b) => b - a);
  const last = dated[0] || null;
  const age = last ? dayDiff(now, last) : Infinity;
  let score = prompt.base + temporalBoost(prompt, signals) + hashJitter(`${scoreContext.dayKey}|${prompt.id}|${scoreContext.seed}`) * 1.1;
  // Time of day and week influence temporal direction as well as named prompt
  // windows: mornings / week starts lean forward; evenings / week ends lean back.
  if ((signals.morning || signals.weekStart) && prompt.directions.includes('forward')) score += 1.8;
  if ((signals.evening || signals.weekEnd) && prompt.directions.includes('back')) score += 1.8;
  if (!matches.length) score += 2.3;
  if (matches.length && !prompt.repeatable) score -= Math.min(6, 1.5 + matches.length * 1.25);
  if (prompt.repeatable && last) {
    const due = recurrenceDays(prompt.cadence);
    if (age >= due) score += Math.min(3.5, age / due);
    else score -= 5 * (1 - age / due);
  }
  if (last && age < 2) score -= 8;
  else if (last && age < 7) score -= 4;
  else if (last && age < 21) score -= 1.5;
  if (prompt.generated) {
    // A recently answered sibling suppresses the family even when this exact
    // frame was never used: no fake freshness through paraphrase. Curated
    // prompts keep their original scoring untouched.
    const stats = scoreContext.familyStats.get(prompt.familyId);
    if (stats && stats.lastAge < familyCooldownDays(prompt.cadence)) {
      score -= 4.5 * (1 - stats.lastAge / familyCooldownDays(prompt.cadence));
    }
  }
  // Recently explored topics rest, gently: exact and family penalties above
  // stay the primary suppression, this only breaks topic ruts.
  const overlap = prompt.topics.filter(topic => scoreContext.recentTopics.has(topic)).length;
  if (overlap) score -= Math.min(2.25, overlap * 0.75);
  return { prompt, score, fingerprint, last, count: matches.length };
}

function overlaps(left, right) {
  return left.prompt.topics.some(topic => right.prompt.topics.includes(topic));
}

/**
 * Pick exactly three choices: strongest contextual candidate, a directionally
 * different strong candidate, then a deliberately less-related wildcard.
 * Siblings of one family never share a set: paraphrases are not diversity.
 * Callers can pass the IDs shown by recent picker openings in
 * `excludedPromptIDs`. This keeps the bounded ranking work from repeating
 * suggestions after the picker has been opened many times.
 */
function selectPrompts({ now = new Date(), occurrences = [], count = 3, seed = 0, excludedPromptIDs = [] } = {}) {
  const normalizedSeed = Number(seed || 0);
  const prepared = prepareSelection(now, occurrences);
  // Rerolls exclude recently shown sets so consecutive picker opens stay
  // fresh without any randomness. The caller supplies the actual recent
  // choices because recomputing only a bounded seed window can drift from
  // the sets shown earlier in a long-lived picker session.
  const exclude = new Set(Array.isArray(excludedPromptIDs)
    ? excludedPromptIDs.filter(id => typeof id === 'string')
    : []);
  let picks = [];
  for (let round = Math.max(0, normalizedSeed - 5); round <= normalizedSeed; round++) {
    picks = rankSelection(prepared, { count, seed: round, exclude });
    for (const prompt of picks) exclude.add(prompt.id);
  }
  return picks;
}

function prepareSelection(now, occurrences) {
  const current = now instanceof Date ? now : new Date(now);
  const signals = calendarSignals(current);
  const ctx = resolveCalendarContext(current);
  const dayKey = `${ctx.year}-${ctx.month}-${ctx.dayOfMonth}`;
  const pool = [...PROMPT_LIBRARY, ...generatedCandidates(ctx)];

  // Precompute identity once per candidate and occurrence: scoring compares
  // hundreds of pairs, and normalizing on every comparison dominates cost.
  const candidateIndex = new Map();
  for (const prompt of pool) {
    candidateIndex.set(prompt, { fingerprint: promptFingerprint(prompt.text), normalized: normalizePromptText(prompt.text) });
  }
  const occurrenceIndex = occurrences.map(occurrence => ({
    occurrence,
    fingerprint: occurrence.fingerprint || promptFingerprint(occurrence.text || ''),
    normalized: normalizePromptText(occurrence.text || ''),
  }));
  const byFingerprint = new Map();
  for (const prompt of pool) {
    const entry = candidateIndex.get(prompt);
    if (!byFingerprint.has(entry.fingerprint)) {
      byFingerprint.set(entry.fingerprint, prompt);
    }
  }
  const familyStats = new Map();
  const recentTopics = new Map();
  // Newest first with per-family early exit: each family only needs its most
  // recent attributable answer, and anchors skip re-rendering for text that
  // cannot belong to a family. Dateless occurrences count as today.
  // Occurrences older than every family cooldown cannot suppress anything
  // (exact matches still apply in scoring), so they are skipped here.
  const dated = occurrenceIndex
    .map(entry => {
      const at = dateOnly(entry.occurrence.date) || current;
      return { ...entry, at, age: dayDiff(current, at), lower: String(entry.occurrence.text || '').toLowerCase() };
    })
    .sort((left, right) => left.age - right.age);
  const pending = new Set(PROMPT_FAMILIES.map(family => family.id));
  for (const { occurrence, fingerprint, normalized, at, age, lower } of dated) {
    const direct = byFingerprint.get(fingerprint) || byFingerprint.get(promptFingerprint(occurrence.text || ''));
    if (direct) {
      if (age <= 14) {
        for (const topic of direct.topics || []) {
          if (!recentTopics.has(topic) || recentTopics.get(topic) > age) recentTopics.set(topic, age);
        }
      }
      continue;
    }
    if (age > MAX_FAMILY_COOLDOWN || pending.size === 0) continue;
    for (const family of PROMPT_FAMILIES) {
      if (!pending.has(family.id) || !family.anchor.test(lower)) continue;
      if (!attributeFamilyOccurrence(family, occurrence, at)) continue;
      familyStats.set(family.id, { lastAge: age, count: 1 });
      pending.delete(family.id);
      if (age <= 14) {
        for (const topic of family.topics) {
          if (!recentTopics.has(topic) || recentTopics.get(topic) > age) recentTopics.set(topic, age);
        }
      }
    }
  }
  return { current, signals, dayKey, pool, familyStats, recentTopics, occurrences, candidateIndex, occurrenceIndex };
}

function rankSelection(prepared, { count, seed, exclude }) {
  const { current, signals, dayKey, pool, familyStats, recentTopics, candidateIndex, occurrenceIndex } = prepared;
  const scoreContext = { dayKey, seed: Number(seed || 0), familyStats, recentTopics, candidateIndex, occurrenceIndex };
  const familyOf = item => item.prompt.familyId || item.prompt.id;
  const eligible = item => !exclude.has(item.prompt.id);
  const scored = pool
    .map(prompt => scorePrompt(prompt, candidateIndex.get(prompt), occurrenceIndex, current, signals, scoreContext))
    .filter(eligible)
    .sort((a, b) => b.score - a.score || a.prompt.id.localeCompare(b.prompt.id));
  if (count <= 1) return scored.slice(0, count).map(item => item.prompt);
  if (!scored.length) return [];
  const selected = [scored[0]];
  const contrastsWith = (item, chosen) => item.prompt.directions.some(direction => !new Set(chosen.flatMap(entry => entry.prompt.directions)).has(direction));
  const second = scored.find(item => !selected.includes(item)
      && contrastsWith(item, selected)
      && familyOf(item) !== familyOf(selected[0])
      && !overlaps(item, selected[0]))
    || scored.find(item => !selected.includes(item)
      && contrastsWith(item, selected)
      && familyOf(item) !== familyOf(selected[0]))
    || scored.find(item => !selected.includes(item) && contrastsWith(item, selected))
    || scored.find(item => !selected.includes(item));
  if (second) selected.push(second);
  const sharesTimeTag = (item, chosen) => chosen.some(other => item.prompt.time.some(tag => other.prompt.time.includes(tag)));
  while (selected.length < count) {
    const candidate = scored.find(item => !selected.includes(item) && item.prompt.time.length === 0
        && selected.every(chosen => familyOf(item) !== familyOf(chosen) && !overlaps(item, chosen)))
      || scored.find(item => !selected.includes(item) && item.prompt.time.length === 0
        && selected.every(chosen => familyOf(item) !== familyOf(chosen)))
      || scored.find(item => !selected.includes(item)
        && selected.every(chosen => familyOf(item) !== familyOf(chosen) && !overlaps(item, chosen) && !sharesTimeTag(item, selected)))
      || scored.find(item => !selected.includes(item)
        && selected.every(chosen => familyOf(item) !== familyOf(chosen) && !overlaps(item, chosen)))
      || scored.find(item => !selected.includes(item)
        && selected.every(chosen => familyOf(item) !== familyOf(chosen))
        && selected.filter(chosen => overlaps(item, chosen)).length <= 1)
      || scored.find(item => !selected.includes(item));
    if (!candidate) break;
    selected.push(candidate);
  }
  return selected.slice(0, count).map(item => item.prompt);
}
  global.MarkataWritingPrompts = Object.freeze({
    PROMPT_LIBRARY,
    normalizePromptText,
    promptFingerprint,
    extractPromptOccurrences,
    promptMarkdown,
    selectPrompts,
    promptHistory,
    rememberPrompt,
    PROMPT_HISTORY_KEY,
  });
})(typeof window !== 'undefined' ? window : globalThis);
