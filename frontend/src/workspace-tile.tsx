import type React from 'react';

import { cn } from '@busypeople/ui/lib/utils';

import type { Workspace } from '@bindings/shell/models';
import { defaultInitials } from '@desktop/workspace-look';

/**
 * A workspace's square, as the rail shows it: the user's initials for it,
 * or its name's, on the user's color for it, or the muted one.
 */
export function WorkspaceTile({
    className,
    color,
    initials,
    workspace: ws,
}: {
    className?: string;
    /** A color to show instead of the workspace's (a preview). */
    color?: string;
    /** Initials to show instead of the workspace's (a preview). */
    initials?: string;
    workspace: Workspace;
}) {
    const shown = (initials ?? ws.initials) || defaultInitials(ws.name);
    const background = (color ?? ws.color) || '';
    const style: React.CSSProperties | undefined = background
        ? { backgroundColor: background, color: textOn(background) }
        : undefined;
    return (
        <span
            aria-hidden
            className={cn(
                'flex',
                'font-semibold',
                'items-center',
                'justify-center',
                'rounded-lg',
                'select-none',
                'size-10',
                'text-sm',

                !background && cn('bg-muted', 'text-foreground'),
                className,
            )}
            style={style}
        >
            {shown}
        </span>
    );
}

/** Black or white, whichever reads best on a #RRGGBB background. */
function textOn(hex: string): string {
    const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex);
    if (!m) return '#FFFFFF';
    const [r, g, b] = m.slice(1).map((v) => {
        const c = parseInt(v, 16) / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    const luminance = 0.2126 * r + 0.7152 * g + 0.0722 * b;
    return luminance > 0.179 ? '#000000' : '#FFFFFF';
}
