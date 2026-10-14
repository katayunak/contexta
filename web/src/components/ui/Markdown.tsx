import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import styles from './Markdown.module.css';

/**
 * Renders context item content. Raw HTML in the source is not rendered, and
 * links open in a new tab without access to this page.
 */
export function Markdown({ source }: { source: string }) {
  if (!source.trim()) {
    return <p className={styles.empty}>No content yet.</p>;
  }
  return (
    <div className={styles.markdown}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          a: ({ href, children }) => (
            <a href={href} target="_blank" rel="noreferrer noopener">
              {children}
            </a>
          ),
        }}
      >
        {source}
      </ReactMarkdown>
    </div>
  );
}
