import { useQuery } from '../shared/query/index.ts'
import { uniqueSuggestions, type AddressSuggestion } from '../shared/ui/index.ts'
import { loadSharePeople } from './api.ts'
import { sharePeopleKey } from './queries.ts'

// The people of the organisation, suggested where mail is forwarded. Suggestions are a help: while they load
// or if they can't be loaded, addresses can still be typed.
export function usePeopleSuggestions(): AddressSuggestion[] {
  const people = useQuery({ queryKey: sharePeopleKey, queryFn: loadSharePeople })
  return uniqueSuggestions((people.data ?? []).map((person) => ({
      address: person.address,
      hint: person.display_name,
      name: person.display_name,
    })))
}
