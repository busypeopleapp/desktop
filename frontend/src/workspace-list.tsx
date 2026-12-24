import type React from 'react';
import { useState } from 'react';

import BPLogo from '@busypeople/ui/components/bp-logo';
import { Button } from '@busypeople/ui/components/button';
import {
    Card,
    CardContent,
    CardFooter,
    CardHeader,
    CardTitle,
} from '@busypeople/ui/components/card';
import { Label } from '@busypeople/ui/components/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@busypeople/ui/components/select';
import { cn } from '@busypeople/ui/lib/utils';

import type { Workspace } from '@bindings/shell/models';
import { CustomizeWorkspace } from '@desktop/customize-workspace';
import useI18N from '@desktop/i18n';
import { ErrorText } from '@desktop/sign-in';
import { WorkspaceTile } from '@desktop/workspace-tile';
import {
    closestCenter,
    DndContext,
    type DragEndEvent,
    KeyboardSensor,
    PointerSensor,
    useSensor,
    useSensors,
} from '@dnd-kit/core';
import {
    SortableContext,
    sortableKeyboardCoordinates,
    useSortable,
    verticalListSortingStrategy,
} from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { GripVertical, Palette } from 'lucide-react';

/** The startup choice for the last workspace used (a Select needs a value). */
const LAST_USED = 'last-used';

interface IWorkspaceListProps {
    error?: string;
    onAdd: () => void;
    /** Keeps the initials and color of a workspace: empty for defaults. */
    onCustomize: (
        ws: Workspace,
        initials: string,
        color: string,
    ) => Promise<void>;
    /** Moves a workspace to index `to` of the list. */
    onMove: (ws: Workspace, to: number) => void;
    onOpen: (ws: Workspace) => void;
    onRemove: (ws: Workspace) => void;
    onSignIn: (ws: Workspace) => void;
    onSignOut: (ws: Workspace) => void;
    /** Chooses the workspace opened at startup; empty for the last used. */
    onStartWith: (id: string) => void;
    /** The workspace opened at startup; empty for the last used. */
    startWith: string;
    workspaces: Workspace[];
}

/**
 * The workspaces added, each signed in or not, in the rail's order: dragged
 * by their handle (or moved with the keyboard) to reorder them. Then which
 * one opens at startup.
 */
