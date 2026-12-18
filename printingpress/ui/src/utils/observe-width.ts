// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

/** Deliver the latest width after resize observation, so replacing a split
 * panel cannot trigger another layout change in the same delivery cycle. */
export function observeWidth(element: HTMLElement, update: (width: number) => void) {
    let frame = 0;
    const observer = new ResizeObserver(([entry]) => {
        if (!entry) return;
        cancelAnimationFrame(frame);
        frame = requestAnimationFrame(() => {
            frame = 0;
            if (element.isConnected) update(entry.contentRect.width);
        });
    });
    observer.observe(element);
    return () => {
        observer.disconnect();
        cancelAnimationFrame(frame);
    };
}
