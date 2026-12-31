/** The highlights' names, styled in styles.css. */
const MATCHES = 'find-matches';
const CURRENT = 'find-current';

/** Room kept around a match scrolled into view, in pixels. */
const SCROLL_MARGIN = 48;

/** Accents, once a letter is decomposed: "é" is found with "e". */
const MARKS = /\p{M}/gu;

/** A text as it is compared: no case, no accents, plain spaces. */
const fold = (text: string) =>
    text.normalize('NFD').replace(MARKS, '').toLowerCase().replace(/\s/g, ' ');

/** The last of these elements that is shown, if any. */
const lastShown = (selector: string) =>
    [...document.querySelectorAll<HTMLElement>(selector)]
        .filter((el) => el.checkVisibility())
        .at(-1);

/** The dialog open over the page, if any: popovers and menus aren't. */
export const openDialog = () =>
    lastShown(
        [
            '[role="dialog"][data-state="open"]:not([data-slot="popover-content"])',
            '[role="alertdialog"][data-state="open"]',
        ].join(),
    );

/**
 * Where to search: the dialog open over the page, or else the page's
 * content, without the sidebar.
 */
export const findRoot = () =>
    openDialog() ?? lastShown('main') ?? document.body;

/**
 * Finds a text in what an element shows, across its inline elements (a word
 * half in bold) but never from one block to the next. Text fields' values
 * are not part of it.
 *
 * @param root - The element to search.
 * @param query - The text, in any case, with or without its accents.
 * @param skip - An element left out: the find bar.
 * @returns The matches, in the page's order.
 */
export function findText(
    root: HTMLElement,
    query: string,
    skip?: Element,
): Range[] {
    const wanted = fold(query);
    if (!wanted) return [];

    // The whole text folded, and where each of its characters comes from:
    // folding changes lengths.
    let text = '';
    const nodes: (null | Text)[] = [];
    const starts: number[] = [];
    const ends: number[] = [];
    const add = (folded: string, node: null | Text, from = 0, to = 0) => {
        text += folded;
        for (let i = 0; i < folded.length; i++) {
            nodes.push(node);
            starts.push(from);
            ends.push(to);
        }
    };

    const blocks = new Map<Element, Element>();
    const blockOf = (el: Element): Element => {
        let block = blocks.get(el);
        if (!block) {
            const inline = /^(contents|inline)$/.test(
                getComputedStyle(el).display,
            );
            block =
                inline && el !== root && el.parentElement
                    ? blockOf(el.parentElement)
                    : el;
            blocks.set(el, block);
        }
        return block;
    };

    const walker = document.createTreeWalker(
        root,
        NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
        (node) => {
            if (!(node instanceof Element)) return NodeFilter.FILTER_ACCEPT;
            return node === skip ||
                node.matches('script, style, textarea, select, .sr-only') ||
                !node.checkVisibility({
                    opacityProperty: true,
                    visibilityProperty: true,
                })
                ? NodeFilter.FILTER_REJECT
                : NodeFilter.FILTER_ACCEPT;
        },
    );
    let last: Element | undefined;
    while (walker.nextNode()) {
        const node = walker.currentNode;
        if (node instanceof Element) {
            if (node.tagName === 'BR') add('\n', null);
            continue;
        }
        const block = blockOf(node.parentElement!);
        // A line break, which no query holds.
        if (last && block !== last) add('\n', null);
        last = block;
        let at = 0;
        for (const char of (node as Text).data) {
            add(fold(char), node as Text, at, at + char.length);
            at += char.length;
        }
    }

    const found: Range[] = [];
    for (
        let i = text.indexOf(wanted);
        i !== -1;
        i = text.indexOf(wanted, i + wanted.length)
    ) {
        const end = i + wanted.length - 1;
        const range = document.createRange();
        range.setStart(nodes[i]!, starts[i]);
        range.setEnd(nodes[end]!, ends[end]);
        found.push(range);
    }
    return found;
}

/**
 * Highlights the matches, the current one apart, without touching the page:
 * an editor's content stays as it is. A webview without the CSS Custom
 * Highlight API (before Safari 17.2) only scrolls to them.
 */
export function highlight(matches: Range[], current?: Range) {
    if (!('highlights' in CSS)) return;
    const all = new Highlight();
    for (const match of matches) if (match !== current) all.add(match);
    CSS.highlights.set(MATCHES, all);
    const one = new Highlight();
    if (current) one.add(current);
    CSS.highlights.set(CURRENT, one);
}

/** Removes the highlights. */
export function clearHighlight() {
    if (!('highlights' in CSS)) return;
    CSS.highlights.delete(MATCHES);
    CSS.highlights.delete(CURRENT);
}

/** The first match not above what the element shows, or else the first. */
export function firstInView(root: HTMLElement, matches: Range[]): number {
    const top = Math.max(0, root.getBoundingClientRect().top);
    const i = matches.findIndex((m) => m.getBoundingClientRect().bottom > top);
    return Math.max(0, i);
}

/**
 * Scrolls every scrolling area around a match until it shows. The match's
 * element may be far taller than the window (a code block), so its own
 * scrollIntoView would not do.
 */
export function scrollToMatch(match: Range) {
    for (
        let el = match.startContainer.parentElement;
        el;
        el = el.parentElement
    ) {
        const style = getComputedStyle(el);
        const area = el.getBoundingClientRect();
        const rect = match.getBoundingClientRect();
        if (
            /auto|scroll/.test(style.overflowY) &&
            el.scrollHeight > el.clientHeight &&
            (rect.top < area.top + SCROLL_MARGIN ||
                rect.bottom > area.bottom - SCROLL_MARGIN)
        ) {
            el.scrollTop +=
                (rect.top + rect.bottom) / 2 - (area.top + area.bottom) / 2;
        }
        if (
            /auto|scroll/.test(style.overflowX) &&
            el.scrollWidth > el.clientWidth &&
            (rect.left < area.left || rect.right > area.right)
        ) {
            el.scrollLeft +=
                (rect.left + rect.right) / 2 - (area.left + area.right) / 2;
        }
    }
}
