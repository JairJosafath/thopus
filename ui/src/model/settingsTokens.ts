// The rights each token needs, and where its host makes one (#940): from docs/guides/github.md,
// deploys.md, aws.md and matrix.md, and hack/seed/seed.sh for a Gitea. When a guide's list changes,
// this one does too.

import { docs as guide } from './versions'

export interface TokenHelp {
  /** What to make, and what it may do. */
  needs: string[]
  /** The host's own page, or the guide where a host has none. */
  links: { label: string; href: string }[]
}

/** The address typed, when it is one to link to; the host's public one when it is empty. */
function site(url: string | undefined, usual: string): string | undefined {
  if (!url?.trim()) return usual || undefined
  try {
    const at = new URL(url.trim())
    if ((at.protocol !== 'https:' && at.protocol !== 'http:') || at.username || at.password) return undefined
    return `${at.origin}${at.pathname.replace(/\/+$/, '')}`
  } catch {
    return undefined
  }
}

const link = (base: string | undefined, path: string, label: string) => (base ? [{ label, href: base + path }] : [])
const NAME = /^[A-Za-z0-9][A-Za-z0-9-]*$/

export function gitToken(provider: string, url?: string): TokenHelp {
  if (provider === 'github')
    return {
      needs: [
        'A classic token of an account that administers the organization, with the rights repo, workflow, write:packages, admin:org and admin:org_hook.',
      ],
      links: link(
        site(url, 'https://github.com'),
        '/settings/tokens/new?description=thopus&scopes=repo,workflow,write:packages,admin:org,admin:org_hook',
        'Make the token on GitHub',
      ),
    }
  if (provider === 'gitlab')
    return {
      needs: [
        'A personal access token with the scopes api and write_registry, of an account that may create projects in the group and is their maintainer.',
        'On gitlab.com the agents’ own tokens need the Premium plan.',
      ],
      links: link(
        site(url, 'https://gitlab.com'),
        '/-/user_settings/personal_access_tokens?name=thopus&scopes=api,write_registry',
        'Make the token on GitLab',
      ),
    }
  return {
    needs: [
      'A token of a site administrator: read and write for admin, issue, organization, package and repository, and read for user.',
    ],
    links: link(site(url, ''), '/user/settings/applications', 'Make the token on this Gitea'),
  }
}

/** The App the agents sign in with, its rights filled in on GitHub's page for a new one. */
export function gitHubApp(owner?: string, url?: string): TokenHelp {
  const org = owner && NAME.test(owner.trim()) ? owner.trim() : undefined
  const query = new URLSearchParams({
    name: `thopus-agents-${org}`,
    description: 'Agents of the thopus factory',
    url: 'https://github.com/JairJosafath/thopus',
    public: 'false',
    webhook_active: 'false',
    contents: 'write',
    pull_requests: 'write',
    issues: 'read',
  })
  return {
    needs: [
      'The agents sign in with a GitHub App: Contents and Pull requests read and write, Issues read, and nothing more. Without it no agent starts there.',
      'Then generate a private key on the App’s page, and install the App on All repositories.',
      ...(org ? [] : ['Fill in the organization above, and the link to make the App stands here.']),
    ],
    links: org
      ? link(
          site(url, 'https://github.com'),
          `/organizations/${org}/settings/apps/new?${query}`,
          `Make the App in ${org}`,
        )
      : [],
  }
}

export function placeToken(place: string, at: { url?: string; path?: string }): TokenHelp {
  if (place === 'github')
    return {
      needs: [
        'A fine-grained token with Contents: read and write on that one repository. The repository needs a first commit.',
      ],
      links: link(
        site(at.url, 'https://github.com'),
        '/settings/personal-access-tokens/new',
        'Make the token on GitHub',
      ),
    }
  if (place === 'gitlab') {
    const project = at.path && /^[\w.-]+(\/[\w.-]+)+$/.test(at.path) ? at.path : undefined
    return {
      needs: ['A project access token with the role Maintainer and the scope api. The project needs a first commit.'],
      links: project
        ? link(site(at.url, 'https://gitlab.com'), `/${project}/-/settings/access_tokens`, 'Make the token on GitLab')
        : [],
    }
  }
  return {
    needs: [
      'An access key of a user whose policy lets it take the roles of the CDK bootstrap and read stacks, and no more. The account and region need that bootstrap first.',
    ],
    links: [
      { label: 'Read the policy and the bootstrap', href: guide('guides/aws.md') },
      { label: 'Make the key in AWS', href: 'https://console.aws.amazon.com/iam/home#/users' },
    ],
  }
}

export const GITHUB_PACKAGES: TokenHelp = {
  needs: [
    'For an app’s image: a classic token with write:packages and read:packages. GitHub’s registry takes no other.',
  ],
  links: [
    {
      label: 'Make it on GitHub',
      href: 'https://github.com/settings/tokens/new?description=thopus+images&scopes=write:packages,read:packages',
    },
  ],
}

export function chatToken(host: string): TokenHelp {
  if (host === 'slack')
    return {
      needs: [
        'A Slack app with Socket Mode on, which gives an app token with connections:write.',
        'Its bot has the scopes groups:write, groups:read, groups:history, chat:write and reactions:write, is subscribed to message.groups, and has token rotation off. Install the app: that gives the bot token.',
      ],
      links: [{ label: 'Make the app on Slack', href: 'https://api.slack.com/apps' }],
    }
  return {
    needs: [
      'An account for the bot on that homeserver, an ordinary one, and its access token. The bot makes the rooms and invites people.',
    ],
    links: [{ label: 'Read about Matrix', href: guide('guides/matrix.md') }],
  }
}
