# Sample app: Recipe book

**What it tests:** Forms for adding recipes, search over saved entries and keeping them between visits (likely browser storage), plus a print button, which calls the print dialog from inside the sandboxed frame; `print()`, like `alert`, needs the frame's `allow-modals` token. It may also show photo uploads or images loaded from outside sources.

## Prompt

```text
I'd love a simple little recipe book for my kitchen, where I can add my recipes with a name, the ingredients and the steps, and have them still be there next time I open it. There should be a search box so I can quickly find a recipe by name or by an ingredient I have on hand. When I pick a recipe, I'd like a button to print it out neatly so I can stick it on the fridge. Please keep the whole thing small, cosy and easy to use. Give it to me as a single HTML file I can download.
```
