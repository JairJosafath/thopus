// Profile & sign-in: who the person is here, and signing out.

import { useContext, useState } from 'react'
import { shortName, signInState } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
import { SignInButton } from '../Account'
import { SettingRow, SettingsCard } from '../settings/layout'
import { ActorAvatar, Button } from '../ui/kit'
import { BuiltInRows } from './BuiltIn'

export function Profile({ id, onSignOut }: { id: string; onSignOut: () => Promise<void> }) {
  const session = useContext(SessionContext)
  const [signingOut, setSigningOut] = useState(false)
  const [trouble, setTrouble] = useState<string>()
  const state = signInState(session)

  if (state !== 'in' || !session?.user)
    return (
      <SettingsCard id={id} title="Profile & sign-in">
        {state === 'out' ? (
          <>
            <p className="panel-text">
              You are not signed in. You can read everything; to change something, sign in first.
            </p>
            <div className="settings-form-actions">
              <SignInButton variant="primary" size="s" />
            </div>
          </>
        ) : (
          <p className="panel-text">
            This thopus signs nobody in, so there is no account here. Your preferences below still count, in this
            browser.
          </p>
        )}
      </SettingsCard>
    )

  async function signOut() {
    setSigningOut(true)
    setTrouble(undefined)
    try {
      await onSignOut()
    } catch (err) {
      setTrouble(`Sign-out failed: ${err instanceof Error ? err.message : String(err)}`)
    } finally {
      setSigningOut(false)
    }
  }

  const { name, groups } = session.user
  const builtIn = session.mode === 'account'
  const signOutButton = session.logout ? (
    <Button variant="secondary" size="s" onClick={signOut} disabled={signingOut}>
      {signingOut ? 'Signing out…' : 'Sign out'}
    </Button>
  ) : undefined
  return (
    <SettingsCard id={id} title="Profile & sign-in">
      <div className="settings-person">
        <ActorAvatar actor="human" size={36} />
        <div>
          <p className="settings-person-name">{builtIn ? 'The owner of this thopus' : shortName(name)}</p>
          <p className="setup-step-detail">
            {builtIn ? 'The built-in account. ' : ''}Everything you do here is recorded as{' '}
            <span className="mono">{name}</span>.
          </p>
        </div>
      </div>
      <ul className="setting-rows">
        <SettingRow label="You may">
          {builtIn
            ? `Approve${session.credentials?.length ? ', set keys,' : ''} and change apps and crews. thopus checks each change when you make it.`
            : session.actions
              ? 'Do what your groups allow. thopus checks each change when you make it.'
              : 'Read everything and enter ideas. Other changes are turned off here.'}
        </SettingRow>
        {builtIn ? (
          <BuiltInRows session={session} signOut={signOutButton} />
        ) : (
          <>
            <SettingRow label="Your groups">{groups.length ? groups.join(', ') : 'None'}</SettingRow>
            <SettingRow label="This sign-in" action={signOutButton}>
              In this browser only
            </SettingRow>
          </>
        )}
      </ul>
      {trouble ? (
        <p className="form-error" role="alert">
          {trouble}
        </p>
      ) : null}
    </SettingsCard>
  )
}
