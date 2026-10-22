import { Archive, Eye, GitBranch, GitPullRequestDraft, MessageSquareWarning, PencilLine, RotateCcw, Save, Send } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { apiSend } from '../../api/client';
import type {
  Category,
  ContributionDetail,
  ContributionInput,
  FeatureDetail,
  FeatureRef,
  ItemDetail,
  ItemFields,
  ItemList,
  Platform,
  ProductDetail,
} from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { CapabilityHint, CapabilityOptions } from '../../components/items/CapabilityOptions';
import { CategoryOptions } from '../../components/items/CategoryOptions';
import { PlatformPicker } from '../../components/items/Platforms';
import { ContributionStatusBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Avatar } from '../../components/ui/Avatar';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Field, FormError, Select, TextArea, TextInput } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { Markdown } from '../../components/ui/Markdown';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { categoryDescription, categoryDomain, isPlatformSection, sectionPlatforms } from '../../lib/labels';
import { previewReviewer } from '../../lib/review';
import { GuidePanel } from '../guide/GuidePanel';
import { useProductGuide, useRelationSuggestions } from '../guide/hooks';
import { RelationshipHints } from '../guide/RelationshipHints';
import { FactsEditor, ListEditor, ReferencesEditor, RelationsEditor } from './editors';
import styles from './ContributionEditorPage.module.css';

/**
 * Route: /p/:productId/contribute/new (optionally ?revise=ID, ?category=…,
 * ?platform=…, ?feature=…) and /contribute/:contributionId. In a feature
 * branch, a revision starts from the feature's version of the item and
 * links may target the feature's items.
 */
export function ContributionEditorPage() {
  const { contributionId } = useParams();
  const [params] = useSearchParams();
  const reviseId = params.get('revise');
  const featureParam = contributionId ? null : params.get('feature');
  const { product, membership } = useShell();
  const { actorId } = useActor();

  const existing = useApi<ContributionDetail>(
    contributionId ? `/api/products/${product.id}/contributions/${contributionId}` : null,
    actorId,
  );
  const featureId = contributionId ? existing.data?.feature?.id : (featureParam ?? undefined);
  const inFeature = featureId ? `feature=${encodeURIComponent(featureId)}` : '';
  const target = useApi<FeatureDetail>(featureParam ? `/api/products/${product.id}/features/${encodeURIComponent(featureParam)}` : null);
  const base = useApi<ItemDetail>(
    !contributionId && reviseId ? `/api/products/${product.id}/items/${reviseId}${inFeature ? `?${inFeature}` : ''}` : null,
    actorId,
  );
  const candidates = useApi<ItemList>(
    contributionId && !existing.data ? null : `/api/products/${product.id}/items?status=approved&limit=500${inFeature ? `&${inFeature}` : ''}`,
  );

  if (!membership) {
    return (
      <EmptyState
        icon={PencilLine}
        title={`Only members of ${product.name} can contribute`}
        message={`Ask the Product Manager (${product.productManager.name}) to add you, or switch who you act as in the top bar.`}
      />
    );
  }
  const loading = existing.loading || base.loading || candidates.loading || target.loading;
  const error = existing.error ?? target.error ?? base.error ?? candidates.error;
  if (loading) return <LoadingState label="Loading contribution…" />;
  if (error) return <ErrorState title="The contribution could not be loaded" message={error.message} />;
  if (target.data && target.data.status !== 'open') {
    return (
      <EmptyState
        icon={GitBranch}
        title={`${target.data.name} is ${target.data.status}`}
        message="Contributions can only target open feature branches."
        action={<Link to={`/p/${product.id}/features/${target.data.id}`}>View the feature branch</Link>}
      />
    );
  }
  const feature: FeatureRef | undefined =
    existing.data?.feature ?? (target.data ? { id: target.data.id, name: target.data.name, status: target.data.status } : undefined);

  if (existing.data && !existing.data.permissions.canEdit) {
    return (
      <EmptyState
        icon={GitPullRequestDraft}
        title={`${existing.data.id} can't be edited`}
        message={
          existing.data.contributor.id !== actorId
            ? `Only ${existing.data.contributor.name}, who contributed it, can edit it.`
            : `It is ${existing.data.status.replace('_', ' ')}. Contributions can be edited while they are drafts or after changes are requested.`
        }
        action={<Link to={`/p/${product.id}/reviews/${existing.data.id}`}>View the contribution</Link>}
      />
    );
  }

  const key = existing.data ? `${existing.data.id}` : `new-${reviseId ?? ''}-${featureId ?? ''}`;
  const platformParam = params.get('platform');
  // New items are shared unless the contributor came from a platform section.
  const section = isPlatformSection(platformParam) ? platformParam : 'shared';
  return (
    <EditorForm
      key={key}
      product={product}
      contribution={existing.data}
      feature={feature}
      baseItem={base.data}
      candidates={candidates.data?.items ?? []}
      defaultCategory={(params.get('category') as Category | null) ?? ''}
      defaultCapability={params.get('capability') ?? ''}
      defaultPlatforms={sectionPlatforms(section)}
    />
  );
}

