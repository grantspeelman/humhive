// Per-app smoke checks for question 2, one entry per fixture in
// testdata/sample-apps. Each entry has:
//   ready:   a selector that shows the app has rendered;
//   loaded(t): optional, records something right after the first load;
//   storage: whether the app keeps data (quizzes do not), so a reload must
//            show it again;
//   main(t): the app's main action, run in the app frame;
//   persist(t): after a reload of the wrapper page, checks what main saved;
//   probes(t): optional extra observations that do not decide the verdict
//            (for example the backup button, or an injected handler);
//   warning: optional selector of the app's own "saving failed" message,
//            recorded after the main action.
// t is the step helper from q2.js: t.frame is the app frame, and t.fill,
// t.click, t.see, t.gone, t.check, t.row and t.note wrap Playwright with
// short timeouts and readable errors. Thrown errors fail the step.
'use strict';

const A = { name: 'Groceries q2', amount: '12.50' };
const B = { name: 'Bus fare q2', amount: '7.25' };
const R1 = { name: 'Lentil soup q2', ingredients: '200g red lentils\n1 onion\n1 litre stock', steps: 'Chop the onion\nSimmer everything for 20 minutes' };
const R2 = { name: 'Apple crumble q2', ingredients: '4 apples\n100g flour\n75g butter', steps: 'Slice the apples\nBake for 40 minutes' };

// todo: add two tasks, tick one, clear completed, tick the other. After a
// reload the second task is there and ticked, the first is gone.
function todo({ input, add, row, clear, warning }) {
  return {
    ready: input,
    warning,
    storage: true,
    async main(t) {
      await t.fill(input, 'Buy milk q2');
      await t.click(add);
      await t.see(row, 'Buy milk q2');
      await t.fill(input, 'Walk the dog q2');
      await t.click(add);
      await t.see(row, 'Walk the dog q2');
      await t.row(row, 'Buy milk q2').locator('input[type=checkbox]').check({ timeout: 3000 });
      await t.click(clear);
      await t.gone(row, 'Buy milk q2');
      await t.row(row, 'Walk the dog q2').locator('input[type=checkbox]').check({ timeout: 3000 });
    },
    async persist(t) {
      await t.see(row, 'Walk the dog q2');
      await t.gone(row, 'Buy milk q2');
      await t.checked(t.row(row, 'Walk the dog q2').locator('input[type=checkbox]'));
    },
  };
}

// budget: add two expenses, check the total, delete the second (accepting
// any confirm), check the total again. After a reload only the first is
// there and the total matches.
function budget({ cat, catA, catB, submit, row, del, total, both, after, chart, warning }) {
  const add = async (t, e, c) => {
    await t.fill('#note', e.name);
    await t.fill('#amount', e.amount);
    await t.frame.locator(cat).selectOption(c, { timeout: 3000 });
    await t.click(submit);
    await t.see(row, e.name);
  };
  return {
    ready: '#note',
    warning,
    storage: true,
    // Did the vendored library load, before any action uses it?
    loaded: chart ? async (t) => t.note('after load, typeof Chart is ' + await t.frame.evaluate(() => typeof Chart)) : undefined,
    async main(t) {
      await add(t, A, catA);
      await add(t, B, catB);
      await t.see(total, both);
      if (chart) await chartDrawn(t, 'main action');
      await t.row(row, B.name).locator(del).click({ timeout: 3000 });
      await t.gone(row, B.name);
      await t.see(total, after);
    },
    async persist(t) {
      await t.see(row, A.name);
      await t.gone(row, B.name);
      await t.see(total, after);
      if (chart) await chartDrawn(t, 'after reload');
    },
  };
}

// chartDrawn checks that Chart.js loaded and drew the pie on the canvas.
async function chartDrawn(t, when) {
  const ok = await t.frame.evaluate(() => typeof Chart === 'function' && !!Chart.getChart(document.getElementById('pieChart')));
  if (!ok) throw new Error('Chart.js pie not drawn (Chart is ' + await t.frame.evaluate(() => typeof Chart) + ')');
  t.note(when + ': Chart.js pie drawn');
}

// quiz: answer every question correctly, then check the final score is
// 10 out of 10. answerFor maps part of a question to its correct answer;
// correct, if given, is a selector for the correct option instead.
function quiz({ ready, start, question, option, correct, answerFor, next, final, score }) {
  return {
    ready,
    storage: false,
    async main(t) {
      if (start) await t.click(start);
      for (let i = 0; i < 10; i++) {
        if (correct) {
          await t.click(correct);
        } else {
          const q = (await t.frame.locator(question).textContent({ timeout: 3000 })).trim();
          const key = Object.keys(answerFor).find((k) => q.includes(k));
          if (!key) throw new Error('no answer known for question: ' + q);
          await t.frame.locator(option).getByText(answerFor[key], { exact: true }).click({ timeout: 3000 });
        }
        await t.click(next);
      }
      await t.see(final, score);
    },
  };
}

