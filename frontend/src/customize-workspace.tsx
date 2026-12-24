import { useState } from 'react';

import { Button } from '@busypeople/ui/components/button';
import { ColorPicker } from '@busypeople/ui/components/color-picker';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@busypeople/ui/components/dialog';
import { Input } from '@busypeople/ui/components/input';
import { Label } from '@busypeople/ui/components/label';
import { cn } from '@busypeople/ui/lib/utils';

import type { Workspace } from '@bindings/shell/models';
import useI18N from '@desktop/i18n';
import { ErrorText } from '@desktop/sign-in';
import { defaultInitials, MAX_INITIALS } from '@desktop/workspace-look';
import { WorkspaceTile } from '@desktop/workspace-tile';

/**
 * Changes how the rail shows a workspace: its initials (its name's by
 * default) and its color (none by default), with a preview.
 */
export function CustomizeWorkspace({
    onClose,
    onSave,
    workspace: ws,
}: {
    onClose: () => void;
    /** Keeps them: empty for the defaults. */
    onSave: (initials: string, color: string) => Promise<void>;
    workspace: Workspace;
}) {
    const { __ } = useI18N();
    const [initials, setInitials] = useState(ws.initials ?? '');
    const [color, setColor] = useState(ws.color ?? '');
    const [error, setError] = useState<string>();
    const [saving, setSaving] = useState(false);
    const validColor = color === '' || /^#[0-9a-f]{6}$/i.test(color);

    const save = () => {
        setSaving(true);
        setError(undefined);
        onSave(initials.trim(), color).then(onClose, () => {
            setSaving(false);
            setError(__('These initials or this color can’t be used.'));
        });
    };

    return (
        <Dialog open onOpenChange={(open) => !open && onClose()}>
            <DialogContent className={cn('sm:max-w-sm')}>
                <DialogHeader>
                    <DialogTitle>{__('Customize %s', ws.name)}</DialogTitle>
                    <DialogDescription>
                        {__(
                            'How the workspace looks on the left of the window.',
                        )}
                    </DialogDescription>
                </DialogHeader>
                <div className={cn('flex', 'flex-col', 'gap-4')}>
                    <div className={cn('flex', 'justify-center')}>
                        <WorkspaceTile
                            className={cn('size-14', 'text-lg')}
                            color={validColor ? color : ''}
                            initials={initials.trim()}
                            workspace={ws}
                        />
                    </div>
                    <div className={cn('flex', 'flex-col', 'gap-2')}>
                        <Label htmlFor="workspace-initials">
                            {__('Initials')}
                        </Label>
                        <Input
                            id="workspace-initials"
                            maxLength={MAX_INITIALS}
                            placeholder={defaultInitials(ws.name)}
                            value={initials}
                            onChange={(e) => setInitials(e.target.value)}
                        />
                    </div>
                    <div className={cn('flex', 'flex-col', 'gap-2')}>
                        <Label>{__('Color')}</Label>
                        <ColorPicker
                            placeholder="#0872B9"
                            value={color}
                            onValueChange={setColor}
                        />
                    </div>
                    {error && <ErrorText>{error}</ErrorText>}
                </div>
                <DialogFooter className={cn('gap-2')}>
                    <Button
                        className={cn('sm:mr-auto')}
                        disabled={saving || (!initials && !color)}
                        variant="ghost"
                        onClick={() => {
                            setInitials('');
                            setColor('');
                        }}
                    >
                        {__('Default')}
                    </Button>
                    <Button variant="outline" onClick={onClose}>
                        {__('Cancel')}
                    </Button>
                    <Button disabled={saving || !validColor} onClick={save}>
                        {__('Save')}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
