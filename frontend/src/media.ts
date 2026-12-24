import { Access, Kind, Media as media } from '@bindings/media';
import { describe, logToFile } from '@desktop/workspace/logger';

/** Sent on the window when the system refused a capture, with its kinds. */
export const BLOCKED_EVENT = 'busypeople:media-blocked';

/**
 * Explains the captures the system refuses: web's pages stay silent when
 * the camera, the microphone or the screen can't be used, and macOS only
 * asks once, then keeps its answer in System Settings.
 *
 * Every refused capture is written to the app's log, with what the system
 * says for each kind. When the system is the one refusing (not the user,
 * who may just have cancelled a screen's choice), MediaBlockedDialog
 * tells where to allow it.
 */
export function watchMediaRefusals() {
    const proto = MediaDevices.prototype;

    const getUserMedia = proto.getUserMedia;
    proto.getUserMedia = function (constraints?: MediaStreamConstraints) {
        return getUserMedia.call(this, constraints).catch((err: unknown) => {
            void explain('getUserMedia', kindsOf(constraints), err);
            throw err;
        });
    };

    const getDisplayMedia = proto.getDisplayMedia as
        MediaDevices['getDisplayMedia'] | undefined;
    if (getDisplayMedia) {
        proto.getDisplayMedia = function (options?: DisplayMediaStreamOptions) {
            return getDisplayMedia.call(this, options).catch((err: unknown) => {
                void explain('getDisplayMedia', [Kind.KindScreen], err);
                throw err;
            });
        };
    }
}

/** What getUserMedia asks for. */
function kindsOf(constraints?: MediaStreamConstraints): Kind[] {
    const kinds: Kind[] = [];
    if (constraints?.video) kinds.push(Kind.KindCamera);
    if (constraints?.audio) kinds.push(Kind.KindMicrophone);
    return kinds;
}

/**
 * Logs a refused capture with what the system says for each kind, and,
 * the system refusing, asks MediaBlockedDialog to explain it.
 */
async function explain(call: string, kinds: Kind[], err: unknown) {
    const name = err instanceof Error ? err.name : '';
    const access = await Promise.all(
        kinds.map((kind) =>
            media.Access(kind).catch(() => Access.AccessUnknown),
        ),
    );
    logToFile(
        'warn',
        '',
        `media refused: ${call} ${kinds.map((kind, i) => `${kind}=${access[i]}`).join(' ')}: ${describe(err)}`,
    );
    // Other errors: no device, or one in use.
    if (name !== 'NotAllowedError') return;
    const blocked = kinds.filter(
        (_, i) =>
            access[i] === Access.AccessDenied ||
            access[i] === Access.AccessRestricted,
    );
    if (blocked.length > 0) {
        window.dispatchEvent(
            new CustomEvent(BLOCKED_EVENT, { detail: blocked }),
        );
    }
}
