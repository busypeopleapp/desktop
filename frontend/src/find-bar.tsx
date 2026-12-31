import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

import { Button } from '@busypeople/ui/components/button';
import { cn } from '@busypeople/ui/lib/utils';

import {
    clearHighlight,
    findRoot,
    findText,
    firstInView,
    highlight,
    openDialog,
    scrollToMatch,
} from '@desktop/find';
import useI18N from '@desktop/i18n';
import { Events } from '@wailsio/runtime';
import { ChevronDown, ChevronUp, X } from 'lucide-react';

/** How long the page is left still before it is searched again. */
const REFRESH_DELAY_MS = 150;

/**
 * Find in the page, as browsers have it and the webview doesn't: ⌘F opens
 * it, ⌘G and ⇧⌘G go to the next and previous match (Go's, the window's key
 * bindings and the Edit menu).
 */
export function FindBar() {
    // How many times ⌘F was pressed since it opened; 0, closed.
    const [asked, setAsked] = useState(0);
    const [query, setQuery] = useState('');
    const stepRef = useRef<(by: -1 | 1) => void>(null);

    useEffect(() => {
        const open = () => setAsked((n) => n + 1);
        const go = (by: -1 | 1) => () => {
            if (stepRef.current) stepRef.current(by);
            else open();
        };
        const offs = [
            Events.On('find:open', open),
            Events.On('find:next', go(1)),
            Events.On('find:previous', go(-1)),
        ];
        return () => offs.forEach((off) => off());
    }, []);

    const close = useCallback(() => setAsked(0), []);
    if (!asked) return null;
    return (
        <OpenFindBar
            asked={asked}
            query={query}
            stepRef={stepRef}
            onClose={close}
            onQuery={setQuery}
        />
    );
}