interface FormState {
  item: ItemFields;
  summary: string;
  contributorRole: string;
  requestedReviewerId: string;
}

function initialState(
  props: Pick<EditorFormProps, 'contribution' | 'baseItem' | 'defaultCategory' | 'defaultCapability' | 'defaultPlatforms'>,
  actorId: string,
  actorRole: string,
): FormState {
  const { contribution, baseItem } = props;
  if (contribution) {
    return {
      item: contribution.item,
      summary: contribution.summary,
      contributorRole: contribution.contributor.roleId ?? actorRole,
      requestedReviewerId: contribution.requestedReviewerId ?? '',
    };
  }
  if (baseItem) {
    return {
      item: {
        title: baseItem.title,
        summary: baseItem.summary,
        body: baseItem.body,
        capability: baseItem.capability,
        category: baseItem.category,
        platforms: baseItem.platforms,
        owner: { personId: baseItem.owner.id, roleId: baseItem.owner.roleId ?? '' },
        epistemic: baseItem.epistemic,
        lifecycle: baseItem.lifecycle,
        references: baseItem.references,
        facts: baseItem.facts,
        relations: baseItem.outgoing.map((l) => ({ type: l.type, target: l.to, pinnedVersion: l.pinnedVersion })),
        assumptions: baseItem.assumptions,
        openQuestions: baseItem.openQuestions,
      },
      summary: '',
      contributorRole: actorRole,
      requestedReviewerId: '',
    };
  }
  return {
    item: {
      title: '',
      summary: '',
      body: '',
      capability: props.defaultCapability,
      category: props.defaultCategory,
      platforms: props.defaultPlatforms,
      owner: { personId: actorId, roleId: actorRole },
      epistemic: 'decided',
      lifecycle: 'active',
      references: [],
      facts: [],
      relations: [],
      assumptions: [],
      openQuestions: [],
    },
    summary: '',
    contributorRole: actorRole,
    requestedReviewerId: '',
  };
}

interface EditorFormProps {
  product: ProductDetail;
  contribution?: ContributionDetail;
  /** The feature branch the contribution targets; absent for main. */
  feature?: FeatureRef;
  baseItem?: ItemDetail;
  candidates: ItemList['items'];
  defaultCategory: Category | '';
  defaultCapability: string;
  defaultPlatforms: Platform[];
}

