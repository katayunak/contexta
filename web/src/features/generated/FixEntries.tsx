import { Eraser, Wand2, X } from 'lucide-react';
import { useState } from 'react';
import { apiSend, toApiError, type ApiError } from '../../api/client';
import type { AIRun, DataNotice as DataNoticeSizes, DraftParagraph, DraftView } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { useShell } from '../../components/layout/shellContext';
import { Button, IconButton } from '../../components/ui/Button';
import { FormError, TextArea } from '../../components/ui/Field';
import { plural } from '../../lib/labels';
import { DataNotice } from './DataNotice';
import { docSections } from './GeneratedDocument';
import styles from './DraftPage.module.css';

/** The most a note may hold, as the server checks it. */
export const maxNoteChars = 500;

export type EntryAction = 'fix' | 'remove';

/** What the reviewer asks for one selected entry. */
export interface EntryChoice {
  action: EntryAction;
  note: string;
}

interface FixEntriesProps {
  draft: DraftView;
  /** The selected entries, keyed by entry reference. */
  choices: Map<string, EntryChoice>;
  onChoice: (entry: string, choice: EntryChoice | undefined) => void;
  onClear: () => void;
  /** Removals only: the server answered with the next revision. */
  onRevised: (draft: DraftView, message: string) => void;
  /** A fix with AI runs on the server. */
  onStarted: (run: AIRun) => void;
  /** A run is running for the product: nothing can be fixed until it ends. */
  running: boolean;
}

/**
 * Fix selected parts (section 4 of docs/05-one-draft-teams-role-scope.md).
 * The reviewer selects entries in the text; here each one is fixed, with a
 * note saying what is wrong, or removed. Removals need no AI and answer at
 * once; fixes are sent to the provider after the data notice, with the
 * notes, and run on the server. Either way the draft gets its next revision,
 * every other entry stays exactly as it is, and approvals given to the
 * revision reviewed are cleared.
 */
