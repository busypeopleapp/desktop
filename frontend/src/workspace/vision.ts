import type { IFaceBox } from '@busypeople/lib/media/framing';
import type {
    CallVisionLoader,
    ICallVision,
    ICallVisionFrame,
    ICallVisionMask,
} from '@busypeople/ui/lib/call-vision';

import { Effects as effects } from '@bindings/effects';

// The socket's messages (internal/effects): an operation, an id the answer
// repeats, the frame's width and height, then its pixels.
const OP_SEGMENT = 1;
const OP_FACE = 2;
const OP_ERROR = 0xff;
const HEADER_SIZE = 9;

/** A request on its way, by id. */
interface IPending {
    reject: (error: Error) => void;
    resolve: (answer: DataView) => void;
}

/**
 * Finds the person and the face for the camera's effects with the
 * system's own vision (Vision on macOS, through Go), in place of MediaPipe
 * in the page. Each small frame goes to Go as a binary message over a
 * local WebSocket, not through the app's own scheme, which would turn it
 * into base64. Rejects where the system has none (Windows, Linux): web's
 * effects stay. Once the socket closes, every request fails: web then
 * hands the call's effects to MediaPipe.
 */
export const desktopVision: CallVisionLoader = async () => {
    if (!(await effects.Supported())) {
        throw new Error('no native vision on this system');
    }
    const socket = new WebSocket(await effects.Address());
    socket.binaryType = 'arraybuffer';
    await new Promise<void>((resolve, reject) => {
        socket.onopen = () => resolve();
        socket.onerror = () => reject(new Error('the vision socket failed'));
        socket.onclose = () => reject(new Error('the vision socket closed'));
    });

    const pending = new Map<number, IPending>();
    let next = 0;
    let closed: Error | null = null;
    socket.onclose = (event) => {
        closed = new Error(`the vision socket closed (${event.code})`);
        for (const p of pending.values()) p.reject(closed);
        pending.clear();
    };
    socket.onerror = null;
    socket.onmessage = (event: MessageEvent<ArrayBuffer>) => {
        const view = new DataView(event.data);
        if (view.byteLength < 5) return;
        const id = view.getUint32(1, true);
        const p = pending.get(id);
        if (!p) return;
        pending.delete(id);
        if (view.getUint8(0) === OP_ERROR) {
            p.reject(
                new Error(
                    new TextDecoder().decode(new Uint8Array(event.data, 5)),
                ),
            );
        } else {
            p.resolve(view);
        }
    };

    const ask = (op: number, frame: ICallVisionFrame) => {
        if (closed) return Promise.reject(closed);
        next = (next + 1) >>> 0;
        const id = next;
        const request = new Uint8Array(HEADER_SIZE + frame.data.length);
        const header = new DataView(request.buffer);
        header.setUint8(0, op);
        header.setUint32(1, id, true);
        header.setUint16(5, frame.width, true);
        header.setUint16(7, frame.height, true);
        request.set(frame.data, HEADER_SIZE);
        return new Promise<DataView>((resolve, reject) => {
            pending.set(id, { reject, resolve });
            socket.send(request);
        });
    };

    const vision: ICallVision = {
        dispose: () => socket.close(),
        findFace: async (frame): Promise<IFaceBox | null> => {
            const answer = await ask(OP_FACE, frame);
            if (answer.getUint8(5) !== 1) return null;
            return {
                height: answer.getFloat32(18, true),
                width: answer.getFloat32(14, true),
                x: answer.getFloat32(6, true),
                y: answer.getFloat32(10, true),
            };
        },
        segment: async (frame): Promise<ICallVisionMask> => {
            const answer = await ask(OP_SEGMENT, frame);
            const width = answer.getUint16(5, true);
            const height = answer.getUint16(7, true);
            return {
                data: new Uint8Array(answer.buffer, 9, width * height),
                height,
                width,
            };
        },
    };
    return vision;
};
