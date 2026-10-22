import { BookOpen, Check, Copy, Download, FileUp, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import type { CategoryGuide, RoleGuideDetail } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { useShell } from '../../components/layout/shellContext';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { Field, Select } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { ErrorState, LoadingState } from '../../components/ui/StateViews';
import { categoryLabel, defaultSection, outgoingRelationLabel } from '../../lib/labels';
import { useProductGuide } from './hooks';
import styles from './GuidePage.module.css';

/**
 * Route: /p/:productId/guide, optionally ?role=…. A role's guide: where to
 * start, its categories with their questions and templates, and agent
 * instructions to copy into the contributor's own coding agent.
 */
export function GuidePage() {
  const { product, membership } = useShell();
  const { actorId } = useActor();
  const [params, setParams] = useSearchParams();
  const guide = useProductGuide(product.id);
  const mine = membership?.roles.map((r) => r.id) ?? [];
  const requested = params.get('role');
  const role = product.roles.some((r) => r.id === requested) ? requested! : (mine[0] ?? product.roles[0]?.id ?? '');
  const detail = useApi<RoleGuideDetail>(role ? `/api/products/${product.id}/guide/roles/${encodeURIComponent(role)}` : null, actorId);
  const others = product.roles.filter((r) => !mine.includes(r.id));

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Context guide"
        description="Which context is worth writing for your role, the questions it should answer, and instructions for your own coding agent so it can draft context files from your part of the codebase."
        actions={
          <ButtonLink to={`/p/${product.id}/contribute/import?platform=${defaultSection(mine)}`} icon={FileUp} variant="primary">
            Add context
          </ButtonLink>
        }
      />

      {guide.data && guide.data.problems.length > 0 && (
        <div className={styles.problems} role="note">
          <TriangleAlert size={16} aria-hidden="true" />
          <div>
            <p className={styles.problemsTitle}>This product's guide.yaml has problems, so the base guide is used</p>
            <ul>
              {guide.data.problems.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          </div>
        </div>
      )}

      <div className={styles.picker}>
        <Field
          label="Role"
          hint={
            guide.data?.source === 'product'
              ? `From ${product.name}'s guide file (guide.yaml), a copy of the base guide that leads can edit in Git.`
              : undefined
          }
        >
          {(p) => (
            <Select {...p} value={role} onChange={(e) => setParams({ role: e.target.value }, { replace: true })}>
              {mine.length > 0 && (
                <optgroup label="Your roles">
                  {product.roles
                    .filter((r) => mine.includes(r.id))
                    .map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.name}
                      </option>
                    ))}
                </optgroup>
              )}
              <optgroup label={mine.length > 0 ? 'Other roles' : 'Roles'}>
                {others.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
              </optgroup>
            </Select>
          )}
        </Field>
      </div>

      {detail.loading ? (
        <LoadingState label="Loading the guide…" />
      ) : detail.error ? (
        <ErrorState title="The guide could not be loaded" message={detail.error.message} onRetry={detail.reload} />
      ) : detail.data ? (
        <RoleGuideView detail={detail.data} />
      ) : null}
    </div>
  );
}

function RoleGuideView({ detail: d }: { detail: RoleGuideDetail }) {
  const { product } = useShell();
  return (
    <div className={styles.columns}>
      <div className={styles.main}>
        <Card
          title="Start here"
          description={
            d.fallback
              ? `${d.role.name} has no guide of its own, so the general guide is used.`
              : `What a ${d.role.name} usually writes first in ${product.name}.`
          }
        >
          <ol className={styles.start}>
            {d.start.map((s) => (
              <li key={s}>{s}</li>
            ))}
          </ol>
        </Card>
        <AgentInstructions detail={d} />
      </div>
      <div className={styles.aside}>
        <Card title="Your categories" description="In priority order. Any member can contribute any category; these matter most for this role.">
          <ul className={styles.categories}>
            {d.guides.map((g, i) => (
              <li key={g.category}>
                <CategoryGuideDetails guide={g} open={i === 0} />
              </li>
            ))}
          </ul>
        </Card>
        <Card
          title="What the role reads"
          description={`Context other roles write that the ${d.role.name}'s instructions are built from too, sent to the AI as summaries and facts without their body. Link an item to yours when the role needs it in full.`}
        >
          {d.reads.length === 0 ? (
            <p className={styles.muted}>Nothing beyond its own categories and the items linked to them.</p>
          ) : (
            <ul className={styles.reads} aria-label={`Categories the ${d.role.name} reads`}>
              {d.reads.map((c) => (
                <li key={c}>
                  <CategoryIcon category={c} size={14} /> {categoryLabel[c]}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  );
}

function CategoryGuideDetails({ guide: g, open }: { guide: CategoryGuide; open: boolean }) {
  return (
    <details className={styles.category} open={open}>
      <summary>
        <CategoryIcon category={g.category} size={14} /> {categoryLabel[g.category]}
      </summary>
      <div className={styles.categoryBody}>
        <p>
          {g.purpose} <span className={styles.muted}>{g.when}</span>
        </p>
        <ol className={styles.questions} aria-label={`Questions for ${categoryLabel[g.category]}`}>
          {g.questions.map((q) => (
            <li key={q}>{q}</li>
          ))}
        </ol>
        <pre className={styles.template} aria-label={`Template for ${categoryLabel[g.category]}`}>
          {g.template}
        </pre>
        {g.facts.length > 0 && (
          <p className={styles.muted}>
            Suggested facts:{' '}
            {g.facts.map((f, i) => (
              <span key={f}>
                {i > 0 && ', '}
                <code>{f}</code>
              </span>
            ))}
          </p>
        )}
        {g.relations.map((p) => (
          <p key={`${p.type}-${p.targets.join()}`} className={styles.muted}>
            {outgoingRelationLabel[p.type]} {p.targets.map((t) => categoryLabel[t]).join(', ')}: {p.why}
          </p>
        ))}
      </div>
    </details>
  );
}

function AgentInstructions({ detail: d }: { detail: RoleGuideDetail }) {
  const { product } = useShell();
  const [copied, setCopied] = useState<'done' | 'failed'>();
  const href = `data:text/markdown;charset=utf-8,${encodeURIComponent(d.instructions)}`;
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(d.instructions);
      setCopied('done');
    } catch {
      setCopied('failed');
    }
  };
  return (
    <Card
      title="Agent instructions"
      description={
        <>
          Paste these into your coding agent (Claude Code, Cursor, Copilot) in your repository. It writes one context file per item, which you
          upload on <Link to={`/p/${product.id}/contribute/import`}>Add context</Link>. They are built from {product.name}'s data; Contexta
          makes no AI call.
        </>
      }
      actions={
        <div className={styles.instructionActions}>
          <Button size="sm" icon={copied === 'done' ? Check : Copy} onClick={copy}>
            Copy
          </Button>
          <a className={styles.download} href={href} download={d.fileName}>
            <Download size={14} aria-hidden="true" /> Download (.md)
          </a>
        </div>
      }
    >
      {copied && (
        <p className={styles.copied} role="status">
          {copied === 'done' ? 'Copied to the clipboard.' : 'Copying failed. Select the text below or download the file.'}
        </p>
      )}
      <pre className={styles.instructions} tabIndex={0} aria-label="Agent instructions (Markdown)">
        {d.instructions}
      </pre>
      <p className={styles.muted}>
        <BookOpen size={13} aria-hidden="true" /> Relations the agent declares are proposals: {product.productManager.name} or{' '}
        {product.supervisor.name} approves them after you submit.
      </p>
    </Card>
  );
}
