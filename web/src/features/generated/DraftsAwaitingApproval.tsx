import { Sparkles } from 'lucide-react';
import { Link } from 'react-router';
import type { DraftSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import { formatRelative } from '../../lib/format';
import { rolePath } from '../instructions/RoleInstructionsPage';
import { approvalsNeeded, draftKindLabel, draftLabelText, draftLabelTone } from './documentText';
import styles from './DraftsAwaitingApproval.module.css';

/**
 * "Waiting for your approval": the AI-written drafts the acting person may
 * approve now, as the server decides it: main-context drafts for the
 * Product Manager and the supervisor, and role instructions for their
 * team's supervisor. Nothing is shown when there are none, or for people
 * outside the product.
 */
export function DraftsAwaitingApproval() {
  const { product, membership } = useShell();
  const { actorId } = useActor();
  const { data } = useApi<{ drafts: DraftSummary[] }>(membership ? `/api/products/${product.id}/generated` : null, actorId);
  const waiting = (data?.drafts ?? []).filter((d) => d.canApprove);
  if (waiting.length === 0) return null;

  return (
    <Card title="Waiting for your approval" description="AI-written drafts. They become active only with every required approval.">
      <ul className={styles.list}>
        {waiting.map((d) => (
          <li key={d.id} className={styles.row}>
            <div className={styles.main}>
              <Link
                to={
                  d.kind === 'role_instructions' && d.role
                    ? `${rolePath(product.id, d.role)}?draft=${encodeURIComponent(d.id)}`
                    : `/p/${product.id}/generated/${encodeURIComponent(d.id)}`
                }
                className={styles.title}
              >
                <Sparkles size={14} aria-hidden="true" />
                <span className={styles.id}>{d.id}</span>{' '}
                {d.kind === 'role_instructions' ? `${product.roles.find((r) => r.id === d.role)?.name ?? d.role} instructions` : draftKindLabel[d.kind]}
              </Link>
              <p className={styles.meta}>
                Generated {formatRelative(d.createdAt)} by {d.createdBy.name} · revision {d.revision} · {d.approvals.length} of{' '}
                {approvalsNeeded(d.kind)} {approvalsNeeded(d.kind) === 1 ? 'approval' : 'approvals'}
                {d.approvals.length > 0 && <> ({d.approvals.map((a) => `${a.person.name}, ${a.asLabel}`).join('; ')})</>}
              </p>
            </div>
            <Badge tone={draftLabelTone[d.label]}>{draftLabelText[d.label]}</Badge>
          </li>
        ))}
      </ul>
    </Card>
  );
}
