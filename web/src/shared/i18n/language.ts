import { createContext, useContext } from 'react'
import type { Locale } from './locale.ts'

export type LanguageContext = { locale: Locale; setLocale: (locale: Locale) => void }

export const Language = createContext<LanguageContext>({ locale: 'en', setLocale: () => {} })

/** The language of the interface and the way to change it (LanguageSwitch). */
export function useLanguage(): LanguageContext {
  return useContext(Language)
}
