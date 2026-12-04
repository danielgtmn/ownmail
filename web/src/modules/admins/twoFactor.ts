import { hrefFor } from '../../shared/routing/index.ts'

// #/admins/two-factor: the signed-in admin's two-factor sign-in.
export const TWO_FACTOR_HREF = hrefFor('admins', 'two-factor')
export const ADMINS_HREF = hrefFor('admins')

// #/admins/notices: whether the signed-in admin gets mails about problems.
export const NOTICES_HREF = hrefFor('admins', 'notices')
