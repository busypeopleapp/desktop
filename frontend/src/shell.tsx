import { useCallback, useEffect, useRef, useState } from 'react';

import { SingleLayout } from '@busypeople/ui/layout/single';
import { cn } from '@busypeople/ui/lib/utils';

import { Native as native } from '@bindings/native';
import { Shell as shell } from '@bindings/shell';
import type { Workspace } from '@bindings/shell/models';
import useI18N from '@desktop/i18n';
import { useMenuBarLabels } from '@desktop/menu-bar';
import { Rail } from '@desktop/rail';
import { useWorkspaceShortcuts } from '@desktop/shortcuts';
import { AddWorkspace, SignInLayout, Waiting } from '@desktop/sign-in';
import { setUnread } from '@desktop/unread';
import { UpdateRequired } from '@desktop/update-required';
import { WorkspaceList } from '@desktop/workspace-list';
import { BackgroundWorkspaces } from '@desktop/workspace/background';
import { forgetPage } from '@desktop/workspace/last-page';
import { useNotificationActions } from '@desktop/workspace/notification-actions';
import { WorkspaceView } from '@desktop/workspace/view';
import { arrayMove } from '@dnd-kit/sortable';
import { Events } from '@wailsio/runtime';

/** What the shell shows. */
type Screen =
    // address: a link's, to fill the form in; path: its page, opened once
    // the workspace is added.
    | { address?: string; kind: 'add'; path?: string }
    | { kind: 'list' }
    | {
          address: string;
          kind: 'waiting';
          path?: string;
          workspace?: Workspace;
      }
    | { id: string; kind: 'workspace'; target?: { path: string } };

/** A sign-in under way: its promise, to cancel it. */
type Pending = { cancel: () => void };

/**
 * The desktop shell: the workspaces added, adding one by its address, the
 * sign-in through the browser, and the open workspace's pages beside the
 * rail of workspaces.
 */
