import { Check, Plus, X } from 'lucide-react';
import { useState } from 'react';
import { apiSend } from '../../api/client';
import type { ContributionDetail, ItemList, ProductDetail, RelationType } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { FormError, Select } from '../../components/ui/Field';
import { outgoingRelationLabel, plural, relationTypes } from '../../lib/labels';
import { useRelationSuggestions } from '../guide/hooks';
import { ProposalRow, SuggestionRow } from '../guide/RelationshipHints';
import styles from './ReviewDetailPage.module.css';

interface RelationshipDecisionsProps {
  product: ProductDetail;
  contribution: ContributionDetail;
  onChanged: (result: ContributionDetail) => void;
}

/**
 * The relationships Contexta found in a contribution. The Product Manager or
 * the supervisor accepts or rejects each one, and can add their own; nobody
 * else can, and the contribution cannot be merged until all are decided.
 */
export function RelationshipDecisions({ product, contribution: c, onChanged }: RelationshipDecisionsProps) {
  const canDecide = c.permissions.canDecideRelations;
  const submit = useSubmit();
  const path = `/api/products/${product.id}/contributions/${encodeURIComponent(c.id)}/relations`;
  const proposals = c.relationProposals;
  const undecided = proposals.filter((p) => p.status === 'proposed').length;
  if (proposals.length === 0 && !canDecide) return null;

  const decide = async (body: { decision: 'accept' | 'reject' | 'accept_all'; target?: string; type?: RelationType }) => {
    const result = await submit.run(() => apiSend<ContributionDetail>('POST', `${path}/decide`, body));
    if (result) onChanged(result);
  };
  const add = async (type: RelationType, target: string) => {
    const result = await submit.run(() => apiSend<ContributionDetail>('POST', path, { type, target }));
    if (result) onChanged(result);
  };

  const leads = `${product.productManager.name} or ${product.supervisor.name}`;
  const description = canDecide
    ? 'Contexta found these in the contribution. Accept or reject each one; it cannot be merged until all are decided.'
    : undecided > 0
      ? `Waiting for ${leads} to accept or reject them. Nothing is linked until they do.`
      : `Decided by ${leads}.`;

  return (
    <Card
      title="Relationships to approve"
      description={description}
      actions={
        canDecide &&
        undecided > 0 && (
          <Button size="sm" variant="primary" icon={Check} onClick={() => decide({ decision: 'accept_all' })} busy={submit.submitting}>
            Accept all ({undecided})
          </Button>
        )
      }
    >
      <div className={styles.relationships}>
        {proposals.length === 0 ? (
          <p className={styles.muted}>Contexta found no relationships in this contribution.</p>
        ) : (
          <ul className={styles.proposals} aria-label="Found relationships">
            {proposals.map((p) => (
              <ProposalRow key={p.target} proposal={p}>
                {canDecide && p.status === 'proposed' && (
                  <div className={styles.proposalActions}>
                    {p.types.map((t) => (
                      <Button
                        key={t}
                        size="sm"
                        icon={Check}
                        busy={submit.submitting}
                        onClick={() => decide({ decision: 'accept', target: p.target, type: t })}
                        aria-label={`Accept ${p.target} as ${outgoingRelationLabel[t].toLowerCase()}`}
                      >
                        {outgoingRelationLabel[t]}
                      </Button>
                    ))}
                    <Button
                      size="sm"
                      variant="ghost"
                      icon={X}
                      busy={submit.submitting}
                      onClick={() => decide({ decision: 'reject', target: p.target })}
                      aria-label={`Reject ${p.target}`}
                    >
                      Reject
                    </Button>
                  </div>
                )}
              </ProposalRow>
            ))}
          </ul>
        )}
        <FormError message={submit.error?.message} />
        {canDecide && <LeadAdditions product={product} contribution={c} onAdd={add} busy={submit.submitting} />}
      </div>
    </Card>
  );
}

/** Weaker suggestions and a picker, for a lead to add relationships of their own. */
function LeadAdditions({
  product,
  contribution: c,
  onAdd,
  busy,
}: {
  product: ProductDetail;
  contribution: ContributionDetail;
  onAdd: (type: RelationType, target: string) => void;
  busy: boolean;
}) {
  const suggestions = useRelationSuggestions(product.id, { item: c.item, contributionId: c.id });
  const inFeature = c.feature ? `&feature=${encodeURIComponent(c.feature.id)}` : '';
  const candidates = useApi<ItemList>(`/api/products/${product.id}/items?status=approved&limit=500${inFeature}`);
  const [type, setType] = useState<RelationType>('depends_on');
  const [target, setTarget] = useState('');
  const related = new Set([...c.item.relations.map((r) => r.target), ...c.relationProposals.map((p) => p.target)]);
  const options = (candidates.data?.items ?? []).filter((i) => i.id !== c.itemId && i.lifecycle !== 'archived' && !related.has(i.id));
  const list = suggestions.data?.suggestions ?? [];

  return (
    <>
      {list.length > 0 && (
        <section aria-label="More suggestions">
          <h3 className={styles.subTitle}>More suggestions</h3>
          <p className={styles.muted}>
            {plural(list.length, 'approved item shares', 'approved items share')} a fact key with this one, or the guide usually pairs it
            with this category.
          </p>
          <ul className={styles.proposals}>
            {list.map((s) => (
              <SuggestionRow key={s.target} suggestion={s} onAdd={onAdd} busy={busy} />
            ))}
          </ul>
        </section>
      )}
      <section aria-label="Add a relationship">
        <h3 className={styles.subTitle}>Add a relationship</h3>
        <div className={styles.addRow}>
          <Select aria-label="Relationship type" value={type} onChange={(e) => setType(e.target.value as RelationType)}>
            {relationTypes
              .filter((t) => t.id !== 'validates' || c.item.category === 'qa_scenario')
              .map((t) => (
                <option key={t.id} value={t.id}>
                  {t.label}
                </option>
              ))}
          </Select>
          <Select aria-label="Related item" value={target} onChange={(e) => setTarget(e.target.value)}>
            <option value="">Choose an approved item</option>
            {options.map((o) => (
              <option key={o.id} value={o.id}>
                {o.id} · {o.title}
              </option>
            ))}
          </Select>
          <Button
            size="sm"
            icon={Plus}
            disabled={!target}
            busy={busy}
            onClick={() => {
              onAdd(type, target);
              setTarget('');
            }}
          >
            Add
          </Button>
        </div>
      </section>
    </>
  );
}
