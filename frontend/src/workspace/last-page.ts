/**
 * The page each workspace was left at, by the workspace's id: going back to
 * it opens it there. In memory only: a new start opens the home page.
 */
const pages = new Map<string, string>();

/** The page a workspace was left at, `/` for none. */
export function lastPage(workspace: string): string {
    return pages.get(workspace) ?? '/';
}

/**
 * Remembers the page a workspace is at.
 *
 * @param workspace - The workspace's id.
 * @param path - The page, from `/`, with its query and fragment.
 */
export function rememberPage(workspace: string, path: string): void {
    pages.set(workspace, path);
}

/** Forgets a workspace's page: its user signed out or left it. */
export function forgetPage(workspace: string): void {
    pages.delete(workspace);
}
