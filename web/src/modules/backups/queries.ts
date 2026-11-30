import { useQuery } from '../../shared/query/index.ts'
import { getBackups } from './api.ts'
import { isBusy } from './rules.ts'

const POLL_BUSY = 3000

// The places for backups and their state, shared by the list and the page of one place. While a
// backup runs, it is looked at again every few seconds.
export function useBackups() {
  return useQuery({
    queryKey: ['backups'],
    queryFn: getBackups,
    refetchInterval: (query) => (query.state.data?.targets.some(isBusy) ? POLL_BUSY : false),
    refetchIntervalInBackground: true,
  })
}
