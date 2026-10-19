import { describe, expect, it, vi } from 'vitest';
import { saveTextFile } from './download';

describe('saveTextFile', () => {
  it('downloads the text under the file name and releases the object URL', async () => {
    const blobs: Blob[] = [];
    const createObjectURL = vi.fn((blob: Blob) => {
      blobs.push(blob);
      return 'blob:export';
    });
    const revokeObjectURL = vi.fn();
    vi.stubGlobal('URL', Object.assign(class extends URL {}, { createObjectURL, revokeObjectURL }));
    const clicked: { download: string; href: string; attached: boolean }[] = [];
    vi.spyOn(HTMLElement.prototype, 'click').mockImplementation(function (this: HTMLElement) {
      const link = this as HTMLAnchorElement;
      clicked.push({ download: link.download, href: link.getAttribute('href') ?? '', attached: link.isConnected });
    });

    saveTextFile('bill-main-context.md', '# Bill', 'text/markdown');

    expect(clicked).toEqual([{ download: 'bill-main-context.md', href: 'blob:export', attached: true }]);
    expect(blobs[0]!.type).toBe('text/markdown');
    expect(blobs[0]!.size).toBe('# Bill'.length);
    expect(document.querySelector('a[download]')).toBeNull();
    await vi.waitFor(() => expect(revokeObjectURL).toHaveBeenCalledWith('blob:export'));
  });
});