export function Shell() {
    const { __ } = useI18N();
    const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
    const [screen, setScreen] = useState<Screen>({ kind: 'list' });
    const [error, setError] = useState<string>();
    const [version, setVersion] = useState<string>();
    // The workspace opened at startup; empty for the last one used.
    const [startWith, setStartWith] = useState('');
    const pending = useRef<Pending>(null);
    useMenuBarLabels();
    useNotificationActions();
    const openWorkspace = useCallback(
        (ws: Workspace) => setScreen({ id: ws.id, kind: 'workspace' }),
        [],
    );
    const shortcuts = useWorkspaceShortcuts(workspaces, openWorkspace);
    // The menu bar checks the workspace shown.
    const shown = screen.kind === 'workspace' ? screen.id : '';
    useEffect(() => {
        void native.SetCurrent(shown);
    }, [shown]);

    const load = useCallback(async () => {
        const list = (await shell.Workspaces()) ?? [];
        setWorkspaces(list);
        return list;
    }, []);

    useEffect(() => {
        void Promise.all([load(), native.Startup()]).then(([list, start]) => {
            setStartWith(start.startWith);
            // Opened with a link: its workspace at its page, or the form to
            // add it.
            const link = start.link;
            if (link?.workspace) {
                setScreen({
                    id: link.workspace,
                    kind: 'workspace',
                    target: link.path ? { path: link.path } : undefined,
                });
                return;
            }
            if (link?.address) {
                setScreen({
                    address: link.address,
                    kind: 'add',
                    path: link.path || undefined,
                });
                return;
            }
            const open = startWorkspace(list, start);
            if (open) setScreen({ id: open.id, kind: 'workspace' });
            else if (list.length === 0) setScreen({ kind: 'add' });
        });
        void native.Version().then(setVersion);
        const offChanged = Events.On('workspaces:changed', () => void load());
        // A notification or the menu bar opens a workspace, adds one, or
        // searches (web's palette, as ⌘K opens it).
        const offOpened = Events.On(
            'workspace:open',
            (event: { data: unknown }) => {
                const open = event.data as null | {
                    path?: string;
                    workspace?: string;
                };
                if (typeof open?.workspace !== 'string') return;
                setScreen({
                    id: open.workspace,
                    kind: 'workspace',
                    // A notification's page, as a new object each time.
                    target: open.path ? { path: open.path } : undefined,
                });
            },
        );
        // From a link to a workspace not added yet, with its address.
        const offAdd = Events.On(
            'workspace:add',
            (event: { data: unknown }) => {
                const add = event.data as null | {
                    address?: string;
                    path?: string;
                };
                setError(undefined);
                setScreen({
                    address:
                        typeof add?.address === 'string'
                            ? add.address
                            : undefined,
                    kind: 'add',
                    path:
                        typeof add?.path === 'string' && add.path
                            ? add.path
                            : undefined,
                });
            },
        );
        const offSearch = Events.On('palette:open', () =>
            window.dispatchEvent(
                new KeyboardEvent('keydown', { key: 'k', metaKey: true }),
            ),
        );
        // A workspace signed out has no unread count any more, and the
        // next to sign in, maybe someone else, starts at the home page.
        const offSignedOut = Events.On(
            'workspace:signed-out',
            (event: { data: unknown }) => {
                if (typeof event.data === 'string') {
                    setUnread(event.data, 0);
                    forgetPage(event.data);
                }
            },
        );
        return () => {
            offChanged();
            offAdd();
            offOpened();
            offSearch();
            offSignedOut();
        };
    }, [load]);

    const signIn = (
        address: string,
        start: () => ReturnType<typeof shell.Add>,
        workspace?: Workspace,
        path?: string,
    ) => {
        setError(undefined);
        setScreen({ address, kind: 'waiting', path, workspace });
        const p = start();
        pending.current = { cancel: () => p.cancel() };
        p.then(
            (ws) =>
                setScreen({
                    id: ws.id,
                    kind: 'workspace',
                    target: path ? { path } : undefined,
                }),
            (err: unknown) => {
                if (pending.current === null) return; // canceled
                setError(describe(err, __));
                setScreen(workspace ? { kind: 'list' } : { kind: 'add' });
            },
        ).finally(() => {
            pending.current = null;
        });
    };

    const cancel = () => {
        const p = pending.current;
        pending.current = null;
        p?.cancel();
        setScreen(workspaces.length ? { kind: 'list' } : { kind: 'add' });
    };

    // The workspaces not shown keep telling: notifications, counts, calls.
    // Beside every screen, at the same place, so they stay mounted.
    const background = (
        <BackgroundWorkspaces
            shown={shown}
            version={version}
            workspaces={workspaces}
        />
    );

    if (screen.kind === 'workspace') {
        const open = workspaces.find((ws) => ws.id === screen.id);
        return (
            <>
                <div className={cn('flex', 'h-svh', 'overflow-hidden')}>
                    <Rail
                        current={screen.id}
                        shortcuts={shortcuts}
                        workspaces={workspaces}
                        onAdd={() => {
                            setError(undefined);
                            setScreen({ kind: 'add' });
                        }}
                        onManage={() => setScreen({ kind: 'list' })}
                        onOpen={openWorkspace}
                    />
                    {/* A transform makes this box the one web's fixed elements
                    (its sidebar, dialogs) are placed in, beside the rail
                    rather than over it. */}
                    <div
                        className={cn(
                            'flex-1',
                            'min-w-0',
                            'overflow-auto',
                            'relative',
                            'transform-gpu',
                        )}
                    >
                        {open &&
                            version &&
                            open.signedIn &&
                            open.updateRequired && (
                                <UpdateRequired
                                    version={version}
                                    workspace={open}
                                />
                            )}
                        {open &&
                            version &&
                            !(open.signedIn && open.updateRequired) && (
                                <WorkspaceView
                                    key={open.id}
                                    target={screen.target}
                                    version={version}
                                    workspace={open}
                                    onLeave={() => setScreen({ kind: 'list' })}
                                />
                            )}
                    </div>
                </div>
                {background}
            </>
        );
    }

    let content;
    switch (screen.kind) {
        case 'add':
            content = (
                <AddWorkspace
                    address={screen.address}
                    error={error}
                    first={workspaces.length === 0}
                    key={screen.address}
                    onAdd={(address) =>
                        signIn(
                            address,
                            () => shell.Add(address),
                            undefined,
                            // The link's page, if its address was kept.
                            address === screen.address
                                ? screen.path
                                : undefined,
                        )
                    }
                    onCancel={
                        workspaces.length
                            ? () => {
                                  setError(undefined);
                                  setScreen({ kind: 'list' });
                              }
                            : undefined
                    }
                />
            );
            break;
        case 'waiting':
            content = (
                <Waiting
                    address={screen.workspace?.url ?? screen.address}
                    onCancel={cancel}
                    onRetry={() => {
                        pending.current?.cancel();
                        const ws = screen.workspace;
                        signIn(
                            screen.address,
                            ws
                                ? () => shell.SignIn(ws.id)
                                : () => shell.Add(screen.address),
                            ws,
                            screen.path,
                        );
                    }}
                />
            );
            break;
        default:
            content = (
                <WorkspaceList
                    error={error}
                    startWith={startWith}
                    workspaces={workspaces}
                    onAdd={() => {
                        setError(undefined);
                        setScreen({ kind: 'add' });
                    }}
                    onCustomize={(ws, initials, color) =>
                        shell.Customize(ws.id, initials, color)
                    }
                    onMove={(ws, to) => {
                        // At once here; Go keeps it, then sends the list.
                        setWorkspaces((list) =>
                            arrayMove(
                                list,
                                list.findIndex((w) => w.id === ws.id),
                                to,
                            ),
                        );
                        void shell.Move(ws.id, to);
                    }}
                    onOpen={openWorkspace}
                    onRemove={(ws) => void shell.Remove(ws.id)}
                    onSignIn={(ws) =>
                        signIn(ws.url, () => shell.SignIn(ws.id), ws)
                    }
                    onSignOut={(ws) => void shell.SignOut(ws.id)}
                    onStartWith={(id) => {
                        setStartWith(id);
                        void native.SetStartWith(id);
                    }}
                />
            );
    }

    if (screen.kind !== 'list') {
        return (
            <>
                <SignInLayout>{content}</SignInLayout>
                {background}
            </>
        );
    }
    return (
        <>
            <SingleLayout
                content={content}
                contentClassName={cn('bg-transparent')}
            />
            {background}
        </>
    );
}

