// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import {html, nothing} from 'lit';
import {customElement, query, state} from 'lit/decorators.js';
import {guard} from 'lit/directives/guard.js';
import {keyed} from 'lit/directives/keyed.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';
import '../shared/code-viewer.js';
import {bodyExample, buildRequest, editableParameter, fieldKey, formFields, isFileBody, isJSON, isMultipart,
  multipartSchemaMessage, requestURL, type BodyChoice, type Choice, type Operation, type TryItOptions} from './request.js';
import {displayJSON, indentJSON} from '../../utils/indent-json.js';
import './schema.js';
import {byteSize, readReply, responseMedia, type Reply} from './response.js';
import {inputField, picker} from './fields.js';

const play = html`<svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
  <path d="M4 2.9a.8.8 0 0 1 1.2-.7l8 5.1a.8.8 0 0 1 0 1.4l-8 5.1a.8.8 0 0 1-1.2-.7z" fill="currentColor"/>
</svg>`;

function icon(name: string) {
  return html`<wa-icon name=${name} aria-hidden="true"></wa-icon>`;
}

/** Interactive OpenAPI request editor. Nothing is sent until the reader presses Send. */
@customElement('pp-try-it')
export class PpTryIt extends LightElement {
  private op!: Operation;
  private options: TryItOptions = {};
  private session?: AbortController;
  private pending?: AbortController;
  private choices = new Map<string, Choice[]>();
  private revision = 0;
  private backdropPressed = false;
  @query('dialog') private dialog!: HTMLDialogElement;
  @query('form') private form!: HTMLFormElement;
  @state() private open = false;
  @state() private loading = false;
  @state() private running = false;
  @state() private url = '';
  @state() private error = '';
  @state() private bodyIndex = 0;
  @state() private reply?: Reply;
  @state() private headers = false;
  @state() private expanded = false;
  @state() private responseVisible = false;
  @state() private copied?: 'url' | 'response';
  private get body() { return this.op.bodies?.[this.bodyIndex]; }
  private get writes() { return !['GET', 'HEAD', 'OPTIONS'].includes(this.op.method); }

  override connectedCallback() {
    super.connectedCallback();
    try {
      this.op = JSON.parse(this.dataset.operation || 'null');
      if (this.op?.parameters) this.op.parameters = this.op.parameters.filter(editableParameter);
    } catch {
      this.hidden = true;
      return;
    }
    this.options = window.printingPressTryIt ?? {};
    // Page navigation reads a CSS default based on our visibility as it connects.
    this.hidden = !this.op || !/^https?:$/.test(location.protocol) || this.options.canExecute?.(this.op) === false;
  }

  override disconnectedCallback() {
    this.close();
    super.disconnectedCallback();
  }

  private async launch() {
    if (this.open) return;
    const session = this.session = new AbortController();
    this.open = true;
    this.loading = true;
    this.choices.clear();
    this.reset();
    await this.updateComplete;
    if (session.signal.aborted) return;
    this.dialog.showModal();
    try {
      const choose = this.options.choices;
      if (choose) {
        await Promise.all((this.op.parameters ?? []).map(async p => {
          const choices = await choose(p, this.op, session.signal);
          if (choices && !session.signal.aborted) this.choices.set(fieldKey(p), choices);
        }));
      }
    } catch (error) {
      if (!session.signal.aborted) this.error = error instanceof Error ? error.message : 'Could not load options.';
    } finally {
      if (!session.signal.aborted) {
        this.loading = false;
        await this.updateComplete;
        if (!session.signal.aborted) this.preview();
      }
    }
  }

  private close() {
    this.backdropPressed = false;
    this.session?.abort();
    this.cancel();
    this.dialog?.close();
    this.open = false;
    this.reply = undefined;
    this.choices.clear();
  }

  private clearResult() {
    this.reply = undefined;
    this.error = '';
    this.copied = undefined;
    this.expanded = this.headers = this.responseVisible = false;
  }

  private reset() {
    this.bodyIndex = 0;
    this.clearResult();
    this.url = '';
    this.revision++;
    this.requestUpdate();
    void this.updateComplete.then(() => this.preview());
  }

