import { type FormEvent, type ReactNode, useState } from 'react';

import BPLogo from '@busypeople/ui/components/bp-logo';
import { Button } from '@busypeople/ui/components/button';
import { Input } from '@busypeople/ui/components/input';
import { Label } from '@busypeople/ui/components/label';
import { cn } from '@busypeople/ui/lib/utils';

import useI18N from '@desktop/i18n';
import { Browser } from '@wailsio/runtime';
import {
    CalendarDays,
    CircleCheck,
    ExternalLink,
    Globe,
    Hash,
    type LucideIcon,
} from 'lucide-react';

/** Where a new workspace is created, in the browser. */
const CREATE_URL = 'https://busypeople.cloud/';

/**
 * The window while no workspace is open: BusyPeople's panel on the left,
 * the form on the right. The panel hides when the window is narrow.
 */
export function SignInLayout({ children }: { children: ReactNode }) {
    return (
        <div className={cn('bg-muted', 'dark:bg-background', 'flex', 'h-svh')}>
            <Welcome />
            <main
                className={cn(
                    'flex',
                    'flex-1',
                    'items-center',
                    'justify-center',
                    'overflow-y-auto',
                    'p-8',
                )}
            >
                <div className={cn('max-w-sm', 'w-full')}>
                    <BPLogo className={cn('md:hidden', 'mb-6', 'size-10')} />
                    {children}
                </div>
            </main>
        </div>
    );
}

/** The form to add a workspace by its address, then sign in to it. */
export function AddWorkspace({
    address: initial = '',
    error,
    first,
    onAdd,
    onCancel,
}: {
    /** The address to start with: a link's. */
    address?: string;
    error?: string;
    /** Whether no workspace was added yet: the form is then the sign-in. */
    first: boolean;
    onAdd: (address: string) => void;
    onCancel?: () => void;
}) {
    const { __ } = useI18N();
    const [address, setAddress] = useState(initial);
    const submit = (e: FormEvent) => {
        e.preventDefault();
        if (address.trim()) onAdd(address.trim());
    };
    return (
        <form className={cn('flex', 'flex-col', 'gap-6')} onSubmit={submit}>
            <Heading
                description={__(
                    'Enter the address of your workspace. You sign in in your browser, with your second factor.',
                )}
                title={first ? __('Sign in') : __('Add a workspace')}
            />
            <div className={cn('flex', 'flex-col', 'gap-2')}>
                <Label htmlFor="address">{__('Workspace address')}</Label>
                <div className={cn('relative')}>
                    <Globe
                        aria-hidden
                        className={cn(
                            '-translate-y-1/2',
                            'absolute',
                            'left-3',
                            'pointer-events-none',
                            'size-4',
                            'text-muted-foreground',
                            'top-1/2',
                        )}
                    />
                    <Input
                        aria-describedby="address-hint"
                        autoCapitalize="off"
                        autoCorrect="off"
                        autoFocus
                        className={cn('bg-background', 'pl-9')}
                        id="address"
                        placeholder="example.busypeople.app"
                        spellCheck={false}
                        value={address}
                        onChange={(e) => setAddress(e.target.value)}
                    />
                </div>
                <p
                    className={cn('text-muted-foreground', 'text-xs')}
                    id="address-hint"
                >
                    {__(
                        'Like example.busypeople.app, or team.example.org on your own server.',
                    )}
                </p>
                {error && <ErrorText>{error}</ErrorText>}
            </div>
            <div className={cn('flex', 'flex-col', 'gap-2')}>
                <Button
                    className={cn('w-full')}
                    disabled={!address.trim()}
                    size="lg"
                    type="submit"
                >
                    {__('Continue in the browser')}
                    <ExternalLink aria-hidden />
                </Button>
                <Button
                    className={cn('w-full')}
                    size="lg"
                    type="button"
                    variant="outline"
                    onClick={() => void Browser.OpenURL(CREATE_URL)}
                >
                    {__('Create a workspace')}
                    <ExternalLink aria-hidden />
                </Button>
                {onCancel && (
                    <Button
                        className={cn('w-full')}
                        size="lg"
                        type="button"
                        variant="ghost"
                        onClick={onCancel}
                    >
                        {__('Cancel')}
                    </Button>
                )}
            </div>
        </form>
    );
}

