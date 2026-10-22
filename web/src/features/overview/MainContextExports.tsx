import { Bot, Check, Copy, Download, FileBraces } from 'lucide-react';
import { useState } from 'react';
import { Link } from 'react-router';
import type { ActiveVersion } from '../../api/types';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { FormError } from '../../components/ui/Field';
import { exportFiles, useExport, type ExportFile } from '../../lib/exports';
import styles from './MainContextExports.module.css';

/**
 * Downloads of the main context and the manifest. The main context is the
 * active approved version when there is one, exactly as approved; otherwise
 * it is labelled as the rules-engine view. Each role's export is on the
 * Role instructions page, which lists only the roles the person is shown.
 * Exports are for product members.
 */
export function MainContextExports({ active }: { active?: ActiveVersion | null }) {
  const { product, membership } = useShell();
  const exporting = useExport();
  const [busy, setBusy] = useState<string>();
  const [copied, setCopied] = useState<'done' | 'failed'>();

  if (!membership) return null;

  // Tracks which button is busy; the hook tracks the request and its error.
  const track = async <T,>(key: string, action: () => Promise<T>) => {
    setBusy(key);
    setCopied(undefined);
    const result = await action();
    setBusy(undefined);
    return result;
  };
  const download = (key: string, file: ExportFile) => track(key, () => exporting.download(file));

  const copy = async () => {
    const text = await track('copy', () => exporting.fetchText(exportFiles.mainContext(product.id)));
    if (text === undefined) return;
    try {
      await navigator.clipboard.writeText(text);
      setCopied('done');
    } catch {
      setCopied('failed');
    }
  };

  return (
    <section className={styles.exports} aria-labelledby="exports-title">
      <h3 id="exports-title" className={styles.title}>
        Export
      </h3>
      <p className={styles.intro}>
        {active ? (
          <>
            Markdown with frontmatter. The main context is the approved AI-written version {active.draft}, exactly as approved
            {!active.freshness.current && ', marked outdated with the reasons'}.
          </>
        ) : (
          'Markdown with frontmatter, labelled as the rules-engine view (not an approved AI document).'
        )}{' '}
        Commit the files next to your code, for example under <code>docs/contexta/</code>, and point <code>AGENTS.md</code> or{' '}
        <code>CLAUDE.md</code> at them. The manifest lets a script check whether a committed export is still current.
      </p>
      <div className={styles.rows}>
        <div className={styles.row}>
          <span className={styles.rowLabel}>Main context</span>
          <Button size="sm" icon={copied === 'done' ? Check : Copy} onClick={copy} busy={busy === 'copy'}>
            Copy
          </Button>
          <Button size="sm" icon={Download} onClick={() => download('main', exportFiles.mainContext(product.id))} busy={busy === 'main'}>
            Download main context (.md)
          </Button>
        </div>
        <div className={styles.row}>
          <span className={styles.rowLabel}>Each role</span>
          <Link to={`/p/${product.id}/instructions`} className={styles.link}>
            <Bot size={14} aria-hidden="true" />
            Role instructions and their exports
          </Link>
        </div>
        <div className={styles.row}>
          <span className={styles.rowLabel}>Every document</span>
          <Button size="sm" icon={FileBraces} onClick={() => download('manifest', exportFiles.manifest(product.id))} busy={busy === 'manifest'}>
            Download manifest (.json)
          </Button>
        </div>
      </div>
      {copied && (
        <p className={styles.status} role="status">
          {copied === 'done' ? 'Copied the main context to the clipboard.' : 'Copying failed. Download the file instead.'}
        </p>
      )}
      <FormError message={exporting.error?.message} />
    </section>
  );
}
