import { Cog, GitCompareArrows, Sparkles, TriangleAlert } from 'lucide-react';
import { useId, useState } from 'react';
import type { DraftParagraph, DraftSectionId, DraftView, DraftWarning } from '../../api/types';
import { ItemLink } from '../../components/items/ItemLink';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Markdown } from '../../components/ui/Markdown';
import { sectionChangeLabel, sectionChangeTone, warningKindLabel } from './documentText';
import styles from './GeneratedDocument.module.css';

/** Entries a reviewer selected to fix or remove (section 4 of docs/05-one-draft-teams-role-scope.md). */
export interface EntrySelection {
  selected: ReadonlySet<string>;
  onToggle: (entry: string) => void;
}

interface GeneratedDocumentProps {
  draft: DraftView;
  /** Mark each AI-written section New, Changed or Unchanged against the active version. */
  showChanges?: boolean;
  /** The active version, to compare changed sections side by side. */
  compareWith?: DraftView;
  /** Set when the acting person may select entries to fix or remove. */
  selection?: EntrySelection;
}

interface DocSection {
  id: DraftSectionId;
  title: string;
  paragraphs: DraftParagraph[];
}

/** "In short" (main context only) and the AI-written sections, as the reviewer reads them. */
export function docSections(d: DraftView): DocSection[] {
  const summary: DocSection[] = d.kind === 'main_context' ? [{ id: 'summary', title: 'In short', paragraphs: d.answer.summary }] : [];
  return [...summary, ...d.answer.sections];
}

/**
 * An AI-written document as it was generated: "In short" and the covered
 * sections, each paragraph with the items it cites and any warning about
 * it, then the part Contexta wrote without AI, marked "From the rules
 * engine". The text is shown as stored; nothing here changes it.
 */
export function GeneratedDocument({ draft, showChanges, compareWith, selection }: GeneratedDocumentProps) {
  const id = useId();
  const changes = new Map(draft.sections.map((s) => [s.id, s.change]));
  const warnings = new Map<string, DraftWarning[]>();
  for (const w of draft.warnings) {
    if (w.entry) warnings.set(w.entry, [...(warnings.get(w.entry) ?? []), w]);
  }
  const before = compareWith ? new Map(docSections(compareWith).map((s) => [s.id, s])) : undefined;
  const versions = new Map(draft.sources.map((s) => [s.itemId, s.version]));

  return (
    <div className={styles.document}>
      <p className={styles.origin}>
        <Sparkles size={13} aria-hidden="true" />
        AI-written from approved items. Each paragraph ends with the items it comes from.
        {selection && ' Select the paragraphs that aren\'t right to fix or remove them.'}
      </p>
      {docSections(draft).map((s) => {
        const change = showChanges ? changes.get(s.id) : undefined;
        const previous = change === 'changed' ? before?.get(s.id) : undefined;
        return (
          <DocumentSection
            key={s.id}
            headingId={`${id}-${s.id}`}
            section={s}
            change={change}
            previous={previous}
            previousId={compareWith?.id}
            versions={versions}
            previousVersions={compareWith ? new Map(compareWith.sources.map((src) => [src.itemId, src.version])) : undefined}
            warnings={warnings}
            selection={selection}
          />
        );
      })}
      <section className={styles.rulesEngine} aria-labelledby={`${id}-rules`}>
        <h3 id={`${id}-rules`} className={styles.rulesTitle}>
          <Cog size={14} aria-hidden="true" />
          From the rules engine
        </h3>
        <p className={styles.rulesIntro}>
          Written by Contexta from the same approved items, without AI, when the draft was generated. It can't be selected: Contexta writes
          it again for every revision.
        </p>
        <Markdown source={draft.rulesEngine} />
      </section>
    </div>
  );
}

interface DocumentSectionProps {
  headingId: string;
  section: DocSection;
  change?: DraftView['sections'][number]['change'];
  previous?: DocSection;
  previousId?: string;
  versions: Map<string, number>;
  previousVersions?: Map<string, number>;
  warnings: Map<string, DraftWarning[]>;
  selection?: EntrySelection;
}

function DocumentSection({ headingId, section, change, previous, previousId, versions, previousVersions, warnings, selection }: DocumentSectionProps) {
  const [comparing, setComparing] = useState(false);
  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <div className={styles.sectionHead}>
        <h3 id={headingId} className={styles.sectionTitle}>
          {section.title}
        </h3>
        {change && <Badge tone={sectionChangeTone[change]}>{sectionChangeLabel[change]}</Badge>}
        {previous && previousId && (
          <Button size="sm" variant="ghost" icon={GitCompareArrows} onClick={() => setComparing((c) => !c)} aria-expanded={comparing}>
            {comparing ? 'Hide comparison' : `Compare with ${previousId}`}
          </Button>
        )}
      </div>
      {comparing && previous && previousId ? (
        <div className={styles.compare}>
          <div className={styles.compareColumn} data-side="before">
            <p className={styles.compareLabel}>Active version {previousId}</p>
            <Paragraphs paragraphs={previous.paragraphs} versions={previousVersions ?? versions} />
          </div>
          <div className={styles.compareColumn} data-side="after">
            <p className={styles.compareLabel}>This draft</p>
            <Paragraphs paragraphs={section.paragraphs} versions={versions} warnings={warnings} selection={selection} />
          </div>
        </div>
      ) : (
        <Paragraphs paragraphs={section.paragraphs} versions={versions} warnings={warnings} selection={selection} />
      )}
    </section>
  );
}

function Paragraphs({
  paragraphs,
  versions,
  warnings,
  selection,
}: {
  paragraphs: DraftParagraph[];
  versions: Map<string, number>;
  warnings?: Map<string, DraftWarning[]>;
  selection?: EntrySelection;
}) {
  return (
    <div className={styles.paragraphs}>
      {paragraphs.map((p) => (
        <div
          key={p.entry}
          className={styles.paragraph}
          data-entry={p.entry}
          data-selected={selection?.selected.has(p.entry) || undefined}
        >
          {selection && (
            <label className={styles.select}>
              <input
                type="checkbox"
                aria-label={`Select ${p.entry}`}
                checked={selection.selected.has(p.entry)}
                onChange={() => selection.onToggle(p.entry)}
              />
              <code aria-hidden="true">{p.entry}</code>
            </label>
          )}
          <p>
            {p.text}{' '}
            <span className={styles.cites}>
              [
              {p.sources.map((src, i) => (
                <span key={src} className={styles.cite}>
                  {i > 0 && ', '}
                  <ItemLink id={src} />
                  {versions.has(src) && <span className={styles.version}> v{versions.get(src)}</span>}
                </span>
              ))}
              ]
            </span>
          </p>
          {warnings?.get(p.entry)?.map((w) => (
            <p key={`${w.kind}-${w.message}`} className={styles.warning} role="note">
              <TriangleAlert size={13} aria-hidden="true" />
              <span>
                <strong>{warningKindLabel[w.kind]}:</strong> {w.message}
              </span>
            </p>
          ))}
        </div>
      ))}
    </div>
  );
}
