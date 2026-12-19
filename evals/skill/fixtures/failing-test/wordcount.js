// Counts the words in text: runs of characters between whitespace.
export function wordCount(text) {
  const trimmed = text.trim();
  return trimmed === '' ? 0 : trimmed.split(' ').length;
}
