// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

/** Indent validated JSON by changing only whitespace. Re-encoding numbers through
 * JavaScript would round int64 IDs and change the request or displayed response. */
export function indentJSON(source: string): string {
  JSON.parse(source);
  let indent = '';
  return source.replace(/"(?:[^"\\]|\\.)*"|\[\s*\]|\{\s*\}|\s+|[{}[\],:]/g, token => {
    if (token.startsWith('"')) return token;
    if (token === ':') return ': ';
    if (token === ',') return ',\n' + indent;
    if (token === '{' || token === '[') {
      if (indent.length >= 128) throw Error('Too many nested levels to format.');
      indent += '  ';
      return token + '\n' + indent;
    }
    if (token === '}' || token === ']') {
      indent = indent.slice(2);
      return '\n' + indent + token;
    }
    if (token[0] === '[') return '[]';
    if (token[0] === '{') return '{}';
    return '';
  });
}

/** Format examples for display. Malformed or very deep inputs stay readable as written. */
export function displayJSON(source: string): string {
  try { return indentJSON(source); }
  catch { return source; }
}
