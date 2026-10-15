import { Plus, TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import type { ProposalStatus, RelationProposal, RelationSuggestion, RelationSuggestions, RelationType } from '../../api/types';
import { ItemLink } from '../../components/items/ItemLink';
import { useShell } from '../../components/layout/shellContext';
import { Badge, type Tone } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { outgoingRelationLabel } from '../../lib/labels';
import styles from './RelationshipHints.module.css';

export const proposalStatusLabel: Record<ProposalStatus, string> = {
  proposed: 'Waiting for a decision',
  accepted: 'Accepted',
  rejected: 'Rejected',
};

export const proposalStatusTone: Record<ProposalStatus, Tone> = {
  proposed: 'violet',
  accepted: 'ok',
  rejected: 'neutral',
};

interface RelationshipHintsProps {
  data: RelationSuggestions | undefined;
  /** Adds a suggestion as one of the contributor's own relationships. */
  onAdd: (type: RelationType, target: string) => void;
  /** Says the list is being refreshed after an edit. */
  loading?: boolean;
}

/**
 * What a contributor sees while writing: the relationships Contexta found in
 * their text, which the Product Manager or the supervisor decides on after
 * submission, and weaker suggestions they can add themselves.
 */
export function RelationshipHints({ data, onAdd, loading }: RelationshipHintsProps) {
  const { product } = useShell();
  if (!data) return null;
  const { found, warnings, suggestions } = data;
  if (found.length === 0 && warnings.length === 0 && suggestions.length === 0) {
    return (
      <p className={styles.empty} aria-live="polite">
        No relationships found yet. Mention the IDs of related items, such as API-002, and Contexta proposes them.
      </p>
    );
  }
  return (
    <div className={styles.hints} aria-live="polite" aria-busy={loading || undefined}>
      {(found.length > 0 || warnings.length > 0) && (
        <section aria-label="Relationships Contexta found">
          <h3 className={styles.heading}>Relationships Contexta found</h3>
          <p className={styles.hint}>
            Declared in the file or mentioned in the text. {product.productManager.name} or {product.supervisor.name} accepts or rejects
            them after you submit; nothing is linked until then.
          </p>
          <ul className={styles.list}>
            {found.map((p) => (
              <ProposalRow key={p.target} proposal={p} />
            ))}
          </ul>
          {warnings.length > 0 && (
            <ul className={styles.warnings} aria-label="Relationships that were dropped">
              {warnings.map((w) => (
                <li key={w}>
                  <TriangleAlert size={13} aria-hidden="true" /> {w}
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
      {suggestions.length > 0 && (
        <section aria-label="Suggested relationships">
          <h3 className={styles.heading}>Suggestions</h3>
          <p className={styles.hint}>Approved items that share a fact key, or that the guide usually pairs with this category. Add one as your own relationship; it is reviewed with your content.</p>
          <ul className={styles.list}>
            {suggestions.map((s) => (
              <SuggestionRow key={s.target} suggestion={s} onAdd={onAdd} />
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

export function ProposalRow({ proposal: p, children }: { proposal: RelationProposal; children?: ReactNode }) {
  return (
    <li className={styles.row}>
      <div className={styles.rowMain}>
        <p className={styles.target}>
          <span className={styles.type}>{outgoingRelationLabel[p.type]}</span> <ItemLink id={p.target} title={p.targetItem?.title} />
          <Badge tone={proposalStatusTone[p.status]}>
            {proposalStatusLabel[p.status]}
            {p.decidedBy && p.status !== 'proposed' && ` by ${p.decidedBy.name}`}
          </Badge>
        </p>
        {p.reasons.length > 0 && <p className={styles.reasons}>{p.reasons.join(' · ')}</p>}
      </div>
      {children}
    </li>
  );
}

export function SuggestionRow({
  suggestion: s,
  onAdd,
  busy,
}: {
  suggestion: RelationSuggestion;
  onAdd: (type: RelationType, target: string) => void;
  busy?: boolean;
}) {
  return (
    <li className={styles.row}>
      <div className={styles.rowMain}>
        <p className={styles.target}>
          <ItemLink id={s.target} title={s.targetItem?.title} />
        </p>
        <p className={styles.reasons}>{s.reasons.join(' · ')}</p>
      </div>
      <div className={styles.buttons}>
        {s.types.map((t) => (
          <Button
            key={t}
            size="sm"
            variant="ghost"
            icon={Plus}
            busy={busy}
            onClick={() => onAdd(t, s.target)}
            aria-label={`Add ${outgoingRelationLabel[t].toLowerCase()} ${s.target}`}
          >
            {outgoingRelationLabel[t]}
          </Button>
        ))}
      </div>
    </li>
  );
}
