import type React from 'react';

import { Button } from '@busypeople/ui/components/button';
import {
    Tooltip,
    TooltipContent,
    TooltipProvider,
    TooltipTrigger,
} from '@busypeople/ui/components/tooltip';
import { cn } from '@busypeople/ui/lib/utils';

import type { Workspace } from '@bindings/shell/models';
import { Updates as updates } from '@bindings/updates';
import { State } from '@bindings/updates/models';
import useI18N from '@desktop/i18n';
import { MAX_SHORTCUTS } from '@desktop/shortcuts';
import { useUnread } from '@desktop/unread';
import { useUpdateStatus } from '@desktop/updates';
import { WorkspaceTile } from '@desktop/workspace-tile';
import { CircleArrowUp, Plus, Settings2 } from 'lucide-react';

/**
 * The workspaces down the window's left edge, as in Slack: one click opens
 * one, its full name in a tooltip and its unread count on its corner; then
 * adding a workspace, and the list to manage them. With `shortcuts`, the
 * first nine show their number (⌘1 to ⌘9). A new version downloaded offers
 * a restart into it at the bottom.
 */
export function Rail({
    current,
    onAdd,
    onManage,
    onOpen,
    shortcuts = false,
    workspaces,
}: {
    /** The id of the workspace open. */
    current?: string;
    onAdd: () => void;
    onManage: () => void;
    onOpen: (ws: Workspace) => void;
    /** Shows the workspaces' numbers: ⌘ is held. */
    shortcuts?: boolean;
    workspaces: Workspace[];
}) {
    const { __, __n } = useI18N();
    const update = useUpdateStatus();
    const unread = useUnread();
    return (
        <TooltipProvider delayDuration={300}>
            <nav
                aria-label={__('Workspaces')}
                className={cn(
                    'bg-sidebar',
                    'border-r',
                    'flex',
                    'flex-col',
                    'gap-2',
                    'items-center',
                    'pb-3',
                    'pt-3',
                    'shrink-0',
                    'w-16',
                )}
            >
                {workspaces.map((ws, i) => {
                    const count = unread.get(ws.id) ?? 0;
                    return (
                        <Tip
                            detail={ws.signedIn ? undefined : __('Signed out')}
                            key={ws.id}
                            label={ws.name}
                        >
                            <button
                                aria-current={
                                    ws.id === current ? 'page' : undefined
                                }
                                aria-label={
                                    count > 0
                                        ? __n(
                                              '%s, %d unread',
                                              '%s, %d unread',
                                              count,
                                              ws.name,
                                              count,
                                          )
                                        : ws.name
                                }
                                className={cn(
                                    'cursor-pointer',
                                    'group',
                                    'relative',
                                    'rounded-lg',

                                    ws.id === current &&
                                        cn(
                                            'ring-2',
                                            'ring-offset-2',
                                            'ring-offset-sidebar',
                                            'ring-primary',
                                        ),
                                )}
                                type="button"
                                onClick={() => onOpen(ws)}
                            >
                                {/* Dimmed alone: its unread count stays bright. */}
                                <WorkspaceTile
                                    className={cn(
                                        ws.id !== current &&
                                            cn(
                                                'group-hover:opacity-100',
                                                'opacity-80',
                                            ),
                                        !ws.signedIn && 'opacity-50',
                                    )}
                                    workspace={ws}
                                />
                                {count > 0 && (
                                    <span
                                        aria-hidden
                                        className={cn(
                                            '-right-1.5',
                                            '-top-1.5',
                                            'absolute',
                                            'bg-primary',
                                            'flex',
                                            'font-medium',
                                            'h-4',
                                            'items-center',
                                            'justify-center',
                                            'min-w-4',
                                            'pointer-events-none',
                                            'px-1',
                                            'ring-2',
                                            'ring-sidebar',
                                            'rounded-full',
                                            'text-[10px]',
                                            'text-primary-foreground',
                                        )}
                                    >
                                        {count > 99 ? '99+' : count}
                                    </span>
                                )}
                                {/* On the left: the next one's count is on the right. */}
                                {i < MAX_SHORTCUTS && (
                                    <span
                                        aria-hidden
                                        className={cn(
                                            '-bottom-1',
                                            '-left-1',
                                            'absolute',
                                            'bg-foreground',
                                            'duration-150',
                                            'font-medium',
                                            'leading-4',
                                            'min-w-4',
                                            'pointer-events-none',
                                            'px-1',
                                            'rounded',
                                            'text-[10px]',
                                            'text-background',
                                            'transition-opacity',

                                            shortcuts
                                                ? 'opacity-90'
                                                : 'opacity-0',
                                        )}
                                    >
                                        {i + 1}
                                    </span>
                                )}
                            </button>
                        </Tip>
                    );
                })}
                <Tip label={__('Add a workspace')}>
                    <Button
                        aria-label={__('Add a workspace')}
                        size="icon"
                        variant="ghost"
                        onClick={onAdd}
                    >
                        <Plus />
                    </Button>
                </Tip>
                <div className={cn('flex-1')} />
                {update?.state === State.StateReady && (
                    <Tip
                        detail={__('A new version of BusyPeople is ready.')}
                        label={__(
                            'Restart to update to %s',
                            update.version ?? '',
                        )}
                    >
                        <Button
                            aria-label={__(
                                'Restart to update to %s',
                                update.version ?? '',
                            )}
                            className={cn('text-primary')}
                            size="icon"
                            variant="ghost"
                            // A failure: Go logs it, says it in the
                            // status, and downloads the version again.
                            onClick={() =>
                                void updates.Restart().catch(() => undefined)
                            }
                        >
                            <CircleArrowUp />
                        </Button>
                    </Tip>
                )}
                <Tip label={__('Manage workspaces')}>
                    <Button
                        aria-label={__('Manage workspaces')}
                        size="icon"
                        variant="ghost"
                        onClick={onManage}
                    >
                        <Settings2 />
                    </Button>
                </Tip>
            </nav>
        </TooltipProvider>
    );
}

/** A tooltip on the rail's right: a label, and a detail under it. */
function Tip({
    children,
    detail,
    label,
}: {
    children: React.ReactElement;
    detail?: string;
    label: string;
}) {
    return (
        <Tooltip>
            <TooltipTrigger asChild>{children}</TooltipTrigger>
            <TooltipContent side="right" sideOffset={8}>
                <div className={cn('font-medium')}>{label}</div>
                {detail && <div className={cn('opacity-70')}>{detail}</div>}
            </TooltipContent>
        </Tooltip>
    );
}
