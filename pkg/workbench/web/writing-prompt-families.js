(function (global) {
  'use strict';
  const { daysUntilText } = global.MarkataPromptCalendar;
/**
 * Authored prompt families: human-written frames plus constrained semantic
 * slots plus exact calendar context. Each family owns its compatible frames
 * and slots so generated questions stay natural — no unrestricted
 * Mad-Lib/cartesian generation. Enumeration is deterministic and total (no
 * sampling), which gives every variant a stable identity for
 * repetition suppression.
 *
 * A variant is `{ key, text, topics?, directions?, boost? }`. The key must
 * capture every text-affecting branch so identity stays stable; families
 * return no variants when their situation does not apply.
 */


const WEEKEND_DAYS = new Set([0, 4, 5, 6]);

const family = (id, config) => Object.freeze({
  id,
  topics: config.topics || [],
  directions: config.directions || ['timeless'],
  cadence: config.cadence || 'evergreen',
  repeatable: config.repeatable ?? false,
  time: config.time || [],
  base: config.base ?? 1,
  // Timeless families render identically every day, so one cached rendering
  // serves all dates. Only set this when variants() ignores its context.
  timeless: config.timeless ?? false,
  // Necessary-condition anchor: EVERY variant text must match. The ranker
  // tests occurrences against anchors before re-rendering, so keep this
  // loose (missing suppression is a mild miss) but never narrower than the
  // frames. Covered by family-invariant tests.
  anchor: config.anchor || /./,
  variants: config.variants,
});

const key = (...parts) => parts.join('+');

const PROMPT_FAMILIES = Object.freeze([
  family('week-superlative', {
    topics: ['weekly', 'positive', 'memory'], directions: ['back'],
    cadence: 'weekly', repeatable: true, time: ['week-end'], base: 1.4,
    anchor: /this week|seven days/i,
    variants: () => {
      const frames = [
        'What was the {lens} thing that happened {period}?',
        'What was the {lens} part of {period}?',
        'What stands out as the {lens} moment from {period}?',
      ];
      const lenses = ['silliest', 'most surprising', 'most meaningful', 'hardest', 'most unexpected'];
      const periods = ['this week', 'the last seven days'];
      const out = [];
      frames.forEach((frame, frameIndex) => {
        lenses.forEach((lens, lensIndex) => {
          periods.forEach((period, periodIndex) => {
            out.push({ key: key(`f${frameIndex}`, `l${lensIndex}`, `p${periodIndex}`), text: frame.replace('{lens}', lens).replace('{period}', period) });
          });
        });
      });
      return out;
    },
  }),

  family('last-week-echo', {
    topics: ['weekly', 'memory'], directions: ['back'],
    cadence: 'weekly', repeatable: true, time: ['week-start'], base: 1.2,
    anchor: /last week|carry into this week|january|february|march|april|may|june|july|august|september|october|november|december/i,
    variants: ctx => {
      const frames = [
        `What from last week, ${ctx.previousWeekLabel}, is still on your mind?`,
        `What was the best part of ${ctx.previousWeekLabel}?`,
        `What from ${ctx.previousWeekLabel} do you want to carry into this week?`,
      ];
      return frames.map((text, index) => ({ key: key(`f${index}`), text }));
    },
  }),

  family('week-finish', {
    topics: ['weekly', 'future'], directions: ['forward'],
    cadence: 'weekly', repeatable: true, time: ['week-start', 'week-end'], base: 1.15,
    anchor: /week of|weekend/i,
    variants: ctx => {
      if (WEEKEND_DAYS.has(ctx.weekday)) {
        return [{ key: key('weekend'), text: 'What are you most looking forward to this weekend?' }];
      }
      return [{ key: key('worthwhile'), text: `What would make the week of ${ctx.weekLabel} feel worthwhile?` }];
    },
  }),

  family('month-so-far', {
    topics: ['monthly', 'memory', 'learning'], directions: ['back', 'compare'],
    cadence: 'monthly', repeatable: true, time: [], base: 1.1,
    anchor: /so far|teaching|hold on to|january|february|march|april|may|june|july|august|september|october|november|december/i,
    variants: ctx => {
      if (ctx.daysIntoMonth < 4) return [];
      const frames = [
        `What has surprised you most about ${ctx.monthLabel} so far?`,
        `What have you learned about yourself in ${ctx.monthLabel} so far?`,
        `What has ${ctx.monthLabel} been teaching you?`,
        `What moment from ${ctx.monthLabel} do you want to hold on to?`,
      ];
      return frames.map((text, index) => ({ key: key(`f${index}`), text }));
    },
  }),

  family('month-finish', {
    topics: ['monthly', 'future'], directions: ['forward'],
    cadence: 'monthly', repeatable: true, time: ['month-end'], base: 1.2,
    anchor: /finish before/i,
    variants: ctx => {
      const left = ctx.daysUntilMonthEnd;
      if (left <= 0) return [{ key: key('plain'), text: `What do you want to finish before ${ctx.monthName} ends?` }];
      const out = [{ key: key('plain'), text: `What do you want to finish before ${ctx.monthName} ends?` }];
      if (left <= 7) {
        out.push({ key: key('countdown'), text: `What do you want to finish before ${ctx.monthName} ends ${daysUntilText(left)}?`, boost: 0.8 });
      }
      return out;
    },
  }),

  family('month-carry', {
    topics: ['monthly', 'change'], directions: ['forward'],
    cadence: 'monthly', repeatable: true, time: ['month-start', 'month-end'], base: 1.1,
    anchor: /carry from/i,
    variants: ctx => {
      if (ctx.daysUntilMonthEnd <= 7) {
        return [{ key: key('forward'), text: `What do you want to carry from ${ctx.monthName} into ${ctx.nextMonthName}?` }];
      }
      if (ctx.dayOfMonth <= 4) {
        return [{ key: key('into'), text: `What do you want to carry from ${ctx.previousMonthName} into ${ctx.monthName}?` }];
      }
      return [];
    },
  }),

  family('quarter-proud', {
    topics: ['quarter', 'positive'], directions: ['back'],
    cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'], base: 1.3,
    anchor: /q[1-4]/i,
    variants: ctx => [
      { key: key('f0'), text: `What are you most proud of from ${ctx.quarterLabel}?` },
      { key: key('f1'), text: `What went better than expected in ${ctx.quarterLabel}?` },
    ],
  }),

  family('quarter-finish', {
    topics: ['quarter', 'future', 'making'], directions: ['forward'],
    cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'], base: 1.25,
    anchor: /final push|finish before|q[1-4]/i,
    variants: ctx => {
      const left = ctx.daysUntilQuarterEnd;
      // A "final push" only reads naturally in the last month of the quarter.
      const out = left <= 31
        ? [{ key: key('push'), text: `What deserves a final push before ${ctx.quarterLabel} ends?` }]
        : [];
      if (left <= 0) {
        out.push({ key: key('plain'), text: `What do you want to finish before ${ctx.quarter} ends?` });
      } else if (left <= 10) {
        out.push({ key: key('countdown'), text: `What do you want to finish before ${ctx.quarterLabel} ends ${daysUntilText(left)}?`, boost: 0.8 });
      } else {
        out.push({ key: key('plain'), text: `What do you want to finish before ${ctx.quarter} ends?` });
      }
      return out;
    },
  }),

  family('quarter-carry', {
    topics: ['quarter', 'change'], directions: ['forward'],
    cadence: 'quarterly', repeatable: true, time: ['quarter-boundary'], base: 1.15,
    anchor: /carry from|q[1-4]/i,
    variants: ctx => {
      if (ctx.daysUntilQuarterEnd > 14 && ctx.daysIntoQuarter > 14) return [];
      return [{ key: key('carry'), text: `What do you want to carry from ${ctx.quarter} into ${ctx.nextQuarterLabel}?` }];
    },
  }),

  family('year-turn', {
    topics: ['year', 'change', 'future'], directions: ['forward', 'back'],
    cadence: 'yearly', repeatable: true, time: ['year-boundary'], base: 1.35,
    anchor: /has begun|be about|feels different/i,
    variants: ctx => {
      if (ctx.daysUntilYearEnd <= 21) {
        return [{ key: key('hope'), text: `What do you hope feels different in ${ctx.nextYear}?` }];
      }
      if (ctx.daysSinceYearStart >= 0 && ctx.daysSinceYearStart <= 21) {
        return [
          { key: key('possible'), text: `What feels possible now that ${ctx.year} has begun?` },
          { key: key('about'), text: `What do you want ${ctx.year} to be about?` },
        ];
      }
      return [];
    },
  }),

  family('season-remember', {
    topics: ['season', 'memory'], directions: ['back'],
    cadence: 'seasonal', repeatable: true, time: ['season-boundary'], base: 1.5,
    anchor: /remember|routine|begins|begun|summer|fall|winter|spring/i,
    variants: ctx => {
      const until = ctx.daysUntilSeasonChange;
      const since = ctx.daysSinceSeasonChange;
      if (until >= 2 && until <= 21) {
        return [{ key: key('countdown'), text: `What will you remember most about ${ctx.seasonLabel} as we move into ${ctx.nextSeason} ${daysUntilText(until)}?`, boost: 0.6 }];
      }
      if (until === 1) {
        return [{ key: key('tomorrow'), text: `What will you remember most about ${ctx.seasonLabel} as ${ctx.nextSeason} begins tomorrow?`, boost: 0.9 }];
      }
      if (since >= 1 && since <= 7) {
        return [{ key: key('begun'), text: `What do you want to remember about ${ctx.previousSeasonLabel} now that ${ctx.season} has begun?`, boost: 0.6 }];
      }
      if (since >= 8 && since <= 30) {
        return [{ key: key('routine'), text: `What has changed in your routine since ${ctx.seasonLabel} began?`, boost: 0.4 }];
      }
      return [];
    },
  }),

  family('season-sense', {
    topics: ['season', 'tiny-things'], directions: ['present'],
    cadence: 'seasonal', repeatable: true, time: ['season-boundary'], base: 1.2,
    anchor: /tells you|feels different/i,
    variants: ctx => {
      if (ctx.daysUntilSeasonChange <= 21) {
        return [{ key: key('way'), text: `What sight, sound, smell, or feeling tells you ${ctx.nextSeason} is on its way?` }];
      }
      if (ctx.daysSinceSeasonChange <= 21) {
        return [{ key: key('here'), text: `What already feels different now that ${ctx.season} is here?` }];
      }
      return [];
    },
  }),

  family('season-forward', {
    topics: ['season', 'future'], directions: ['forward'],
    cadence: 'seasonal', repeatable: true, time: ['season-boundary'], base: 1.1,
    anchor: /ritual|looking forward to about/i,
    variants: ctx => {
      const out = [{ key: key('ritual'), text: `What small ritual do you want for ${ctx.seasonLabel}?` }];
      if (ctx.daysUntilSeasonChange <= 31) {
        out.push({ key: key('looking'), text: `What are you looking forward to about ${ctx.nextSeasonLabel}?` });
      }
      return out;
    },
  }),

  family('today-why', {
    timeless: true,
    topics: ['daily', 'gratitude', 'positive'], directions: ['back'],
    cadence: 'daily', repeatable: true, time: ['evening'], base: 1.2,
    anchor: /went well|small win|grateful for/i,
    variants: () => {
      const frames = [
        'What went well {period}, and what helped make it happen?',
        'What small win {period} are you grateful for, and why?',
      ];
      const periods = ['today', 'this week'];
      const out = [];
      frames.forEach((frame, frameIndex) => {
        periods.forEach((period, periodIndex) => {
          out.push({ key: key(`f${frameIndex}`, `p${periodIndex}`), text: frame.replace('{period}', period) });
        });
      });
      return out;
    },
  }),

  family('story-seed', {
    timeless: true,
    topics: ['story', 'memory'], directions: ['back'],
    cadence: 'evergreen', repeatable: false, time: [], base: 1,
    anchor: /tell the story of/i,
    variants: () => {
      const slots = [
        'a time you laughed until it hurt',
        'a meal that went wrong',
        'a plan that fell apart and worked out anyway',
        'a wrong number or mistaken identity',
        'a power outage',
        'a time you were the new person somewhere',
        'a road trip detour',
        'a gift you never expected',
        'a small misunderstanding with big consequences',
        'a time you stayed up all night',
      ];
      return slots.map((slot, index) => ({ key: key(`s${index}`), text: `Tell the story of ${slot}.` }));
    },
  }),

  family('who-taught', {
    timeless: true,
    topics: ['people', 'learning'], directions: ['back'],
    cadence: 'evergreen', repeatable: false, time: [], base: 1,
    anchor: /who taught you/i,
    variants: () => {
      const slots = [
        'to cook something from scratch',
        'to drive',
        'to listen before reacting',
        'to fix things instead of replacing them',
        'to be on time',
        'to swim',
        'to apologize well',
        'to dance',
      ];
      return slots.map((slot, index) => ({ key: key(`s${index}`), text: `Who taught you ${slot}?` }));
    },
  }),

  family('place-memory', {
    timeless: true,
    topics: ['place', 'memory'], directions: ['back'],
    cadence: 'evergreen', repeatable: false, time: [], base: 1,
    anchor: /what do you remember about/i,
    variants: () => {
      const slots = [
        'the street you grew up on',
        'your first apartment',
        'the school cafeteria',
        "your grandparents' kitchen",
        'the longest trip you took as a kid',
        'the first place that felt like yours',
      ];
      return slots.map((slot, index) => ({ key: key(`s${index}`), text: `What do you remember about ${slot}?` }));
    },
  }),

  family('change-leave', {
    timeless: true,
    topics: ['change'], directions: ['present', 'forward'],
    cadence: 'evergreen', repeatable: false, time: [], base: 1,
    anchor: /leaving behind|outgrown|want less of/i,
    variants: () => [
      { key: key('f0'), text: 'What habit are you quietly leaving behind?' },
      { key: key('f1'), text: 'What belief have you outgrown?' },
      { key: key('f2'), text: 'What are you ready to want less of?' },
    ],
  }),

  family('more-of', {
    timeless: true,
    topics: ['future', 'positive'], directions: ['forward'],
    cadence: 'evergreen', repeatable: false, time: [], base: 1,
    anchor: /want more of/i,
    variants: () => {
      const slots = ['this season', 'in your ordinary days', 'in the year ahead', 'right now', 'this month'];
      return slots.map((slot, index) => ({ key: key(`s${index}`), text: `What do you want more of ${slot}?` }));
    },
  }),
]);

const FAMILY_BY_ID = new Map(PROMPT_FAMILIES.map(family => [family.id, family]));

function promptFamily(id) {
  return FAMILY_BY_ID.get(String(id || '')) || null;
}

/** Deterministic total enumeration of a family's variants for this context. */
function enumerateFamilyVariants(family, ctx) {
  const variants = family.variants(ctx) || [];
  return variants.filter(variant => variant
    && typeof variant.text === 'string'
    && variant.text.trim().length > 0
    && variant.text.includes('{') === false
    && variant.text.includes('}') === false);
}

function familyVariantId(family, variant) {
  return `${family.id}:${variant.key}`;
}
  global.MarkataPromptFamilies = Object.freeze({
    PROMPT_FAMILIES, promptFamily, enumerateFamilyVariants, familyVariantId,
  });
})(typeof window !== 'undefined' ? window : globalThis);
