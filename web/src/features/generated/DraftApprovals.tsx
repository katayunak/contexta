import { CircleCheck, CircleDashed, CircleX, ShieldAlert } from 'lucide-react';
import { useState } from 'react';
import { apiSend } from '../../api/client';
import type { DraftView } from '../../api/types';
import { useSubmit } from '../../api/useSubmit';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { Field, FormError, TextArea } from '../../components/ui/Field';
import { formatDateTime, formatRelative } from '../../lib/format';
import { identityNote, requiredApprovals } from './documentText';
import styles from './DraftPage.module.css';

const missingFeedbackMessage = 'Write feedback before rejecting the draft.';

interface DraftApprovalsProps {
  draft: DraftView;
  onDecided: (draft: DraftView, message: string) => void;
}

/**
 * Who approved the draft and who is still missing, with Approve and Reject
 * for the acting person when they may. Approving asks for confirmation and
 * says that identities are simulated; rejecting requires feedback, which is
 * shown to people and never sent to the model.
 */
export function DraftApprovals({ draft: d, onDecided }: DraftApprovalsProps) {
  const { product, isProductManager, isSupervisor } = useShell();
  const [step, setStep] = useState<'approve' | 'reject'>();
  const [feedback, setFeedback] = useState('');
  const [missingFeedback, setMissingFeedback] = useState(false);
  const submit = useSubmit();
  const path = `/api/products/${product.id}/generated/${encodeURIComponent(d.id)}`;
  // The capacity the acting person approves in, as the server decides it: the PM first.
  const capacity = isProductManager ? 'Product Manager' : isSupervisor ? product.supervisorTitle : undefined;

  const approve = async () => {
    const result = await submit.run(() => apiSend<DraftView>('POST', `${path}/approve`));
    if (!result) return;
    setStep(undefined);
    onDecided(
      result,
      result.status === 'approved'
        ? `${result.id} is now the active main context.`
        : `Approved ${result.id} (${result.approvals.length} of ${requiredApprovals}). It needs one more approval.`,
    );
  };

  const reject = async () => {
    if (!feedback.trim()) {
      setMissingFeedback(true);
      return;
    }
    setMissingFeedback(false);
    const result = await submit.run(() => apiSend<DraftView>('POST', `${path}/reject`, { feedback }));
    if (!result) return;
    setStep(undefined);
    setFeedback('');
    onDecided(result, `Rejected ${result.id}.`);
  };

  return (
    <section className={styles.card} aria-labelledby="draft-approvals-title">
      <h2 id="draft-approvals-title" className={styles.cardTitle}>
        Approvals
      </h2>
      <ul className={styles.approvals}>
        {d.approvals.map((a) => (
          <li key={`${a.person.id}-${a.as}`} data-state="approved">
            <CircleCheck size={15} aria-hidden="true" />
            <span>
              <strong>{a.asLabel}</strong> ✓ {a.person.name}{' '}
              <time className={styles.muted} dateTime={a.at} title={formatDateTime(a.at)}>
                {formatRelative(a.at)}
              </time>
            </span>
          </li>
        ))}
        {d.missing.map((m) => (
          <li key={m.as} data-state="waiting">
            <CircleDashed size={15} aria-hidden="true" />
            <span>
              <strong>{m.asLabel}</strong>: waiting{m.person && ` (${m.person.name})`}
            </span>
          </li>
        ))}
      </ul>
      <p className={styles.identity}>
        <ShieldAlert size={14} aria-hidden="true" />
        {identityNote}
      </p>

      {d.status === 'ready' && !d.approvable && d.notApprovable && <p className={styles.blocked}>Can't be approved: {d.notApprovable}</p>}
      {d.status === 'ready' && d.approvable && !d.permissions.canApprove && d.permissions.reason && (
        <p className={styles.muted}>{d.permissions.reason}</p>
      )}

      {step === 'approve' && (
        <div className={styles.confirm} role="group" aria-labelledby="approve-confirm-title">
          <p id="approve-confirm-title" className={styles.confirmTitle}>
            Approve {d.id}
            {capacity && ` as ${capacity}`}?
          </p>
          <p className={styles.muted}>{identityNote}</p>
          <p className={styles.muted}>
            With both approvals it becomes the active main context, exactly as shown, and can't be changed afterwards.
          </p>
          <FormError message={submit.error?.message} />
          <div className={styles.buttons}>
            <Button variant="primary" size="sm" icon={CircleCheck} onClick={approve} busy={submit.submitting}>
              Confirm approval
            </Button>
            <Button size="sm" onClick={() => setStep(undefined)} disabled={submit.submitting}>
              Cancel
            </Button>
          </div>
        </div>
      )}

      {step === 'reject' && (
        <div className={styles.confirm} role="group" aria-labelledby="reject-title">
          <p id="reject-title" className={styles.confirmTitle}>
            Reject {d.id}
          </p>
          <Field
            label="Feedback"
            hint="Shown to the team. It is never sent to the AI provider."
            error={missingFeedback ? missingFeedbackMessage : submit.error?.fieldMessage('feedback')}
          >
            {(p) => <TextArea {...p} rows={3} value={feedback} onChange={(e) => setFeedback(e.target.value)} />}
          </Field>
          <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
          <div className={styles.buttons}>
            <Button variant="danger" size="sm" icon={CircleX} onClick={reject} busy={submit.submitting}>
              Reject draft
            </Button>
            <Button size="sm" onClick={() => setStep(undefined)} disabled={submit.submitting}>
              Cancel
            </Button>
          </div>
        </div>
      )}

      {d.status === 'ready' && !step && (d.permissions.canApprove || d.permissions.canReject) && (
        <div className={styles.buttons}>
          <Button
            variant="primary"
            size="sm"
            icon={CircleCheck}
            onClick={() => {
              submit.clearError();
              setStep('approve');
            }}
            disabled={!d.permissions.canApprove}
            title={d.permissions.canApprove ? undefined : d.permissions.reason}
          >
            Approve
          </Button>
          {d.permissions.canReject && (
            <Button
              variant="danger"
              size="sm"
              icon={CircleX}
              onClick={() => {
                submit.clearError();
                setStep('reject');
              }}
            >
              Reject
            </Button>
          )}
        </div>
      )}
    </section>
  );
}
