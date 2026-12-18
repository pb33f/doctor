// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

// Storage may be unavailable in an embedded page or a private browsing session.

/** Read a toggle, leaving its initial value to the caller if no choice is available. */
export function readPreference(key: string): boolean | undefined {
    try {
        const value = localStorage.getItem(key);
        return value === null ? undefined : value === 'true';
    } catch {
        return undefined;
    }
}

/** Remember a toggle when possible. The current page already has its own state. */
export function savePreference(key: string, value: boolean) {
    try {
        localStorage.setItem(key, String(value));
    } catch {
        // The preference applies only to this page.
    }
}