/** Waiting for the browser to hand the sign-in back. */
export function Waiting({
    address,
    onCancel,
    onRetry,
}: {
    address: string;
    onCancel: () => void;
    onRetry: () => void;
}) {
    const { __ } = useI18N();
    return (
        <div className={cn('flex', 'flex-col', 'gap-6')}>
            <Heading
                description={__(
                    'Sign in to your workspace in the browser, then click “Open BusyPeople”.',
                )}
                title={__('Continue in your browser')}
            />
            <div
                className={cn(
                    'bg-background',
                    'border',
                    'break-all',
                    'flex',
                    'gap-2',
                    'items-center',
                    'px-3',
                    'py-2',
                    'rounded-md',
                    'text-sm',
                )}
            >
                <Globe
                    aria-hidden
                    className={cn(
                        'shrink-0',
                        'size-4',
                        'text-muted-foreground',
                    )}
                />
                {address}
            </div>
            <div className={cn('flex', 'flex-col', 'gap-2')}>
                <Button
                    className={cn('w-full')}
                    size="lg"
                    variant="outline"
                    onClick={onRetry}
                >
                    {__('Open the browser again')}
                    <ExternalLink aria-hidden />
                </Button>
                <Button
                    className={cn('w-full')}
                    size="lg"
                    variant="ghost"
                    onClick={onCancel}
                >
                    {__('Cancel')}
                </Button>
            </div>
        </div>
    );
}

/** A message in red, read out when it shows. */
export function ErrorText({ children }: { children: string }) {
    return (
        <p className={cn('text-destructive', 'text-sm')} role="alert">
            {children}
        </p>
    );
}

/** BusyPeople's panel: the logo, what it does, and a glimpse of a workspace. */
function Welcome() {
    const { __ } = useI18N();
    return (
        <aside
            className={cn(
                'bg-linear-to-b',
                'flex-col',
                'from-[#0872B9]',
                'hidden',
                'justify-between',
                'md:flex',
                'p-10',
                'text-white',
                'to-[#0A3A66]',
                'w-2/5',
            )}
        >
            <div className={cn('flex', 'gap-3', 'items-center')}>
                <div className={cn('bg-white', 'p-1', 'rounded-lg')}>
                    <BPLogo className={cn('size-7')} />
                </div>
                <span className={cn('font-semibold', 'text-lg')}>
                    BusyPeople
                </span>
            </div>
            <div className={cn('flex', 'flex-col', 'gap-6')}>
                <div className={cn('flex', 'flex-col', 'gap-3')}>
                    <h2
                        className={cn(
                            'font-bold',
                            'leading-tight',
                            'text-3xl',
                            'text-balance',
                        )}
                    >
                        {__(
                            'Chats, calendar, projects and pages, in one place.',
                        )}
                    </h2>
                    <p className={cn('text-sm', 'text-white/80')}>
                        {__(
                            'End-to-end encrypted. Several workspaces in the same app.',
                        )}
                    </p>
                </div>
                <ul className={cn('flex', 'flex-col', 'gap-2', 'max-w-xs')}>
                    <Glimpse
                        detail={__('Camille: the demo is set for 4 pm')}
                        icon={Hash}
                        title={__('general')}
                    />
                    <Glimpse
                        detail={__('9:30 – 10:00 · Video call')}
                        icon={CalendarDays}
                        title={__('Daily stand-up')}
                    />
                    <Glimpse
                        detail={__('APP-12 · In progress')}
                        icon={CircleCheck}
                        title={__('iOS and Android mockups')}
                    />
                </ul>
            </div>
        </aside>
    );
}

/** One line of a workspace, in BusyPeople's panel. */
function Glimpse({
    detail,
    icon: Icon,
    title,
}: {
    detail: string;
    icon: LucideIcon;
    title: string;
}) {
    return (
        <li
            className={cn(
                'bg-white/10',
                'border',
                'border-white/20',
                'flex',
                'gap-3',
                'items-center',
                'px-3',
                'py-2',
                'rounded-lg',
            )}
        >
            <span
                className={cn(
                    'bg-white/15',
                    'flex',
                    'items-center',
                    'justify-center',
                    'rounded-md',
                    'shrink-0',
                    'size-7',
                )}
            >
                <Icon aria-hidden className={cn('size-4')} />
            </span>
            <span className={cn('flex', 'flex-col', 'min-w-0')}>
                <span className={cn('font-medium', 'text-sm', 'truncate')}>
                    {title}
                </span>
                <span className={cn('text-white/70', 'text-xs', 'truncate')}>
                    {detail}
                </span>
            </span>
        </li>
    );
}

/** A screen's title and what to do. */
function Heading({
    description,
    title,
}: {
    description: string;
    title: string;
}) {
    return (
        <div className={cn('flex', 'flex-col', 'gap-2')}>
            <h1 className={cn('font-semibold', 'text-2xl', 'tracking-tight')}>
                {title}
            </h1>
            <p className={cn('text-muted-foreground', 'text-sm')}>
                {description}
            </p>
        </div>
    );
}