  private preview() {
    if (!this.form || this.loading) return;
    try {
      this.url = requestURL(this.op, new FormData(this.form), this.options);
    } catch (error) {
      this.url = '';
      this.error = error instanceof Error ? error.message : 'Invalid URL.';
    }
  }

  private cancel() {
    if (!this.pending) return;
    this.pending.abort();
    this.pending = undefined;
    this.running = false;
    this.error = 'Request canceled.';
  }

  private async send() {
    if (this.running || this.loading) return;
    if (!this.form.checkValidity()) {
      this.responseVisible = this.expanded = false;
      await this.updateComplete;
      this.form.reportValidity();
      return;
    }
    const current = this.pending = new AbortController();
    this.clearResult();
    try {
      const request = buildRequest(this.op, this.body, new FormData(this.form), this.options, current.signal);
      this.running = this.responseVisible = true;
      await this.options.prepareRequest?.(request, this.op);
      if (current.signal.aborted) return;
      const started = performance.now();
      const response = await (this.options.execute ? this.options.execute(request, this.op) : fetch(request));
      if (current.signal.aborted) return;
      const result = await readReply(response, started, next => {
        if (!current.signal.aborted) this.reply = next;
      }, current.signal);
      if (!current.signal.aborted) this.reply = result;
    } catch (error) {
      if (!current.signal.aborted) this.error = error instanceof Error ? error.message : 'Could not send this request.';
    } finally {
      if (this.pending === current) {
        this.pending = undefined;
        this.running = false;
      }
    }
  }

