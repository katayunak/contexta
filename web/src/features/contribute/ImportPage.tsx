import { BookOpen, CircleAlert, ClipboardPaste, FileText, FileUp, GitBranch, PencilLine, Save, Send, TriangleAlert, X } from 'lucide-react';
import { useEffect, useRef, useState, type DragEvent } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { apiSend } from '../../api/client';
import type {
  Category,
  FeatureDetail,
  Guide,
  ImportFile,
  ImportInput,
  ImportPreview,
  ImportResult,
  ItemFields,
  ProductDetail,
  RelationRef,
  RelationSuggestions,
} from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { CapabilityHint, CapabilityOptions } from '../../components/items/CapabilityOptions';
import { CategoryOptions } from '../../components/items/CategoryOptions';
import { PlatformPicker, platformIcon } from '../../components/items/Platforms';
import { useShell } from '../../components/layout/shellContext';
import { Button, ButtonLink, IconButton } from '../../components/ui/Button';
import { Field, FormError, Select, TextArea, TextInput } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import {
  categoryDescription,
  defaultSection,
  isPlatformSection,
  outgoingRelationLabel,
  platformSections,
  plural,
  sectionGroups,
  sectionPlatforms,
  type PlatformSection,
} from '../../lib/labels';
import { GuidePanel } from '../guide/GuidePanel';
import { useProductGuide, useRelationSuggestions } from '../guide/hooks';
import { RelationshipHints } from '../guide/RelationshipHints';
import styles from './ImportPage.module.css';

/** Mirrors app.MaxImportFiles and content.MaxImportChars. */
const MAX_FILES = 20;
const MAX_CHARS = 50_000;
/** Files above this size are reported without being sent: they cannot fit in 50,000 characters of text. */
const MAX_FILE_BYTES = 160_000;
const ACCEPT = '.md,.markdown,.txt,.json,.yaml,.yml';

interface Draft {
  key: string;
  section: PlatformSection;
  fileName: string;
  item: ItemFields;
  warnings: string[];
  /** The file could not be used; it is listed but never saved. */
  error?: string;
  /** Relations the file declares, sent back on save so Contexta can propose them. */
  declaredRelations: RelationRef[];
  /** What the preview found in the file, before any edit. */
  found?: RelationSuggestions;
}

/**
 * Route: /p/:productId/contribute/import, optionally ?platform=backend|frontend|android|ios|shared,
 * ?mode=paste and ?feature=… to add the drafts to a feature branch.
 */
export function ImportPage() {
  const { product, membership } = useShell();
  const [params] = useSearchParams();
  const featureId = params.get('feature');
  const feature = useApi<FeatureDetail>(featureId ? `/api/products/${product.id}/features/${encodeURIComponent(featureId)}` : null);
  if (!membership) {
    return (
      <EmptyState
        icon={FileUp}
        title={`Only members of ${product.name} can add context`}
        message={`Ask the Product Manager (${product.productManager.name}) to add you, or switch who you act as in the top bar.`}
      />
    );
  }
  if (feature.loading) return <LoadingState label="Loading feature branch…" />;
  if (feature.error) return <ErrorState title="The feature branch could not be loaded" message={feature.error.message} />;
  if (feature.data && feature.data.status !== 'open') {
    return (
      <EmptyState
        icon={GitBranch}
        title={`${feature.data.name} is ${feature.data.status}`}
        message="Context can only be added to open feature branches."
        action={<Link to={`/p/${product.id}/features/${feature.data.id}`}>View the feature branch</Link>}
      />
    );
  }
  return <ImportForm key={product.id} product={product} roleIds={membership.roles.map((r) => r.id)} feature={feature.data} />;
}

