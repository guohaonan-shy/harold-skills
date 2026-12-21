/**
 * The rules behind scripts/seo-expert-decoupled.test.mjs: seo-expert and idea-loop are strictly
 * decoupled in BOTH directions.
 *   - seo-expert side (rules 1-5): names nothing of idea-loop, no issue states, no unauthorized
 *     dyna commands (only `seo`, `writer`, and `research` are allowed, plus launcher/test exceptions), no
 *     idea-loop skill/agent names, and no concrete Bot carrier wording.
 *   - idea-loop side (rules 6-9): names nothing of seo-expert, no `type:seo` labels, no
 *     seo-expert skill/agent names, and no `dyna seo` commands.
 *
 * Pure — no filesystem — so the test can feed it constructed texts and pre-split baselines.
 * A violation is { file, line, rule, text }.
 */
import { dynaMentions } from './dyna-scan.mjs';

const STATES = 'backlog|triage|in-design|todo|in-progress|in-review|done|canceled';
const IDEA_LOOP_NAME = /idea[-_]loop/i;
const ISSUE_STATE = new RegExp(`(?<![\\w-])in-design(?![\\w-])|status:(?:${STATES})(?![\\w-])`);
const BOT_CARRIER = new RegExp(
  [
    String.raw`\bseo[- ]?engineer\b`,
    String.raw`\b(?:openclaw|clawdbot|moltbot)\b`,
    String.raw`\b(?:telegram|discord|slack|feishu|lark|wecom|dingtalk)[- ]?bot\b`,
    String.raw`\bseo[- ]?bot\b`,
    String.raw`(?:飞书|企微|钉钉|电报)机器人`,
    String.raw`(?:bot|机器人)\s*载体`,
  ].join('|'),
  'i',
);

const SEO_EXPERT_NAME = /seo[-_]expert/i;
const TYPE_SEO_LABEL = /type:seo(?:\/[a-z0-9-]+)?/i;

const named = (names) => new RegExp(`(?<![\\w-])(?:${names.join('|')})(?![\\w-])`, 'g');

/**
 * Explicit skill/agent invocation context for unhyphenated short names (e.g. `pr`, `setup`, `cover`, `og`),
 * avoiding false positives on ordinary prose like "open a PR" or "cover letter".
 */
const shortSkillInvocation = (names) => {
  const alts = names.join('|');
  const qOpen = '[`\'"「『]?';
  const qClose = '[`\'"」』]?';
  return new RegExp(
    [
      `(?:调用|调|跑|走|用|执行|启动|触发|进|交由|交给|派|\\b(?:run|invoke|call|use))\\s*${qOpen}(?:${alts})${qClose}\\s*(?:技能|skill|子代理|代理|agent)(?![\\w-])`,
      `(?:技能|skill|子代理|代理|agent)\\s*[:：]?\\s*${qOpen}(?:${alts})${qClose}(?![\\w-])`,
      `(?<![\\w./:-])/(?:${alts})(?![\\w./\\\\-])`,
      `(?<![\\w:/-])(?:[a-z][a-z0-9-]*)?:(?:${alts})(?![\\w-])`,
    ].join('|'),
    'i',
  );
};

function isAllowedSeoCommand([module]) {
  if (!/^[a-z]/.test(module ?? '')) return true;
  return module === 'seo' || module === 'writer' || module === 'research';
}

const LAUNCHER = /(?:^|\/)(?:libexec\/dyna|dyna-launcher\.test\.mjs)$/;
const TEST = /(?:\.test|(?:^|\/)dyna-test-bin)\.mjs$/;

function isSparedInScript(file, [module, command]) {
  if (LAUNCHER.test(file) && (module === 'version' || (module === 'self' && /^(?:install|upgrade)$/.test(command ?? '')))) return true;
  return TEST.test(file) && module === 'test';
}

