const HOST = /^(?=.{1,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/

// The domain an address asks to fill in; anything that isn't a plain domain name is ignored.
export function prefilledDomain(query: URLSearchParams): string | undefined {
  const value = (query.get('domain') ?? '').trim().toLowerCase().replace(/\.$/, '')
  return HOST.test(value) ? value : undefined
}
