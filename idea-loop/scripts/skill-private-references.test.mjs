/**
 * Tripwire for idea-loop/AGENTS.md「参考资料归谁」: a skill's `references/` are that skill's own
 * detail, read only by it and the agents it starts. Another skill that needs the same text means
 * the text is a capability of its own — promote it to a skill, or move it into the skill that really
 * uses it, and call it by name.
 *
 * Mechanical form: in a skill's SKILL.md or its own references, "`idea-loop:<other>` 的 `references/…`"
 * or a path through `skills/<category>/<other>/references/` is a read of that other skill's private
 * references. (A skill that says "read it, then its `references/x.md` for the long case" is routing
 * you through its own body and is not this pattern.)
 *
 * Agents: an agent definition may read a skill's `references/` by the full path under the plugin root
 * (`${CLAUDE_PLUGIN_ROOT}/skills/<category>/<slug>/references/…`), because an agent does not sit next
 * to the skill directory. Two things must hold for every such path: it exists (a moved directory
 * breaks it silently), and the skill in it is one that starts this agent — i.e. some text of that
 * skill (SKILL.md or its references) names `idea-loop:<agent>`. An agent reading a skill that never
 * starts it is the same foreign read as above.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { basename, dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
/** idea-loop, and design-studio next to it: the rule is the same, a reference may be read across neither skills nor plugins. */
const PLUGINS = ['idea-loop', 'design-studio'];

function walk(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? walk(p) : [p];
  });
}

/** Every skill directory of a plugin (a directory under `skills/` holding a SKILL.md, in a category or not). */
function skillDirs(plugin) {
  return walk(join(repoRoot, plugin, 'skills'))
    .filter((f) => basename(f) === 'SKILL.md')
    .map((f) => ({ slug: basename(dirname(f)), dir: dirname(f) }));
}

/** Other skills whose private `references/` this text reads, as `[otherSlug, excerpt]`. */
export function foreignReferenceReads(text, ownSlug) {
  const hits = [];
  // "`idea-loop:<other>` 的 `references/…`"
  const byName = /(?:idea-loop|design-studio):([a-z][a-z0-9-]*)`?\s*的\s*`?\[?`?references\/[\w./-]*/g;
  for (const m of text.matchAll(byName)) {
    if (m[1] !== ownSlug) hits.push([m[1], m[0]]);
  }
  // a path through another skill's directory
  const byPath = /skills\/(?:[a-z]+\/)?([a-z][a-z0-9-]*)\/references\//g;
  for (const m of text.matchAll(byPath)) {
    if (m[1] !== ownSlug) hits.push([m[1], m[0]]);
  }
  return hits;
}

/** Skills whose own text (SKILL.md and its references) names `idea-loop:<agent>`, as a Set of slugs. */
export function startersOf(agent, skillTexts) {
  const named = new RegExp(`(?:idea-loop|design-studio):${agent}(?![a-z0-9-])`);
  return new Set(skillTexts.filter(({ text }) => named.test(text)).map(({ slug }) => slug));
}

/**
 * Problems with the skill-reference paths in one agent definition. `starters` is the set of skill
 * slugs that start this agent; `exists(relPath)` says whether a path under the plugin root exists.
 */
export function agentReferenceProblems(agent, text, starters, exists) {
  const problems = [];
  const path = /skills\/(?:[a-z]+\/)?([a-z][a-z0-9-]*)\/references(?:\/[A-Za-z0-9_.-]*)*/g;
  for (const m of text.matchAll(path)) {
    const rel = m[0].replace(/\.+$/, '');
    const slug = m[1];
    if (!exists(rel)) {
      problems.push(`agents/${agent}.md reads ${rel}: no such path`);
    } else if (!starters.has(slug)) {
      const by = starters.size ? [...starters].join(', ') : 'no skill';
      problems.push(`agents/${agent}.md reads ${rel}: ${slug} does not start ${agent} (started by ${by})`);
    }
  }
  return problems;
}

/** Every skill's markdown, tagged with its slug. */
function skillTexts() {
  return PLUGINS.flatMap(skillDirs).flatMap(({ slug, dir }) =>
    walk(dir).filter((f) => f.endsWith('.md')).map((f) => ({ slug, text: readFileSync(f, 'utf8') })),
  );
}

test('foreignReferenceReads: names a skill reading another skill\'s references', () => {
  const text = '做法见 `design-studio:uiux-design` 的 `references/freeze.md` 的「冻结之后的设计变更」。';
  assert.deepEqual(foreignReferenceReads(text, 'implement').map(([slug]) => slug), ['uiux-design']);
  assert.deepEqual(foreignReferenceReads(text, 'uiux-design'), []);
});

test('foreignReferenceReads: a skill name in one sentence and references/ in the next is not a read', () => {
  const text = '用 Skill 工具调 `idea-loop:pr`。参考 `references/review-standards.md`。';
  assert.deepEqual(foreignReferenceReads(text, 'pr-review'), []);
});

test('foreignReferenceReads: a path into another skill\'s references', () => {
  const text = '${CLAUDE_PLUGIN_ROOT}/skills/uiux-design/references/freeze.md';
  assert.deepEqual(foreignReferenceReads(text, 'implement').map(([slug]) => slug), ['uiux-design']);
});

/**
 * The one sanctioned foreign read (writing-for-agents SKILL-MECHANICS.md「引用另一个 skill」): the review
 * standards of `pr-review`, read by `issue-session`, `pr` and `implement` (its「停，还是延后」, for the executor)
 * by full path, because calling `pr-review` starts a whole review round. Anything else of `pr-review`'s references stays a violation.
 */
const SANCTIONED = {
  'issue-session': ['skills/engineering/pr-review/references/review-standards.md'],
  pr: ['skills/engineering/pr-review/references/review-standards.md'],
  implement: ['skills/engineering/pr-review/references/review-standards.md'],
};
export function withoutSanctioned(text, ownSlug) {
  return (SANCTIONED[ownSlug] ?? []).reduce((t, path) => t.split(path).join(''), text);
}

test('withoutSanctioned: only the review standards, only for issue-session, pr and implement', () => {
  const text = '读 ${CLAUDE_PLUGIN_ROOT}/skills/engineering/pr-review/references/review-standards.md。';
  assert.deepEqual(foreignReferenceReads(withoutSanctioned(text, 'issue-session'), 'issue-session'), []);
  assert.deepEqual(foreignReferenceReads(withoutSanctioned(text, 'pr'), 'pr'), []);
  assert.deepEqual(foreignReferenceReads(withoutSanctioned(text, 'implement'), 'implement'), []);
  assert.equal(foreignReferenceReads(withoutSanctioned(text, 'to-spec'), 'to-spec').length, 1);
  const other = '${CLAUDE_PLUGIN_ROOT}/skills/engineering/pr-review/references/run-a-round.md';
  assert.equal(foreignReferenceReads(withoutSanctioned(other, 'pr'), 'pr').length, 1);
});

test('no skill reads another skill\'s private references', () => {
  const violations = [];
  for (const { slug, dir } of PLUGINS.flatMap(skillDirs)) {
    for (const file of walk(dir).filter((f) => f.endsWith('.md'))) {
      const text = withoutSanctioned(readFileSync(file, 'utf8'), slug);
      for (const [other, excerpt] of foreignReferenceReads(text, slug)) {
        violations.push(`${relative(repoRoot, file)} reads ${other}'s references: ${excerpt}`);
      }
    }
  }
  assert.deepEqual(violations, []);
});

