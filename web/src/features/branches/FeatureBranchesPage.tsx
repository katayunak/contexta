import { GitBranch, Plus } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router';
import { apiSend } from '../../api/client';
import type { FeatureDetail, FeatureKind, FeatureSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { PlatformBadges } from '../../components/items/Platforms';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { Field, FormError, Select, TextArea, TextInput } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatDate, formatRelative } from '../../lib/format';
import { featureStatusLabel, plural } from '../../lib/labels';
import { confirmationsText, featureKindLabel, featureProgress } from './featureText';
import styles from './FeatureBranches.module.css';

/** Route: /p/:productId/features. */
export function FeatureBranchesPage() {
  const { product, membership } = useShell();
  const { data, error, loading, reload } = useApi<{ features: FeatureSummary[] }>(`/api/products/${product.id}/features`);
  const all = data?.features ?? [];
  const open = all.filter((f) => f.status === 'open');
  const finished = all.filter((f) => f.status !== 'open');

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Feature branches"
        description={`A feature branch is a separate line of ${product.name} context for a feature being built, started from main. Everyone can add context to it; approved contributions become part of the feature at once, so backend, frontend and mobile stay in sync. A product feature is merged into main once the Product Manager and the ${product.supervisorTitle} have confirmed the context they supervise; a technical feature never changes product context and the ${product.supervisorTitle} merges it. It is not a Git branch.`}
      />
      {membership && <NewFeatureForm />}
      {loading ? (
        <LoadingState label="Loading feature branches…" />
      ) : error ? (
        <ErrorState title="Feature branches could not be loaded" message={error.message} onRetry={reload} />
      ) : (
        <>
          <Card title="Open feature branches" description={plural(open.length, 'feature in progress', 'features in progress')}>
            {open.length === 0 ? (
              <EmptyState compact icon={GitBranch} title="No open feature branches" message="Start one when a feature needs context that is not in main yet." />
            ) : (
              <ul className={styles.list}>
                {open.map((f) => (
                  <li key={f.id} className={styles.row}>
                    <div className={styles.rowMain}>
                      <Link to={`/p/${product.id}/features/${f.id}`} className={styles.title}>
                        <GitBranch size={15} aria-hidden="true" className={styles.titleIcon} />
                        {f.name}
                      </Link>
                      {f.description && <p className={styles.description}>{f.description}</p>}
                      <p className={styles.meta}>
                        {featureKindLabel[f.kind]} · {featureProgress(f)} · started by {f.createdBy.name} · updated {formatRelative(f.updatedAt)}
                      </p>
                      {f.confirmations.length > 0 && <p className={styles.meta}>Merge: {confirmationsText(f)}</p>}
                    </div>
                    <div className={styles.rowSide}>
                      <PlatformBadges platforms={f.platforms} />
                      {f.conflicts > 0 && <Badge tone="warn">{plural(f.conflicts, 'conflict', 'conflicts')}</Badge>}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </Card>
          {finished.length > 0 && (
            <Card title="Merged and closed" description="Merged features are part of main; closed ones never reached it.">
              <ul className={styles.list}>
                {finished.map((f) => (
                  <li key={f.id} className={styles.row}>
                    <div className={styles.rowMain}>
                      <Link to={`/p/${product.id}/features/${f.id}`} className={styles.title}>
                        {f.name}
                      </Link>
                      <p className={styles.meta}>
                        {f.status === 'merged'
                          ? `Merged by ${f.mergedBy?.name ?? 'its supervisors'}${f.mergedAt ? ` on ${formatDate(f.mergedAt)}` : ''} · ${plural(f.changedItems, 'item', 'items')}`
                          : `Closed by ${f.closedBy?.name ?? 'a lead'}${f.closedAt ? ` on ${formatDate(f.closedAt)}` : ''}`}
                      </p>
                    </div>
                    <Badge tone={f.status === 'merged' ? 'ok' : 'neutral'}>{featureStatusLabel[f.status]}</Badge>
                  </li>
                ))}
              </ul>
            </Card>
          )}
        </>
      )}
    </div>
  );
}

function NewFeatureForm() {
  const { product, refreshProduct } = useShell();
  const navigate = useNavigate();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [kind, setKind] = useState<FeatureKind | ''>('');
  const [missingName, setMissingName] = useState(false);
  const [missingKind, setMissingKind] = useState(false);
  const submit = useSubmit();

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setMissingName(!name.trim());
    setMissingKind(!kind);
    if (!name.trim() || !kind) return;
    const result = await submit.run(() => apiSend<FeatureDetail>('POST', `/api/products/${product.id}/features`, { name, description, kind }));
    if (result) {
      refreshProduct();
      navigate(`/p/${product.id}/features/${result.id}`);
    }
  };

  return (
    <Card title="Start a feature branch" description="Any member can start one. It starts from main as it is today.">
      <form className={form.form} onSubmit={onSubmit} noValidate>
        <div className={form.row}>
          <Field label="Name" required error={missingName ? 'Name the feature.' : submit.error?.fieldMessage('name')}>
            {(p) => <TextInput {...p} value={name} onChange={(e) => setName(e.target.value)} placeholder="Scheduled payments" maxLength={80} />}
          </Field>
          <Field label="Description" hint="What the feature is and why it needs its own context.">
            {(p) => <TextArea {...p} rows={2} value={description} onChange={(e) => setDescription(e.target.value)} />}
          </Field>
          <Field
            label="Kind"
            required
            hint="A product feature can change any context; the Product Manager and the Engineering Manager confirm the parts they supervise. A technical feature can't change product context; the Engineering Manager merges it."
            error={missingKind ? 'Choose a product feature or a technical feature.' : submit.error?.fieldMessage('kind')}
          >
            {(p) => (
              <Select {...p} value={kind} onChange={(e) => setKind(e.target.value as FeatureKind | '')}>
                <option value="">Choose…</option>
                <option value="product">Product feature</option>
                <option value="technical">Technical feature</option>
              </Select>
            )}
          </Field>
        </div>
        <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
        <div className={form.actions}>
          <Button type="submit" variant="primary" icon={Plus} busy={submit.submitting}>
            Start feature branch
          </Button>
        </div>
      </form>
    </Card>
  );
}
