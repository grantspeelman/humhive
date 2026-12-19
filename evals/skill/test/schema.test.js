// Checks the GraphQL operations lib/store.js sends (and the stand-in store
// answers) against the store's schema, schema.graphql at the repository's
// root, so renaming a field there breaks `rake skill:test` rather than the
// paid evals. A small reader of the schema's types and fields, enough for
// this: not a GraphQL parser.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { OPERATIONS } from '../lib/store.js';

// The schema's types: { Type: { field: { args: { name: type }, type } } }.
function readSchema(text) {
  const code = text.replace(/"""[\s\S]*?"""|"[^"\n]*"|#[^\n]*/g, '');
  const types = {};
  for (const [, name, body] of code.matchAll(/\btype\s+(\w+)\s*\{([^}]*)\}/g)) {
    types[name] = {};
    for (const [, field, args = '', type] of body.matchAll(/(\w+)\s*(?:\(([^)]*)\))?\s*:\s*([\w!\[\]]+)/g)) {
      const parsed = Object.fromEntries([...args.matchAll(/(\w+)\s*:\s*([\w!\[\]]+)/g)].map(([, n, t]) => [n, t]));
      types[name][field] = { args: parsed, type: type.replace(/[!\[\]]/g, '') };
    }
  }
  types.scalars = [...code.matchAll(/\bscalar\s+(\w+)/g)].map((m) => m[1]);
  return types;
}

// An operation's root type, variables ({ name: type }), root field, its
// arguments ({ arg: variable }) and the fields it selects.
function readOperation(text) {
  const match = text.match(/^\s*(mutation|query)?\s*(?:\(([^)]*)\))?\s*\{\s*(\w+)\s*(?:\(([^)]*)\))?\s*\{([^}]*)\}\s*\}\s*$/);
  assert.ok(match, `can't read the operation ${text}`);
  const [, kind = 'query', vars = '', field, args = '', selection] = match;
  return {
    root: kind === 'mutation' ? 'Mutation' : 'Query',
    variables: Object.fromEntries([...vars.matchAll(/\$(\w+)\s*:\s*([\w!\[\]]+)/g)].map(([, n, t]) => [n, t])),
    field,
    args: Object.fromEntries([...args.matchAll(/(\w+)\s*:\s*\$(\w+)/g)].map(([, a, v]) => [a, v])),
    selection: selection.trim().split(/\s+/),
  };
}

const schema = readSchema(readFileSync(new URL('../../../schema.graphql', import.meta.url), 'utf8'));

test('the schema reader finds the types it should', () => {
  assert.ok(schema.Query && schema.Mutation && schema.App, Object.keys(schema).join(', '));
});

for (const [name, text] of Object.entries(OPERATIONS)) {
  test(`lib/store.js's ${name} matches schema.graphql`, () => {
    const op = readOperation(text);
    const field = schema[op.root][op.field];
    assert.ok(field, `${op.root} has no field ${op.field}`);
    for (const [arg, variable] of Object.entries(op.args)) {
      assert.ok(field.args[arg], `${op.root}.${op.field} has no argument ${arg}`);
      assert.equal(op.variables[variable], field.args[arg], `$${variable}'s type differs from ${op.field}(${arg})'s`);
    }
    for (const [arg, type] of Object.entries(field.args)) {
      if (type.endsWith('!')) assert.ok(op.args[arg], `${op.field} needs ${arg}, which ${name} doesn't give`);
    }
    for (const selected of op.selection) {
      assert.ok(schema[field.type]?.[selected], `${field.type} has no field ${selected}`);
    }
  });
}

test('a renamed field would fail the check', () => {
  const renamed = readSchema('type Mutation { removeAnApp(slug: String!): App! } type App { slug: String! }');
  assert.equal(renamed.Mutation.removeApp, undefined);
  assert.deepEqual(renamed.Mutation.removeAnApp, { args: { slug: 'String!' }, type: 'App' });
});
