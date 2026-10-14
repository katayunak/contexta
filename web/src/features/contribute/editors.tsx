import { Plus, X } from 'lucide-react';
import type { Fact, ItemSummary, Reference, RelationType } from '../../api/types';
import { Button, IconButton } from '../../components/ui/Button';
import { Select, TextInput } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { relationTypes } from '../../lib/labels';
import styles from './ContributionEditorPage.module.css';

type ErrorFor = (field: string) => string | undefined;

function RowError({ message }: { message?: string }) {
  if (!message) return null;
  return (
    <p className={styles.rowError} role="alert">
      {message}
    </p>
  );
}

/** Edits a list of plain strings, such as assumptions or open questions. */
export function ListEditor({
  label,
  values,
  onChange,
  placeholder,
  addLabel,
  errorFor,
  field,
}: {
  label: string;
  values: string[];
  onChange: (values: string[]) => void;
  placeholder: string;
  addLabel: string;
  errorFor: ErrorFor;
  field: string;
}) {
  return (
    <fieldset className={styles.fieldset}>
      <legend>{label}</legend>
      {values.map((v, i) => (
        <div key={i} className={form.listRow}>
          <TextInput
            aria-label={`${label} ${i + 1}`}
            value={v}
            placeholder={placeholder}
            onChange={(e) => onChange(values.map((x, j) => (j === i ? e.target.value : x)))}
          />
          <IconButton icon={X} label={`Remove ${label.toLowerCase()} ${i + 1}`} onClick={() => onChange(values.filter((_, j) => j !== i))} />
        </div>
      ))}
      <RowError message={errorFor(field)} />
      <div>
        <Button size="sm" variant="ghost" icon={Plus} onClick={() => onChange([...values, ''])}>
          {addLabel}
        </Button>
      </div>
    </fieldset>
  );
}

export function FactsEditor({ values, onChange, errorFor }: { values: Fact[]; onChange: (v: Fact[]) => void; errorFor: ErrorFor }) {
  const set = (i: number, patch: Partial<Fact>) => onChange(values.map((f, j) => (j === i ? { ...f, ...patch } : f)));
  return (
    <fieldset className={styles.fieldset}>
      <legend>Key facts</legend>
      <p className={styles.legendHint}>
        Comparable statements such as <code>provider.submit_timeout_seconds = 5</code>. Approved items that state different values for
        the same key are reported as conflicts.
      </p>
      {values.map((f, i) => (
        <div key={i}>
          <div className={form.listRow2}>
            <TextInput aria-label={`Fact ${i + 1} key`} placeholder="key, e.g. duplicate.window_minutes" value={f.key} onChange={(e) => set(i, { key: e.target.value })} />
            <TextInput aria-label={`Fact ${i + 1} value`} placeholder="value" value={f.value} onChange={(e) => set(i, { value: e.target.value })} />
            <IconButton icon={X} label={`Remove fact ${i + 1}`} onClick={() => onChange(values.filter((_, j) => j !== i))} />
          </div>
          <RowError message={errorFor(`facts[${i}].key`) ?? errorFor(`facts[${i}].value`)} />
        </div>
      ))}
      <div>
        <Button size="sm" variant="ghost" icon={Plus} onClick={() => onChange([...values, { key: '', value: '' }])}>
          Add fact
        </Button>
      </div>
    </fieldset>
  );
}

export function ReferencesEditor({
  values,
  onChange,
  errorFor,
}: {
  values: Reference[];
  onChange: (v: Reference[]) => void;
  errorFor: ErrorFor;
}) {
  const set = (i: number, patch: Partial<Reference>) => onChange(values.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  return (
    <fieldset className={styles.fieldset}>
      <legend>References</legend>
      <p className={styles.legendHint}>Evidence outside Contexta: specs, tickets, designs, code. Links must be http or https.</p>
      {values.map((r, i) => (
        <div key={i}>
          <div className={form.listRow2}>
            <TextInput aria-label={`Reference ${i + 1} label`} placeholder="Label" value={r.label} onChange={(e) => set(i, { label: e.target.value })} />
            <TextInput
              aria-label={`Reference ${i + 1} URL`}
              placeholder="https://…"
              type="url"
              value={r.url ?? ''}
              onChange={(e) => set(i, { url: e.target.value })}
            />
            <IconButton icon={X} label={`Remove reference ${i + 1}`} onClick={() => onChange(values.filter((_, j) => j !== i))} />
          </div>
          <RowError message={errorFor(`references[${i}].label`) ?? errorFor(`references[${i}].url`)} />
        </div>
      ))}
      <div>
        <Button size="sm" variant="ghost" icon={Plus} onClick={() => onChange([...values, { label: '', url: '' }])}>
          Attach reference
        </Button>
      </div>
    </fieldset>
  );
}

export interface RelationRow {
  type: RelationType;
  target: string;
  pinnedVersion?: number;
}

export function RelationsEditor({
  values,
  onChange,
  candidates,
  selfId,
  isQAScenario,
  errorFor,
}: {
  values: RelationRow[];
  onChange: (v: RelationRow[]) => void;
  candidates: ItemSummary[];
  selfId?: string;
  isQAScenario: boolean;
  errorFor: ErrorFor;
}) {
  const set = (i: number, patch: Partial<RelationRow>) => onChange(values.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  const options = candidates.filter((c) => c.id !== selfId);
  return (
    <fieldset className={styles.fieldset}>
      <legend>Related items</legend>
      <p className={styles.legendHint}>
        Link to approved items this one builds on. Each link records the version you checked it against, so later changes flag it as
        stale. Only QA scenarios can validate other items.
      </p>
      {values.map((r, i) => {
        const target = options.find((o) => o.id === r.target);
        const outdated = r.pinnedVersion && target && target.version > r.pinnedVersion;
        return (
          <div key={i}>
            <div className={form.listRow2}>
              <Select aria-label={`Relationship ${i + 1} type`} value={r.type} onChange={(e) => set(i, { type: e.target.value as RelationType })}>
                {relationTypes
                  .filter((t) => t.id !== 'validates' || isQAScenario)
                  .map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.label}
                    </option>
                  ))}
              </Select>
              <Select aria-label={`Relationship ${i + 1} item`} value={r.target} onChange={(e) => set(i, { target: e.target.value, pinnedVersion: undefined })}>
                <option value="">Choose an approved item</option>
                {options.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.id} · {o.title} (v{o.version})
                  </option>
                ))}
              </Select>
              <IconButton icon={X} label={`Remove relationship ${i + 1}`} onClick={() => onChange(values.filter((_, j) => j !== i))} />
            </div>
            {r.pinnedVersion ? (
              <p className={styles.pin} data-outdated={outdated || undefined}>
                Checked against v{r.pinnedVersion}
                {outdated && ` — ${r.target} is now v${target!.version}, so this link will be flagged as stale`}
              </p>
            ) : null}
            <RowError message={errorFor(`relations[${i}].target`) ?? errorFor(`relations[${i}].type`) ?? errorFor(`relations[${i}]`)} />
          </div>
        );
      })}
      <div>
        <Button size="sm" variant="ghost" icon={Plus} onClick={() => onChange([...values, { type: 'depends_on', target: '' }])}>
          Link an item
        </Button>
      </div>
    </fieldset>
  );
}
