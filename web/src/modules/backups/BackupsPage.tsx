import type { ModuleProps } from '../types.ts'
import { BackupsList } from './BackupsList.tsx'
import { NewTargetPage } from './NewTargetPage.tsx'
import { TargetPage } from './TargetPage.tsx'

// #/backups, #/backups/new?for=backup|restore, #/backups/<id>
export function BackupsPage({ segments }: ModuleProps) {
  const [sub] = segments
  if (!sub) return <BackupsList />
  if (sub === 'new') return <NewTargetPage />
  return <TargetPage key={sub} id={sub} />
}
