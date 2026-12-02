import {describe, expect, it} from 'vitest';
import {fenceIfTrace, renderMarkdown} from './markdown';

describe('renderMarkdown', () => {
  it('never lets markup or script URLs through', () => {
    const html = renderMarkdown([
      '<script>alert(1)</script>',
      '<img src=x onerror=alert(1)>',
      '[click](javascript:alert(1))',
      '![x](javascript:alert(1))',
      '![x](http://tracker.example/pixel.png)',
      '<a href="javascript:alert(1)">raw</a>',
    ].join('\n\n'));
    expect(html).not.toMatch(/<script|<img|<a\s/i);
    expect(html).not.toMatch(/<[^>]*\son\w+=/i);
    expect(html).toContain('&lt;script&gt;');
  });

  it('keeps safe links, attachments and highlighted code', () => {
    const html = renderMarkdown('[docs](https://example.com)\n\n![s](attachments/ab12.png)\n\n```go\nfunc x() {}\n```');
    expect(html).toContain('<a href="https://example.com">docs</a>');
    expect(html).toContain('<img src="attachments/ab12.png"');
    expect(html).toContain('class="hljs"');
  });
});

describe('fenceIfTrace', () => {
  it('fences stack traces only', () => {
    expect(fenceIfTrace('panic: boom\ngoroutine 1 [running]:\nmain.go:12')).toMatch(/^```\n[\s\S]*\n```$/);
    expect(fenceIfTrace('just\nsome\nnotes')).toBe('just\nsome\nnotes');
  });
});
