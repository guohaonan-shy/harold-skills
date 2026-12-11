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

/** The names design-studio may not write: idea-loop's skills and agents whose name has a hyphen, and `dreaming`, less the names design-studio has too. */
export function foreignNames(ideaLoopNames, ownNames) {
  return ideaLoopNames.filter((n) => (n.includes('-') || n === 'dreaming') && !ownNames.includes(n));
}

/**
 * Rules 1 to 4, over one file of design-studio:
 *   1  idea-loop's name;
 *   2  an issue state: `in-design`, or `status:` with a state name right after it;
 *   3  in a markdown file's code or a .json file, a dyna command other than `design …`, `ui …`, `mcp design-archive`;
 *   4  the name of one of idea-loop's skills or agents (`foreign`, from foreignNames).
 */
export function coupledLines({ file, text, foreign }) {
  const out = [];
  const foreignName = foreign.length ? named(foreign) : null;
  text.split('\n').forEach((l, i) => {
    const add = (rule) => out.push({ file, line: i + 1, rule, text: l.trim().slice(0, 120) });
    if (PLUGIN_NAME.test(l)) add(1);
    if (ISSUE_STATE.test(l)) add(2);
    if (foreignName && l.search(foreignName) >= 0) add(4);
  });
  if (/\.(md|json)$/.test(file)) {
    for (const { line, words } of dynaMentions(file, text)) {
      if (!isAllowedCommand(words)) out.push({ file, line, rule: 3, text: `dyna ${words.join(' ')}`.slice(0, 120) });
    }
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

/** Violations with the not-yet-decoupled files left out, and those of the listed files that no longer violate anything. */
export function withoutExempt(violations, exempt) {
  return {
    left: violations.filter((v) => !exempt.includes(v.file)),
    stale: exempt.filter((f) => !violations.some((v) => v.file === f)),
  };
}

export const show = ({ file, line, rule, text }) => `${file}:${line}  规则 ${rule}  ${text}`;
