import { useQuery } from '../../shared/query/index.ts'
import type { AddressSuggestion } from '../../shared/ui/index.ts'
import { listAllAliases, listAllMailboxes } from './api.ts'
import { mailKeys } from './queries.ts'
import { addressSuggestions } from './rules.ts'

// Every mailbox and forwarding address, suggested where mail goes. Suggestions are a help: while they load or
// if they can't be loaded, addresses can still be typed.
export function useAddressSuggestions(): AddressSuggestion[] {
  const mailboxes = useQuery({ queryKey: mailKeys.allMailboxes, queryFn: listAllMailboxes })
  const aliases = useQuery({ queryKey: mailKeys.allAliases, queryFn: listAllAliases })
  return addressSuggestions(mailboxes.data ?? [], aliases.data ?? [])
}
