import { useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';

import { WorkspaceRoot } from '@busypeople/app/app-root';
import { CallLayer } from '@busypeople/app/pages/workspace/chats/call-layer';
import type { IPlatformCall } from '@busypeople/app/platform/context';
import { Button } from '@busypeople/ui/components/button';
import useCalls from '@busypeople/ui/hooks/calls/use';
import { cn } from '@busypeople/ui/lib/utils';

import { Calls as calls } from '@bindings/calls';
import { Native as native } from '@bindings/native';
import { Shell as shell } from '@bindings/shell';
import type { Workspace } from '@bindings/shell/models';
import useI18N from '@desktop/i18n';
import { logger, workspaceLogger } from '@desktop/workspace/logger';
import { desktopPlatform } from '@desktop/workspace/platform';
import { desktopTransport } from '@desktop/workspace/transport';

/** What the call window runs: the call, and its workspace. */
interface ICallRun {
    call: IPlatformCall;
    version: string;
    workspace: Workspace;
}

/**
 * The call window's page: the call a main window's page asked for (its
 * platform's openCall), run here with web's call layer, full size. The
 * window closes once the call is over.
 */
export function CallWindow() {
    const [run, setRun] = useState<ICallRun>();
    useEffect(() => {
        void Promise.all([
            calls.Request(),
            shell.Workspaces(),
            native.Version(),
        ])
            .then(([req, list, version]) => {
                const workspace = (list ?? []).find(
                    (ws) => ws.id === req.workspace,
                );
                if (!workspace) {
                    void calls.Ended();
                    return;
                }
                setRun({
                    call: JSON.parse(req.call) as IPlatformCall,
                    version,
                    workspace,
                });
            })
            // No call to run: nothing to show.
            .catch(() => void calls.Ended());
    }, []);
    return run ? <CallRoot {...run} /> : null;
}

/** The workspace's providers around the call, as the pages have them. */
function CallRoot({ call, version, workspace }: ICallRun) {
    // Made once: WorkspaceRoot wants the same objects on every render. No
    // openCall: the call runs here.
    const [platform] = useState(() =>
        desktopPlatform(workspace, {
            onLeave: () => void calls.Ended(),
            version,
        }),
    );
    const [transport] = useState(() => desktopTransport(workspace));
    // Its warnings and errors in the app's log too.
    const [log] = useState(() => workspaceLogger(workspace.id));
    return (
        <WorkspaceRoot
            logger={log}
            platform={platform}
            ring={false}
            serverURL={workspace.api}
            storageScope={workspace.id}
            transport={transport}
        >
            <CallRunner call={call} />
        </WorkspaceRoot>
    );
}

/**
 * Starts the call (joins, starts or answers it) once, shows it, and closes
 * the window when nothing is left: no choices, no call, no notice.
 */
function CallRunner({ call }: { call: IPlatformCall }) {
    const { __ } = useI18N();
    const { active, join, joinEvent, notice, setup } = useCalls();
    const [failed, setFailed] = useState(false);
    const started = useRef(false);
    const shown = useRef(false);

    useEffect(() => {
        if (started.current) return;
        started.current = true;
        // Answering is joining the call ringing.
        const run =
            'event' in call
                ? joinEvent(call.event, call.kind)
                : join(call.chat, call.kind);
        run.catch((err: unknown) => {
            logger.warn('the call could not start', err);
            setFailed(true);
        });
    }, [call, join, joinEvent]);

    useEffect(() => {
        if (setup || active || notice) {
            shown.current = true;
        } else if (shown.current) {
            void calls.Ended();
        }
    }, [active, notice, setup]);

    // A link followed here opens its page in the main window.
    const location = useLocation();
    const navigate = useNavigate();
    useEffect(() => {
        const path = `${location.pathname}${location.search}${location.hash}`;
        if (path === '/') return;
        void calls.OpenPage(path);
        void navigate('/', { replace: true });
    }, [location, navigate]);

    if (failed) {
        return (
            <div
                className={cn(
                    'flex',
                    'flex-col',
                    'gap-4',
                    'h-svh',
                    'items-center',
                    'justify-center',
                    'p-6',
                    'text-center',
                )}
            >
                <p className={cn('text-muted-foreground', 'text-sm')}>
                    {__('The call couldn’t start. Try again in a moment.')}
                </p>
                <Button variant="outline" onClick={() => void calls.Ended()}>
                    {__('Close')}
                </Button>
            </div>
        );
    }
    // The whole window: the call's page layout fills its parent.
    return (
        <div className={cn('h-svh', 'w-full')}>
            <CallLayer layout="page" />
        </div>
    );
}
