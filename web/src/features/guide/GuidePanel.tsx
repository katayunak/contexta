import { BookOpen, ChevronDown, ChevronRight, FilePlus, Plus } from 'lucide-react';
import { useId, useState } from 'react';
import { Link } from 'react-router';
import type { Category, Guide } from '../../api/types';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { categoryLabel, outgoingRelationLabel } from '../../lib/labels';
import styles from './GuidePanel.module.css';

interface GuidePanelProps {
  guide: Guide | undefined;
  category: Category | '';
  /** The body is empty, so the category's template can be inserted. */
  bodyEmpty: boolean;
  onInsertTemplate: (template: string) => void;
  /** Fact keys the draft already has. */
  factKeys: string[];
  /** Adds a suggested fact key; without it, suggested keys are only listed. */
  onAddFact?: (key: string) => void;
  defaultOpen?: boolean;
}

/**
 * A collapsible guide for the selected category: what it is for, the
 * questions a good item answers, suggested fact keys and usual relationships.
 * It renders nothing until the product's guide is loaded.
 */
export function GuidePanel({ guide, category, bodyEmpty, onInsertTemplate, factKeys, onAddFact, defaultOpen = false }: GuidePanelProps) {
  const { product } = useShell();
  const [open, setOpen] = useState(defaultOpen);
  const regionId = useId();
  if (!guide) return null;
  const cg = category ? guide.categories.find((c) => c.category === category) : undefined;
  const title = cg ? `Guide: ${categoryLabel[cg.category]}` : 'Guide';

  return (
    <section className={styles.panel} aria-label={title}>
      <button type="button" className={styles.toggle} aria-expanded={open} aria-controls={regionId} onClick={() => setOpen((o) => !o)}>
        {open ? <ChevronDown size={15} aria-hidden="true" /> : <ChevronRight size={15} aria-hidden="true" />}
        <BookOpen size={15} aria-hidden="true" />
        <span>{title}</span>
        {cg && !open && <span className={styles.count}>{cg.questions.length} questions</span>}
      </button>
      {open && (
        <div id={regionId} className={styles.body}>
          {!cg ? (
            <p className={styles.muted}>Choose a category to see what a good item of that kind answers.</p>
          ) : (
            <>
              <p>
                {cg.purpose} <span className={styles.muted}>{cg.when}</span>
              </p>
              <div>
                <h3 className={styles.heading}>Questions a good item answers</h3>
                <ol className={styles.questions}>
                  {cg.questions.map((q) => (
                    <li key={q}>{q}</li>
                  ))}
                </ol>
              </div>
              {cg.facts.length > 0 && (
                <div>
                  <h3 className={styles.heading}>Suggested facts</h3>
                  <ul className={styles.facts}>
                    {cg.facts.map((key) => {
                      const present = factKeys.includes(key);
                      if (!onAddFact) {
                        return (
                          <li key={key}>
                            <code className={styles.fact}>{key}</code>
                          </li>
                        );
                      }
                      return (
                        <li key={key}>
                          <button
                            type="button"
                            className={styles.fact}
                            disabled={present}
                            onClick={() => onAddFact(key)}
                            aria-label={present ? `${key} is already a fact` : `Add fact ${key}`}
                          >
                            {!present && <Plus size={12} aria-hidden="true" />}
                            <code>{key}</code>
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              )}
              {cg.relations.length > 0 && (
                <div>
                  <h3 className={styles.heading}>Usually related to</h3>
                  <ul className={styles.pairings}>
                    {cg.relations.map((p) => (
                      <li key={`${p.type}-${p.targets.join()}`}>
                        <strong>{outgoingRelationLabel[p.type]}</strong> {p.targets.map((t) => categoryLabel[t]).join(', ')}.{' '}
                        <span className={styles.muted}>{p.why}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
              <div className={styles.actions}>
                {bodyEmpty && (
                  <Button size="sm" icon={FilePlus} onClick={() => onInsertTemplate(cg.template)}>
                    Insert template
                  </Button>
                )}
                <Link to={`/p/${product.id}/guide`} className={styles.link}>
                  Context guide and agent instructions
                </Link>
              </div>
            </>
          )}
        </div>
      )}
    </section>
  );
}