export function WorkspaceList({
    error,
    onAdd,
    onCustomize,
    onMove,
    onOpen,
    onRemove,
    onSignIn,
    onSignOut,
    onStartWith,
    startWith,
    workspaces,
}: IWorkspaceListProps) {
    const { __ } = useI18N();
    // The workspace whose look is being changed.
    const [customizing, setCustomizing] = useState<Workspace | null>(null);
    const sensors = useSensors(
        useSensor(PointerSensor),
        useSensor(KeyboardSensor, {
            coordinateGetter: sortableKeyboardCoordinates,
        }),
    );
    const onDragEnd = ({ active, over }: DragEndEvent) => {
        if (!over || active.id === over.id) return;
        const ws = workspaces.find((w) => w.id === active.id);
        const to = workspaces.findIndex((w) => w.id === over.id);
        if (ws && to >= 0) onMove(ws, to);
    };
    // A workspace removed since is the last used again.
    const chosen = workspaces.some((ws) => ws.id === startWith)
        ? startWith
        : LAST_USED;

    return (
        <Card className={cn('max-w-2xl', 'w-full')}>
            <CardHeader
                className={cn(
                    'flex',
                    'flex-col',
                    'items-center',
                    'text-center',
                )}
            >
                <BPLogo className={cn('size-12')} />
                <CardTitle>{__('Your workspaces')}</CardTitle>
            </CardHeader>
            <CardContent className={cn('flex', 'flex-col', 'gap-3')}>
                <DndContext
                    collisionDetection={closestCenter}
                    sensors={sensors}
                    onDragEnd={onDragEnd}
                >
                    <SortableContext
                        items={workspaces.map((ws) => ws.id)}
                        strategy={verticalListSortingStrategy}
                    >
                        {workspaces.map((ws) => (
                            <WorkspaceRow
                                key={ws.id}
                                workspace={ws}
                                onCustomize={() => setCustomizing(ws)}
                            >
                                {ws.signedIn ? (
                                    <>
                                        <Button
                                            size="sm"
                                            variant="ghost"
                                            onClick={() => onSignOut(ws)}
                                        >
                                            {__('Sign out')}
                                        </Button>
                                        <Button
                                            size="sm"
                                            onClick={() => onOpen(ws)}
                                        >
                                            {__('Open')}
                                        </Button>
                                    </>
                                ) : (
                                    <>
                                        <Button
                                            size="sm"
                                            variant="ghost"
                                            onClick={() => onRemove(ws)}
                                        >
                                            {__('Remove')}
                                        </Button>
                                        <Button
                                            size="sm"
                                            onClick={() => onSignIn(ws)}
                                        >
                                            {__('Sign in')}
                                        </Button>
                                    </>
                                )}
                            </WorkspaceRow>
                        ))}
                    </SortableContext>
                </DndContext>
                {error && <ErrorText>{error}</ErrorText>}
                {workspaces.length > 1 && (
                    <div
                        className={cn(
                            'flex',
                            'gap-3',
                            'items-center',
                            'justify-between',
                            'pt-2',
                        )}
                    >
                        <Label htmlFor="start-with">{__('At startup')}</Label>
                        <Select
                            value={chosen}
                            onValueChange={(value) =>
                                onStartWith(value === LAST_USED ? '' : value)
                            }
                        >
                            <SelectTrigger
                                className={cn('max-w-56', 'w-full')}
                                id="start-with"
                            >
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem value={LAST_USED}>
                                    {__('Open the last one used')}
                                </SelectItem>
                                {workspaces.map((ws) => (
                                    <SelectItem key={ws.id} value={ws.id}>
                                        {__('Open %s', ws.name)}
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    </div>
                )}
            </CardContent>
            {customizing && (
                <CustomizeWorkspace
                    workspace={customizing}
                    onClose={() => setCustomizing(null)}
                    onSave={(initials, color) =>
                        onCustomize(customizing, initials, color)
                    }
                />
            )}
            <CardFooter className={cn('flex', 'justify-center')}>
                <Button variant="outline" onClick={onAdd}>
                    {__('Add a workspace')}
                </Button>
            </CardFooter>
        </Card>
    );
}

/** A workspace of the list, dragged by its handle. */
function WorkspaceRow({
    children,
    onCustomize,
    workspace: ws,
}: {
    /** Its actions. */
    children: React.ReactNode;
    onCustomize: () => void;
    workspace: Workspace;
}) {
    const { __ } = useI18N();
    const {
        attributes,
        isDragging,
        listeners,
        setActivatorNodeRef,
        setNodeRef,
        transform,
        transition,
    } = useSortable({ id: ws.id });

    return (
        <div
            className={cn(
                'bg-card',
                'border',
                'flex',
                'gap-3',
                'items-center',
                'p-3',
                'rounded-md',

                isDragging && cn('relative', 'shadow-md', 'z-10'),
            )}
            ref={setNodeRef}
            style={{
                transform: CSS.Transform.toString(transform),
                transition,
            }}
        >
            <button
                aria-label={__('Reorder %s', ws.name)}
                className={cn(
                    '-ml-1',
                    'cursor-grab',
                    'text-muted-foreground',
                    'touch-none',
                )}
                ref={setActivatorNodeRef}
                type="button"
                {...attributes}
                {...listeners}
            >
                <GripVertical className={cn('size-4')} />
            </button>
            <WorkspaceTile workspace={ws} />
            <div className={cn('flex-1', 'min-w-0')}>
                <div className={cn('font-medium', 'truncate')}>{ws.name}</div>
                <div
                    className={cn(
                        'text-muted-foreground',
                        'text-xs',
                        'truncate',
                    )}
                >
                    {ws.signedIn && ws.updateRequired
                        ? __('Needs a newer version of BusyPeople')
                        : ws.signedIn
                          ? __('Signed in as %s', ws.email)
                          : __('Signed out')}
                </div>
            </div>
            <Button
                aria-label={__('Customize %s', ws.name)}
                size="icon"
                title={__('Customize %s', ws.name)}
                variant="ghost"
                onClick={onCustomize}
            >
                <Palette />
            </Button>
            {children}
        </div>
    );
}
