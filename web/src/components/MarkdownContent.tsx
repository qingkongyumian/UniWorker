import Markdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import './markdown.css';

export default function MarkdownContent({ text }: { text: string }) {
  return (
    <div className="uw-markdown">
      <Markdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        components={{
          // Employee output must not initiate requests to external image hosts.
          img: ({ alt }) => <span>[图片：{alt || '未命名'}]</span>,
          a: ({ href, children }) =>
            href && /^https?:\/\//i.test(href) ? (
              <a href={href} target="_blank" rel="noopener noreferrer">{children}</a>
            ) : <>{children}</>,
          table: ({ children }) => <div className="uw-table-scroll"><table>{children}</table></div>,
        }}
      >
        {text}
      </Markdown>
    </div>
  );
}
