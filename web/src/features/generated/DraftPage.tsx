import { CircleCheck, CircleX, Download, FileWarning, Sparkles, TriangleAlert } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link, Navigate, useParams } from 'react-router';
import { apiGetText } from '../../api/client';
import type { AIRun, DraftSummary, DraftView } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { ItemLink } from '../../components/items/ItemLink';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { FormError } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { ErrorState, LoadingState } from '../../components/ui/StateViews';
import { saveTextFile } from '../../lib/download';
import { formatDateTime, formatRelative } from '../../lib/format';
import { plural } from '../../lib/labels';
import { exportFiles } from '../overview/MainContextExports';
import { RunStatus, useRun } from './AIRunStatus';
import { DraftApprovals } from './DraftApprovals';
import { DraftRevisions, UpdateDraft } from './DraftRevisions';
import { FixEntries, type EntryChoice } from './FixEntries';
import {
  aiDocumentCopy,
  approverNames,
  draftKindLabel,
  draftLabelText,
  draftLabelTone,
  draftStatusLabel,
  freshnessText,
  warningKindLabel,
} from './documentText';
import { GeneratedDocument } from './GeneratedDocument';
import styles from './DraftPage.module.css';

/** The label shown for a draft; the active version also says whether it is current. */
function labelText(d: DraftSummary): string {
  return d.label === 'active' ? `Active · ${d.freshness.current ? 'current' : 'outdated'}` : draftLabelText[d.label];
}

/**
 * Route: /p/:productId/generated/:draftId. One main-context draft as people
 * review it. Role instructions are reviewed on their role's page, so a
 * role-instructions draft opens there.
 */
export function DraftPage() {
  const { draftId = '' } = useParams();
  const { product } = useShell();
  const { actorId } = useActor();
  const draftResult = useApi<DraftView>(`/api/products/${product.id}/generated/${encodeURIComponent(draftId)}`, actorId);

  if (draftResult.loading) return <LoadingState label={`Loading ${draftId}…`} />;
  if (draftResult.error) {
    return <ErrorState title={`${draftId} could not be loaded`} message={draftResult.error.message} onRetry={draftResult.reload} />;
  }
  const draft = draftResult.data;
  if (!draft) return null;
  if (draft.kind === 'role_instructions' && draft.role) {
    return <Navigate to={`/p/${product.id}/instructions/${encodeURIComponent(draft.role)}?draft=${encodeURIComponent(draft.id)}`} replace />;
  }

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title={`${draftKindLabel[draft.kind]} ${draft.id}`}
        description={
          <>
            AI-written from {plural(draft.sources.length, 'approved item', 'approved items')}.{' '}
            {draft.status === 'approved'
              ? `Approved by ${approverNames(draft.approvals)}.`
              : draft.status === 'rejected'
                ? "It was rejected and can't be approved."
                : `It becomes the main context only when the Product Manager and the ${product.supervisorTitle} both approve it.`}{' '}
            {aiDocumentCopy}
          </>
        }
        meta={<DraftMeta draft={draft} />}
        actions={draft.status === 'approved' && <DownloadVersion draft={draft} />}
      />
      <DraftReview key={draft.id} draft={draft} onReload={draftResult.refresh} />
    </div>
  );
}

/** A draft's label, freshness, revision and who generated it. */
export function DraftMeta({ draft }: { draft: DraftView }) {
  return (
    <span className={styles.meta}>
      <Badge tone={draftLabelTone[draft.label]}>{labelText(draft)}</Badge>
      {draft.label !== 'active' && (
        <Badge tone={draft.freshness.current ? 'ok' : 'warn'} title={draft.freshness.reasons.join('; ') || undefined}>
          {freshnessText(draft.freshness)}
        </Badge>
      )}
      <span className={styles.muted}>
        Revision {draft.revision} · generated{' '}
        <time dateTime={draft.createdAt} title={formatDateTime(draft.createdAt)}>
          {formatRelative(draft.createdAt)}
        </time>{' '}
        by {draft.createdBy.name} · {draft.writtenBy}
      </span>
    </span>
  );
}

/**
 * One AI-written draft under review: the text with its citations and
 * warnings, how it differs from the active version, the selection of
 * entries to fix or remove, Update for an outdated main-context draft, the
 * approvals, what the rules engine left unresolved, the revisions with their
 * tokens and the document's history. A fix or an update runs on the server;
 * onReload fetches the draft again when it ends.
 */
