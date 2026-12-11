/**
 * The rules behind scripts/design-studio-decoupled.test.mjs: design-studio can be installed without idea-loop, so it
 * names nothing of idea-loop's; idea-loop may name design-studio's skills and agents, and only ones that are there.
 * Pure — no filesystem — so the test can feed it constructed texts. A violation is { file, line, rule, text }.
 */
import { dynaMentions } from './dyna-scan.mjs';

const STATES = 'backlog|triage|in-design|todo|in-progress|in-review|done|canceled';
const PLUGIN_NAME = /idea[-_]loop/i;
const ISSUE_STATE = new RegExp(`(?<![\\w-])in-design(?![\\w-])|status:(?:${STATES})(?![\\w-])`);

const named = (names) => new RegExp(`(?<![\\w-])(?:${names.join('|')})(?![\\w-])`, 'g');

/** Whether design-studio may call this dyna command (the words after `dyna`); no command named (`dyna --help`) is fine. */
function isAllowedCommand([module, command]) {
  if (!/^[a-z]/.test(module ?? '')) return true;
  return module === 'design' || module === 'ui' || (module === 'mcp' && command === 'design-archive');
}

const LAUNCHER = /(?:^|\/)(?:libexec\/dyna|dyna-launcher\.test\.mjs)$/;
const TEST = /(?:\.test|(?:^|\/)dyna-test-bin)\.mjs$/;

/** What else a script may call: the launcher (and its test) what installs or upgrades it, a test `dyna test`. */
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
 * Every dyna command a script writes, comments and strings included: `dyna home …` by name or path; in JavaScript a list
 * of arguments (`['home', 'map']`); in a shell script the words after a variable (`"$bin" home …`). Prose says "dyna" too,
 * so only a word that is one of dyna's `modules` counts.
 */
function scriptCalls(file, text, modules) {
  const matches = [BY_NAME, JS.test(file) ? ARGUMENT_LIST : BY_VARIABLE].flatMap((re) => [...text.matchAll(re)]);
  return matches
    .map((m) => ({ line: text.slice(0, m.index).split('\n').length, words: m.slice(1).filter(Boolean) }))
    .filter(({ words: [module] }) => module === 'self' || modules.includes(module));
}

/** The names design-studio may not write: idea-loop's skills and agents whose name has a hyphen, and `dreaming`, less the names design-studio has too. */
export function foreignNames(ideaLoopNames, ownNames) {
  return ideaLoopNames.filter((n) => (n.includes('-') || n === 'dreaming') && !ownNames.includes(n));
}

/**
 * Rules 1 to 4, over one file of design-studio:
 *   1  idea-loop's name;
 *   2  an issue state: `in-design`, or `status:` with a state name right after it;
 *   3  a dyna command other than `design …`, `ui …`, `mcp design-archive`, in a markdown file's code, a .json file or a
 *      script (any other file but dyna-version; `modules` are dyna's, to tell a call there from prose);
 *   4  the name of one of idea-loop's skills or agents (`foreign`, from foreignNames).
 */
export function coupledLines({ file, text, foreign, modules }) {
  const out = [];
  const foreignName = foreign.length ? named(foreign) : null;
  text.split('\n').forEach((l, i) => {
    const add = (rule) => out.push({ file, line: i + 1, rule, text: l.trim().slice(0, 120) });
    if (PLUGIN_NAME.test(l)) add(1);
    if (ISSUE_STATE.test(l)) add(2);
    if (foreignName && l.search(foreignName) >= 0) add(4);
  });
  const isScript = !/(\.(md|json)|\/dyna-version)$/.test(file);
  for (const { line, words } of isScript ? scriptCalls(file, text, modules) : dynaMentions(file, text)) {
    if (isAllowedCommand(words) || (isScript && isSparedInScript(file, words))) continue;
    out.push({ file, line, rule: 3, text: `dyna ${words.join(' ')}`.slice(0, 120) });
  }
  return out.sort((a, b) => a.line - b.line || a.rule - b.rule);
}

/** Rule 5, over one file of idea-loop: every `design-studio:<name>` is a skill or agent in `names`, and none of them is still called `idea-loop:<name>`. */
export function badPointers({ file, text, names }) {
  return text.split('\n').flatMap((l, i) =>
    [...l.matchAll(/(design-studio|idea-loop):([a-z][a-z0-9-]*)/g)]
      .filter(([, plugin, name]) => names.includes(name) === (plugin === 'idea-loop'))
      .map(([text]) => ({ file, line: i + 1, rule: 5, text })),
  );
}

export const show = ({ file, line, rule, text }) => `${file}:${line}  规则 ${rule}  ${text}`;