  private async copy(source: 'url' | 'response') {
    const {reply, url, headers} = this;
    const text = source === 'url' ? url : headers
      ? reply?.headers.map(([k, v]) => `${k}: ${v}`).join('\n') : reply?.text;
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      if (url === this.url && reply === this.reply && headers === this.headers) this.copied = source;
    } catch {
      this.error = 'Clipboard unavailable. Select the text to copy it.';
    }
  }

  private download() {
    if (!this.reply?.binary) return;
    const link = document.createElement('a');
    link.href = URL.createObjectURL(this.reply.binary);
    link.download = 'response.bin';
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 0);
  }

  private editExample(name: string) {
    const input = this.form.querySelector('textarea[name="body"]');
    if (input instanceof HTMLTextAreaElement) input.value = bodyExample(this.body, name);
    this.clearResult();
  }

  private formatBody() {
    const input = this.form.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!;
    try {
      input.value = indentJSON(input.value);
      this.clearResult();
    } catch (error) {
      this.error = error instanceof SyntaxError ? 'Fix the JSON syntax before formatting.' : 'Cannot format this request body.';
      input.focus();
    }
  }

  private schema(media: BodyChoice | undefined, label: string) {
    if (!media || !(media.schemaRef || media.itemsRef || media.schemaJson || media.formSchema)) return nothing;
    return keyed(media, html`<pp-try-schema .media=${media} .label=${label}></pp-try-schema>`);
  }

  private renderBody() {
    const body = this.body;
    if (!body) return nothing;
    const types = this.op.bodies ?? [];
    return html`<section>
      <div class="group"><h3>Body</h3>
        ${types.length > 1 ? picker(html`<select aria-label="Content type" @change=${(e: Event) => {
          this.bodyIndex = (e.target as HTMLSelectElement).selectedIndex;
          this.clearResult();
        }}>${types.map(b => html`<option>${b.mediaType}</option>`)}</select>`) : html`<code>${body.mediaType}</code>`}
      </div>
      ${this.schema(body, 'Request schema')}
      ${keyed(body.mediaType, this.renderBodyInput(body))}
    </section>`;
  }

  private renderBodyInput(body: BodyChoice) {
    const fields = formFields(body);
    const multipart = isMultipart(body.mediaType);
    if (fields.length) {
      return fields.map(p => inputField({...p, required: this.op.bodyRequired && p.required}, undefined, multipart));
    }
    if (multipart) return html`<p role="status">${multipartSchemaMessage}</p>`;
    if (isFileBody(body)) {
      return html`<input type="file" name="body" aria-label="Request file" ?required=${this.op.bodyRequired}>`;
    }
    const names = Object.keys(body.examples ?? {});
    return html`<div class="editor">
      <div class="actions">
        ${names.length > 1 ? picker(html`<select aria-label="Body example" @change=${(e: Event) =>
          this.editExample((e.target as HTMLSelectElement).value)}>${names.map(name => html`<option>${name}</option>`)}</select>`) :
          html`<span>${names[0] ?? (body.mock ? 'Generated example' : 'Request body')}</span>`}
        ${isJSON(body.mediaType) ? html`<button type="button" @click=${this.formatBody}>${icon('braces')} Format</button>` : nothing}
      </div>
      <textarea name="body" aria-label="Request body" .value=${bodyExample(body)}
        spellcheck="false" ?required=${this.op.bodyRequired} rows="12"></textarea>
    </div>`;
  }

  private renderFields() {
    if (this.loading) return html`<p role="status">Loading options…</p>`;
    return keyed(this.revision, html`<fieldset ?disabled=${this.running}>
      ${(['path', 'query', 'header'] as const).map(group => {
        const fields = this.op.parameters?.filter(p => p.in === group);
        if (!fields?.length) return nothing;
        return html`<section><h3>${{path: 'Path parameters', query: 'Query parameters', header: 'Headers'}[group]}</h3>
          ${fields.map(p => inputField(p, this.choices.get(fieldKey(p))))}</section>`;
      })}
      ${guard([this.body], () => this.renderBody())}
      ${!this.op.parameters?.length && !this.body ? html`<p>No parameters or request body required.</p>` : nothing}
    </fieldset>`);
  }

  private renderPayload(reply: Reply) {
    if (this.headers) return html`<dl>${reply.headers.map(([name, value]) => html`<dt>${name}</dt><dd>${value}</dd>`)}</dl>`;
    if (reply.binary) return html`<div class="empty"><button @click=${this.download}>${icon('download')} Save file</button></div>`;
    if (!reply.size) return html`<div class="empty">${this.running ? 'Waiting for data…' : 'No response body.'}</div>`;
    if (isJSON(reply.mediaType) && reply.size < 100000 && !reply.truncated) {
      return html`<pp-code-viewer .code=${displayJSON(reply.text)}></pp-code-viewer>`;
    }
    return html`<pre>${reply.text}</pre>`;
  }

  private get example() {
    return this.reply || this.running || this.error ? undefined : this.op.example;
  }

  private renderReply() {
    const reply = this.reply;
    const example = this.example;
    if (example) return html`<div class="result example">
      ${this.schema(responseMedia(this.op, example.status, this.op.accept ?? ''), 'Response schema')}
      <div class="payload"><pp-code-viewer .code=${example.json}></pp-code-viewer></div>
      <p>Send the request to see the live response.</p>
    </div>`;
    if (!reply) return html`<div class="empty" role="status">
      ${this.running ? 'Waiting for a response…' : 'Send the request to see the response.'}
    </div>`;
    return html`<div class="result">
      <div class="stats" role="status"><span class=${reply.status >= 400 ? 'failed' : 'success'}>${reply.status} ${reply.reason}</span>
        <span>${Math.round(reply.elapsed)} ms</span><span>${byteSize(reply.size)}</span>
        <code>${reply.mediaType}</code></div>
      ${this.schema(responseMedia(this.op, String(reply.status), reply.mediaType), 'Response schema')}
      ${reply.status === 401 ? html`<p role="status">Authentication required. Sign in and try again.</p>` : nothing}
      ${reply.truncated ? html`<p role="status">Stopped at ${byteSize(reply.size)}. This response is incomplete.</p>` : nothing}
      <div class="actions">
        <button aria-pressed=${!this.headers} @click=${() => this.switchPane(false)}>Body</button>
        <button aria-pressed=${this.headers} @click=${() => this.switchPane(true)}>Headers ${reply.headers.length}</button>
        ${this.headers || reply.text ? html`<button class="copy" @click=${() => this.copy('response')}>${icon('copy')} ${this.copied === 'response' ? 'Copied' : 'Copy'}</button>` : nothing}
      </div>
      <div class="payload">${this.renderPayload(reply)}</div>
    </div>`;
  }

  private switchPane(headers: boolean) {
    this.headers = headers;
    this.copied = undefined;
  }

  override render() {
    if (this.hidden) return nothing;
    const op = this.op;
    const reset = html`<button class="reset" title="Reset request" aria-label="Reset" @click=${this.reset}
      ?disabled=${this.running || this.loading}>${icon('arrow-counterclockwise')}<span>Reset</span></button>`;
    return html`<button class="launch" type="button" @click=${this.launch} aria-haspopup="dialog">${play} Try It</button>
      ${this.open ? html`<dialog aria-label="Try It" @cancel=${this.close}
        @pointerdown=${(event: PointerEvent) => { this.backdropPressed = event.target === this.dialog; }}
        @click=${(event: MouseEvent) => {
          // A drag from the editor to the backdrop also clicks their common ancestor, the dialog.
          if (this.backdropPressed && event.target === this.dialog) this.close();
          this.backdropPressed = false;
        }}>
        <div class="console" ?data-expanded=${this.expanded} ?data-show-response=${this.responseVisible}>
          <header>
            <div class="heading">${op.summary || op.id || 'Try It'}</div>
            ${this.options.context ? html`<span class="context">${icon('lock')} ${this.options.context}</span>` : nothing}
            <button class="close" aria-label="Close" @click=${this.close}>${icon('x-lg')}</button>
          </header>
          <div class="target"><span class="verb" data-method=${op.method}>${op.method}</span>
            <code>${this.url ? html`<span>${location.origin}</span>${this.url.slice(location.origin.length)}` : op.path}</code>
            <button aria-label=${this.copied === 'url' ? 'URL copied' : 'Copy URL'} title="Copy URL"
              ?disabled=${!this.url || this.url.includes('{')} @click=${() => this.copy('url')}>
              ${this.copied === 'url' ? html`<svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16">
                <path d="M2.5 8.5 6 12l7.5-8" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/>
              </svg>` : icon('copy')}
            </button>
          </div>
          <div class="mobile">
            <button aria-pressed=${!this.responseVisible} @click=${() => {this.responseVisible = false; this.expanded = false;}}>Request</button>
            <button aria-pressed=${this.responseVisible} @click=${() => this.responseVisible = true}>${this.example ? 'Example' : 'Response'} ${this.reply?.status}</button>
            ${reset}
          </div>
          <div class="panels">
            <div class="request">
              <div class="bar"><h2>Request</h2>${reset}</div>
              <form autocomplete="off" @submit=${(e: Event) => e.preventDefault()} @input=${(e: Event) => {
                this.clearResult();
                if ((e.target as HTMLInputElement).name !== 'body') this.preview();
              }}>${this.renderFields()}</form>
            </div>
            <div class="reply-pane">
              <div class="bar"><h2>${this.example ? 'Example response' : 'Response'}</h2>
                ${this.example ? html`<span class="example-type">${this.example.status} · ${op.accept}</span>` : nothing}
                <button class="expand" aria-label=${this.expanded ? 'Show request' : 'Expand response'}
                  @click=${() => this.expanded = !this.expanded}>${icon(this.expanded ? 'arrow-left' : 'arrows-fullscreen')}</button>
              </div>
              ${this.renderReply()}
            </div>
          </div>
          ${this.error ? html`<div class="error" role="alert">${this.error}</div>` : nothing}
          <footer>
            ${this.writes ? html`<span class="warning">${icon('exclamation-triangle')} This request can change live data.</span>` : html`<span>Read-only request</span>`}
            ${this.running ? html`<button class="cancel" @click=${this.cancel}>Cancel</button>` :
            html`<button class="send" ?disabled=${this.loading} @click=${this.send}>${play} Send ${op.method}</button>`}
          </footer>
        </div>
      </dialog>` : nothing}`;
  }
}
