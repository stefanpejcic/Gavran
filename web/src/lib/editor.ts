// SPDX-License-Identifier: GPL-3.0-or-later

import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap } from '@codemirror/autocomplete';
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { bracketMatching, HighlightStyle, indentOnInput, syntaxHighlighting } from '@codemirror/language';
import { MariaSQL, MySQL, sql, type SQLNamespace } from '@codemirror/lang-sql';
import { Compartment, EditorState, Prec } from '@codemirror/state';
import {
  drawSelection,
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  keymap,
  lineNumbers,
  placeholder as placeholderExt,
} from '@codemirror/view';
import { tags } from '@lezer/highlight';

// colors come from theme tokens, so the editor follows light and dark like the rest of the page
const highlight = HighlightStyle.define([
  { tag: [tags.keyword, tags.operatorKeyword, tags.modifier], color: 'var(--color-syntax-keyword)', fontWeight: '600' },
  { tag: [tags.string, tags.special(tags.string)], color: 'var(--color-syntax-string)' },
  { tag: [tags.number, tags.bool, tags.null], color: 'var(--color-syntax-number)' },
  { tag: [tags.comment, tags.lineComment, tags.blockComment], color: 'var(--color-syntax-comment)', fontStyle: 'italic' },
  { tag: [tags.typeName, tags.standard(tags.name)], color: 'var(--color-syntax-type)' },
  { tag: [tags.name, tags.special(tags.name), tags.propertyName], color: 'var(--color-syntax-name)' },
]);

const theme = EditorView.theme({
  '&': {
    color: 'var(--color-text)',
    backgroundColor: 'var(--color-input-bg)',
    border: '1px solid var(--color-input-border)',
    borderRadius: 'var(--radius)',
    fontSize: '0.9rem',
    minHeight: '10rem',
    maxHeight: '50dvh',
  },
  '.cm-scroller': { overflow: 'auto' },
  '&.cm-focused': { outline: 'none', borderColor: 'var(--color-focus)', boxShadow: '0 0 0 3px var(--color-focus-ring)' },
  '.cm-scroller.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.5' },
  '.cm-content': { caretColor: 'var(--color-text)', paddingBlock: '0.5rem' },
  '.cm-cursor': { borderLeftColor: 'var(--color-text)' },
  '.cm-gutters': {
    backgroundColor: 'var(--color-surface)',
    color: 'var(--color-text-muted)',
    border: 'none',
    borderInlineEnd: '1px solid var(--color-border)',
    borderStartStartRadius: 'var(--radius)',
    borderEndStartRadius: 'var(--radius)',
  },
  '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--color-hover)' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': { backgroundColor: 'var(--color-selection)' },
  '.cm-tooltip': {
    color: 'var(--color-text)',
    backgroundColor: 'var(--color-surface-raised)',
    border: '1px solid var(--color-border)',
    borderRadius: 'var(--radius)',
    boxShadow: 'var(--shadow)',
  },
  '.cm-tooltip-autocomplete ul li[aria-selected]': { backgroundColor: 'var(--color-accent)', color: 'var(--color-accent-text)' },
  '.cm-placeholder': { color: 'var(--color-text-muted)' },
  '.cm-matchingBracket': { backgroundColor: 'var(--color-selection)', outline: 'none' },
});

export interface EditorOptions {
  doc: string;
  mariadb: boolean;
  placeholder: string;
  label: string;
  onRun: () => void;
  onRunCurrent: () => void;
  onChange: (doc: string) => void;
}

export interface Editor {
  view: EditorView;
  setSchema(schema: SQLNamespace): void;
  setDoc(doc: string): void;
  destroy(): void;
}

export function createEditor(host: HTMLElement, o: EditorOptions): Editor {
  // inside a shadow root CodeMirror styles itself with constructed sheets, which a strict style-src allows
  const root = host.shadowRoot ?? host.attachShadow({ mode: 'open' });
  const parent = document.createElement('div');
  root.replaceChildren(parent);
  const language = new Compartment();
  const lang = (schema: SQLNamespace) =>
    sql({ dialect: o.mariadb ? MariaSQL : MySQL, schema, upperCaseKeywords: true });

  const view = new EditorView({
    parent,
    root,
    state: EditorState.create({
      doc: o.doc,
      extensions: [
        lineNumbers(),
        highlightActiveLineGutter(),
        history(),
        drawSelection(),
        indentOnInput(),
        bracketMatching(),
        closeBrackets(),
        autocompletion({ icons: false }),
        highlightActiveLine(),
        syntaxHighlighting(highlight),
        placeholderExt(o.placeholder),
        language.of(lang({})),
        theme,
        EditorView.lineWrapping,
        EditorView.contentAttributes.of({ 'aria-label': o.label, 'data-testid': 'sql-editor' }),
        Prec.highest(
          keymap.of([
            { key: 'Mod-Enter', run: () => (o.onRun(), true) },
            { key: 'Shift-Mod-Enter', run: () => (o.onRunCurrent(), true) },
          ]),
        ),
        keymap.of([...closeBracketsKeymap, ...defaultKeymap, ...historyKeymap, ...completionKeymap, indentWithTab]),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) o.onChange(u.state.doc.toString());
        }),
      ],
    }),
  });

  return {
    view,
    setSchema(schema) {
      view.dispatch({ effects: language.reconfigure(lang(schema)) });
    },
    setDoc(doc) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: doc } });
    },
    destroy() {
      view.destroy();
    },
  };
}
