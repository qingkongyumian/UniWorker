import { lazy, Suspense } from 'react';

const MarkdownContent = lazy(() => import('./MarkdownContent'));

export function MarkdownBody({ text }: { text: string }) {
  return (
    <Suspense fallback={<div style={{ whiteSpace: 'pre-wrap' }}>{text}</div>}>
      <MarkdownContent text={text} />
    </Suspense>
  );
}