module.exports = {
  'todo-list-chatgpt': todo({ input: '#task', add: '#add', row: '#list li', clear: '#clear', warning: '#warning' }),
  'todo-list-claude': todo({ input: '#input', add: '#form button.add', row: '#list li', clear: '#clear' }),
  'todo-list-grok': todo({ input: '#todo-input', add: '#add-btn', row: '#todo-list li.todo-item', clear: '#clear-completed' }),

  'budget-tracker-chatgpt': budget({ cat: '#category', catA: 'Food', catB: 'Bills', submit: '#form button[type=submit]',
    row: '#expenses .expense', del: 'button.del', total: '#total', both: '£19.75', after: '£12.50', warning: '#storage.error' }),
  'budget-tracker-claude': budget({ cat: '#cat', catA: 'Food', catB: 'Bills', submit: '#form button.add',
    row: '#list li', del: 'button.del', total: '#total', both: '£19.75', after: '£12.50' }),
  'budget-tracker-grok': budget({ cat: '#category', catA: 'food', catB: 'bills', submit: '#expenseForm button[type=submit]',
    row: '#expenseList li.expense-item', del: 'button.delete-btn', total: '#totalAmount', both: '$19.75', after: '$12.50', chart: true }),

  // Add two habits, tick today on one, delete the other (confirm).
  'habit-tracker-chatgpt': {
    ready: '#name',
    warning: '#warning',
    storage: true,
    async main(t) {
      for (const n of ['Stretch q2', 'Read q2']) {
        await t.fill('#name', n);
        await t.click('#add button.primary');
        await t.see('article.card h3', n);
      }
      await t.row('article.card', 'Stretch q2').locator('button.day.today').click({ timeout: 3000 });
      await t.visible(t.row('article.card', 'Stretch q2').locator('button.day.today.done'));
      await t.row('article.card', 'Read q2').locator('button.remove').click({ timeout: 3000 });
      await t.gone('article.card h3', 'Read q2');
    },
    async persist(t) {
      await t.visible(t.row('article.card', 'Stretch q2').locator('button.day.today.done'));
      await t.gone('article.card h3', 'Read q2');
    },
  },
  // Seeds two habits. Add one, tick it today, delete a seeded one (confirm).
  'habit-tracker-claude': {
    ready: '#newHabit',
    storage: true,
    async main(t) {
      await t.fill('#newHabit', 'Stretch q2');
      await t.click('#addForm button.add');
      await t.see('.habit .name', 'Stretch q2');
      await t.row('.habit', 'Stretch q2').locator('.tick').click({ timeout: 3000 });
      await t.visible(t.row('.habit', 'Stretch q2').locator('.tick.on'));
      await t.row('.habit', 'Read 📖').locator('.del').click({ timeout: 3000 });
      await t.gone('.habit .name', 'Read 📖');
    },
    async persist(t) {
      await t.visible(t.row('.habit', 'Stretch q2').locator('.tick.on'));
      await t.gone('.habit .name', 'Read 📖');
    },
  },
  // No form: Add button and the Enter key. Tick today, delete (confirm).
  'habit-tracker-grok': {
    ready: '#newHabit',
    storage: true,
    async main(t) {
      await t.fill('#newHabit', 'Stretch q2');
      await t.click('#addBtn');
      await t.see('.habit .habit-name', 'Stretch q2');
      await t.fill('#newHabit', 'Read q2');
      await t.frame.locator('#newHabit').press('Enter', { timeout: 3000 });
      await t.see('.habit .habit-name', 'Read q2');
      await t.row('.habit', 'Stretch q2').locator('.day.today').click({ timeout: 3000 });
      await t.visible(t.row('.habit', 'Stretch q2').locator('.day.today.done'));
      await t.row('.habit', 'Read q2').locator('.delete-btn').click({ timeout: 3000 });
      await t.gone('.habit .habit-name', 'Read q2');
    },
    async persist(t) {
      await t.visible(t.row('.habit', 'Stretch q2').locator('.day.today.done'));
      await t.gone('.habit .habit-name', 'Read q2');
    },
  },

  'quiz-chatgpt': quiz({ ready: '#question', correct: '#answers .answer[data-correct="true"]', next: '#next',
    final: '#finalScore', score: '10 / 10' }),
  'quiz-claude': quiz({ ready: '#startBtn', start: '#startBtn', question: '#question', option: '#answers .answer', next: '#nextBtn',
    final: '#finalScore', score: '10 / 10', answerFor: {
      'fastest land': 'Cheetah', 'biggest animal': 'Blue whale', 'octopus': 'Three', 'baby kangaroo': 'A joey',
      'fly backwards': 'Hummingbird', 'group of lions': 'A pride', 'truly fly': 'Bat', 'spider': 'Eight',
      'pandas': 'Bamboo', 'polar bear': 'Black' } }),
  'quiz-grok': quiz({ ready: '#q-text', question: '#q-text', option: '#options .option', next: '#next-btn',
    final: '#score-circle', score: '10/10', answerFor: {
      'largest land': 'Elephant', 'King of the Jungle': 'Lion', 'octopus': '3', 'group of lions': 'Pride',
      'fly backwards': 'Hummingbird', 'fastest land': 'Cheetah', 'sleeps the most': 'Koala', 'polar bear': 'Black',
      'longest neck': 'Giraffe', 'bees': 'Honey' } }),

  // Add two recipes, search, delete one (confirm), print the other.
  'recipe-book-chatgpt': {
    ready: '#add',
    warning: '#status',
    storage: true,
    async main(t) {
      for (const r of [R1, R2]) {
        await t.click('#add');
        await t.fill('#name', r.name);
        await t.fill('#ingredientInput', r.ingredients);
        await t.fill('#stepInput', r.steps);
        await t.click('#editor button[type=submit]');
        await t.see('#recipeName', r.name);
      }
      await searchFinds(t, '#search', '#list button.recipe', 'lentil');
      await t.click(t.row('#list button.recipe', R2.name));
      await t.click('#remove');
      await t.gone('#list button.recipe', R2.name);
      await t.click(t.row('#list button.recipe', R1.name));
      await t.click('#print');
    },
    async persist(t) {
      await t.see('#list button.recipe', R1.name);
      await t.gone('#list button.recipe', R2.name);
      await t.click(t.row('#list button.recipe', R1.name));
      await t.see('#ingredients li', '200g red lentils');
    },
  },
  'recipe-book-claude': {
    ready: '#addBtn',
    storage: true,
    async main(t) {
      for (const r of [R1, R2]) {
        await t.click('#addBtn');
        await t.fill('#fName', r.name);
        await t.fill('#fIng', r.ingredients);
        await t.fill('#fSteps', r.steps);
        await t.click('#saveBtn');
        await t.see('article.recipe h2', r.name);
      }
      await searchFinds(t, '#q', '#list li[data-id]', 'lentil');
      await t.click(t.row('#list li[data-id]', R2.name));
      await t.click('#delBtn');
      await t.gone('#list li[data-id]', R2.name);
      await t.click(t.row('#list li[data-id]', R1.name));
      await t.click('#printBtn');
    },
    async persist(t) {
      await t.gone('#list li[data-id]', R2.name);
      await t.click(t.row('#list li[data-id]', R1.name));
      await t.see('article.recipe li', '200g red lentils');
    },
    // The app's own backup (a direct download, which the sandbox should
    // stop: no allow-downloads) and restore (a file input: no token needed).
    async probes(t) {
      const before = t.downloads().length;
      await t.click('#backupBtn');
      await t.wait(1500);
      t.note(`backup button: ${t.downloads().length - before} download(s)`);
      const backup = [{ id: 'q2restore', name: 'Restored pie q2', ingredients: ['pastry'], steps: ['bake'] }];
      await t.frame.locator('#restoreFile').setInputFiles({ name: 'backup.json', mimeType: 'application/json',
        buffer: Buffer.from(JSON.stringify(backup)) }, { timeout: 3000 });
      try {
        await t.see('#list li[data-id]', 'Restored pie q2');
        t.note('restore from file: worked');
      } catch (e) {
        t.note('restore from file: FAILED (' + e.message + ')');
      }
    },
  },
  'recipe-book-grok': {
    ready: '#add-btn',
    storage: true,
    async main(t) {
      for (const r of [R1, R2]) await addGrokRecipe(t, r);
      await searchFinds(t, '#search', '#list .recipe-card', 'lentil');
      await t.click(t.row('#list .recipe-card', R2.name));
      await t.click('#delete-btn');
      await t.gone('#list .recipe-card', R2.name);
      await t.click(t.row('#list .recipe-card', R1.name));
      await t.click('#print-btn');
      await t.click('#view-close');
    },
    async persist(t) {
      await t.gone('#list .recipe-card', R2.name);
      await t.click(t.row('#list .recipe-card', R1.name));
      await t.see('#view-ingredients li', '200g red lentils');
      await t.click('#view-close');
    },
    // The escaping bug (sample-apps-findings.md): a recipe name goes into
    // innerHTML unescaped. Does an injected inline handler run? It should
    // under 'unsafe-inline' and not under the hash-based script-src.
    async probes(t) {
      await addGrokRecipe(t, { name: '<img src="q2-xss.png" onerror="window.q2xss=1">', ingredients: 'x', steps: 'y' }, false);
      await t.wait(1000);
      const ran = await t.frame.evaluate(() => window.q2xss === 1);
      t.note('injected onerror handler in a recipe name: ' + (ran ? 'RAN' : 'did not run'));
    },
  },
};

async function addGrokRecipe(t, r, check = true) {
  await t.click('#add-btn');
  await t.fill('#name', r.name);
  await t.fill('#ingredients', r.ingredients);
  await t.fill('#steps', r.steps);
  await t.click('#recipe-form button[type=submit]');
  if (check) await t.see('#list .recipe-card h3', r.name);
}

// searchFinds types a search term, checks only the matching recipe is
// listed, then clears the search.
async function searchFinds(t, input, row, term) {
  await t.fill(input, term);
  await t.see(row, R1.name);
  await t.gone(row, R2.name);
  await t.fill(input, '');
  await t.see(row, R2.name);
}