function ImportForm({ product, roleIds, feature }: { product: ProductDetail; roleIds: string[]; feature?: FeatureDetail }) {
  const { refreshProduct } = useShell();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const platformParam = params.get('platform');
  const section: PlatformSection = isPlatformSection(platformParam) ? platformParam : defaultSection(roleIds);
  const [drafts, setDrafts] = useState<Draft[]>([]);
  const [paste, setPaste] = useState('');
  const [defaults, setDefaults] = useState<{ category: Category | ''; capability: string }>({
    category: '',
    capability: product.capabilities.length === 1 ? product.capabilities[0]!.id : '',
  });
  const [localErrors, setLocalErrors] = useState<Record<string, string>>({});
  const [notice, setNotice] = useState<string>();
  const [dragging, setDragging] = useState(false);
  const nextKey = useRef(0);
  const fileInput = useRef<HTMLInputElement>(null);
  const preview = useSubmit();
  const save = useSubmit();
  const guide = useProductGuide(product.id);

  const usable = drafts.filter((d) => !d.error);
  const indexOf = (d: Draft) => usable.indexOf(d);
  const serverErrors = (d: Draft) => {
    const i = indexOf(d);
    const prefix = `drafts[${i}].`;
    return i < 0 ? [] : (save.error?.fields ?? []).filter((f) => f.field.startsWith(prefix) || f.field === `drafts[${i}]`);
  };
  const errorFor = (d: Draft, field: string) =>
    localErrors[`${d.key}.${field}`] ?? save.error?.fieldMessage(`drafts[${indexOf(d)}].${field}`);
  const hasErrors = (d: Draft) => Boolean(d.error) || Object.keys(localErrors).some((k) => k.startsWith(`${d.key}.`)) || serverErrors(d).length > 0;

  const setSection = (s: PlatformSection) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.set('platform', s);
        return next;
      },
      { replace: true },
    );

  // After a failed save, show the section of the first draft that needs attention.
  const failedFields = save.error?.fields;
  useEffect(() => {
    if (!failedFields?.length) return;
    const first = usable.find((d) => serverErrors(d).length > 0);
    if (first && first.section !== section) setSection(first.section);
  }, [failedFields]); // only a new save result should move the view

  const withDefaults = (item: ItemFields): ItemFields => ({
    ...item,
    category: item.category || defaults.category,
    capability: item.capability || defaults.capability,
  });

  const addFiles = async (files: ImportFile[], tooLarge: string[] = []) => {
    setNotice(undefined);
    const rejected: Draft[] = tooLarge.map((name) => ({
      key: `d${nextKey.current++}`,
      section,
      fileName: name,
      item: emptyFields(),
      warnings: [],
      declaredRelations: [],
      error: `The file is larger than ${MAX_CHARS.toLocaleString('en-US')} characters; split it into smaller files.`,
    }));
    if (files.length > MAX_FILES) {
      setNotice(`Add at most ${MAX_FILES} files at a time.`);
      return false;
    }
    let added: Draft[] = [];
    if (files.length > 0) {
      const result = await preview.run(() =>
        apiSend<ImportPreview>('POST', `/api/products/${product.id}/imports/preview`, { files, platforms: sectionPlatforms(section) }),
      );
      if (!result) return false;
      added = result.drafts.map((d) => ({
        key: `d${nextKey.current++}`,
        section,
        fileName: d.fileName,
        item: d.error ? d.item : withDefaults(d.item),
        warnings: d.warnings,
        error: d.error,
        declaredRelations: d.declaredRelations ?? [],
        found: d.error ? undefined : { found: d.foundRelations ?? [], warnings: d.relationWarnings ?? [], suggestions: [] },
      }));
    }
    setDrafts((prev) => [...prev, ...added, ...rejected]);
    return true;
  };

  const onFiles = async (list: FileList | null) => {
    if (!list || list.length === 0) return;
    const all = Array.from(list);
    const tooLarge = all.filter((f) => f.size > MAX_FILE_BYTES).map((f) => f.name);
    const files = await Promise.all(all.filter((f) => f.size <= MAX_FILE_BYTES).map(async (f) => ({ name: f.name, content: await readText(f) })));
    await addFiles(files, tooLarge);
    if (fileInput.current) fileInput.current.value = '';
  };

  const onDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragging(false);
    void onFiles(e.dataTransfer.files);
  };

  const onAddPaste = async () => {
    if (!paste.trim()) return;
    if (await addFiles([{ name: '', content: paste }])) setPaste('');
  };

  const update = (key: string, patch: Partial<ItemFields>) =>
    setDrafts((prev) => prev.map((d) => (d.key === key ? { ...d, item: { ...d.item, ...patch } } : d)));
  const remove = (key: string) => setDrafts((prev) => prev.filter((d) => d.key !== key));

  // Changing a default fills that field in every draft that does not have one yet.
  const changeDefault = (patch: Partial<typeof defaults>) => {
    setDefaults((prev) => ({ ...prev, ...patch }));
    setDrafts((prev) =>
      prev.map((d) =>
        d.error
          ? d
          : {
              ...d,
              item: {
                ...d.item,
                category: d.item.category || patch.category || '',
                capability: d.item.capability || patch.capability || '',
              },
            },
      ),
    );
  };

  const onSave = async (submit: boolean) => {
    const errors: Record<string, string> = {};
    for (const d of usable) {
      if (!d.item.category) errors[`${d.key}.category`] = 'Choose a category.';
      if (!d.item.title.trim()) errors[`${d.key}.title`] = 'Give the item a title.';
    }
    setLocalErrors(errors);
    save.clearError();
    const firstInvalid = usable.find((d) => Object.keys(errors).some((k) => k.startsWith(`${d.key}.`)));
    if (firstInvalid) {
      if (firstInvalid.section !== section) setSection(firstInvalid.section);
      return;
    }
    const body: ImportInput = {
      drafts: usable.map((d) => ({ fileName: d.fileName, item: d.item, summary: '', declaredRelations: d.declaredRelations })),
      contributorRole: '',
      submit,
      feature: feature?.id,
    };
    const result = await save.run(() => apiSend<ImportResult>('POST', `/api/products/${product.id}/imports`, body));
    if (result) {
      refreshProduct();
      const q = new URLSearchParams({ imported: String(result.contributions.length) });
      if (submit) q.set('submitted', '1');
      navigate(feature ? `/p/${product.id}/features/${feature.id}?${q.toString()}` : `/p/${product.id}/contribute?${q.toString()}`);
    }
  };

  const inSection = drafts.filter((d) => d.section === section);
  const current = platformSections.find((s) => s.id === section)!;
  const unusable = drafts.length - usable.length;
  const sectionsUsed = new Set(usable.map((d) => d.section)).size;
  const generalError = save.error && save.error.fields.length === 0 ? save.error.message : undefined;

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Add context"
        description="Upload or paste the context you already have: specs, notes, decisions, contracts. Each file becomes one draft that you check before saving. Nothing becomes official until it is approved and merged into main."
        actions={
          <>
            <ButtonLink to={`/p/${product.id}/guide`} icon={BookOpen} variant="ghost">
              Context guide
            </ButtonLink>
            <ButtonLink
              to={`/p/${product.id}/contribute/new?platform=${section}${feature ? `&feature=${encodeURIComponent(feature.id)}` : ''}`}
              icon={PencilLine}
            >
              Write manually
            </ButtonLink>
          </>
        }
      />
      {feature && (
        <p className={styles.featureNote} role="note">
          <GitBranch size={16} aria-hidden="true" />
          <span>
            Adding to feature branch <Link to={`/p/${product.id}/features/${feature.id}`}>{feature.name}</Link>. Approved drafts become part
            of the feature's context and reach main when the feature is merged.
          </span>
        </p>
      )}

      <div className={styles.tabs} role="tablist" aria-label="Platform sections">
        {platformSections.map((s) => {
          const Icon = platformIcon[s.id];
          const count = drafts.filter((d) => d.section === s.id).length;
          const flagged = drafts.some((d) => d.section === s.id && hasErrors(d));
          return (
            <button
              key={s.id}
              type="button"
              role="tab"
              id={`tab-${s.id}`}
              aria-controls="section-panel"
              aria-selected={section === s.id}
              onClick={() => setSection(s.id)}
            >
              <Icon size={15} aria-hidden="true" />
              {s.label}
              {count > 0 && (
                <span className={styles.count} data-flagged={flagged || undefined}>
                  {count}
                  {flagged && <span className="visually-hidden"> (needs attention)</span>}
                </span>
              )}
            </button>
          );
        })}
      </div>

      <section id="section-panel" role="tabpanel" aria-labelledby={`tab-${section}`} className={styles.panel}>
        <p className={styles.sectionHint}>
          <strong>{current.label}.</strong> {current.description}{' '}
          {section === 'shared' ? 'Drafts added here are not specific to a platform.' : `Drafts added here are marked ${current.label}.`}
        </p>

        <div className={styles.inputs}>
          <div
            className={styles.dropzone}
            data-dragging={dragging || undefined}
            onDragOver={(e) => {
              e.preventDefault();
              setDragging(true);
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={onDrop}
          >
            <FileUp size={22} aria-hidden="true" />
            <p className={styles.dropTitle}>Drop files here</p>
            <p className={styles.dropHint}>
              Markdown, text, JSON or YAML · up to {MAX_FILES} files · {MAX_CHARS.toLocaleString('en-US')} characters each
            </p>
            <Button size="sm" icon={FileUp} onClick={() => fileInput.current?.click()} busy={preview.submitting}>
              Choose files
            </Button>
            <input
              ref={fileInput}
              type="file"
              multiple
              accept={ACCEPT}
              className="visually-hidden"
              aria-label={`Upload ${current.label} context files`}
              onChange={(e) => void onFiles(e.target.files)}
            />
          </div>

          <div className={styles.paste}>
            <Field label="Paste text" hint="Markdown works best. A leading # heading becomes the title.">
              {(p) => (
                <TextArea
                  {...p}
                  rows={6}
                  value={paste}
                  onChange={(e) => setPaste(e.target.value)}
                  className={styles.mono}
                  autoFocus={params.get('mode') === 'paste'}
                />
              )}
            </Field>
            <div>
              <Button size="sm" icon={ClipboardPaste} onClick={onAddPaste} disabled={!paste.trim()} busy={preview.submitting}>
                Add as draft
              </Button>
            </div>
          </div>
        </div>

        <FormError message={notice ?? preview.error?.message} />

        <div className={styles.defaults}>
          <p className={styles.defaultsLabel}>Fill in empty fields with</p>
          <div className={form.row}>
            <Field label="Default category" hint={defaults.category ? categoryDescription[defaults.category] : undefined}>
              {(p) => (
                <Select {...p} value={defaults.category} onChange={(e) => changeDefault({ category: e.target.value as Category | '' })}>
                  <CategoryOptions first={sectionGroups(section)} />
                </Select>
              )}
            </Field>
            <Field label="Default capability" hint={<CapabilityHint />}>
              {(p) => (
                <Select {...p} value={defaults.capability} onChange={(e) => changeDefault({ capability: e.target.value })}>
                  <CapabilityOptions product={product} />
                </Select>
              )}
            </Field>
          </div>
        </div>

        {inSection.length === 0 ? (
          <p className={styles.empty}>No {current.label} drafts yet. Add files or paste text above.</p>
        ) : (
          <ul className={styles.drafts} aria-label={`${current.label} drafts`}>
            {inSection.map((d) => (
              <li key={d.key}>
                <DraftCard
                  draft={d}
                  product={product}
                  guide={guide.data}
                  feature={feature?.id}
                  errorFor={(field) => errorFor(d, field)}
                  otherErrors={serverErrors(d).filter((f) => !shownFields.some((s) => f.field.endsWith(`.${s}`)))}
                  onChange={(patch) => update(d.key, patch)}
                  onRemove={() => remove(d.key)}
                />
              </li>
            ))}
          </ul>
        )}
      </section>

      {drafts.length > 0 && (
        <div className={styles.saveBar}>
          <p role="status">
            {plural(usable.length, 'draft', 'drafts')} in {plural(sectionsUsed, 'section', 'sections')}
            {unusable > 0 && ` · ${plural(unusable, 'file', 'files')} could not be used`}
          </p>
          <FormError message={generalError} />
          {save.error && save.error.fields.length > 0 && (
            <p className={styles.saveError} role="alert">
              <CircleAlert size={14} aria-hidden="true" /> Nothing was saved. Fix the drafts marked below, then save again.
            </p>
          )}
          <div className={form.actions}>
            <Button icon={Save} onClick={() => onSave(false)} busy={save.submitting} disabled={usable.length === 0}>
              Save as drafts
            </Button>
            <Button variant="primary" icon={Send} onClick={() => onSave(true)} busy={save.submitting} disabled={usable.length === 0}>
              Save and submit for review
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}

/** Fields with their own control in a draft card; other server errors are listed together. */
const shownFields = ['title', 'category', 'capability', 'summary', 'body'];

interface DraftCardProps {
  draft: Draft;
  product: ProductDetail;
  guide: Guide | undefined;
  feature: string | undefined;
  errorFor: (field: string) => string | undefined;
  otherErrors: { field: string; message: string }[];
  onChange: (patch: Partial<ItemFields>) => void;
  onRemove: () => void;
}

function DraftCard({ draft: d, product, guide, feature, errorFor, otherErrors, onChange, onRemove }: DraftCardProps) {
  const name = d.fileName || 'Pasted text';
  const relations = useRelationSuggestions(
    product.id,
    d.error ? null : { item: d.item, feature, declared: d.declaredRelations },
    d.found,
  );
  return (
    <article className={styles.draft} aria-label={name} data-unusable={d.error ? true : undefined}>
      <header className={styles.draftHead}>
        <FileText size={15} aria-hidden="true" />
        <span className={styles.fileName}>{name}</span>
        <IconButton icon={X} label={`Remove ${name}`} onClick={onRemove} />
      </header>

      {d.error ? (
        <p className={styles.fileError} role="alert">
          <CircleAlert size={14} aria-hidden="true" /> {d.error}
        </p>
      ) : (
        <>
          {d.warnings.length > 0 && (
            <ul className={styles.warnings} aria-label={`Notes on ${name}`}>
              {d.warnings.map((w) => (
                <li key={w}>
                  <TriangleAlert size={13} aria-hidden="true" /> {w}
                </li>
              ))}
            </ul>
          )}
          <div className={form.row}>
            <Field label="Title" required error={errorFor('title')}>
              {(p) => <TextInput {...p} value={d.item.title} maxLength={120} onChange={(e) => onChange({ title: e.target.value })} />}
            </Field>
            <Field label="Category" required error={errorFor('category')} hint={d.item.category ? categoryDescription[d.item.category] : undefined}>
              {(p) => (
                <Select {...p} value={d.item.category} onChange={(e) => onChange({ category: e.target.value as Category })}>
                  <CategoryOptions first={sectionGroups(d.section)} />
                </Select>
              )}
            </Field>
          </div>
          <div className={form.row}>
            <Field label="Capability" error={errorFor('capability')}>
              {(p) => (
                <Select {...p} value={d.item.capability} onChange={(e) => onChange({ capability: e.target.value })}>
                  <CapabilityOptions product={product} />
                </Select>
              )}
            </Field>
            <PlatformPicker value={d.item.platforms} onChange={(platforms) => onChange({ platforms })} />
          </div>
          <GuidePanel
            guide={guide}
            category={d.item.category}
            bodyEmpty={!d.item.body.trim()}
            onInsertTemplate={(body) => onChange({ body })}
            factKeys={d.item.facts.map((f) => f.key)}
          />
          <Field label="Summary" required error={errorFor('summary')} hint="One or two sentences. Shown in the main context and in lists.">
            {(p) => <TextArea {...p} rows={2} maxLength={280} value={d.item.summary} onChange={(e) => onChange({ summary: e.target.value })} />}
          </Field>
          <details className={styles.content}>
            <summary>Content · {plural(d.item.body.length, 'character', 'characters')}</summary>
            <Field label="Content (Markdown)" error={errorFor('body')}>
              {(p) => <TextArea {...p} rows={10} value={d.item.body} onChange={(e) => onChange({ body: e.target.value })} className={styles.mono} />}
            </Field>
          </details>
          {d.item.relations.length > 0 && (
            <div className={styles.relations}>
              <p className={styles.relationsTitle}>Your relationships</p>
              <ul aria-label={`Relationships of ${name}`}>
                {d.item.relations.map((r, i) => (
                  <li key={`${r.type}-${r.target}`}>
                    {outgoingRelationLabel[r.type]} <code>{r.target}</code>
                    <IconButton
                      icon={X}
                      label={`Remove ${outgoingRelationLabel[r.type].toLowerCase()} ${r.target}`}
                      onClick={() => onChange({ relations: d.item.relations.filter((_, j) => j !== i) })}
                    />
                  </li>
                ))}
              </ul>
            </div>
          )}
          <RelationshipHints
            data={relations.data}
            loading={relations.loading}
            onAdd={(type, target) => onChange({ relations: [...d.item.relations, { type, target }] })}
          />
          {otherErrors.length > 0 && (
            <ul className={styles.otherErrors} role="alert" aria-label={`Problems with ${name}`}>
              {otherErrors.map((f) => (
                <li key={f.field + f.message}>
                  <code>{f.field.replace(/^drafts\[\d+\]\.?/, '') || 'draft'}</code> {f.message}
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </article>
  );
}

function emptyFields(): ItemFields {
  return {
    title: '',
    summary: '',
    body: '',
    capability: '',
    category: '',
    platforms: [],
    owner: { personId: '', roleId: '' },
    epistemic: 'decided',
    lifecycle: 'active',
    references: [],
    facts: [],
    relations: [],
    assumptions: [],
    openQuestions: [],
  };
}

function readText(file: File): Promise<string> {
  if (typeof file.text === 'function') return file.text();
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.onerror = () => reject(reader.error ?? new Error(`Could not read ${file.name}`));
    reader.readAsText(file);
  });
}
