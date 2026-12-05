# Sample app prompts

Five prompts for the [packaging spike](../packaging.md). They show what Claude, ChatGPT and Grok do naturally, with no help from us, when a non-technical person asks for a small app. The results are fixtures for the packaging spike and the starting point for the first static build skill (see Supply chain in [BRAINSTORM.md](../../../BRAINSTORM.md)).

## Prompts

- [todo-list.md](todo-list.md): a plain todo list that remembers itself.
- [budget-tracker.md](budget-tracker.md): monthly spending with a pie chart.
- [habit-tracker.md](habit-tracker.md): daily habits on a month calendar.
- [quiz.md](quiz.md): a colourful animal quiz with a score.
- [recipe-book.md](recipe-book.md): saved recipes with search and printing.

Each file has a "What it tests" note and the prompt itself.

## How to run

- Start a fresh chat on each assistant, with no custom instructions, memory, projects or skills.
- Use the default model and note its name.
- Paste the prompt exactly. Do not edit a prompt between assistants, so the results can be compared.
- If the answer is not a single HTML file (for example React `.jsx` code, or several files), ask once: "Can you give it to me as a single HTML file I can download?" Note that it needed asking.
- Do not fix or edit the output.

## What to note

For each run, note (for example in the pull request description or a comment on it, which are harder to lose than a commit message) the prompt, assistant, model, date, whether the follow-up was needed, how the file was obtained (a download button, or code copied from the chat or a canvas or artifact panel), and anything notable, such as a refusal, questions asked back, or code split across files.

The first round (December 2026) did not note these details (see [sample-apps-findings.md](../sample-apps-findings.md)); later runs should.

## Where to save

Save each result unchanged in `testdata/sample-apps/`, the fixture folder named in the spike plan, one file per prompt per assistant:

```
<prompt>-<assistant>.html    for example budget-tracker-chatgpt.html
```
