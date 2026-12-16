// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import type {Operation, TryMedia} from './request.js';

/** Match the documented status first, then the most specific media range.
 * A reply with a different representation must not inherit the success type. */
export function responseMedia(op: Operation, status: string, contentType: string): TryMedia | undefined {
  const media = contentType.split(';', 1)[0].trim().toLowerCase();
  if (!media || !op.responses) return;
  const lookup = (code: string) => op.responses?.find(r => r.status.toUpperCase() === code);
  const response = lookup(status.toUpperCase()) ?? lookup(status[0] + 'XX') ?? lookup('DEFAULT');
  const match = (type: string) => response?.content?.find(m => m.mediaType.split(';', 1)[0].trim().toLowerCase() === type);
  return match(media) ?? match(media.split('/', 1)[0] + '/*') ?? match('*/*');
}

/** Browser-visible response data. HTTP error codes are ordinary responses. */
export interface Reply {
  status: number;
  reason: string;
  headers: [string, string][];
  mediaType: string;
  elapsed: number;
  size: number;
  text: string;
  binary?: Blob;
  truncated?: boolean;
}

/** Human-readable size for the decoded response. */
export function byteSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1048576).toFixed(1)} MB`;
}

/** Limit retained bytes on open-ended streams. Never offer a partial file as a complete download. */
export async function readReply(response: Response, start: number, update: (reply: Reply) => void,
  signal?: AbortSignal): Promise<Reply> {
  const mediaType = response.headers.get('content-type')?.split(';')[0].trim().toLowerCase() || '';
  const result: Reply = {
    status: response.status, reason: response.statusText, headers: Array.from(response.headers.entries()),
    mediaType, elapsed: performance.now() - start, size: 0, text: '',
  };
  if (!response.body) return result;
  signal?.throwIfAborted();
  const reader = response.body.getReader();
  const binary = mediaType !== '' && !/^text\/|json|xml|yaml|javascript|x-www-form-urlencoded/.test(mediaType);
  const limit = (binary ? 25 : 1) * 1024 * 1024;
  const parts: BlobPart[] = [];
  const decoder = new TextDecoder();
  let flush: ReturnType<typeof setTimeout> | undefined;
  const stop = () => { void reader.cancel().catch(() => {}); };
  signal?.addEventListener('abort', stop, {once: true});
  update({...result});
  try {
    while (true) {
      const {done, value} = await reader.read();
      if (done) break;
      const available = limit - result.size;
      const chunk = value.subarray(0, available);
      result.size += chunk.byteLength;
      if (binary) parts.push(chunk.slice());
      else result.text += decoder.decode(chunk, {stream: true});
      if (value.byteLength > available) {
        result.truncated = true;
        await reader.cancel();
        break;
      }
      // Coalesce bursts, but also draw the last event if the stream goes quiet.
      if (mediaType === 'text/event-stream' && flush === undefined) {
        flush = setTimeout(() => {
          flush = undefined;
          if (!signal?.aborted) update({...result});
        }, 100);
      }
    }
  } finally {
    clearTimeout(flush);
    signal?.removeEventListener('abort', stop);
    reader.releaseLock();
  }
  if (binary && !result.truncated) result.binary = new Blob(parts, {type: 'application/octet-stream'});
  if (!binary) result.text += decoder.decode();
  result.elapsed = performance.now() - start;
  return result;
}
