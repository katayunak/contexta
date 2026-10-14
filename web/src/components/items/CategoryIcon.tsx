import {
  Boxes,
  Braces,
  Database,
  FlaskConical,
  Gauge,
  Gavel,
  ListChecks,
  ListOrdered,
  Lock,
  MonitorSmartphone,
  PenTool,
  Plug,
  Scale,
  Signpost,
  Target,
  Users,
  type LucideIcon,
} from 'lucide-react';
import type { Category } from '../../api/types';

export const categoryIcon: Record<Category, LucideIcon> = {
  product_goal: Target,
  user_need: Users,
  scope: ListOrdered,
  business_rule: Scale,
  product_decision: Gavel,
  acceptance_criteria: ListChecks,
  ux_design: PenTool,
  client_behavior: MonitorSmartphone,
  architecture: Boxes,
  api_contract: Braces,
  data_model: Database,
  integration: Plug,
  technical_decision: Signpost,
  technical_constraint: Lock,
  operations: Gauge,
  qa_scenario: FlaskConical,
};

export function CategoryIcon({ category, size = 14 }: { category: Category; size?: number }) {
  const Icon = categoryIcon[category] ?? Boxes;
  return <Icon size={size} strokeWidth={2} aria-hidden="true" />;
}
