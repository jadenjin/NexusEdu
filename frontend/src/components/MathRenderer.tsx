import React, { useMemo } from 'react';
import katex from 'katex';

interface MathRendererProps {
  content?: string;
  className?: string;
  inline?: boolean;
}

function escapeHtml(str: string): string {
  return str
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

function renderKaTeXSafe(expr: string, displayMode: boolean): string {
  try {
    const html = katex.renderToString(expr.trim(), {
      displayMode,
      throwOnError: false,
      strict: false,
      trust: true,
    });
    return displayMode ? `<div class="my-2 overflow-x-auto">${html}</div>` : html;
  } catch {
    return `<code>${escapeHtml(expr)}</code>`;
  }
}

function renderMarkdownWithKaTeX(raw: string, inline = false): string {
  if (!raw) return '';

  // 1. Protect all math expressions BEFORE HTML escaping & Markdown transforms
  //    so characters like <, >, &, _, ** inside formulas are never corrupted.
  const placeholders: string[] = [];
  const stash = (html: string) => {
    const idx = placeholders.length;
    placeholders.push(html);
    return `@@NEXUSMATH${idx}@@`;
  };

  let text = raw.replace(/\r\n/g, '\n');

  // Block math: $$ ... $$
  text = text.replace(/\$\$([\s\S]+?)\$\$/g, (_, expr) => stash(renderKaTeXSafe(expr, true)));

  // Block math: \[ ... \]
  text = text.replace(/\\\[([\s\S]+?)\\\]/g, (_, expr) => stash(renderKaTeXSafe(expr, true)));

  // Inline math: \( ... \)
  text = text.replace(/\\\(([\s\S]+?)\\\)/g, (_, expr) => stash(renderKaTeXSafe(expr, false)));

  // Inline math: $ ... $ (non-greedy, single-line, avoid escaped \$)
  text = text.replace(/(^|[^\\])\$([^\n$]+?)\$/g, (_, prefix, expr) => {
    return `${prefix}${stash(renderKaTeXSafe(expr, false))}`;
  });

  // 2. Escape HTML on non-math prose
  text = escapeHtml(text);

  // 3. Markdown images ![alt](url)
  text = text.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, (_, alt, url) => {
    const safeUrl = url.replace(/"/g, '&quot;');
    return `<img src="${safeUrl}" alt="${alt || '配图'}" loading="lazy" />`;
  });

  // 4. Bold **text**
  text = text.replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>');

  // 5. Blockquote > text
  text = text.replace(
    /^&gt;\s?(.*)$/gm,
    '<blockquote class="border-l-3 border-indigo-400 pl-3 py-1 my-1 text-slate-600 bg-indigo-50/50 rounded-r">$1</blockquote>',
  );

  // 6. Paragraph / inline line-break formatting
  if (inline) {
    text = text.replace(/\n/g, '<br/>');
  } else {
    text = text
      .split('\n')
      .map((line) => {
        const trimmed = line.trim();
        if (!trimmed) return '<div class="h-1.5"></div>';
        if (/^@@NEXUSMATH\d+@@$/.test(trimmed)) return trimmed;
        return `<p>${line}</p>`;
      })
      .join('');
  }

  // 7. Restore stashed KaTeX HTML
  text = text.replace(/@@NEXUSMATH(\d+)@@/g, (_, idx) => placeholders[Number(idx)] ?? '');

  return text;
}

export const MathRenderer: React.FC<MathRendererProps> = ({
  content = '',
  className = '',
  inline = false,
}) => {
  const html = useMemo(() => renderMarkdownWithKaTeX(content, inline), [content, inline]);
  if (inline) {
    return <span className={`math-content text-slate-800 ${className}`} dangerouslySetInnerHTML={{ __html: html }} />;
  }
  return <div className={`math-content text-slate-800 ${className}`} dangerouslySetInnerHTML={{ __html: html }} />;
};
