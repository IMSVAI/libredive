// GFM's literal autolinks accept non-ASCII text as part of a URL. In Korean,
// a postposition directly after a link is normally prose, not part of the URL.
// Only change GFM literal links: explicit Markdown and <autolinks> are left to
// the Markdown parser, as are code spans and blocks.
type Node = {
  type: string;
  value?: string;
  url?: string;
  children?: Node[];
  position?: { start?: { offset?: number }; end?: { offset?: number } };
};

const URL_CHAR = /^[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]$/;
const HEX = /^[0-9a-fA-F]{2}$/;
const TRAILING = /[.,;:!?'"]/;
const PAIRS: Record<string, string> = { ")": "(", "]": "[", "}": "{" };

export function literalLinkEnd(text: string): number {
  let end = 0;
  while (end < text.length && URL_CHAR.test(text[end])) {
    if (text[end] === "%" && !HEX.test(text.slice(end + 1, end + 3))) break;
    end++;
  }
  const stack: string[] = [];
  const unmatched = new Set<number>();
  for (let index = 0; index < end; index++) {
    const char = text[index];
    if (char === "(" || char === "[" || char === "{") stack.push(char);
    else if (PAIRS[char]) {
      if (stack[stack.length - 1] === PAIRS[char]) stack.pop();
      else unmatched.add(index);
    }
  }
  while (end > 0) {
    const last = text[end - 1];
    if (TRAILING.test(last)) { end--; continue; }
    if (unmatched.has(end - 1)) { end--; continue; }
    break;
  }
  return end;
}

export function remarkLiteralLinks() {
  return (tree: Node, file: { value: string | Uint8Array }) => {
    const source = String(file.value);
    const walk = (parent: Node) => {
      if (!parent.children) return;
      const result: Node[] = [];
      for (const child of parent.children) {
        const offset = child.position?.start?.offset;
        const text = child.children?.[0]?.value || "";
        // GFM's post-processing can create literal links without position
        // metadata (for example after an opening quote). Explicit Markdown
        // links retain positions, while these nodes have identical text/URL.
        const plainURL = /^www\./i.test(text) ? `http://${text}` : text;
        const literal = child.type === "link" && child.children?.length === 1 &&
          child.children[0].type === "text" && /^(?:https?:\/\/|www\.)/i.test(text) &&
          (offset !== undefined ? /^(?:https?:\/\/|www\.)/i.test(source.slice(offset)) : child.url === plainURL);
        if (!literal) { walk(child); result.push(child); continue; }
        const end = literalLinkEnd(text);
        if (end === text.length) { result.push(child); continue; }
        const label = text.slice(0, end);
        const href = /^www\./i.test(label) ? `http://${label}` : label;
        try {
          const parsed = new URL(href);
          if (!/^https?:$/.test(parsed.protocol) || !parsed.hostname || /^www\.$/i.test(label)) throw new Error();
          child.url = href;
          child.children = [{ type: "text", value: label }];
          result.push(child);
          if (text.slice(end)) result.push({ type: "text", value: text.slice(end) });
        } catch {
          result.push({ type: "text", value: text });
        }
      }
      parent.children = result;
    };
    walk(tree);
  };
}
