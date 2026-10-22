import { CircleCheck, CircleDashed, ShieldAlert } from 'lucide-react';
import { useState } from 'react';
import { apiSend } from '../../api/client';
import type { DraftView } from '../../api/types';
import { useSubmit } from '../../api/useSubmit';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { FormError } from '../../components/ui/Field';
import { formatDateTime, formatRelative } from '../../lib/format';
import { approvalsNeeded, identityNote } from './documentText';
import styles from './DraftPage.module.css';

interface DraftApprovalsProps {
  draft: DraftView;
  onDecided: (draft: DraftView, message: string) => void;
  /** A fix or an update of this draft is running: its next revision clears approvals anyway. */
  revising?: boolean;
}

/**
 * Who approved the draft's current revision and who is still missing, with
 * Approve for the acting person when they may. Approving asks for
 * confirmation, says that identities are simulated and names the revision
 * reviewed, so a draft fixed meanwhile is refused. A draft that isn't right
 * is fixed in place; there is no Reject. The main context needs the Product
 * Manager and the supervisor; role instructions their team's supervisor.
 */
export function DraftApprovals({ draft: d, onDecided, revising }: DraftApprovalsProps) {
  const { product, isProductManager, isSupervisor } = useShell();
  const [step, setStep] = useState<'approve'>();
  const submit = useSubmit();
  const path = `/api/products/${product.id}/generated/${encodeURIComponent(d.id)}`;
  const role = d.kind === 'role_instructions';
  const roleName = role ? (product.roles.find((r) => r.id === d.role)?.name ?? d.role) : undefined;
  // The capacity the acting person approves in, as the server decides it: the PM first for the main
  // context; the team's supervisor for role instructions.
  const capacity = role ? d.missing[0]?.asLabel : isProductManager ? 'Product Manager' : isSupervisor ? product.supervisorTitle : undefined;
  const needed = approvalsNeeded(d.kind);

  const approve = async () => {
    const result = await submit.run(() => apiSend<DraftView>('POST', `${path}/approve`, { revision: d.revision }));
    if (!result) return;
    setStep(undefined);
    onDecided(
      result,
      role
        ? `Approved ${result.id}. The ${roleName} export now uses these instructions.`
        : result.status === 'approved'
          ? `${result.id} is now the active main context.`
          : `Approved ${result.id} (${result.approvals.length} of ${needed}). It needs one more approval.`,
    );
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
      {d.status === 'ready' && revising && <p className={styles.blocked}>{d.id} is being revised; approve its next revision.</p>}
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
            {role
              ? `Once approved, the ${roleName} export uses these instructions exactly as shown (revision ${d.revision}); they can't be changed afterwards.`
              : `With both approvals it becomes the active main context, exactly as shown (revision ${d.revision}), and can't be changed afterwards.`}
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

      {d.status === 'ready' && !step && (d.permissions.canApprove || d.permissions.canFix || d.permissions.canUpdate) && (
        <div className={styles.buttons}>
          <Button
            variant="primary"
            size="sm"
            icon={CircleCheck}
            onClick={() => {
              submit.clearError();
              setStep('approve');
            }}
            disabled={!d.permissions.canApprove || revising}
            title={d.permissions.canApprove ? undefined : d.permissions.reason}
          >
            Approve
          </Button>
        </div>
      )}
    </section>
  );
}
