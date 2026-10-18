import { GitMerge, Undo2 } from 'lucide-react';
import { useState } from 'react';
import { apiSend } from '../../api/client';
import type { ContributionDetail, ContributionSummary, ProductDetail } from '../../api/types';
import { useSubmit } from '../../api/useSubmit';
import { Button } from '../../components/ui/Button';
import { Field, FormError, TextArea } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { plural } from '../../lib/labels';
import styles from './ReviewDetailPage.module.css';

export type MergeOutcome = 'merged' | 'sent_back';

const missingFeedbackMessage = 'Write feedback before sending the contribution back.';

function contributionPath(productId: string, id: string) {
  return `/api/products/${productId}/contributions/${encodeURIComponent(id)}`;
}

/** The version a contribution becomes once merged into main. */
export function mergedVersion(c: ContributionSummary): number {
  return c.kind === 'update' ? c.baseVersion + 1 : 1;
}

interface MergeActionsProps {
  product: ProductDetail;
  contribution: ContributionDetail;
  onDone: (result: ContributionDetail, outcome: MergeOutcome) => void;
}

/**
 * The supervisor's decision on an approved contribution: merge it into main,
 * or send it back to the contributor with feedback.
 */
export function MergeActions({ product, contribution: c, onDone }: MergeActionsProps) {
  const [feedback, setFeedback] = useState('');
  const [missingFeedback, setMissingFeedback] = useState(false);
  const submit = useSubmit();
  const path = contributionPath(product.id, c.id);

  const merge = async () => {
    setMissingFeedback(false);
    const result = await submit.run(() => apiSend<ContributionDetail>('POST', `${path}/merge`));
    if (result) onDone(result, 'merged');
  };
  const sendBack = async () => {
    if (!feedback.trim()) {
      setMissingFeedback(true);
      return;
    }
    setMissingFeedback(false);
    const result = await submit.run(() => apiSend<ContributionDetail>('POST', `${path}/send-back`, { feedback }));
    if (result) onDone(result, 'sent_back');
  };

  return (
    <section className={styles.actions} aria-labelledby="merge-decision">
      <h2 id="merge-decision" className={form.sectionTitle}>
        Merge into main
      </h2>
      <p className={styles.actionsHint}>
        {c.mergeConflict
          ? 'This contribution conflicts with main, so it cannot be merged. Send it back so the contributor can update it.'
          : c.undecidedRelations > 0
            ? `Accept or reject the ${plural(c.undecidedRelations, 'relationship', 'relationships')} Contexta found before merging.`
            : `Merging writes ${c.itemId} v${mergedVersion(c)} to main, and the rules engine recalculates the main context. Send it back with feedback if it must change first.`}
      </p>
      <Field
        label="Feedback for the contributor"
        hint="Required to send the contribution back."
        error={missingFeedback ? missingFeedbackMessage : submit.error?.fieldMessage('feedback')}
      >
        {(p) => <TextArea {...p} rows={3} value={feedback} onChange={(e) => setFeedback(e.target.value)} />}
      </Field>
      <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
      <div className={form.actions}>
        <Button variant="primary" icon={GitMerge} onClick={merge} busy={submit.submitting} disabled={!c.permissions.canMerge}>
          Merge into main
        </Button>
        <Button icon={Undo2} onClick={sendBack} disabled={submit.submitting}>
          Send back
        </Button>
      </div>
    </section>
  );
}

interface SendBackFormProps {
  productId: string;
  contribution: ContributionSummary;
  onSent: (result: ContributionDetail) => void;
  onCancel: () => void;
}

/** An inline form to send an approved contribution back, used in lists. */
export function SendBackForm({ productId, contribution: c, onSent, onCancel }: SendBackFormProps) {
  const [feedback, setFeedback] = useState('');
  const [missingFeedback, setMissingFeedback] = useState(false);
  const submit = useSubmit();

  const sendBack = async () => {
    if (!feedback.trim()) {
      setMissingFeedback(true);
      return;
    }
    setMissingFeedback(false);
    const result = await submit.run(() =>
      apiSend<ContributionDetail>('POST', `${contributionPath(productId, c.id)}/send-back`, { feedback }),
    );
    if (result) onSent(result);
  };

  return (
    <div className={form.form}>
      <Field
        label={`Feedback for ${c.contributor.name}`}
        hint={c.mergeConflict ? 'Say what to update so it can be merged.' : 'Say what must change before it can be merged.'}
        error={missingFeedback ? missingFeedbackMessage : submit.error?.fieldMessage('feedback')}
      >
        {(p) => <TextArea {...p} rows={2} value={feedback} onChange={(e) => setFeedback(e.target.value)} autoFocus />}
      </Field>
      <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
      <div className={form.actions}>
        <Button size="sm" icon={Undo2} onClick={sendBack} busy={submit.submitting}>
          Send back to {c.contributor.name}
        </Button>
        <Button size="sm" variant="ghost" onClick={onCancel} disabled={submit.submitting}>
          Cancel
        </Button>
      </div>
    </div>
  );
}
