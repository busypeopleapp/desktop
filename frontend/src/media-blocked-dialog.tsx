import { useEffect, useState } from 'react';

import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from '@busypeople/ui/components/alert-dialog';

import { Kind, Media as media } from '@bindings/media';
import useI18N from '@desktop/i18n';
import { BLOCKED_EVENT } from '@desktop/media';

/**
 * The system's refusal of a capture, explained: where to allow it, in the
 * system's settings.
 */
export function MediaBlockedDialog() {
    const { __ } = useI18N();
    const [kinds, setKinds] = useState<Kind[]>([]);
    useEffect(() => {
        const blocked = (event: Event) =>
            setKinds((event as CustomEvent<Kind[]>).detail);
        window.addEventListener(BLOCKED_EVENT, blocked);
        return () => window.removeEventListener(BLOCKED_EVENT, blocked);
    }, []);

    const kind = kinds[0];
    let title = '';
    let description = __(
        'macOS doesn’t allow it. Turn on BusyPeople in System Settings, Privacy & Security, then try again.',
    );
    if (
        kinds.includes(Kind.KindCamera) &&
        kinds.includes(Kind.KindMicrophone)
    ) {
        title = __('BusyPeople can’t use your camera and microphone');
    } else if (kind === Kind.KindCamera) {
        title = __('BusyPeople can’t use your camera');
    } else if (kind === Kind.KindMicrophone) {
        title = __('BusyPeople can’t use your microphone');
    } else if (kind === Kind.KindScreen) {
        title = __('BusyPeople can’t share your screen');
        description = __(
            'macOS doesn’t allow it. Turn on BusyPeople in System Settings, Privacy & Security, Screen & System Audio Recording, then quit and reopen BusyPeople.',
        );
    }

    return (
        <AlertDialog
            open={kind !== undefined}
            onOpenChange={(open) => {
                if (!open) setKinds([]);
            }}
        >
            <AlertDialogContent>
                <AlertDialogHeader>
                    <AlertDialogTitle>{title}</AlertDialogTitle>
                    <AlertDialogDescription>
                        {description}
                    </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                    <AlertDialogCancel>{__('Close')}</AlertDialogCancel>
                    <AlertDialogAction
                        onClick={() => {
                            if (kind) void media.OpenSettings(kind);
                        }}
                    >
                        {__('Open System Settings')}
                    </AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    );
}
