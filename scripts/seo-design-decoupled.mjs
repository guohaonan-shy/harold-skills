/**
 * Bidirectional zero-coupling rules between seo-expert and design-studio:
 *   - seo-expert side (rules 1-3): no design-studio plugin name or DESIGN_STUDIO_* env vars,
 *     no design-studio skill/agent names (hyphenated bare; short names in explicit invocation
 *     context), and no `dyna design` / `dyna ui` command calls. Generic `DESIGN.md` is allowed.
 *   - design-studio side (rules 4-7): no seo-expert plugin name or SEO_EXPERT_* env vars,
 *     no `SEO.md`, no seo-expert skill/agent names, and no `dyna seo` / `dyna writer` calls.
 *
 * Pure — no filesystem — so tests can feed constructed texts and pre-migration baselines.
 * A violation is { file, line, rule, text }.
 */
import { dynaMentions } from './dyna-scan.mjs';

const DESIGN_STUDIO_NAME = /design[-_]studio/i;
const SEO_EXPERT_NAME = /seo[-_]expert/i;
const SEO_MD = /(?<![\w.-])SEO\.md(?![\w-])/i;

const named = (names) => new RegExp(`(?<![\\w-])(?:${names.join('|')})(?![\\w-])`, 'g');

const shortSkillInvocation = (names) => {
  const alts = names.join('|');
  const qOpen = '[`\'"「『]';
  const qClose = '[`\'"」』]';
  const zhDirect = '(?:调用|(?<![协强微基色格单步论定])调|跑|执行|启动|触发|交由|交给|派)';
  const enDirect = '\\b(?:run|invoke|call|trigger|execute)';
  const anyVerb = `(?:${zhDirect}|走|用|进|${enDirect}|\\buse)`;
  return new RegExp(
    [
      `${anyVerb}\\s*${qOpen}?(?:${alts})${qClose}?\\s*(?:技能|skill|子代理|代理|agent)(?![\\w-])`,
      `${anyVerb}\\s*${qOpen}(?:${alts})${qClose}(?![\\w-])`,
      `${zhDirect}\\s*(?:${alts})(?![\\w-])`,
      `${enDirect}\\s+(?:${alts})(?![\\w-])`,
      `(?:技能|skill|子代理|代理|agent)\\s*[:：]?\\s*${qOpen}?(?:${alts})${qClose}?(?![\\w-])`,
      `(?<![\\w./:-])/(?:${alts})(?![\\w./\\\\-])`,
      `(?<![\\w:/-])(?:[a-z][a-z0-9-]*)?:(?:${alts})(?![\\w-])`,
    ].join('|'),
    'i',
  );
};

