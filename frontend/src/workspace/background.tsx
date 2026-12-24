import { useState } from 'react';

import { WorkspaceRoot } from '@busypeople/app/app-root';
import { CallLayer } from '@busypeople/app/pages/workspace/chats/call-layer';
import { useChatNames } from '@busypeople/app/pages/workspace/chats/use-chat-names';
import { SystemNotifications } from '@busypeople/ui/components/system-notifications';
import useChats from '@busypeople/ui/hooks/chats/use';
import { cn } from '@busypeople/ui/lib/utils';

import type { Workspace } from '@bindings/shell/models';
import { workspaceLogger } from '@desktop/workspace/logger';
import {
    desktopPlatform,
    type IDesktopPlatform,
} from '@desktop/workspace/platform';
import { desktopTransport } from '@desktop/workspace/transport';

/** A workspace not shown is never looked at: it always tells. */
const notShown = () => false;

/**
 * The workspaces signed in but not shown, kept alive without their pages:
 * their system notifications, unread counts and incoming calls, as web's
 * layout has them for the one shown.
 */
export function BackgroundWorkspaces({
    shown,
    version,
    workspaces,
}: {
    /** The workspace shown, with its own pages; none: empty. */
    shown: string;
    /** The app's version, once known. */
    version?: string;
    workspaces: Workspace[];
}) {
    if (!version) return null;
    return (
        <>
            {workspaces
                // An instance that no longer takes this version refuses
                // them all: its workspace waits for the update.
                .filter(
                    (ws) =>
                        ws.signedIn && !ws.updateRequired && ws.id !== shown,
                )
                .map((ws) => (
                    <BackgroundWorkspace
                        key={ws.id}
                        version={version}
                        workspace={ws}
                    />
                ))}
        </>
    );
}

/**
 * One workspace not shown: web's providers, its notifications and the call
 * ringing (answered in the call window). Keyed by the workspace's id: the
 * platform and transport are made once.
 */
function BackgroundWorkspace({
    version,
    workspace,
}: {
    version: string;
    workspace: Workspace;
}) {
    const [platform] = useState(() =>
        desktopPlatform(workspace, {
            callWindow: true,
            // Left (deleted, or the user left it): the list says it once read
            // again.
            onLeave: () => undefined,
            version,
        }),
    );
    const [transport] = useState(() => desktopTransport(workspace));
    // Its warnings and errors in the app's log too.
    const [log] = useState(() => workspaceLogger(workspace.id));
    // Hidden: its toasts are the shown workspace's too (web's Toasters
    // share them), and it has nothing else to show in place. Its dialogs
    // (the call ringing) are in portals, shown.
    return (
        <div className={cn('hidden')}>
            <WorkspaceRoot
                logger={log}
                platform={platform}
                serverURL={workspace.api}
                // The page's time zone is the shown workspace's; its stored
                // keys apart from the others' (one origin).
                setsTimeZone={false}
                storageScope={workspace.id}
                transport={transport}
            >
                <Watch platform={platform} />
            </WorkspaceRoot>
        </div>
    );
}

/** What a workspace not shown says: notifications, counts, calls. */
function Watch({ platform }: { platform: IDesktopPlatform }) {
    const { chats } = useChats();
    const chatName = useChatNames([...chats.values()]);
    return (
        <>
            <CallLayer />
            <SystemNotifications
                chatName={chatName}
                hasFocus={notShown}
                notify={platform.notify}
                setBadge={platform.setBadge}
            />
        </>
    );
}
