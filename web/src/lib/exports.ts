import { apiGetText } from '../api/client';
import { useSubmit } from '../api/useSubmit';
import { saveTextFile } from './download';

/** Mirrors internal/export: where each export is served and the file it saves as. */
export const exportFiles = {
  mainContext: (productId: string) => ({
    path: `/api/products/${productId}/exports/main-context.md`,
    name: `${productId}-main-context.md`,
    type: 'text/markdown',
  }),
  role: (productId: string, roleId: string) => ({
    path: `/api/products/${productId}/exports/roles/${encodeURIComponent(roleId)}.md`,
    name: `${productId}-${roleId}-instructions.md`,
    type: 'text/markdown',
  }),
  manifest: (productId: string) => ({
    path: `/api/products/${productId}/exports/manifest.json`,
    name: `${productId}-contexta-manifest.json`,
    type: 'application/json',
  }),
};

export type ExportFile = ReturnType<typeof exportFiles.mainContext>;

/**
 * Fetches exports as the acting person, tracking progress and errors:
 * fetchText for copying, download to save the file. A draft names a
 * specific approved version.
 */
export function useExport() {
  const exporting = useSubmit();
  const fetchText = (file: ExportFile, draft?: string) =>
    exporting.run(() => apiGetText(draft ? `${file.path}?draft=${encodeURIComponent(draft)}` : file.path));
  const download = async (file: ExportFile, draft?: string) => {
    const text = await fetchText(file, draft);
    if (text !== undefined) saveTextFile(file.name, text, file.type);
  };
  return { ...exporting, fetchText, download };
}
