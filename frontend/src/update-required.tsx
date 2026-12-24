import { useState } from 'react';

import { Button } from '@busypeople/ui/components/button';
import { cn } from '@busypeople/ui/lib/utils';

import { Shell as shell } from '@bindings/shell';
import type { Workspace } from '@bindings/shell/models';
import { Updates as updates } from '@bindings/updates';
import { State } from '@bindings/updates/models';
import useI18N from '@desktop/i18n';
import { useUpdateStatus } from '@desktop/updates';
import { CircleArrowUp, LoaderCircle } from 'lucide-react';

/** What Go tells when the instance didn't say which version it takes. */
const UNKNOWN_VERSION = 'unknown';

/**
 * In place of a workspace's pages, once its instance no longer takes this
 * version of the app: update it, through the app's updates when they run.
 * "Try again" asks the server once more, for a minimum lowered since.
 */
export function UpdateRequired({
    version,
    workspace,
}: {
    /** The app's version. */
    version: string;
    workspace: Workspace;
}) {
    const { __ } = useI18N();
    const status = useUpdateStatus();
    const [trying, setTrying] = useState(false);
    const minimum = workspace.updateRequired ?? '';

    const tryAgain = () => {
        setTrying(true);
        // A refusal keeps this screen; an answer takes it away.
        void shell
            .Refresh(workspace.id)
            .catch(() => undefined)
            .finally(() => setTrying(false));
    };

    let update;
    switch (status?.state) {
        case State.StateReady:
            update = (
                <Button
                    className={cn('w-full')}
                    size="lg"
                    // A failure: Go logs it, says it in the status, and
                    // downloads the version again.
                    onClick={() =>
                        void updates.Restart().catch(() => undefined)
                    }
                >
                    <CircleArrowUp aria-hidden />
                    {__('Restart to update to %s', status.version ?? '')}
                </Button>
            );
            break;
        case State.StateChecking:
        case State.StateDownloading:
            update = (
                <Button className={cn('w-full')} disabled size="lg">
                    <LoaderCircle aria-hidden className={cn('animate-spin')} />
                    {status.state === State.StateChecking
                        ? __('Checking for updates…')
                        : __('Downloading %s…', status.version ?? '')}
                </Button>
            );
            break;
        case State.StateOff:
        case undefined:
            update = null;
            break;
        default:
            update = (
                <Button
                    className={cn('w-full')}
                    size="lg"
                    onClick={() => updates.Check()}
                >
                    {__('Check for updates')}
                </Button>
            );
    }

    return (
        <div
            className={cn(
                'flex',
                'h-full',
                'items-center',
                'justify-center',
                'p-8',
            )}
        >
            <div
                className={cn(
                    'flex',
                    'flex-col',
                    'gap-6',
                    'max-w-sm',
                    'w-full',
                )}
            >
                <div className={cn('flex', 'flex-col', 'gap-2')}>
                    <h1
                        className={cn(
                            'font-semibold',
                            'text-2xl',
                            'tracking-tight',
                        )}
                    >
                        {__('Update BusyPeople')}
                    </h1>
                    <p className={cn('text-muted-foreground', 'text-sm')}>
                        {minimum && minimum !== UNKNOWN_VERSION
                            ? __(
                                  '%s needs BusyPeople %s or later. This is version %s.',
                                  workspace.name,
                                  minimum,
                                  version,
                              )
                            : __(
                                  '%s needs a newer version of BusyPeople. This is version %s.',
                                  workspace.name,
                                  version,
                              )}
                    </p>
                    {status?.state === State.StateUpToDate && (
                        <p className={cn('text-muted-foreground', 'text-sm')}>
                            {__(
                                'No newer version is available yet. Try again later, or ask your administrator.',
                            )}
                        </p>
                    )}
                    {status?.state === State.StateError && (
                        <p className={cn('text-destructive', 'text-sm')}>
                            {__('The update failed. Check again.')}
                        </p>
                    )}
                    {status?.state === State.StateOff && (
                        <p className={cn('text-muted-foreground', 'text-sm')}>
                            {__(
                                'This copy of BusyPeople doesn’t update itself: install the latest version.',
                            )}
                        </p>
                    )}
                </div>
                <div className={cn('flex', 'flex-col', 'gap-2')}>
                    {update}
                    <Button
                        className={cn('w-full')}
                        disabled={trying}
                        size="lg"
                        variant="outline"
                        onClick={tryAgain}
                    >
                        {__('Try again')}
                    </Button>
                </div>
            </div>
        </div>
    );
}
