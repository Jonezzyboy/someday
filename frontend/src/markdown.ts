import {Marked} from 'marked';
import hljs from 'highlight.js/lib/core';
import bash from 'highlight.js/lib/languages/bash';
import css from 'highlight.js/lib/languages/css';
import diff from 'highlight.js/lib/languages/diff';
import go from 'highlight.js/lib/languages/go';
import javascript from 'highlight.js/lib/languages/javascript';
import json from 'highlight.js/lib/languages/json';
import php from 'highlight.js/lib/languages/php';
import python from 'highlight.js/lib/languages/python';
import sql from 'highlight.js/lib/languages/sql';
import typescript from 'highlight.js/lib/languages/typescript';
import xml from 'highlight.js/lib/languages/xml';
import yaml from 'highlight.js/lib/languages/yaml';

Object.entries({bash, css, diff, go, javascript, json, php, python, sql, typescript, xml, yaml})
  .forEach(([name, lang]) => hljs.registerLanguage(name, lang));

const escape = (s: string) =>
  s.replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'})[c]!);

// Notes are rendered with the Go bindings in scope, so raw HTML is escaped and only safe URLs survive.
const md = new Marked({
  gfm: true,
  breaks: true,
  renderer: {
    html: ({text}) => escape(text),
    code({text, lang}) {
      const language = lang && hljs.getLanguage(lang) ? lang : undefined;
      const html = language ? hljs.highlight(text, {language}).value : hljs.highlightAuto(text).value;
      return `<pre><code class="hljs">${html}</code></pre>`;
    },
    link({href, tokens}) {
      const text = this.parser.parseInline(tokens);
      return /^https?:\/\//i.test(href) ? `<a href="${escape(href)}">${text}</a>` : text;
    },
    image({href, text}) {
      return /^(attachments\/[\w.-]+|https:\/\/)/.test(href)
        ? `<img src="${escape(href)}" alt="${escape(text)}" loading="lazy">`
        : escape(text);
    },
  },
});

// Every keystroke and j/k re-renders the list, and highlightAuto is costly, so cache by source.
// shortcut: the cache only grows; fine for a personal list, cap it if notes run to thousands.
const rendered = new Map<string, string>();

export function renderMarkdown(src: string) {
  let html = rendered.get(src);
  if (html === undefined) {
    html = md.parse(src, {async: false});
    rendered.set(src, html);
  }
  return html;
}

const TRACE = /(^\s+at\s|goroutine \d+|Traceback \(most recent|panic:|Exception|\.(go|ts|js|php|py):\d+)/m;

// Wraps pasted stack traces and logs in a fence so they keep their layout.
export function fenceIfTrace(text: string) {
  return text.split('\n').length >= 3 && TRACE.test(text) && !text.includes('```')
    ? '```\n' + text.replace(/\s+$/, '') + '\n```'
    : text;
}