/**
 * The workspace to open at startup: the one chosen, or else the last one
 * used, when still there and signed in; or else the first signed in.
 */
function startWorkspace(
    list: Workspace[],
    start: { lastUsed: string; startWith: string },
): Workspace | undefined {
    const signedIn = (id: string) =>
        list.find((ws) => ws.id === id && ws.signedIn);
    return (
        signedIn(start.startWith) ??
        signedIn(start.lastUsed) ??
        list.find((ws) => ws.signedIn)
    );
}

/** What went wrong, for the user, in the user's language. */
function describe(err: unknown, __: ReturnType<typeof useI18N>['__']): string {
    const message = err instanceof Error ? err.message : String(err);
    if (/not a BusyPeople workspace|no such workspace/i.test(message)) {
        return __('No workspace at this address.');
    }
    if (/incompatible server version|is not compatible/i.test(message)) {
        return __(
            'This version of BusyPeople can’t connect to this workspace’s server. Update the app, or ask your administrator to update the server.',
        );
    }
    const update = /app update required(?:: (\S+) or later)?/i.exec(message);
    if (update) {
        return update[1]
            ? __(
                  'This workspace needs BusyPeople %s or later. Update the app, then try again.',
                  update[1],
              )
            : __(
                  'This workspace needs a newer version of BusyPeople. Update the app, then try again.',
              );
    }
    if (/sign-in refused|context deadline/i.test(message)) {
        return __('The sign-in was refused or took too long. Try again.');
    }
    return __('Something went wrong: %s', message);
}
