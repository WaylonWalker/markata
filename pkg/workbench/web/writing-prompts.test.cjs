const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const test = require('node:test');

const ROOT = __dirname;

function loadPromptEngine(storage = {getItem:() => null, setItem:() => {}}) {
  const window = {localStorage:storage};
  const context = vm.createContext({window});
  for (const file of ['writing-prompt-calendar.js', 'writing-prompt-families.js', 'writing-prompts.js']) {
    vm.runInContext(fs.readFileSync(path.join(ROOT, file), 'utf8'), context, {filename:file});
  }
  return {api:window.MarkataWritingPrompts, families:window.MarkataPromptFamilies};
}

test('ships a broad prompt library and stable family identifiers', () => {
  const {api, families} = loadPromptEngine();
  assert.ok(api.PROMPT_LIBRARY.length >= 100);
  assert.equal(new Set(api.PROMPT_LIBRARY.map(prompt => prompt.id)).size, api.PROMPT_LIBRARY.length);
  assert.ok(families.PROMPT_FAMILIES.length >= 15);
  assert.equal(new Set(families.PROMPT_FAMILIES.map(family => family.id)).size, families.PROMPT_FAMILIES.length);
});

test('inserts an unobtrusive Markdown prompt marker and discovers it outside code fences', () => {
  const {api} = loadPromptEngine();
  const prompt = api.PROMPT_LIBRARY.find(item => item.id === 'today-smile');
  const markdown = api.promptMarkdown(prompt);
  assert.equal(markdown, `> **Writing prompt**\n>\n> ${prompt.text} <!-- #prompt -->`);
  const found = api.extractPromptOccurrences(markdown + '\n\n```md\nFake? #prompt\n```', {path:'post.md', date:'2026-11-28'});
  assert.equal(found.length, 1);
  assert.equal(found[0].text, prompt.text);
  assert.equal(found[0].path, 'post.md');
  assert.equal(api.promptFingerprint(`${prompt.text} <!-- #prompt -->`), api.promptFingerprint(prompt.text));
});

test('selects three distinct suggestions that fit calendar context', () => {
  const {api} = loadPromptEngine();
  const friday = api.selectPrompts({now:new Date('2026-09-11T19:00:00-05:00'), seed:0});
  assert.equal(friday.length, 3);
  assert.equal(new Set(friday.map(prompt => prompt.id)).size, 3);
  assert.equal(new Set(friday.map(prompt => prompt.familyId || prompt.id)).size, 3);
  assert.ok(friday.some(prompt => prompt.directions.includes('back')));
  assert.ok(friday.some(prompt => prompt.time.includes('week-end')));

  const seasonal = api.selectPrompts({now:new Date(2026, 8, 12, 19), seed:0});
  assert.ok(seasonal.some(prompt => prompt.text.includes('Summer 2026') && prompt.text.includes('fall')));
});

test('suppresses recent markers and varies deterministic rerolls', () => {
  const {api} = loadPromptEngine();
  const now = new Date('2026-09-11T19:00:00-05:00');
  const first = api.selectPrompts({now, seed:0});
  const question = first[0];
  const occurrences = [{text:question.text, fingerprint:api.promptFingerprint(question.text), date:'2026-09-11'}];
  assert.equal(api.selectPrompts({now, occurrences, seed:0}).some(item => item.id === question.id), false);
  const reroll = () => Array.from(api.selectPrompts({now, seed:1}), item => item.id);
  assert.deepEqual(reroll(), reroll());
  assert.notDeepEqual(Array.from(first, item => item.id), reroll());
});

test('excludes recently shown prompt IDs after many palette openings', () => {
  const {api} = loadPromptEngine();
  const now = new Date('2026-12-08T14:00:00-06:00');
  const recentSets = [];
  for (let seed = 0; seed < 12; seed++) {
    const excludedPromptIDs = recentSets.flat();
    const selected = api.selectPrompts({now, seed, excludedPromptIDs});
    assert.equal(selected.length, 3, `seed ${seed} should return three prompts`);
    assert.equal(new Set(selected.map(item => item.id)).size, 3);
    assert.ok(selected.every(item => !excludedPromptIDs.includes(item.id)), `seed ${seed} reused a recent prompt`);
    recentSets.push(selected.map(item => item.id));
    if (recentSets.length > 5) recentSets.shift();
  }
});

test('keeps bounded local selection history without storing document text', () => {
  let saved = null;
  const storage = {
    getItem:() => saved,
    setItem:(key, value) => { assert.equal(key, 'markata-writing-prompt-history-v1'); saved = value; },
  };
  const {api} = loadPromptEngine(storage);
  const prompt = api.PROMPT_LIBRARY[0];
  assert.equal(api.rememberPrompt(prompt, new Date('2026-11-28T12:00:00Z')), true);
  assert.deepEqual(JSON.parse(JSON.stringify(api.promptHistory())), [{text:prompt.text, date:'2026-11-28T12:00:00.000Z'}]);
  assert.equal(saved.includes('document'), false);
});

test('caps browser history at the most recent 90 selected prompts', () => {
  let saved = JSON.stringify(Array.from({length:100}, (_, index) => ({
    text:`Prompt ${index}?`, date:`2026-11-${String((index % 28) + 1).padStart(2, '0')}`,
  })));
  const storage = {getItem:() => saved, setItem:(_key, value) => { saved = value; }};
  const {api} = loadPromptEngine(storage);
  api.rememberPrompt({text:'A new prompt?'}, new Date('2026-11-28T12:00:00Z'));
  const history = JSON.parse(saved);
  assert.equal(history.length, 90);
  assert.equal(history.at(-1).text, 'A new prompt?');
  assert.equal(history[0].text, 'Prompt 11?');
});

test('works when browser storage is unavailable', () => {
  const {api} = loadPromptEngine({getItem:() => {throw new Error('blocked');}, setItem:() => {throw new Error('blocked');}});
  assert.deepEqual(JSON.parse(JSON.stringify(api.promptHistory())), []);
  assert.equal(api.selectPrompts({now:new Date('2026-11-28T12:00:00Z'), seed:0}).length, 3);
  assert.equal(api.rememberPrompt(api.PROMPT_LIBRARY[0]), false);
});