const JS = /\.[cm]?js$/;
const WORDS = String.raw`[ \t]+["']?([a-z][a-z0-9-]*)["']?(?:[ \t]+["']?([a-z][a-z0-9-]*))?`;
const BY_NAME = new RegExp(String.raw`(?<![\w-])dyna\\?["']?(?=${WORDS})`, 'g');
const BY_VARIABLE = new RegExp(String.raw`(?:\$\w+|\$\{\w+\}|\$\([^()]*\))["']?(?=${WORDS})`, 'g');
const ARGUMENT_LIST = /(?<![\w)\]])\[\s*(?:'([a-z][a-z0-9-]*)'|"([a-z][a-z0-9-]*)")(?:\s*,\s*(?:'([a-z][a-z0-9-]*)'|"([a-z][a-z0-9-]*)"))?/g;

function scriptCalls(file, text, modules) {
  const matches = [BY_NAME, JS.test(file) ? ARGUMENT_LIST : BY_VARIABLE].flatMap((re) => [...text.matchAll(re)]);
  return matches
    .map((m) => ({ line: text.slice(0, m.index).split('\n').length, words: m.slice(1).filter(Boolean) }))
    .filter(({ words: [module] }) => module === 'self' || modules.includes(module));
}

function isScriptFile(file) {
  return !/(\.(md|json)|\/dyna-version)$/.test(file);
}

/** Hyphenated foreign skill/agent names checked bare, excluding any shared own names. */
export function foreignHyphenatedNames(foreignNames, ownNames = []) {
  return foreignNames.filter((n) => n.includes('-') && !ownNames.includes(n));
}

/** Unhyphenated short foreign skill/agent names checked in explicit invocation contexts. */
export function foreignShortNames(foreignNames, ownNames = []) {
  return foreignNames.filter((n) => !n.includes('-') && !ownNames.includes(n));
}

/**
 * Rules 1 to 3, over one file of seo-expert:
 *   1  design-studio plugin name (any case, hyphen or underscore) or `DESIGN_STUDIO_*` env var;
 *   2  any design-studio skill or agent name (hyphenated bare; short names in explicit invocation context);
 *   3  a `dyna design` or `dyna ui` command call in markdown code, .json, or scripts.
 */
export function seoToDesignCoupledLines({ file, text, designNames = [], ownNames = [], modules = [] }) {
  const out = [];
  const hyphenated = foreignHyphenatedNames(designNames, ownNames);
  const shortNames = foreignShortNames(designNames, ownNames);
  const bareName = hyphenated.length ? named(hyphenated) : null;
  const shortName = shortNames.length ? shortSkillInvocation(shortNames) : null;
  text.split('\n').forEach((l, i) => {
    const add = (rule) => out.push({ file, line: i + 1, rule, text: l.trim().slice(0, 120) });
    if (DESIGN_STUDIO_NAME.test(l)) add(1);
    if ((bareName && l.search(bareName) >= 0) || (shortName && shortName.test(l))) add(2);
  });
  const isScript = isScriptFile(file);
  for (const { line, words } of isScript ? scriptCalls(file, text, modules) : dynaMentions(file, text)) {
    if (words[0] === 'design' || words[0] === 'ui') {
      out.push({ file, line, rule: 3, text: `dyna ${words.join(' ')}`.slice(0, 120) });
    }
  }
  return out.sort((a, b) => a.line - b.line || a.rule - b.rule);
}

/**
 * Rules 4 to 7, over one file of design-studio:
 *   4  seo-expert plugin name (any case, hyphen or underscore) or `SEO_EXPERT_*` env var;
 *   5  `SEO.md` reference;
 *   6  any seo-expert skill or agent name (hyphenated bare; short names in explicit invocation context);
 *   7  a `dyna seo` or `dyna writer` command call in markdown code, .json, or scripts.
 */
export function designToSeoCoupledLines({ file, text, seoNames = [], ownNames = [], modules = [] }) {
  const out = [];
  const hyphenated = foreignHyphenatedNames(seoNames, ownNames);
  const shortNames = foreignShortNames(seoNames, ownNames);
  const bareName = hyphenated.length ? named(hyphenated) : null;
  const shortName = shortNames.length ? shortSkillInvocation(shortNames) : null;
  text.split('\n').forEach((l, i) => {
    const add = (rule) => out.push({ file, line: i + 1, rule, text: l.trim().slice(0, 120) });
    if (SEO_EXPERT_NAME.test(l)) add(4);
    if (SEO_MD.test(l)) add(5);
    if ((bareName && l.search(bareName) >= 0) || (shortName && shortName.test(l))) add(6);
  });
  const isScript = isScriptFile(file);
  for (const { line, words } of isScript ? scriptCalls(file, text, modules) : dynaMentions(file, text)) {
    if (words[0] === 'seo' || words[0] === 'writer') {
      out.push({ file, line, rule: 7, text: `dyna ${words.join(' ')}`.slice(0, 120) });
    }
  }
  return out.sort((a, b) => a.line - b.line || a.rule - b.rule);
}

/** Format a single violation for test failure output. */
export const show = ({ file, line, rule, text }) => `${file}:${line}  规则 ${rule}  ${text}`;
