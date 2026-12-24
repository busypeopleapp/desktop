import { useEffect, useState } from 'react';

import { Updates as updates } from '@bindings/updates';
import type { Status } from '@bindings/updates/models';
import { Events } from '@wailsio/runtime';

/** The event of `internal/updates` when its status changes. */
const EVENT_STATUS = 'updates:status';

/** The updates' status, as Go tells it; undefined until it does. */
export function useUpdateStatus(): Status | undefined {
    const [status, setStatus] = useState<Status>();
    useEffect(() => {
        void updates.Status().then(setStatus);
        return Events.On(EVENT_STATUS, (event: { data: unknown }) =>
            setStatus(event.data as Status),
        );
    }, []);
    return status;
}
