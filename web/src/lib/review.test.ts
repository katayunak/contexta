import { describe, expect, it } from 'vitest';
import type { Category } from '../api/types';
import { billDetail } from '../test/fixtures';
import { previewReviewer } from './review';

describe('reviewer preview', () => {
  const who = (category: Category, contributorId: string, requestedId: string) =>
    previewReviewer(billDetail, category, contributorId, requestedId)?.reviewer.id;

  it('routes product and business context to the Product Manager', () => {
    expect(who('business_rule', 'daniel-okafor', '')).toBe('maya-chen');
    expect(who('acceptance_criteria', 'amara-nwosu', '')).toBe('maya-chen');
    expect(who('ux_design', 'amara-nwosu', '')).toBe('maya-chen');
  });

  it('routes technical context to the supervisor', () => {
    expect(who('api_contract', 'daniel-okafor', '')).toBe('marcus-lee');
    expect(who('operations', 'daniel-okafor', '')).toBe('marcus-lee');
    expect(who('database', 'daniel-okafor', '')).toBe('marcus-lee');
    expect(who('coding_conventions', 'daniel-okafor', '')).toBe('marcus-lee');
    expect(who('state_management', 'daniel-okafor', '')).toBe('marcus-lee');
  });

  it('routes other context to the requested reviewer, else the supervisor', () => {
    expect(who('qa_scenario', 'amara-nwosu', 'daniel-okafor')).toBe('daniel-okafor');
    expect(who('qa_scenario', 'amara-nwosu', '')).toBe('marcus-lee');
    expect(who('known_issue', 'amara-nwosu', 'daniel-okafor')).toBe('daniel-okafor');
  });

  it("routes the Product Manager's own product context to the Product Manager", () => {
    expect(who('business_rule', 'maya-chen', '')).toBe('maya-chen');
    expect(previewReviewer(billDetail, 'scope', 'maya-chen', '')?.reason).toBe('Product Manager reviews product context, their own included');
  });

  it('otherwise never lets someone review their own contribution', () => {
    expect(who('architecture', 'marcus-lee', '')).toBe('maya-chen');
    expect(who('qa_scenario', 'marcus-lee', '')).toBe('maya-chen');
    expect(who('technical_constraint', 'maya-chen', '')).toBe('marcus-lee');
  });

  it('has nothing to preview without a category', () => {
    expect(previewReviewer(billDetail, '', 'daniel-okafor', '')).toBeUndefined();
  });
});
