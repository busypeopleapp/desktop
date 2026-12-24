import { useSyncExternalStore } from 'react';

import { Native as native } from '@bindings/native';

/** The workspaces' unread counts by id, those at 0 left out. */
let counts: ReadonlyMap<string, number> = new Map();
const listeners = new Set<() => void>();

/**
 * Sets a workspace's unread count (its notifications and chats): the rail
 * shows it on the workspace, the app's icon and the menu bar the total.
 *
 * @param workspace - The workspace's id.
 * @param count - How many; 0 for none.
 */
export function setUnread(workspace: string, count: number): void {
    void native.SetBadge(workspace, count);
    if ((counts.get(workspace) ?? 0) === count) return;
    const next = new Map(counts);
    if (count > 0) next.set(workspace, count);
    else next.delete(workspace);
    counts = next;
    for (const listener of listeners) listener();
}

/** The workspaces' unread counts by id; none for those with nothing unread. */
export function useUnread(): ReadonlyMap<string, number> {
    return useSyncExternalStore(subscribe, () => counts);
}

function subscribe(listener: () => void): () => void {
    listeners.add(listener);
    return () => listeners.delete(listener);
}