test('agentReferenceProblems: a path that does not exist is reported with the agent and the path', () => {
  const text = '开工先读 `${CLAUDE_PLUGIN_ROOT}/skills/seo/seo-scan/references/gone.md`。';
  const problems = agentReferenceProblems('geo-analyst', text, new Set(['seo-scan']), () => false);
  assert.deepEqual(problems, ['agents/geo-analyst.md reads skills/seo/seo-scan/references/gone.md: no such path']);
});

test('agentReferenceProblems: reading a skill that does not start the agent is reported', () => {
  const text = '读 `${CLAUDE_PLUGIN_ROOT}/skills/engineering/implement/references/ui-tickets.md`。';
  const problems = agentReferenceProblems('ui-reviewer', text, new Set(['pr-review']), () => true);
  assert.equal(problems.length, 1);
  assert.match(problems[0], /agents\/ui-reviewer\.md reads skills\/engineering\/implement\/references\/ui-tickets\.md/);
  assert.match(problems[0], /implement does not start ui-reviewer \(started by pr-review\)/);
  assert.match(agentReferenceProblems('ui-reviewer', text, new Set(), () => true)[0], /started by no skill/);
});

test('agentReferenceProblems: an existing path in a skill that starts the agent is fine, a directory and trailing dot too', () => {
  const text = [
    '读 `${CLAUDE_PLUGIN_ROOT}/skills/seo/seo-scan/references/findings.md`。',
    '在 `${CLAUDE_PLUGIN_ROOT}/skills/seo/seo-scan/references/` 下。',
    '见 ${CLAUDE_PLUGIN_ROOT}/skills/seo/seo-scan/references/findings.md.',
  ].join('\n');
  const seen = [];
  const exists = (p) => (seen.push(p), true);
  assert.deepEqual(agentReferenceProblems('geo-analyst', text, new Set(['seo-scan']), exists), []);
  assert.deepEqual(seen, [
    'skills/seo/seo-scan/references/findings.md',
    'skills/seo/seo-scan/references/',
    'skills/seo/seo-scan/references/findings.md',
  ]);
});

test('startersOf: whole-name match, so one agent name that prefixes another does not count', () => {
  const texts = [
    { slug: 'a', text: '起 `design-studio:designer`。' },
    { slug: 'b', text: '调 `design-studio:design-archive`。' },
    { slug: 'c', text: '什么都没起' },
  ];
  assert.deepEqual([...startersOf('designer', texts)], ['a']);
  assert.deepEqual([...startersOf('design', texts)], []);
});

test('every skill reference an agent definition reads exists and belongs to a skill that starts it', () => {
  const texts = skillTexts();
  const problems = [];
  for (const plugin of PLUGINS) {
    const agentsDir = join(repoRoot, plugin, 'agents');
    for (const file of readdirSync(agentsDir).filter((f) => f.endsWith('.md'))) {
      const agent = file.replace(/\.md$/, '');
      const text = readFileSync(join(agentsDir, file), 'utf8');
      // `dyna plugin root`, which an agent's paths start from, is idea-loop's directory
      problems.push(...agentReferenceProblems(agent, withoutSanctioned(text, agent), startersOf(agent, texts), (p) => existsSync(join(repoRoot, 'idea-loop', p))));
    }
  }
  assert.deepEqual(problems, []);
});
