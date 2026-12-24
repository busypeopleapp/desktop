import { useEffect, useState } from 'react';

import type { Workspace } from '@bindings/shell/models';

/** How many workspaces have a shortcut: ⌘1 to ⌘9, as Go binds them. */
export const MAX_SHORTCUTS = 9;

/**
 * How long ⌘ is held alone before the rail shows the workspaces' numbers:
 * a quick ⌘C or ⌘K shows nothing.
 */
const HINT_DELAY_MS = 500;

/**
 * The workspaces' shortcuts in the page. ⌘1 to ⌘9 (Ctrl elsewhere than on
 * macOS) are Go's, the window's key bindings: the window takes them before
 * the page. Wails names no key of the numeric keypad on macOS, so the
 * keypad's ⌘1 to ⌘9 reach the page, which opens the workspace itself.
 *
 * @param workspaces - The workspaces, in the rail's order.
 * @param open - Opens one.
 * @returns Whether to show the workspaces' numbers on the rail: ⌘ held
 * alone for a moment.
 */
export function useWorkspaceShortcuts(
    workspaces: Workspace[],
    open: (ws: Workspace) => void,
): boolean {
    const [hinting, setHinting] = useState(false);

    useEffect(() => {
        const mac = navigator.userAgent.includes('Mac');
        const modifier = mac ? 'Meta' : 'Control';
        let timer: ReturnType<typeof setTimeout> | undefined;
        const hide = () => {
            clearTimeout(timer);
            timer = undefined;
            setHinting(false);
        };
        const onKeyDown = (e: KeyboardEvent) => {
            if (e.key !== modifier) {
                // Another key: ⌘ was held for something else.
                hide();
                const keypad = /^Numpad([1-9])$/.exec(e.code);
                const command = mac ? e.metaKey : e.ctrlKey;
                const ws =
                    keypad && command && workspaces[Number(keypad[1]) - 1];
                if (!ws || e.altKey || e.shiftKey) return;
                e.preventDefault();
                e.stopPropagation();
                open(ws);
                return;
            }
            if (!e.repeat && timer === undefined) {
                timer = setTimeout(() => setHinting(true), HINT_DELAY_MS);
            }
        };
        const onKeyUp = (e: KeyboardEvent) => {
            if (e.key === modifier) hide();
        };

        const capture = { capture: true };
        window.addEventListener('keydown', onKeyDown, capture);
        window.addEventListener('keyup', onKeyUp, capture);
        window.addEventListener('blur', hide);
        return () => {
            clearTimeout(timer);
            window.removeEventListener('keydown', onKeyDown, capture);
            window.removeEventListener('keyup', onKeyUp, capture);
            window.removeEventListener('blur', hide);
        };
    }, [open, workspaces]);

    return hinting;
}
