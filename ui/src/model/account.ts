// The rules a person reads while choosing a password for the built-in account
// (#934). The UI server holds them (ui/account.mjs); here they only spare a try.

const MIN_PASSWORD = 12

export const passwordHint = `${MIN_PASSWORD} characters or more`

/** What to mend before a new password is sent, or undefined. */
export function passwordProblem(password: string, again: string): string | undefined {
  if ([...password].length < MIN_PASSWORD || !password.trim()) return `Choose a password of ${passwordHint}.`
  if (password !== again) return 'The two passwords are not the same.'
  return undefined
}

/** "today, 13:58", "tomorrow at 01:58" or a date: a moment as Account settings says it. */
export function nearTime(at: string | undefined, now: number): string {
  const t = Date.parse(at ?? '')
  if (Number.isNaN(t)) return ''
  const d = new Date(t)
  const clock = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
  const day = (offset: number) => {
    const other = new Date(now)
    other.setDate(other.getDate() + offset)
    return other.toDateString()
  }
  if (d.toDateString() === day(0)) return `today, ${clock}`
  if (d.toDateString() === day(1)) return `tomorrow, ${clock}`
  if (d.toDateString() === day(-1)) return `yesterday, ${clock}`
  return `${d.toLocaleDateString(undefined, { dateStyle: 'medium' })}, ${clock}`
}