export function DraftReview({ draft: loaded, onReload }: { draft: DraftView; onReload: () => void }) {
  const { product } = useShell();
  const { actorId } = useActor();
  const base = `/api/products/${product.id}/generated`;
  const [decided, setDecided] = useState<DraftView>();
  const [notice, setNotice] = useState<string>();
  const [choices, setChoices] = useState<Map<string, EntryChoice>>(new Map());
  useEffect(() => {
    setDecided(undefined);
    setChoices(new Map());
  }, [loaded]);

  const draft = decided?.id === loaded.id && decided.revision >= loaded.revision ? decided : loaded;
  const roleQuery = draft.kind === 'role_instructions' && draft.role ? `&role=${encodeURIComponent(draft.role)}` : '';
  const history = useApi<{ drafts: DraftSummary[] }>(`${base}?kind=${draft.kind}${roleQuery}`, actorId);
  const against = draft.comparison?.against;
  const active = useApi<DraftView>(against ? `${base}/${encodeURIComponent(against)}` : null, actorId);
  // A fix or an update of this draft runs on the server; the page reloads when it ends.
  const [run, setRun] = useRun(product.id, draft.run, (ended) => {
    if (ended.state === 'done' && ended.result?.draft === draft.id) {
      setNotice(`${draft.id} is now at revision ${ended.result.revision}. Approvals given to earlier revisions were cleared.`);
    }
    onReload();
    history.refresh();
  });
  const revising = run?.state === 'running' && run.draft === draft.id;
  const productRunning = run?.state === 'running';

  const onDecided = (result: DraftView, message: string) => {
    setDecided(result);
    setNotice(message);
    setChoices(new Map());
    history.refresh();
  };
  const onStarted = (started: AIRun) => {
    setNotice(undefined);
    setRun(started);
  };
  const onChoice = (entry: string, choice: EntryChoice | undefined) =>
    setChoices((prev) => {
      const next = new Map(prev);
      if (choice) next.set(entry, choice);
      else next.delete(entry);
      return next;
    });
  const canSelect = draft.status === 'ready' && draft.permissions.canFix && !revising;
  const defaultAction = draft.permissions.aiReason ? 'remove' : 'fix';

  // Warnings about an entry are shown next to it; the rest are listed above the text.
  const entries = new Set([...draft.answer.summary, ...draft.answer.sections.flatMap((s) => s.paragraphs)].map((p) => p.entry));
  const loose = draft.warnings.filter((w) => !w.entry || !entries.has(w.entry));
  const rolePage = draft.role ? `/p/${product.id}/instructions/${encodeURIComponent(draft.role)}` : undefined;

  return (
    <>
      {notice && (
        <p className={styles.notice} role="status">
          <CircleCheck size={16} aria-hidden="true" />
          {notice}
        </p>
      )}
      {run && run.state !== 'done' && run.draft === draft.id && (
        <RunStatus
          run={run}
          productId={product.id}
          onCanceled={(canceled) => {
            setRun(canceled);
            onReload();
          }}
        />
      )}
      {!draft.freshness.current && (
        <div className={styles.banner} data-tone="warn">
          <TriangleAlert size={16} aria-hidden="true" />
          <div className={styles.bannerBody}>
            <span>
              <strong>Outdated:</strong> {draft.freshness.reasons.join('; ')}.{' '}
              {draft.status !== 'ready' ? (
                'Approved context changed after this version was generated.'
              ) : draft.kind === 'main_context' ? (
                `The Product Manager or the ${product.supervisorTitle} can update it from the current context.`
              ) : (
                <>
                  It can't be approved. Generate instructions for the active main context on{' '}
                  {rolePage ? <Link to={rolePage}>the role's page</Link> : "the role's page"} instead.
                </>
              )}
            </span>
            {draft.status === 'ready' && draft.kind === 'main_context' && !revising && (
              <UpdateDraft draft={draft} onStarted={onStarted} running={productRunning} />
            )}
          </div>
        </div>
      )}
      {draft.label === 'superseded' && (
        <p className={styles.banner}>
          <FileWarning size={16} aria-hidden="true" />
          <span>
            <strong>Superseded.</strong>{' '}
            {draft.status === 'approved' ? 'A later approved version is the active main context.' : 'A newer draft replaced this one.'} See the
            history.
          </span>
        </p>
      )}
      {draft.rejection && (
        <p className={styles.banner} data-tone="danger">
          <CircleX size={16} aria-hidden="true" />
          <span>
            <strong>
              Rejected by {draft.rejection.person.name} {formatRelative(draft.rejection.at)}:
            </strong>{' '}
            {draft.rejection.feedback}
          </span>
        </p>
      )}

      <div className={styles.columns}>
        <div className={styles.main}>
          {draft.comparison && <Comparison draft={draft} />}
          {loose.length > 0 && (
            <section className={styles.card} aria-labelledby="draft-warnings-title">
              <h2 id="draft-warnings-title" className={styles.cardTitle}>
                Warnings
              </h2>
              <ul className={styles.list}>
                {loose.map((w) => (
                  <li key={`${w.kind}-${w.entry}-${w.message}`}>
                    <strong>{warningKindLabel[w.kind]}:</strong> {w.message}
                  </li>
                ))}
              </ul>
            </section>
          )}
          <section className={styles.card} aria-label="Draft content">
            <GeneratedDocument
              draft={draft}
              showChanges={Boolean(draft.comparison)}
              compareWith={active.data}
              selection={
                canSelect
                  ? {
                      selected: new Set(choices.keys()),
                      onToggle: (entry) => onChoice(entry, choices.has(entry) ? undefined : { action: defaultAction, note: '' }),
                    }
                  : undefined
              }
            />
          </section>
          <details className={styles.raw}>
            <summary>Markdown, as reviewed and exported</summary>
            <pre>{draft.markdown}</pre>
          </details>
        </div>

        <aside className={styles.aside}>
          <DraftApprovals draft={draft} onDecided={onDecided} revising={revising} />
          {canSelect && (
            <FixEntries
              draft={draft}
              choices={choices}
              onChoice={onChoice}
              onClear={() => setChoices(new Map())}
              onRevised={onDecided}
              onStarted={onStarted}
              running={productRunning}
            />
          )}
          {draft.status === 'ready' && !draft.permissions.canFix && draft.permissions.fixReason && (
            <p className={styles.muted}>{draft.permissions.fixReason}</p>
          )}
          <DraftRevisions draft={draft} />
          <Findings draft={draft} />
          <History drafts={history.data?.drafts} current={draft.id} error={history.error?.message} />
          <Generation draft={draft} />
        </aside>
      </div>
    </>
  );
}

function DownloadVersion({ draft }: { draft: DraftView }) {
  const { product } = useShell();
  const exporting = useSubmit();
  const file = exportFiles.mainContext(product.id);
  const download = async () => {
    const text = await exporting.run(() => apiGetText(`${file.path}?draft=${encodeURIComponent(draft.id)}`));
    if (text !== undefined) saveTextFile(file.name, text, file.type);
  };
  return (
    <span className={styles.download}>
      <Button size="sm" icon={Download} onClick={download} busy={exporting.submitting}>
        Download {draft.id} (.md)
      </Button>
      <FormError message={exporting.error?.message} />
    </span>
  );
}

/** How the draft differs from the active version: sections by hash, and source item versions. */
function Comparison({ draft }: { draft: DraftView }) {
  const cmp = draft.comparison!;
  const count = (c: 'new' | 'changed' | 'unchanged') => draft.sections.filter((s) => s.change === c).length;
  return (
    <section className={styles.card} aria-labelledby="comparison-title">
      <h2 id="comparison-title" className={styles.cardTitle}>
        Compared with the active version {cmp.against}
      </h2>
      <p className={styles.muted}>
        {plural(count('changed'), 'section changed', 'sections changed')} · {count('new')} new · {count('unchanged')} unchanged, by section
        hash.
        {cmp.removedSections.length > 0 && <> No longer covered: {cmp.removedSections.map((s) => s.title).join(', ')}.</>}
      </p>
      <h3 className={styles.subTitle}>Source changes</h3>
      {cmp.sourceChanges.length === 0 ? (
        <p className={styles.muted}>Same items and versions as {cmp.against}.</p>
      ) : (
        <ul className={styles.list}>
          {cmp.sourceChanges.map((c) => (
            <li key={c}>{c}</li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** What the rules engine left unresolved when the draft was generated; the AI may not resolve it. */
function Findings({ draft }: { draft: DraftView }) {
  const f = draft.findings;
  const total = f.conflicts.length + f.gaps.length + f.openQuestions.length + f.assumptions.length + f.staleLinks.length;
  return (
    <section className={styles.card} aria-labelledby="draft-findings-title">
      <h2 id="draft-findings-title" className={styles.cardTitle}>
        Unresolved when generated
      </h2>
      <p className={styles.muted}>The AI was told not to pick a value in a conflict or fill a gap. Check that the draft doesn't.</p>
      {total === 0 ? (
        <p className={styles.muted}>No conflicts, gaps or open questions.</p>
      ) : (
        <dl className={styles.findings}>
          {f.conflicts.length > 0 && (
            <div>
              <dt>Conflicts</dt>
              {f.conflicts.map((c) => (
                <dd key={c.key}>
                  <code>{c.key}</code>:{' '}
                  {c.claims.map((cl, i) => (
                    <span key={cl.itemId}>
                      {i > 0 && ', '}
                      <strong>{cl.value}</strong> in <ItemLink id={cl.itemId} />
                    </span>
                  ))}
                </dd>
              ))}
            </div>
          )}
          {f.openQuestions.length > 0 && (
            <div>
              <dt>Open questions</dt>
              {f.openQuestions.map((q) => (
                <dd key={`${q.itemId}-${q.text}`}>
                  <ItemLink id={q.itemId} /> {q.text} <span className={styles.muted}>Owner: {q.owner.name}</span>
                </dd>
              ))}
            </div>
          )}
          {f.assumptions.length > 0 && (
            <div>
              <dt>Assumptions</dt>
              {f.assumptions.map((a) => (
                <dd key={`${a.itemId}-${a.text}`}>
                  <ItemLink id={a.itemId} /> {a.text}
                </dd>
              ))}
            </div>
          )}
          {f.gaps.length > 0 && (
            <div>
              <dt>Gaps</dt>
              {f.gaps.map((g, i) => (
                <dd key={`${g.kind}-${i}`}>{g.message}</dd>
              ))}
            </div>
          )}
          {f.staleLinks.length > 0 && (
            <div>
              <dt>Stale relationships</dt>
              {f.staleLinks.map((l) => (
                <dd key={`${l.from}-${l.type}-${l.to}`}>{l.staleReason ?? `${l.from} → ${l.to}`}</dd>
              ))}
            </div>
          )}
        </dl>
      )}
    </section>
  );
}

/** Every draft of the document, newest first: stored status, Active or Superseded, freshness. */
function History({ drafts, current, error }: { drafts: DraftSummary[] | undefined; current: string; error?: string }) {
  const { product } = useShell();
  return (
    <section className={styles.card} aria-labelledby="draft-history-title">
      <h2 id="draft-history-title" className={styles.cardTitle}>
        History
      </h2>
      {error ? (
        <FormError message={error} />
      ) : !drafts ? (
        <p className={styles.muted}>Loading…</p>
      ) : (
        <ol className={styles.history}>
          {drafts.map((d) => (
            <li key={d.id} aria-current={d.id === current ? 'page' : undefined}>
              <div className={styles.historyHead}>
                {d.id === current ? (
                  <strong className={styles.historyId}>{d.id}</strong>
                ) : (
                  <Link to={`/p/${product.id}/generated/${encodeURIComponent(d.id)}`} className={styles.historyId}>
                    {d.id}
                  </Link>
                )}
                <Badge tone={draftLabelTone[d.label]}>{labelText(d)}</Badge>
              </div>
              <p className={styles.muted}>
                {draftStatusLabel[d.status]} · {freshnessText(d.freshness)} · generated {formatRelative(d.createdAt)} by {d.createdBy.name}
              </p>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function Generation({ draft: d }: { draft: DraftView }) {
  const g = d.generation;
  return (
    <section className={styles.card} aria-labelledby="draft-generation-title">
      <h2 id="draft-generation-title" className={styles.cardTitle}>
        <Sparkles size={14} aria-hidden="true" /> How it was written
      </h2>
      <dl className={styles.details}>
        <dt>Provider</dt>
        <dd>
          {g.provider} · {g.model}
        </dd>
        <dt>Model version</dt>
        <dd>{g.modelVersion}</dd>
        <dt>Prompt</dt>
        <dd>{g.promptVersion}</dd>
        <dt>Tokens</dt>
        <dd>
          {g.usage.input} in · {g.usage.output} out · {g.usage.thinking} thinking
        </dd>
        <dt>Duration</dt>
        <dd>{(g.durationMs / 1000).toFixed(1)} s</dd>
        <dt>Rules-engine revision</dt>
        <dd>{d.inputs.sourceRevision}</dd>
        <dt>Source fingerprint</dt>
        <dd>
          <code>{d.inputs.sourceFingerprint}</code>
        </dd>
        <dt>Content hash</dt>
        <dd>
          <code>{d.contentHash}</code>
        </dd>
      </dl>
    </section>
  );
}