export function FixEntries({ draft: d, choices, onChoice, onClear, onRevised, onStarted, running }: FixEntriesProps) {
  const { product } = useShell();
  const { actorId } = useActor();
  const [confirming, setConfirming] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  // Measuring a fix builds the whole request, so it happens only when the notice opens.
  const sizes = useApi<DataNoticeSizes>(confirming ? `/api/products/${product.id}/generated/${encodeURIComponent(d.id)}/notice` : null, actorId);
  const [error, setError] = useState<ApiError>();
  const [missingNotes, setMissingNotes] = useState(false);

  const paragraphs = new Map<string, DraftParagraph>();
  for (const s of docSections(d)) for (const p of s.paragraphs) paragraphs.set(p.entry, p);
  // In the order of the document.
  const selected = [...paragraphs.keys()].filter((e) => choices.has(e)).map((entry) => ({ entry, ...choices.get(entry)! }));
  const fixes = selected.filter((c) => c.action === 'fix');
  const aiReason = d.permissions.aiReason;
  const notice = d.notice;
  const provider = notice?.provider ?? 'the AI provider';
  const model = notice?.model ? ` ${notice.model}` : '';

  const fieldError = (i: number, field: 'note' | 'ref' | 'action') => error?.fieldMessage(`entries[${i}].${field}`);

  const review = () => {
    setError(undefined);
    const empty = fixes.some((c) => !c.note.trim());
    setMissingNotes(empty);
    if (empty) return;
    if (fixes.length > 0) setConfirming(true);
    else void send();
  };

  const send = async () => {
    setConfirming(false);
    setSubmitting(true);
    setError(undefined);
    try {
      const result = await apiSend<DraftView | AIRun>('POST', `/api/products/${product.id}/generated/${encodeURIComponent(d.id)}/fixes`, {
        revision: d.revision,
        entries: selected.map((c) => ({ ref: c.entry, action: c.action, note: c.note.trim() })),
      });
      onClear();
      if ('answer' in result) {
        onRevised(
          result,
          `Removed ${plural(selected.length, 'entry', 'entries')}. ${result.id} is now at revision ${result.revision}; approvals given to revision ${d.revision} were cleared.`,
        );
      } else {
        onStarted(result);
      }
    } catch (err) {
      setError(toApiError(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className={styles.card} aria-labelledby="fix-title">
      <h2 id="fix-title" className={styles.cardTitle}>
        <Wand2 size={14} aria-hidden="true" /> Fix selected parts
      </h2>
      <p className={styles.muted}>
        Select the paragraphs that aren't right in the text. The AI rewrites only the ones you fix; Contexta keeps every other paragraph
        exactly as it is. The result is revision {d.revision + 1} of {d.id}, and approvals given to revision {d.revision} are cleared.
      </p>
      {aiReason && <p className={styles.blocked}>{aiReason}</p>}
      {running && <p className={styles.blocked}>A generation is running for {product.name}. Wait for it to finish before fixing.</p>}

      {selected.length === 0 ? (
        <p className={styles.muted}>Nothing selected yet.</p>
      ) : (
        <ol className={styles.choices}>
          {selected.map((c, i) => (
            <li key={c.entry} className={styles.choice}>
              <div className={styles.choiceHead}>
                <code>{c.entry}</code>
                <span className={styles.excerpt}>{excerpt(paragraphs.get(c.entry)?.text ?? '')}</span>
                <IconButton icon={X} label={`Unselect ${c.entry}`} onClick={() => onChoice(c.entry, undefined)} />
              </div>
              <div className={styles.segmented} role="radiogroup" aria-label={`What to do with ${c.entry}`}>
                <label>
                  <input
                    type="radio"
                    name={`action-${c.entry}`}
                    checked={c.action === 'fix'}
                    disabled={Boolean(aiReason)}
                    onChange={() => onChoice(c.entry, { ...c, action: 'fix' })}
                  />
                  Fix with AI
                </label>
                <label>
                  <input type="radio" name={`action-${c.entry}`} checked={c.action === 'remove'} onChange={() => onChoice(c.entry, { ...c, action: 'remove' })} />
                  Remove
                </label>
              </div>
              <label className={styles.noteLabel} htmlFor={`note-${c.entry}`}>
                {c.action === 'fix' ? `What is wrong with ${c.entry}?` : `Why remove ${c.entry}? (optional, not sent)`}
              </label>
              <TextArea
                id={`note-${c.entry}`}
                rows={2}
                maxLength={maxNoteChars}
                value={c.note}
                onChange={(e) => onChoice(c.entry, { ...c, note: e.target.value })}
                aria-invalid={Boolean(fieldError(i, 'note') || (missingNotes && c.action === 'fix' && !c.note.trim())) || undefined}
              />
              <p className={styles.noteCount}>
                {c.note.length} / {maxNoteChars}
              </p>
              <FormError
                message={fieldError(i, 'note') ?? fieldError(i, 'ref') ?? (missingNotes && c.action === 'fix' && !c.note.trim() ? 'Say what is wrong, so the AI can fix it.' : undefined)}
              />
            </li>
          ))}
        </ol>
      )}

      {fixes.length > 0 && !confirming && (
        <p className={styles.muted}>
          Your notes are sent to {provider}
          {model} with the selected parts. Don't include names, emails or secrets.
        </p>
      )}

      {confirming && (
        <DataNotice
          title="Before you fix"
          headingId="fix-notice-title"
          provider={provider}
          model={notice?.model}
          sends={
            <>
              Contexta sends the same approved context as a generation, the paragraphs it keeps (read-only), the{' '}
              {plural(fixes.length, 'paragraph', 'paragraphs')} to fix and your notes
            </>
          }
          request={sizes.data?.fix}
          sizePending={sizes.loading}
          sizeError={sizes.error?.message}
          actions={
            <>
              <Button variant="primary" size="sm" icon={Wand2} onClick={send}>
                Send and fix
              </Button>
              <Button size="sm" onClick={() => setConfirming(false)}>
                Cancel
              </Button>
            </>
          }
        >
          <p>The request size counts every paragraph as kept; a fix sends a little less. Don't include names, emails or secrets in your notes.</p>
          {selected.length > fixes.length && (
            <p>
              {selected.length - fixes.length === 1 ? 'The entry you remove is' : `The ${selected.length - fixes.length} entries you remove are`}{' '}
              dropped without AI.
            </p>
          )}
        </DataNotice>
      )}

      <FormError message={error && error.fields.length === 0 ? error.message : undefined} />
      {selected.length > 0 && !confirming && (
        <div className={styles.buttons}>
          <Button
            variant="primary"
            size="sm"
            icon={fixes.length > 0 ? Wand2 : Eraser}
            onClick={review}
            busy={submitting}
            disabled={running}
          >
            {fixes.length > 0
              ? `Fix ${plural(fixes.length, 'entry', 'entries')}${selected.length > fixes.length ? `, remove ${selected.length - fixes.length}` : ''}`
              : `Remove ${plural(selected.length, 'entry', 'entries')}`}
          </Button>
          <Button size="sm" onClick={onClear} disabled={submitting}>
            Clear selection
          </Button>
        </div>
      )}
    </section>
  );
}

function excerpt(text: string): string {
  return text.length > 90 ? `${text.slice(0, 88)}…` : text;
}