const JS = /\.[cm]?js$/;
const WORDS = String.raw`[ \t]+["']?([a-z][a-z0-9-]*)["']?(?:[ \t]+["']?([a-z][a-z0-9-]*))?`;
// the words are looked ahead at, not consumed: a line can hold more than one call
const BY_NAME = new RegExp(String.raw`(?<![\w-])dyna\\?["']?(?=${WORDS})`, 'g');
const BY_VARIABLE = new RegExp(String.raw`(?:\$\w+|\$\{\w+\}|\$\([^()]*\))["']?(?=${WORDS})`, 'g');
const ARGUMENT_LIST = /(?<![\w)\]])\[\s*(?:'([a-z][a-z0-9-]*)'|"([a-z][a-z0-9-]*)")(?:\s*,\s*(?:'([a-z][a-z0-9-]*)'|"([a-z][a-z0-9-]*)"))?/g;

/**
 * Every dyna command a script writes, comments and strings included: `dyna home …` by name or path;
 * in JavaScript an argument list (`['home', 'map']`); in a shell script the words after a variable.
 */
function scriptCalls(file, text, modules) {
  const matches = [BY_NAME, JS.test(file) ? ARGUMENT_LIST : BY_VARIABLE].flatMap((re) => [...text.matchAll(re)]);
  return matches
    .map((m) => ({ line: text.slice(0, m.index).split('\n').length, words: m.slice(1).filter(Boolean) }))
    .filter(({ words: [module] }) => module === 'self' || modules.includes(module));
}

/** Names seo-expert may not write bare: idea-loop's hyphenated skills/agents and `dreaming`, less own names. */
export function foreignIdeaLoopNames(ideaLoopNames, ownNames) {
  return ideaLoopNames.filter((n) => (n.includes('-') || n === 'dreaming') && !ownNames.includes(n));
}

/** Unhyphenated short idea-loop skill/agent names checked in explicit skill invocation contexts. */
export function foreignIdeaLoopShortNames(ideaLoopNames, ownNames) {
  return ideaLoopNames.filter((n) => !n.includes('-') && n !== 'dreaming' && !ownNames.includes(n));
}

/** Names idea-loop may not write bare: seo-expert's hyphenated skills/agents. */
export function foreignSeoNames(seoNames, ownNames) {
  return seoNames.filter((n) => n.includes('-') && !ownNames.includes(n));
}

/** Unhyphenated short seo-expert skill/agent names checked in explicit skill invocation contexts. */
export function foreignSeoShortNames(seoNames, ownNames) {
  return seoNames.filter((n) => !n.includes('-') && !ownNames.includes(n));
}

/**
 * Rules 1 to 5, over one file of seo-expert:
 *   1  idea-loop's name (any case, hyphen or underscore);
 *   2  an issue state: `in-design`, or `status:` with a state name right after it;
 *   3  a dyna command other than `seo …`, `writer …`, or `research …`, in markdown code, .json, or scripts;
 *   4  the name of one of idea-loop's skills or agents (`foreign` bare, or `shortForeign` in explicit skill invocation context);
 *   5  concrete Bot carrier wording (not search/AI crawlers like Googlebot or GPTBot).
 */
export function seoCoupledLines({ file, text, foreign, shortForeign = [], modules }) {
  const out = [];
  const foreignName = foreign.length ? named(foreign) : null;
  const shortForeignName = shortForeign.length ? shortSkillInvocation(shortForeign) : null;
  text.split('\n').forEach((l, i) => {
    const add = (rule) => out.push({ file, line: i + 1, rule, text: l.trim().slice(0, 120) });
    if (IDEA_LOOP_NAME.test(l)) add(1);
    if (ISSUE_STATE.test(l)) add(2);
    if ((foreignName && l.search(foreignName) >= 0) || (shortForeignName && shortForeignName.test(l))) add(4);
    if (BOT_CARRIER.test(l)) add(5);
  });
  const isScript = !/(\.(md|json)|\/dyna-version)$/.test(file);
  for (const { line, words } of isScript ? scriptCalls(file, text, modules) : dynaMentions(file, text)) {
    if (isAllowedSeoCommand(words) || (isScript && isSparedInScript(file, words))) continue;
    out.push({ file, line, rule: 3, text: `dyna ${words.join(' ')}`.slice(0, 120) });
  }
  return out.sort((a, b) => a.line - b.line || a.rule - b.rule);
}

/**
 * Rules 6 to 9, over one file of idea-loop:
 *   6  seo-expert's name (any case, hyphen or underscore);
 *   7  `type:seo` label (bare or `type:seo/<subtype>`);
 *   8  any seo-expert skill or agent name (hyphenated names bare, short names in explicit skill invocation context, or any name with `<plugin>:` prefix);
 *   9  a `dyna seo` command call in markdown code, .json, or scripts.
 */
export function ideaLoopSeoCoupledLines({ file, text, seoNames, modules }) {
  const out = [];
  const hyphenated = foreignSeoNames(seoNames, []);
  const shortNames = foreignSeoShortNames(seoNames, []);
  const bareSeoName = hyphenated.length ? named(hyphenated) : null;
  const shortSeoName = shortNames.length ? shortSkillInvocation(shortNames) : null;
  const prefixedSeoName = seoNames.length ? new RegExp(`(?:idea-loop|seo-expert):(?:${seoNames.join('|')})(?![\\w-])`) : null;
  text.split('\n').forEach((l, i) => {
    const add = (rule) => out.push({ file, line: i + 1, rule, text: l.trim().slice(0, 120) });
    if (SEO_EXPERT_NAME.test(l)) add(6);
    if (TYPE_SEO_LABEL.test(l)) add(7);
    if (
      (bareSeoName && l.search(bareSeoName) >= 0)
      || (shortSeoName && shortSeoName.test(l))
      || (prefixedSeoName && prefixedSeoName.test(l))
    ) add(8);
  });
  const isScript = !/(\.(md|json)|\/dyna-version)$/.test(file);
  for (const { line, words } of isScript ? scriptCalls(file, text, modules) : dynaMentions(file, text)) {
    if (words[0] === 'seo') {
      out.push({ file, line, rule: 9, text: `dyna ${words.join(' ')}`.slice(0, 120) });
    }
  }
  return out.sort((a, b) => a.line - b.line || a.rule - b.rule);
}

export const show = ({ file, line, rule, text }) => `${file}:${line}  规则 ${rule}  ${text}`;
