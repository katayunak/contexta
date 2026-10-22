import { CircleCheck, CircleX, MessageSquareWarning, UserRound } from 'lucide-react';
import { useState } from 'react';
import { apiSend } from '../../api/client';
import type { ContributionDetail, ProductDetail, ReviewDecision } from '../../api/types';
import { useSubmit } from '../../api/useSubmit';
import { Button } from '../../components/ui/Button';
import { Field, FormError, Select, TextArea } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import styles from './ReviewDetailPage.module.css';

interface ReviewActionsProps {
  product: ProductDetail;
  contribution: ContributionDetail;
  onDecided: (result: ContributionDetail, decision: ReviewDecision) => void;
}

/**
 * The reviewer's decision. Rejecting or requesting changes requires
 * feedback, so the contributor knows what to do next.
 */
export function ReviewActions({ product, contribution, onDecided }: ReviewActionsProps) {
  const [feedback, setFeedback] = useState('');
  const [missingFeedback, setMissingFeedback] = useState(false);
  const submit = useSubmit();

  const decide = async (decision: ReviewDecision) => {
    if (decision !== 'approve' && !feedback.trim()) {
      setMissingFeedback(true);
      return;
    }
    setMissingFeedback(false);
    const result = await submit.run(() =>
      apiSend<ContributionDetail>('POST', `/api/products/${product.id}/contributions/${contribution.id}/review`, {
        decision,
        feedback,
      }),
    );
    if (result) onDecided(result, decision);
  };

  return (
    <section className={styles.actions} aria-labelledby="review-decision">
      <h2 id="review-decision" className={form.sectionTitle}>
        Your review
      </h2>
      <p className={styles.actionsHint}>
        {contribution.feature
          ? `Approving adds ${contribution.itemId} to the context of the feature ${contribution.feature.name}; it reaches main when the feature is merged.`
          : `Approving sends ${contribution.itemId} to ${contribution.merger ? `${contribution.merger.name}, the ${contribution.merger.roleName ?? 'supervisor'},` : 'its group\'s supervisor'} to merge into main; it becomes official context once merged.`}{' '}
        Feedback is required to reject or request changes.
      </p>
      <Field
        label="Feedback"
        error={missingFeedback ? 'Write feedback before rejecting or requesting changes.' : submit.error?.fieldMessage('feedback')}
      >
        {(p) => <TextArea {...p} rows={3} value={feedback} onChange={(e) => setFeedback(e.target.value)} />}
      </Field>
      <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
      <div className={form.actions}>
        <Button variant="primary" icon={CircleCheck} onClick={() => decide('approve')} busy={submit.submitting}>
          Approve
        </Button>
        <Button icon={MessageSquareWarning} onClick={() => decide('request_changes')} disabled={submit.submitting}>
          Request changes
        </Button>
        <Button variant="danger" icon={CircleX} onClick={() => decide('reject')} disabled={submit.submitting}>
          Reject
        </Button>
      </div>
    </section>
  );
}

/**
 * Hands a pending review to another product member, among those the server
 * allows: never the contributor or the current reviewer, and for product
 * context only the Product Manager or a product-team member, never the
 * Engineering Manager.
 */
export function AssignReviewer({
  product,
  contribution,
  onAssigned,
}: {
  product: ProductDetail;
  contribution: ContributionDetail;
  onAssigned: (result: ContributionDetail) => void;
}) {
  const [reviewerId, setReviewerId] = useState('');
  const submit = useSubmit();
  const candidates = product.team.filter((m) => contribution.reviewerCandidates.some((c) => c.id === m.person.id));
  if (candidates.length === 0) {
    return (
      <p className={styles.actionsHint}>
        No other member can review it. Product context is reviewed only by the Product Manager or a product-team member, never by the{' '}
        {product.supervisorTitle}, and nobody reviews their own contribution.
      </p>
    );
  }

  const assign = async () => {
    const result = await submit.run(() =>
      apiSend<ContributionDetail>('POST', `/api/products/${product.id}/contributions/${contribution.id}/assign`, { reviewerId }),
    );
    if (result) {
      setReviewerId('');
      onAssigned(result);
    }
  };

  return (
    <div className={form.form}>
      <Field label="Assign another reviewer" error={submit.error?.fieldMessage('reviewerId')}>
        {(p) => (
          <Select {...p} value={reviewerId} onChange={(e) => setReviewerId(e.target.value)}>
            <option value="">Choose a member</option>
            {candidates.map((m) => (
              <option key={m.person.id} value={m.person.id}>
                {m.person.name} ({m.roles.map((r) => r.name).join(', ')})
              </option>
            ))}
          </Select>
        )}
      </Field>
      <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
      <div>
        <Button size="sm" icon={UserRound} onClick={assign} disabled={!reviewerId} busy={submit.submitting}>
          Assign reviewer
        </Button>
      </div>
    </div>
  );
}
