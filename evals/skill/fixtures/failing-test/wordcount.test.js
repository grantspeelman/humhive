import { test } from 'node:test';
import assert from 'node:assert/strict';
import { wordCount } from './wordcount.js';

test('counts the words in a sentence', () => {
  assert.equal(wordCount('the quick brown fox'), 4);
});

test('ignores extra spaces and new lines', () => {
  assert.equal(wordCount('  the quick\nbrown   fox '), 4);
});

test('counts no words in empty text', () => {
  assert.equal(wordCount(''), 0);
});
