import { useEffect, useState } from 'react';

import { AppRoot } from '@busypeople/app/app-root';

import type { Workspace } from '@bindings/shell/models';
import { workspaceLogger } from '@desktop/workspace/logger';
import { desktopPlatform } from '@desktop/workspace/platform';
import { desktopTransport } from '@desktop/workspace/transport';

/**
 * One workspace's pages, web's own, on the desktop's platform: its requests
 * and session go through Go. Mount it with the workspace's id as its key:
 * the platform and transport are made once.
 */
export function WorkspaceView({
    onLeave,
    target,
    version,
    workspace,
}: {
    /** The pages left the workspace (it was deleted, the user left it). */
    onLeave: () => void;
    /** A page to go to (a notification's); a new object goes again. */
    target?: { path: string };
    /** The app's version. */
    version: string;
    workspace: Workspace;
}) {
    // Made once: AppRoot wants the same objects on every render, and the
    // view is keyed by the workspace's id.
    const [platform] = useState(() =>
        desktopPlatform(workspace, {
            callWindow: true,
            onLeave,
            resumes: true,
            version,
        }),
    );
    const [transport] = useState(() => desktopTransport(workspace));
    // Its warnings and errors in the app's log too.
    const [log] = useState(() => workspaceLogger(workspace.id));
    useEffect(() => {
        if (target) platform.open(target.path);
    }, [platform, target]);

    return (
        <AppRoot
            logger={log}
            platform={platform}
            serverURL={workspace.api}
            // Its stored keys apart from the other workspaces' (one origin).
            storageScope={workspace.id}
            transport={transport}
        />
    );
}
