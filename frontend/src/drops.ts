/** The browser's own drop effect, which Wails' runtime must not set. */
const dropEffect = Object.getOwnPropertyDescriptor(
    DataTransfer.prototype,
    'dropEffect',
);

/**
 * Keeps the page's own drops of files, an image dragged into a document from
 * Finder, a file into a chat, working as in a browser.
 *
 * Wails' runtime listens to every drag of files on the document's root and,
 * file drops being Go's only when the window enables them (it does not, the
 * webview takes them), sets their drop effect to none: the webview then
 * refuses every drop. Restoring the effect read before it is not enough:
 * WebKit reads an effect nobody set, which lets the drop through, as none.
 * So, while the event is at the root, the effect of its data can be read but
 * not set. Wails still prevents the default of a drop, which keeps a file
 * dropped outside the page's targets from replacing the page.
 */
export const keepPageDrops = () => {
    if (!dropEffect?.get) return;
    const read = dropEffect.get;
    for (const type of ['dragenter', 'dragover'] as const) {
        // Just before the root: the event bubbles from the body to it.
        document.body.addEventListener(type, (event) => {
            if (!event.dataTransfer?.types.includes('Files')) return;
            Object.defineProperty(event.dataTransfer, 'dropEffect', {
                configurable: true,
                get() {
                    return read.call(this);
                },
                set() {
                    // The root's listeners do not choose the effect.
                },
            });
        });
        // Just after it.
        document.addEventListener(type, (event) => {
            if (
                event.dataTransfer &&
                Object.hasOwn(event.dataTransfer, 'dropEffect')
            ) {
                delete (event.dataTransfer as Partial<DataTransfer>).dropEffect;
            }
        });
    }
};
