import { Cog, GitCompareArrows, Sparkles, TriangleAlert } from 'lucide-react';
import { useId, useState } from 'react';
import type { DraftParagraph, DraftSectionId, DraftView, DraftWarning } from '../../api/types';
import { ItemLink } from '../../components/items/ItemLink';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Markdown } from '../../components/ui/Markdown';
import { sectionChangeLabel, sectionChangeTone, warningKindLabel } from './documentText';
import styles from './GeneratedDocument.module.css';

interface GeneratedDocumentProps {
  draft: DraftView;
  /** Mark each AI-written section New, Changed or Unchanged against the active version. */
  showChanges?: boolean;
  /** The active version, to compare changed sections side by side. */
  compareWith?: DraftView;
}

interface DocSection {
  id: DraftSectionId;
  title: string;
  paragraphs: DraftParagraph[];
}

function docSections(d: DraftView): DocSection[] {
  return [{ id: 'summary', title: 'In short', paragraphs: d.answer.summary }, ...d.answer.sections];
}

/**
 * An AI-written document as it was generated: "In short" and the covered
 * sections, each paragraph with the items it cites and any warning about
 * it, then the part Contexta wrote without AI, marked "From the rules
 * engine". The text is shown as stored; nothing here changes it.
 */
export function GeneratedDocument({ draft, showChanges, compareWith }: GeneratedDocumentProps) {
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
          />
        );
      })}
      <section className={styles.rulesEngine} aria-labelledby={`${id}-rules`}>
        <h3 id={`${id}-rules`} className={styles.rulesTitle}>
          <Cog size={14} aria-hidden="true" />
          From the rules engine
        </h3>
        <p className={styles.rulesIntro}>Written by Contexta from the same approved items, without AI, when the draft was generated.</p>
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
}

function DocumentSection({ headingId, section, change, previous, previousId, versions, previousVersions, warnings }: DocumentSectionProps) {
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
            <Paragraphs paragraphs={section.paragraphs} versions={versions} warnings={warnings} />
          </div>
        </div>
      ) : (
        <Paragraphs paragraphs={section.paragraphs} versions={versions} warnings={warnings} />
      )}
    </section>
  );
}

function Paragraphs({
  paragraphs,
  versions,
  warnings,
}: {
  paragraphs: DraftParagraph[];
  versions: Map<string, number>;
  warnings?: Map<string, DraftWarning[]>;
}) {
  return (
    <div className={styles.paragraphs}>
      {paragraphs.map((p) => (
        <div key={p.entry} className={styles.paragraph} data-entry={p.entry}>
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