function EditorForm(props: EditorFormProps) {
  const { product, contribution, feature, baseItem, candidates } = props;
  const { membership, refreshProduct } = useShell();
  const { actorId } = useActor();
  const navigate = useNavigate();
  const actorRoles = membership?.roles ?? [];
  const [state, setState] = useState<FormState>(() => initialState(props, actorId ?? '', actorRoles[0]?.id ?? ''));
  const [revision, setRevision] = useState(contribution?.revision ?? 0);
  const [detail, setDetail] = useState(contribution);
  const [tab, setTab] = useState<'write' | 'preview'>('write');
  const [localErrors, setLocalErrors] = useState<Record<string, string>>({});
  const save = useSubmit();
  const submit = useSubmit();
  const archive = useSubmit();
  const guide = useProductGuide(product.id);

  const isRevision = Boolean(detail ? detail.kind === 'update' : baseItem);
  const itemId = detail?.itemId ?? baseItem?.id;
  const item = state.item;
  const setItem = (patch: Partial<ItemFields>) => setState((s) => ({ ...s, item: { ...s.item, ...patch } }));
  const relations = useRelationSuggestions(product.id, {
    item,
    itemId,
    feature: feature?.id,
    contributionId: detail?.id,
  });
  const error = submit.error ?? save.error;
  const errorFor = (field: string) => localErrors[field] ?? error?.fieldMessage(field);
  const ownerMember = product.team.find((m) => m.person.id === item.owner.personId);
  const domain = item.category ? categoryDomain[item.category] : undefined;
  const preview =
    detail?.reviewerPreview && !state.requestedReviewerId
      ? { reviewer: detail.reviewerPreview, reason: detail.reviewerPreviewReason ?? '' }
      : previewReviewer(product, item.category, actorId ?? '', state.requestedReviewerId);
  const latestFeedback = detail?.reviews.at(-1);

  const validateLocally = () => {
    const errors: Record<string, string> = {};
    if (!item.category) errors.category = 'Choose a category.';
    if (!item.title.trim()) errors.title = 'Give the item a title.';
    setLocalErrors(errors);
    return Object.keys(errors).length === 0;
  };

  const persist = async (rebase = false): Promise<ContributionDetail | undefined> => {
    const body: ContributionInput = {
      item: state.item,
      summary: state.summary,
      contributorRole: state.contributorRole,
      requestedReviewerId: domain === 'other' ? state.requestedReviewerId : '',
    };
    if (detail) {
      const updated = await save.run(() =>
        apiSend<ContributionDetail>('PUT', `/api/products/${product.id}/contributions/${detail.id}`, { ...body, revision, rebase }),
      );
      if (updated) {
        setDetail(updated);
        setRevision(updated.revision);
        setState((s) => ({ ...s, item: { ...s.item, relations: updated.item.relations } }));
      }
      return updated;
    }
    return save.run(() =>
      apiSend<ContributionDetail>('POST', `/api/products/${product.id}/contributions`, {
        ...body,
        kind: baseItem ? 'update' : 'create',
        itemId: baseItem?.id,
        feature: feature?.id,
      }),
    );
  };

  const onSaveDraft = async (e?: FormEvent) => {
    e?.preventDefault();
    submit.clearError();
    if (!validateLocally()) return;
    const saved = await persist();
    if (saved && !detail) navigate(`/p/${product.id}/contribute/${saved.id}`, { replace: true });
  };

  const onSubmitForReview = async () => {
    submit.clearError();
    if (!validateLocally()) return;
    const saved = await persist();
    if (!saved) return;
    const submitted = await submit.run(() =>
      apiSend<ContributionDetail>('POST', `/api/products/${product.id}/contributions/${saved.id}/submit`),
    );
    if (submitted) {
      refreshProduct();
      navigate(`/p/${product.id}/reviews/${submitted.id}`);
    } else if (!detail) {
      // Saved as a draft but not submitted: continue editing the saved draft.
      navigate(`/p/${product.id}/contribute/${saved.id}`, { replace: true });
    }
  };

  const onArchive = async () => {
    if (!detail) return;
    const archived = await archive.run(() => apiSend('POST', `/api/products/${product.id}/contributions/${detail.id}/archive`));
    if (archived) navigate(`/p/${product.id}/contribute`);
  };

  const title = detail
    ? `${detail.kind === 'update' ? 'Revise' : 'Draft'} ${detail.itemId}`
    : baseItem
      ? `Propose a change to ${baseItem.id}`
      : 'New contribution';

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={
          detail
            ? `${detail.id} · ${isRevision ? (detail.baseVersion > 0 ? `revision of v${detail.baseVersion}` : 'revision in the feature') : 'new item'}`
            : 'Contribute context'
        }
        title={title}
        description="Drafts are private work in progress. Nothing becomes official product context until its reviewer approves it and its group's supervisor merges it into main: the Product Manager for product context, the Engineering Manager for the rest."
        meta={detail && <ContributionStatusBadge status={detail.status} />}
      />

      {feature && (
        <div className={styles.banner} data-tone="violet" role="note">
          <GitBranch size={16} aria-hidden="true" />
          <div>
            <p className={styles.bannerTitle}>
              In feature branch <Link to={`/p/${product.id}/features/${feature.id}`}>{feature.name}</Link>
            </p>
            <p>
              Once approved, this becomes part of the feature's context. It reaches main when the feature is merged.{baseItem?.feature && ` You are revising the feature's version of ${baseItem.id}.`}
            </p>
          </div>
        </div>
      )}
      {detail?.status === 'changes_requested' && latestFeedback && (
        <div className={styles.banner} data-tone="warn" role="note">
          <MessageSquareWarning size={16} aria-hidden="true" />
          <div>
            <p className={styles.bannerTitle}>
              {latestFeedback.decision === 'send_back'
                ? `${latestFeedback.reviewer.name} sent this back instead of merging it`
                : `${latestFeedback.reviewer.name} requested changes`}
            </p>
            <p>{latestFeedback.feedback}</p>
          </div>
        </div>
      )}
      {detail?.outdated && (
        <div className={styles.banner} data-tone="warn" role="note">
          <RotateCcw size={16} aria-hidden="true" />
          <div>
            <p className={styles.bannerTitle}>
              {detail.itemId} changed to v{detail.currentVersion} after you started this revision on v{detail.baseVersion}
            </p>
            <p>
              Check the <Link to={`/p/${product.id}/items/${detail.itemId}`}>current version</Link>, update your changes, then rebase so
              the revision can be approved.
            </p>
            <Button size="sm" onClick={() => persist(true)} busy={save.submitting}>
              Rebase onto v{detail.currentVersion}
            </Button>
          </div>
        </div>
      )}

      {error && error.fields.length > 0 && (
        <div className={styles.errorSummary} role="alert">
          <p>Some fields need attention:</p>
          <ul>
            {error.fields.map((f) => (
              <li key={`${f.field}-${f.message}`}>
                <code>{f.field}</code> {f.message}
              </li>
            ))}
          </ul>
        </div>
      )}
      <FormError message={error && error.fields.length === 0 ? error.message : undefined} />

      <form className={styles.layout} onSubmit={onSaveDraft} noValidate aria-label={title}>
        <div className={form.form}>
          <section className={form.section} aria-labelledby="what">
            <h2 id="what" className={form.sectionTitle}>
              What are you contributing?
            </h2>
            <div className={form.row}>
              <Field
                label="Category"
                required
                error={errorFor('category')}
                hint={item.category ? categoryDescription[item.category] : 'What kind of knowledge this is. Categories are independent of your role.'}
              >
                {(p) => (
                  <Select {...p} value={item.category} onChange={(e) => setItem({ category: e.target.value as Category })}>
                    <CategoryOptions />
                  </Select>
                )}
              </Field>
              <Field label="Capability" error={errorFor('capability')} hint={<CapabilityHint />}>
                {(p) => (
                  <Select {...p} value={item.capability} onChange={(e) => setItem({ capability: e.target.value })}>
                    <CapabilityOptions product={product} />
                  </Select>
                )}
              </Field>
            </div>
            <PlatformPicker
              value={item.platforms}
              onChange={(platforms) => setItem({ platforms })}
              error={errorFor('platforms') ?? errorFor('platforms[0]')}
            />
            <Field label="Title" required error={errorFor('title')}>
              {(p) => <TextInput {...p} value={item.title} onChange={(e) => setItem({ title: e.target.value })} maxLength={120} />}
            </Field>
            <Field label="Summary" required error={errorFor('summary')} hint="One or two sentences. Shown in the main context and in lists.">
              {(p) => <TextArea {...p} rows={2} value={item.summary} onChange={(e) => setItem({ summary: e.target.value })} maxLength={280} />}
            </Field>
          </section>

          <GuidePanel
            guide={guide.data}
            category={item.category}
            bodyEmpty={!item.body.trim()}
            onInsertTemplate={(body) => setItem({ body })}
            factKeys={item.facts.map((f) => f.key)}
            onAddFact={(key) => setItem({ facts: [...item.facts, { key, value: '' }] })}
            defaultOpen={!item.body.trim()}
          />

          <section className={form.section} aria-labelledby="content">
            <div className={styles.sectionHead}>
              <h2 id="content" className={form.sectionTitle}>
                Content
              </h2>
              <div className={styles.tabs} role="group" aria-label="Content view">
                <button type="button" aria-pressed={tab === 'write'} onClick={() => setTab('write')}>
                  <PencilLine size={14} aria-hidden="true" /> Write
                </button>
                <button type="button" aria-pressed={tab === 'preview'} onClick={() => setTab('preview')}>
                  <Eye size={14} aria-hidden="true" /> Preview
                </button>
              </div>
            </div>
            {tab === 'write' ? (
              <Field label="Content (Markdown)" error={errorFor('body')}>
                {(p) => <TextArea {...p} rows={12} value={item.body} onChange={(e) => setItem({ body: e.target.value })} className={styles.body} />}
              </Field>
            ) : (
              <div className={styles.preview}>
                <Markdown source={item.body} />
              </div>
            )}
          </section>

          <section className={form.section} aria-labelledby="certainty">
            <h2 id="certainty" className={form.sectionTitle}>
              Certainty
            </h2>
            <Field
              label="State"
              error={errorFor('epistemic')}
              hint="Decided only when nothing rests on an assumption or an open question."
            >
              {(p) => (
                <Select {...p} value={item.epistemic} onChange={(e) => setItem({ epistemic: e.target.value as ItemFields['epistemic'] })}>
                  <option value="decided">Decided</option>
                  <option value="assumption">Rests on an assumption</option>
                  <option value="unresolved">Has an unresolved question</option>
                </Select>
              )}
            </Field>
            <ListEditor
              label="Assumptions"
              field="assumptions"
              values={item.assumptions}
              onChange={(assumptions) => setItem({ assumptions })}
              placeholder="Something believed true but not confirmed"
              addLabel="Add assumption"
              errorFor={errorFor}
            />
            <ListEditor
              label="Unresolved questions"
              field="openQuestions"
              values={item.openQuestions}
              onChange={(openQuestions) => setItem({ openQuestions })}
              placeholder="A decision that is still needed"
              addLabel="Add question"
              errorFor={errorFor}
            />
          </section>

          <section className={form.section} aria-label="Facts, references and relationships">
            <FactsEditor values={item.facts} onChange={(facts) => setItem({ facts })} errorFor={errorFor} />
            <ReferencesEditor values={item.references} onChange={(references) => setItem({ references })} errorFor={errorFor} />
            <RelationsEditor
              values={item.relations}
              onChange={(relations) => setItem({ relations })}
              candidates={candidates}
              selfId={itemId}
              isQAScenario={item.category === 'qa_scenario'}
              errorFor={errorFor}
            />
            {relations.data && (
              <fieldset className={styles.fieldset}>
                <legend>Found and suggested relationships</legend>
                <RelationshipHints
                  data={relations.data}
                  loading={relations.loading}
                  onAdd={(type, target) => setItem({ relations: [...item.relations, { type, target }] })}
                />
              </fieldset>
            )}
          </section>
        </div>

        <aside className={styles.side}>
          <section className={form.section} aria-labelledby="ownership">
            <h2 id="ownership" className={form.sectionTitle}>
              Ownership and review
            </h2>
            <Field label="Contributing as" error={errorFor('contributorRole')}>
              {(p) => (
                <Select {...p} value={state.contributorRole} onChange={(e) => setState((s) => ({ ...s, contributorRole: e.target.value }))}>
                  {actorRoles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
            <Field label="Owner" error={errorFor('owner.personId') ?? errorFor('owner.person')} hint="The person accountable for this item once approved.">
              {(p) => (
                <Select
                  {...p}
                  value={item.owner.personId}
                  onChange={(e) => {
                    const m = product.team.find((x) => x.person.id === e.target.value);
                    setItem({ owner: { personId: e.target.value, roleId: m?.roles[0]?.id ?? '' } });
                  }}
                >
                  {product.team
                    .filter((m) => m.person.kind === 'human')
                    .map((m) => (
                      <option key={m.person.id} value={m.person.id}>
                        {m.person.name}
                      </option>
                    ))}
                </Select>
              )}
            </Field>
            <Field label="Owner's role" error={errorFor('owner.roleId') ?? errorFor('owner.role')}>
              {(p) => (
                <Select {...p} value={item.owner.roleId} onChange={(e) => setItem({ owner: { ...item.owner, roleId: e.target.value } })}>
                  {(ownerMember?.roles ?? []).map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
            {domain === 'other' && (
              <Field
                label="Reviewer"
                error={errorFor('requestedReviewerId')}
                hint={`For this category you can choose a reviewer; otherwise the ${product.supervisorTitle} reviews.`}
              >
                {(p) => (
                  <Select {...p} value={state.requestedReviewerId} onChange={(e) => setState((s) => ({ ...s, requestedReviewerId: e.target.value }))}>
                    <option value="">Default: {product.supervisor.name}</option>
                    {product.team
                      .filter((m) => m.person.id !== actorId && m.person.kind === 'human')
                      .map((m) => (
                        <option key={m.person.id} value={m.person.id}>
                          {m.person.name} ({m.roles.map((r) => r.name).join(', ')})
                        </option>
                      ))}
                  </Select>
                )}
              </Field>
            )}
            <div className={styles.reviewer} aria-live="polite">
              {preview ? (
                <>
                  <Avatar person={preview.reviewer} size={26} />
                  <div>
                    <p className={styles.reviewerName}>Reviewed by {preview.reviewer.name}</p>
                    <p className={styles.reviewerReason}>{preview.reason}</p>
                  </div>
                </>
              ) : (
                <p className={styles.reviewerReason}>Choose a category to see who will review this.</p>
              )}
            </div>
          </section>

          <section className={form.section} aria-labelledby="change">
            <h2 id="change" className={form.sectionTitle}>
              {isRevision ? 'Change summary' : 'Note for the reviewer'}
            </h2>
            <Field
              label={isRevision ? 'What changed and why' : 'Note (optional)'}
              required={isRevision}
              error={errorFor('changeSummary')}
            >
              {(p) => <TextArea {...p} rows={4} value={state.summary} onChange={(e) => setState((s) => ({ ...s, summary: e.target.value }))} />}
            </Field>
            {isRevision && (
              <Field label="Lifecycle" error={errorFor('lifecycle')} hint="Deprecate an item that is superseded but still referenced.">
                {(p) => (
                  <Select {...p} value={item.lifecycle} onChange={(e) => setItem({ lifecycle: e.target.value as ItemFields['lifecycle'] })}>
                    <option value="active">Active</option>
                    <option value="deprecated">Deprecated</option>
                  </Select>
                )}
              </Field>
            )}
          </section>

          <div className={styles.buttons}>
            <Button type="submit" icon={Save} busy={save.submitting && !submit.submitting}>
              Save draft
            </Button>
            <Button variant="primary" icon={Send} onClick={onSubmitForReview} busy={submit.submitting}>
              Submit for review
            </Button>
            {detail?.permissions.canArchive && (
              <Button variant="ghost" icon={Archive} onClick={onArchive} busy={archive.submitting}>
                Archive draft
              </Button>
            )}
            <ButtonLink to={`/p/${product.id}/contribute`} variant="ghost">
              Back to my contributions
            </ButtonLink>
          </div>
          {save.submitting === false && detail && !error && (
            <p className={styles.saved} role="status">
              Saved · revision {revision}
            </p>
          )}
          <FormError message={archive.error?.message} />
        </aside>
      </form>
    </div>
  );
}
