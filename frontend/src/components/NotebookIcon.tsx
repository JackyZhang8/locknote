import { Folder, FolderOpen } from 'lucide-react';

export function NotebookIcon({ open = false, size = 'compact' }: {
  open?: boolean;
  size?: 'compact' | 'tree';
}) {
  const Icon = open ? FolderOpen : Folder;
  return <Icon aria-hidden="true" className={`shrink-0 text-primary-400 ${size === 'tree' ? 'h-5 w-5' : 'h-4 w-4'}`} />;
}
