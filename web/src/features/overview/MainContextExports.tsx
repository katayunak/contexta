import { Check, Copy, Download, FileBraces } from 'lucide-react';
import { useState } from 'react';
import { apiGetText } from '../../api/client';
import type { ActiveVersion } from '../../api/types';
import { useSubmit } from '../../api/useSubmit';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { FormError, Select } from '../../components/ui/Field';
import { saveTextFile } from '../../lib/download';
import styles from './MainContextExports.module.css';

/** Mirrors internal/export: where each export is served and the file it saves as. */
export const exportFiles = {
  mainContext: (productId: string) => ({
    path: `/api/products/${productId}/exports/main-context.md`,
    name: `${productId}-main-context.md`,
    type: 'text/markdown',
  }),
  role: (productId: string, roleId: string) => ({
    path: `/api/products/${productId}/exports/roles/${encodeURIComponent(roleId)}.md`,
    name: `${productId}-${roleId}-instructions.md`,
    type: 'text/markdown',
  }),
  manifest: (productId: string) => ({
    path: `/api/products/${productId}/exports/manifest.json`,
    name: `${productId}-contexta-manifest.json`,
    type: 'application/json',
  }),
};

type ExportFile = ReturnType<typeof exportFiles.mainContext>;

/**
 * Downloads of the main context, one role's view and the manifest. The main
 * context is the active approved version when there is one, exactly as
 * approved; otherwise, like the role views, it is labelled as the
 * rules-engine view. Exports are for product members.
 */
export function MainContextExports({ active }: { active?: ActiveVersion | null }) {
  const { product, membership } = useShell();
  const exporting = useSubmit();
  const [busy, setBusy] = useState<string>();
  const [copied, setCopied] = useState<'done' | 'failed'>();
  const [roleId, setRoleId] = useState(() => membership?.roles[0]?.id ?? product.roles[0]?.id ?? '');

  if (!membership) return null;

  const fetchText = async (key: string, file: ExportFile) => {
    setBusy(key);
    setCopied(undefined);
    const text = await exporting.run(() => apiGetText(file.path));
    setBusy(undefined);
    return text;
  };

  const download = async (key: string, file: ExportFile) => {
    const text = await fetchText(key, file);
    if (text !== undefined) saveTextFile(file.name, text, file.type);
  };

  const copy = async () => {
    const text = await fetchText('copy', exportFiles.mainContext(product.id));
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
            {!active.freshness.current && ', marked outdated with the reasons'}; role views are labelled as the rules-engine view.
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
          <label className={styles.rowLabel} htmlFor="export-role">
            Role view
          </label>
          <Select id="export-role" className={styles.roleSelect} value={roleId} onChange={(e) => setRoleId(e.target.value)}>
            {product.roles.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </Select>
          <Button size="sm" icon={Download} onClick={() => download('role', exportFiles.role(product.id, roleId))} busy={busy === 'role'} disabled={!roleId}>
            Download role view (.md)
          </Button>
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