/** The bar while it is open. */
function OpenFindBar({
    asked,
    onClose,
    onQuery,
    query,
    stepRef,
}: {
    /** Changes when ⌘F is pressed again: back to the field. */
    asked: number;
    onClose: () => void;
    onQuery: (query: string) => void;
    query: string;
    /** Given the way to go to the next or previous match. */
    stepRef: React.RefObject<((by: -1 | 1) => void) | null>;
}) {
    const { __ } = useI18N();
    // Its own element, moved into the dialog open over the page: a modal
    // dialog keeps the focus, and closes on a click outside. As a popover it
    // still shows above everything, at the window's corner.
    const [host] = useState(() => {
        const el = document.createElement('div');
        el.popover = 'manual';
        el.className = cn(
            'bg-transparent',
            'fixed',
            'inset-auto',
            'm-0',
            'overflow-visible',
            'p-0',
            'right-4',
            'top-3',
        );
        return el;
    });
    const input = useRef<HTMLInputElement>(null);
    const matches = useRef<Range[]>([]);
    const [found, setFound] = useState({ count: 0, index: 0 });
    const index = useRef(0);

    const show = useCallback((at: number, scroll: boolean) => {
        const list = matches.current;
        index.current = at;
        highlight(list, list[at]);
        if (scroll && list[at]) scrollToMatch(list[at]);
        setFound((was) =>
            was.count === list.length && was.index === at
                ? was
                : { count: list.length, index: at },
        );
    }, []);

    // The bar in its place, and the focus back where it was once closed.
    useEffect(() => {
        const before = document.activeElement;
        return () => {
            host.remove();
            clearHighlight();
            if (before instanceof HTMLElement && before.isConnected) {
                before.focus({ preventScroll: true });
            }
        };
    }, [host]);

    // Searches as the text changes, then as the page does (another page, a
    // dialog, live changes), without scrolling it then.
    useEffect(() => {
        const place = () => {
            const parent = openDialog() ?? document.body;
            if (host.parentElement !== parent) parent.append(host);
            if (!host.matches(':popover-open')) host.showPopover();
        };
        place();
        const root = findRoot();
        matches.current = findText(root, query, host);
        show(firstInView(root, matches.current), true);

        const refresh = () => {
            place();
            // The current match, before the page's change moved it.
            const was = matches.current[index.current];
            const node = was?.startContainer;
            const offset = was?.startOffset;
            matches.current = findText(findRoot(), query, host);
            const same = matches.current.findIndex(
                (m) => m.startContainer === node && m.startOffset === offset,
            );
            const last = Math.max(0, matches.current.length - 1);
            show(same === -1 ? Math.min(index.current, last) : same, false);
        };
        let timer: ReturnType<typeof setTimeout> | undefined;
        const observer = new MutationObserver((changes) => {
            if (changes.every((c) => host.contains(c.target))) return;
            // Not put off by each change: a page that never stops changing
            // (a timer) is searched too.
            timer ??= setTimeout(() => {
                timer = undefined;
                refresh();
            }, REFRESH_DELAY_MS);
        });
        observer.observe(document.body, {
            attributeFilter: ['data-state', 'hidden', 'open'],
            characterData: true,
            childList: true,
            subtree: true,
        });
        return () => {
            clearTimeout(timer);
            observer.disconnect();
        };
    }, [host, query, show]);

    // After the bar is placed: an element outside the page takes no focus.
    useEffect(() => {
        input.current?.focus();
        input.current?.select();
    }, [/* effect dep */ asked]);

    const go = useCallback(
        (by: -1 | 1) => {
            const count = matches.current.length;
            if (count) show((index.current + by + count) % count, true);
        },
        [show],
    );
    useEffect(() => {
        stepRef.current = go;
        return () => {
            stepRef.current = null;
        };
    }, [go, stepRef]);

    // Escape closes the bar, not the dialog it is in: dialogs listen on the
    // document, so this comes before them.
    useEffect(() => {
        const onKeyDown = (e: KeyboardEvent) => {
            if (e.key !== 'Escape' || e.isComposing) return;
            if (!host.contains(document.activeElement)) return;
            e.preventDefault();
            e.stopImmediatePropagation();
            onClose();
        };
        window.addEventListener('keydown', onKeyDown, { capture: true });
        return () =>
            window.removeEventListener('keydown', onKeyDown, { capture: true });
    }, [host, onClose]);

    const { count, index: at } = found;
    let status = '';
    if (count) status = __('%s of %s', String(at + 1), String(count));
    else if (query) status = __('No results');

    return createPortal(
        <div
            aria-label={__('Find in page')}
            className={cn(
                'bg-popover',
                'border',
                'flex',
                'gap-1',
                'items-center',
                'p-1.5',
                'pl-3',
                'rounded-lg',
                'shadow-lg',
                'text-popover-foreground',
                'text-sm',
            )}
            role="search"
            // The field keeps the focus when a button is clicked: WebKit
            // gives it to no button, but to the dialog around, which Escape
            // would then close.
            onMouseDown={(e) => {
                if (e.target !== input.current) e.preventDefault();
            }}
        >
            <input
                aria-label={__('Find in page')}
                autoComplete="off"
                autoCorrect="off"
                className={cn(
                    'bg-transparent',
                    'outline-none',
                    'placeholder:text-muted-foreground',
                    'w-48',
                )}
                placeholder={__('Find in page')}
                ref={input}
                spellCheck={false}
                type="text"
                value={query}
                onChange={(e) => onQuery(e.target.value)}
                onKeyDown={(e) => {
                    if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
                    e.preventDefault();
                    go(e.shiftKey ? -1 : 1);
                }}
            />
            <span
                aria-live="polite"
                className={cn(
                    'min-w-16',
                    'px-1',
                    'tabular-nums',
                    'text-muted-foreground',
                    'text-right',
                    'text-xs',
                    'whitespace-nowrap',
                )}
            >
                {status}
            </span>
            <Button
                aria-label={__('Previous match')}
                className={cn('size-7')}
                disabled={!count}
                size="icon"
                title={__('Previous match')}
                variant="ghost"
                onClick={() => go(-1)}
            >
                <ChevronUp />
            </Button>
            <Button
                aria-label={__('Next match')}
                className={cn('size-7')}
                disabled={!count}
                size="icon"
                title={__('Next match')}
                variant="ghost"
                onClick={() => go(1)}
            >
                <ChevronDown />
            </Button>
            <Button
                aria-label={__('Close')}
                className={cn('size-7')}
                size="icon"
                title={__('Close')}
                variant="ghost"
                onClick={onClose}
            >
                <X />
            </Button>
        </div>,
        host,
    );
}
