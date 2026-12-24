/** How many characters a workspace's initials have at most, as Go checks. */
export const MAX_INITIALS = 3;

/** The first letters of a workspace's name: its tile's by default. */
export function defaultInitials(name: string): string {
    const words = name.trim().split(/\s+/).filter(Boolean);
    const letters =
        words.length > 1
            ? `${words[0][0]}${words[1][0]}`
            : (words[0]?.slice(0, 2) ?? '?');
    return letters.toUpperCase();
}
