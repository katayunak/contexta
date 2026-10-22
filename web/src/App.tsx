import { Navigate, Route, Routes } from 'react-router';
import { AppShell } from './components/layout/AppShell';
import { GlobalShell } from './components/layout/GlobalShell';
import { ActivityPage } from './features/activity/ActivityPage';
import { FeatureBranchPage } from './features/branches/FeatureBranchPage';
import { FeatureBranchesPage } from './features/branches/FeatureBranchesPage';
import { CreateProductPage } from './features/catalog/CreateProductPage';
import { ProductCatalogPage } from './features/catalog/ProductCatalogPage';
import { ContributePage } from './features/contribute/ContributePage';
import { ContributionEditorPage } from './features/contribute/ContributionEditorPage';
import { ImportPage } from './features/contribute/ImportPage';
import { ExplorerPage } from './features/explorer/ExplorerPage';
import { DraftPage } from './features/generated/DraftPage';
import { ContextGraphPage } from './features/graph/ContextGraphPage';
import { GuidePage } from './features/guide/GuidePage';
import { ItemDetailPage } from './features/explorer/ItemDetailPage';
import { ImpactPage } from './features/impact/ImpactPage';
import { RoleInstructionsPage } from './features/instructions/RoleInstructionsPage';
import { RolePage } from './features/instructions/RolePage';
import { OverviewPage } from './features/overview/OverviewPage';
import { ReviewDetailPage } from './features/reviews/ReviewDetailPage';
import { ReviewQueuePage } from './features/reviews/ReviewQueuePage';
import { SupervisorPage } from './features/supervisor/SupervisorPage';
import { TeamPage } from './features/team/TeamPage';
import { NotFoundPage } from './pages/NotFoundPage';

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/" element={<Navigate to="/products" replace />} />
      <Route element={<GlobalShell />}>
        <Route path="/products" element={<ProductCatalogPage />} />
        <Route path="/products/new" element={<CreateProductPage />} />
      </Route>
      <Route path="/p/:productId" element={<AppShell />}>
        <Route index element={<Navigate to="overview" replace />} />
        <Route path="overview" element={<OverviewPage />} />
        <Route path="team" element={<TeamPage />} />
        <Route path="explorer" element={<ExplorerPage />} />
        <Route path="graph" element={<ContextGraphPage />} />
        <Route path="items/:itemId" element={<ItemDetailPage />} />
        <Route path="contribute" element={<ContributePage />} />
        <Route path="contribute/new" element={<ContributionEditorPage />} />
        <Route path="contribute/import" element={<ImportPage />} />
        <Route path="contribute/:contributionId" element={<ContributionEditorPage />} />
        <Route path="guide" element={<GuidePage />} />
        <Route path="generated/:draftId" element={<DraftPage />} />
        <Route path="instructions" element={<RoleInstructionsPage />} />
        <Route path="instructions/:roleId" element={<RolePage />} />
        <Route path="reviews" element={<ReviewQueuePage />} />
        <Route path="reviews/:contributionId" element={<ReviewDetailPage />} />
        <Route path="supervisor" element={<SupervisorPage />} />
        <Route path="features" element={<FeatureBranchesPage />} />
        <Route path="features/:featureId" element={<FeatureBranchPage />} />
        <Route path="impact" element={<ImpactPage />} />
        <Route path="activity" element={<ActivityPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  );
}
