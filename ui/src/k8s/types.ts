// TypeScript shapes of factory.thopus.io/v1beta1 resources, as the Kubernetes API
// returns them. They mirror api/v1beta1/*_types.go; every status field is optional
// because the operator may not have reported yet.

export const GROUP = 'factory.thopus.io'
export const VERSION = 'v1beta1'

export interface ObjectMeta {
  name: string
  namespace?: string
  uid?: string
  resourceVersion?: string
  generation?: number
  creationTimestamp?: string
  deletionTimestamp?: string
  labels?: Record<string, string>
  annotations?: Record<string, string>
  /** What holds it, once it is deleted, until that is done. */
  finalizers?: string[]
  ownerReferences?: { uid: string }[]
}

export interface ListMeta {
  resourceVersion?: string
  continue?: string
}

export interface K8sObject {
  apiVersion?: string
  kind?: string
  metadata: ObjectMeta
}

export interface K8sList<T> {
  apiVersion?: string
  kind?: string
  metadata: ListMeta
  items: T[]
}

/** metav1.Status, returned for errors and in ERROR watch events. */
export interface K8sStatus {
  kind: 'Status'
  status?: 'Success' | 'Failure'
  message?: string
  reason?: string
  code?: number
}

export interface Condition {
  type: string
  status: 'True' | 'False' | 'Unknown'
  reason?: string
  message?: string
  lastTransitionTime?: string
  observedGeneration?: number
}

export interface LocalRef {
  name: string
}

export type UnitType =
  'static-site' | 'service' | 'job' | 'worker' | 'mobile-app' | 'cli' | 'extension' | 'operator' | 'function'
export type UnitPhase = 'Pending' | 'Scaffolding' | 'Ready' | 'Failed'
export type SessionPhase = 'Active' | 'Stale'
export type Actor = 'agent' | 'human'

/** The SPDX id of a license the scaffold can write; the schema's enum (api/v1beta1/shared_types.go). */
export type License =
  | 'MIT'
  | 'Apache-2.0'
  | 'BSD-2-Clause'
  | 'BSD-3-Clause'
  | 'ISC'
  | '0BSD'
  | 'MPL-2.0'
  | 'GPL-2.0-only'
  | 'GPL-3.0-only'
  | 'LGPL-3.0-only'
  | 'AGPL-3.0-only'
  | 'Unlicense'

export interface Project extends K8sObject {
  spec?: {
    displayName?: string
    description?: string
    /** The license its Units are scaffolded with, unless their own spec.license says otherwise. */
    license?: License
    /** How the namespace's Problems lay out their Units when a Problem sets none; monorepo when unset. */
    layout?: Layout
    /** How the person likes solutions built, in plain sentences; a Problem's planner follows them unless it states its own. */
    preferences?: string[]
    /** Whether an agent drafts a template when nothing installed fits (#814); On when unset. */
    templateDrafts?: 'On' | 'Off'
    /** The most all its apps' agent runs may cost in a UTC day, in whole US dollars; no limit when unset (#943). */
    dailyBudgetUSD?: number
    /** Set for a project made in the UI: the operator sets it up, and the condition Started says how far it is. */
    starter?: 'Default'
  }
  status?: {
    /** What its apps' agent runs cost today, while spec.dailyBudgetUSD is set (#943). */
    dailySpend?: NonNullable<Problem['status']>['dailySpend']
    /** The operator that last reconciled the Project, and the chart it was installed with. */
    factory?: { operatorVersion?: string; chartVersion?: string }
    conditions?: Condition[]
  }
}

/** How a Problem's Units are laid out in repositories: one for all, or one each. */
export type Layout = 'monorepo' | 'multirepo'

/** Another Unit a Unit uses; bundles: it ships inside this one's releases. */
export interface UnitUse {
  unit: string
  bundles?: boolean
}

/** When a Unit's CI runs its full check (design.md, Crews and releases, "The full check"). */
export type ChecksMode = 'EveryChange' | 'BeforeRelease'

/** One of a Standard's files in a Unit's repository, at a ref of the Standard. */
export interface StandardFile {
  path: string
  ref: string
  pullRequestURL?: string
  /**
   * For a file behind, what the Standard changed in it from ref to the
   * Standard's ref, as a unified diff, and the repository's lines a take would
   * drop; cut at 4 KiB, and only the first 16 files behind carry it.
   */
  change?: string
}

/** A Unit's status.standardAdoption (api/v1beta1 StandardAdoptionStatus). */
export interface StandardAdoption {
  /** The Standard the pull request brings; empty reads as the one the Unit names. */
  name?: string
  /** The Standard's template ref the pull request brings the files at. */
  ref: string
  /** When CI runs the full check as the pull request renders the files; empty is EveryChange. */
  checks?: ChecksMode
  branch?: string
  commit?: string
  /** Main's head the pull request was planned from; once stopped, the head main's files were last compared at. */
  base?: string
  pullRequest?: number
  pullRequestURL?: string
  /** The Standard's files the pull request writes: the ones main didn't hold as the Standard renders them. */
  paths?: string[]
  /**
   * Why it stopped, or empty while the pull request is open: UpdateClosed when a person closed it,
   * StandardFilesDiffer when it merged and main holds a file the Standard protects with other content.
   */
  stopped?: string
}

/** A Unit's operations: what its deploy target's backups, recovery and alarms are rendered with. */
export interface Operations {
  backups?: {
    /** Days of backups kept; 0 is point-in-time recovery only. */
    retentionDays?: number
    /** An AWS region a copy goes to; empty is none. */
    copyToRegion?: string
  }
  recovery?: {
    /** How much data may be lost, such as 1h. */
    rpo?: string
    /** How long a recovery may take, such as 4h. */
    rto?: string
  }
  alerts?: {
    /** Who the alarms tell; empty is nobody. */
    email?: string
  }
}

export interface Unit extends K8sObject {
  spec: {
    /** The Problem it is part of, which owns it. */
    problemRef: LocalRef
    /** Where its code lives: a repository (its name when unset) and a path in it. */
    place?: { repository?: string; path?: string }
    /** The Connectors, by name, whose settings go into its repository at the scaffold. */
    connectorRefs?: string[]
    /** The other Units it uses. */
    uses?: UnitUse[]
    displayName?: string
    description?: string
    type: UnitType
    gitProviderRef: LocalRef
    /** Picks the four sides below instead; the API server takes one of bundleRef and frameworkRef. */
    bundleRef?: LocalRef
    frameworkRef?: LocalRef
    standardRef?: LocalRef
    computeRef?: LocalRef
    deploymentRef?: LocalRef
    /** When CI runs the full check; the API server defaults it to EveryChange. */
    checks?: ChecksMode
    /** It takes over a repository that already has commits; nothing is scaffolded, and it needs nothing from the catalog. */
    adopt?: boolean
    /** The check of a repository adopted with no Standard: what the agent's workspace runs; make check when unset. */
    checkCommand?: string
    /** The status checks main requires on a repository adopted with no Standard, as patterns; check* when unset. */
    checkContexts?: string[]
    /** Backups, recovery and alerts; any field left out takes its default. */
    operations?: Operations
    /** The DeployTargets each release ships to, in order (docs/plans/done/deploy.md). */
    deploy?: UnitDeploy[]
    /** The license it is scaffolded with, over the Project's; read at the scaffold only (docs/plans/done/license.md). */
    license?: License
  }
  status?: {
    phase?: UnitPhase
    /** The operations infra/operations.ts was last rendered with, every field filled in. */
    operations?: Operations
    /**
     * The pull request that renders infra/operations.ts again from a changed spec.operations: in
     * flight, stopped, or merged (it stays, naming its commit, until the next change).
     */
    operationsUpdate?: {
      /** The block it renders, every field filled in. */
      operations: Operations
      branch?: string
      commit?: string
      pullRequest?: number
      pullRequestURL?: string
      /** Why it stopped without merging, such as UpdateClosed. */
      stopped?: string
      /** The commit on main that holds the block, once merged. */
      mergeCommit?: string
    }
    repositoryURL?: string
    scaffoldedFrom?: string[]
    /** The Domains its system named when it was scaffolded, by name; their refs are in scaffoldedFrom. */
    scaffoldedDomains?: string[]
    /** What spec.bundleRef expanded to: the entries' names. */
    bundle?: { name: string; framework: string; standard?: string; compute?: string; deployment?: string }
    /** The Connectors that went into the scaffold; Applied compares spec.connectorRefs with them. */
    appliedConnectors?: string[]
    /** Its slice of its Problem's open context, on that repository's main: what its agents read. */
    context?: { repository: string; path: string }
    /** The latest CI result on the default branch; only Units with a Standard have it. */
    checks?: CheckStatus
    /** Which ref of its Standard the repository's Standard files are at, and the update in flight. */
    standard?: {
      name: string
      ref: string
      /** When the repository's CI runs the full check, as its Standard files were last rendered; empty is EveryChange. */
      checks?: ChecksMode
      /** The paths of behind. */
      leftOut?: string[]
      /**
       * The Standard's files its updates left out, because the repository changed them in lines the
       * Standard changed too, each with the ref its copy was last brought to and the pull request that
       * last left it out. They wait on a person (StandardUpdated False, FilesBehind).
       */
      behind?: StandardFile[]
      /** The Standard's files a person kept as the repository has them, with the ref kept at. */
      kept?: StandardFile[]
      /** The Standard update in flight, or the last one, stopped. */
      update?: {
        ref: string
        /** The pull request takes the Standard's version at ref of the files behind, as a person answered. */
        take?: boolean
        branch?: string
        commit?: string
        pullRequest?: number
        pullRequestURL?: string
        paths?: string[]
        merged?: string[]
        leftOut?: string[]
        /** Why the update stopped without merging, such as UpdateClosed. */
        stopped?: string
      }
    }
    /**
     * The pull request that brings its Standard's files into a repository it adopted without them
     * (#97). A person merges or closes it; the operator never merges it. Gone once the Standard is
     * recorded in status.standard.
     */
    standardAdoption?: StandardAdoption
    /** The newest release whose runs succeeded: the version an unpinned spec.deploy entry follows. */
    newestRelease?: string
    /** What runs at each of spec.deploy's targets, in its order. */
    deploys?: UnitDeployStatus[]
    /** The accounts of the external Agents its Crews name, and the write access the operator gave, waits on or refused. */
    outsideAccounts?: UnitOutsideAccount[]
    activeSessions?: number
    observedGeneration?: number
    conditions?: Condition[]
  }
}

/** An external Agent's account on a Unit's repository. */
export interface UnitOutsideAccount {
  agent: string
  account: string
  state: 'Given' | 'NotInvited' | 'Refused'
  /** Why it was refused, or waits: AccountIsOperators, AccountInUse, AccountAlreadyWrites, AccountAdministers, AccountNotFound or AccountNotInvited. */
  reason?: string
  message?: string
}

/** One place a Unit's releases ship to. */
export interface UnitDeploy {
  /** The DeployTarget, in the Unit's namespace. */
  target: string
  /** An earlier entry's target: a version ships here only once that entry runs it. */
  after?: string
  /** A pinned release tag; empty follows the newest release. */
  version?: string
  /** The version a person let in, where the target needs approval. */
  approved?: string
}

export type DeployPhase = 'Waiting' | 'Deploying' | 'Deployed' | 'Failed'
export type DeployHealth = 'Healthy' | 'Progressing' | 'Degraded' | 'Unknown'

/** What runs at one of a Unit's targets. */
export interface UnitDeployStatus {
  target: string
  /** The version running there, as its tool last reported. */
  version?: string
  /** The versions that ran there before this one, the last to run first; at most ten. */
  before?: string[]
  /** The version the entry should run: its pin, else the newest release. */
  wantedVersion?: string
  phase: DeployPhase
  /** What the target's tool reports of what runs there. */
  health?: DeployHealth
  /** Where the app, or its release, answers, when the tool knows it. */
  url?: string
  reason?: string
  message?: string
  /** When the phase, reason or wanted version last changed. */
  since?: string
  /** The release's image at the target, host/repository@digest, once copied there (a github target's GHCR, a gitlab target's project registry). */
  image?: string
  /** The bug the operator filed for a degraded or failed deploy of a version, in the Unit's repository. */
  issue?: UnitDeployIssue
}

/** A bug the monitor filed for a deploy entry (api's UnitDeployIssue). */
export interface UnitDeployIssue {
  number: number
  version: string
  state: 'Degraded' | 'Failed'
  url?: string
}

/**
 * A place Units are shipped to: exactly one member says which tool owns
 * it. Its Secret is named, never read: the UI's proxy serves only
 * factory.thopus.io, so no Secret data reaches the browser.
 */
export interface DeployTarget extends K8sObject {
  spec: {
    /**
     * Ships each release as a GitHub release of a repository: owner/name, on
     * github.com or, when url is set (https://host, a GitHub Enterprise
     * Server), on that server, whose registry is units.<host>;
     * tagPrefix before each tag (unset: the Unit's name and "-");
     * latest (default true) whether each release becomes Latest; source, set,
     * commits the app's files at the tag into path (unset: the Unit's
     * name) under its own tagPrefix (unset: the path and "/").
     */
    github?: {
      url?: string
      repository: string
      tagPrefix?: string
      latest?: boolean
      source?: { path?: string; tagPrefix?: string }
    }
    /**
     * Ships each release as a GitLab release of a project: its full path
     * (group/sub/project), on gitlab.com or, when url is set
     * (https://host[:port], a path allowed for an instance under a relative
     * URL root), on that instance; tagPrefix and source as github's, the
     * source committed through the Commits API and the release made of that
     * commit; the files go to the project's generic package registry and the
     * image to its container registry. No latest: GitLab's latest release is
     * the newest (docs/plans/done/gitlab-deploy.md, decision 1).
     */
    gitlab?: {
      url?: string
      project: string
      tagPrefix?: string
      source?: { path?: string; tagPrefix?: string }
    }
    /**
     * Ships each release as one Argo CD Application, in the operator's
     * cluster: namespace (default argocd) and project (default default) are
     * Argo CD's; destination is where the apps run (server defaults to the
     * cluster Argo CD runs in).
     */
    argoCD?: { namespace?: string; project?: string; destination: { namespace: string; server?: string } }
    /**
     * Ships each release as CloudFormation stacks, through the CDK bootstrap's
     * roles, in an AWS region; account, when set, is the twelve-digit account
     * the credential must belong to.
     */
    cloudFormation?: { region: string; account?: string }
    /** Optional only for argoCD, which uses the operator's own ServiceAccount. */
    credentialsSecretRef?: LocalRef
    /** development (the default) or production. */
    tier?: 'development' | 'production'
    /** Required or None; empty is the tier's default. */
    approval?: 'Required' | 'None'
    /** Deploy-time values that differ per place and are not secret. */
    parameters?: Record<string, string>
  }
  status?: {
    /** Ready: whether the target accepts the credential (for argoCD, whether Argo CD and its project are there). */
    conditions?: Condition[]
    /** When the operator last asked the target whether it accepts the credential. */
    checkedTime?: string
  }
}

/** A Kubernetes toleration, as a test environment's local member lists it. */
export interface Toleration {
  key?: string
  operator?: 'Exists' | 'Equal'
  value?: string
  effect?: string
  tolerationSeconds?: number
}

/** One live lease of a test environment, as its provider reports it. */
export interface TestEnvironmentLease {
  /** The provider's name for it: for local, the pod's; for aws, the machine's lease tag. */
  id: string
  /** The Task whose run holds it, or, for a remote machine that runs a CI job, ci/<GitProvider>/<runner id>. */
  holder?: string
  state?: 'Pending' | 'Ready' | 'Failed' | 'Ended'
  since?: string
  /** Why a lease is Pending or Failed. */
  message?: string
  /** What it cost so far, in thousandths of a US dollar; 0 for local. */
  costMilliUSD?: number
}

/**
 * A test package run a deviceFarm environment's lease asked for, over its Git
 * host, with thopus-env test (docs/plans/done/test-environments.md, step 10).
 */
export interface TestEnvironmentTestRun {
  /** The run's ID on the provider: its lease and its request. */
  id: string
  /** The lease whose branch the request is on. */
  lease: string
  /** The Task whose run holds the lease. */
  holder?: string
  /** The Unit on whose repository the lease's branch is. */
  unit?: string
  /** The request commit on the lease's branch, and the run's commit the app and tests were built from. */
  request: string
  commit?: string
  /** The test package's type, such as instrumentation or xctest. */
  type?: string
  /** Pending or Running on the provider, Reported once its result is on the branch, Rejected when nothing ran. */
  state?: 'Pending' | 'Running' | 'Reported' | 'Rejected'
  /** Once there is one: Passed, Warned, Failed, Skipped, Errored, Stopped or Rejected. */
  result?: 'Passed' | 'Warned' | 'Failed' | 'Skipped' | 'Errored' | 'Stopped' | 'Rejected'
  /** The result's one line, such as "passed: 12 passed of 12 tests on 2 devices". */
  outcome?: string
  /** The run on the provider's console. */
  url?: string
  /** What it cost, in thousandths of a US dollar. */
  costMilliUSD?: number
  since?: string
  /** The operator's result commit on the lease's branch. */
  answer?: string
  /** The pull request comment still to post once the holder has a pull request; empty once posted. */
  comment?: string
}

/**
 * A named set of tools the agents' runs and CI lease, such as a browser, an
 * Android emulator or a game engine on a GPU (docs/plans/done/test-environments.md):
 * exactly one provider member, its limits and its CI.
 */
export interface TestEnvironment extends K8sObject {
  spec: {
    /** One line for people and the agents that choose it. */
    description?: string
    /** A pod per lease on the cluster, from image, fenced like an agent sandbox. */
    local?: {
      image: string
      resources?: { requests?: Record<string, string>; limits?: Record<string, string> }
      /** Extended resources the cluster's device plugins name, such as devices.kubevirt.io/kvm. */
      devices?: Record<string, string>
      runtimeClassName?: string
      nodeSelector?: Record<string, string>
      tolerations?: Toleration[]
    }
    /**
     * An EC2 machine per lease in the user's AWS account, from imageId in
     * subnetId; an EC2 Mac (a mac* instanceType) on a dedicated host the
     * operator keeps for mac.keepHostHours (default 24). Only the operator
     * reads the Secret credentialsSecretRef names.
     */
    aws?: {
      region: string
      /** The twelve-digit account the credential must be in. */
      account?: string
      instanceType: string
      mac?: { keepHostHours?: number }
      imageId: string
      subnetId: string
      credentialsSecretRef: LocalRef
    }
    /** AWS Device Farm's real phones, which run the test packages a lease's run asks for. */
    deviceFarm?: {
      projectArn: string
      devicePoolArn: string
      account?: string
      credentialsSecretRef: LocalRef
    }
    /**
     * maxLeases (default 2) at once, each lasting maxLeaseMinutes (default
     * 180) at most, costing budgetUSDPerDay a UTC day at most (required for a
     * remote member).
     */
    limits?: { maxLeases?: number; maxLeaseMinutes?: number; budgetUSDPerDay?: number }
    /**
     * A local member's pool of size (default 0) CI runner pods for jobs that
     * run on env-<name>; an aws member's {} leases a machine for each such job.
     */
    ci?: { size?: number; runnerImage?: string }
  }
  status?: {
    leases?: TestEnvironmentLease[]
    /** What the leases cost on day (UTC, such as 2026-11-06), the ended ones' included. */
    spentToday?: { day: string; milliUSD?: number }
    /** A deviceFarm environment's test runs, the last ones of each lease. */
    testRuns?: TestEnvironmentTestRun[]
    /**
     * Ready: a local member's image is pinned and the project's fence for its
     * pods exists, a remote member's credential is valid; CredentialsValid,
     * for a remote member; CI, for an aws member with a ci block.
     */
    conditions?: Condition[]
  }
}

export interface Session extends K8sObject {
  spec: {
    unitRef: LocalRef
    actor: Actor
    summary?: string
  }
  status?: {
    phase?: SessionPhase
    lastHeartbeat?: string
    openInEditor?: string
  }
}

/** Framework, Compute, Deployment and Connector share one spec; a Framework adds deploysItself. */
export interface CatalogEntry extends K8sObject {
  spec: {
    displayName?: string
    description?: string
    supportedTypes: UnitType[]
    template: { url: string; ref: string; path?: string }
    /** A Framework only: its template is its Unit's deployment, so it takes no Compute or Deployment. */
    deploysItself?: boolean
    /** A Framework only: its template renders infra/operations.ts from a Unit's spec.operations. */
    readsOperations?: boolean
    /** A Framework only: it takes signed requests alone, and its stack makes a role for each Unit in a cluster that uses it. */
    signedCalls?: boolean
  }
}

/** A Connector: a catalog entry that may name the Frameworks whose templates wire its files. */
export interface Connector extends K8sObject {
  spec: CatalogEntry['spec'] & {
    /** The Frameworks, by name, that wire it; a Unit on any other is refused. Unset means no restriction. */
    wiredBy?: string[]
  }
}

/** A Standard: a catalog entry with the coding rules and checks of a Unit. */
export interface Standard extends K8sObject {
  spec: CatalogEntry['spec'] & {
    /** The Frameworks, by name, whose code it can check. */
    supportedFrameworks: string[]
    /** Files agents must not change: a path, or a directory ending in "/". */
    protectedPaths?: string[]
    /**
     * Recurring goals it proposes to the Crews of its Units, each in the
     * shape of a Crew's schedule. None runs: a Crew has one once its own
     * spec.schedules holds a schedule of that name.
     */
    schedules?: CrewSchedule[]
  }
}

/**
 * A Bundle: the four catalog entries a team picked together, which a Unit
 * names instead of the four (docs/plans/done/catalog-bundles.md). It has no status:
 * what it supports is computed from its entries (model/choices.ts).
 */
export interface Bundle extends K8sObject {
  spec: {
    displayName?: string
    description?: string
    frameworkRef: LocalRef
    standardRef?: LocalRef
    computeRef?: LocalRef
    deploymentRef?: LocalRef
  }
}

/**
 * A Domain: what a system is about, a template of Markdown rendered into each
 * of the system's Units once, at their scaffold, under
 * docs/agents/domain/<name>/ (docs/plans/done/domains.md). It supports every
 * Unit type, so it has no supportedTypes, and it has no status.
 */
export interface Domain extends K8sObject {
  spec: {
    displayName?: string
    description?: string
    template: { url: string; ref: string; path?: string }
  }
}

/**
 * Where repositories are created. Its Secret is named, never read: the UI's
 * proxy serves only factory.thopus.io, so no Secret data reaches the browser.
 */
export interface GitProvider extends K8sObject {
  spec: {
    provider?: string
    /** Unset for github.com alone. */
    url?: string
    owner: string
    credentialsSecretRef: LocalRef
    /** Its CI's runners and its package registries: shown as they are, as Settings can't change them (#940). */
    ci?: object
    packages?: object
  }
  status?: {
    /** The login the operator acts as there; empty until the host has answered it. */
    operatorLogin?: string
    /** CredentialsValid: whether the host takes the token; AgentAccess: whether agents can get a credential there; Events; Capabilities. The host has no Ready. */
    conditions?: Condition[]
  }
}

/** What a Chat's room holds (docs/design.md, Chat), in the order the operator makes them. */
export const CHAT_PURPOSES = ['updates', 'general', 'triage', 'specs', 'reviews', 'alerts'] as const
export type ChatPurpose = (typeof CHAT_PURPOSES)[number]

/** The chat app a Chat is on (docs/plans/done/requests-and-chat.md, decision 1). A Chat with no host is on matrix: the CRD defaults it. */
export type ChatHost = 'matrix' | 'slack'

/**
 * A project's conversation with the factory on a chat host, where people follow and steer it: one per
 * namespace. On Matrix, a Space on a homeserver with a room per purpose; on Slack, a private channel per
 * purpose and no Space (the workspace is the Space), its people in spec.slack.people.
 */
export interface Chat extends K8sObject {
  spec: {
    host?: ChatHost
    homeserver?: string
    credentialsSecretRef: LocalRef
    space?: string
    aliasPrefix?: string
    rooms?: Partial<Record<ChatPurpose, string>>
    digestMinutes?: number
    people?: { matrixID: string; user: string; groups?: string[] }[]
    /** What a Chat with host: slack holds of its own; a Matrix Chat has none (the CRD refuses it). */
    slack?: {
      people?: { slackID: string; user: string; groups?: string[] }[]
    }
  }
  status?: {
    homeserver?: string
    bot?: string
    space?: { id: string; alias?: string }
    rooms?: { purpose: ChatPurpose; id: string; alias?: string }[]
    invited?: string[]
    /** People the chat host refused to invite to some rooms (#251); a person is in invited or here, never both. */
    refused?: { id: string; code?: string; rooms?: string[] }[]
    conditions?: Condition[]
  }
}

/** The tools an AlertSource listens to; generic is anything that posts JSON. */
export type AlertTool = 'alertmanager' | 'sentry' | 'generic'

/** A tool whose alerts a project takes: each new alert files one issue in the repository of its part (docs/design.md, Alerts). */
export interface AlertSource extends K8sObject {
  spec: {
    type: AlertTool
    secretRef: LocalRef
    /** What a person writes by hand: Settings has no form for the rest and leaves it as it is. */
    unitLabel?: string
    namespaceLabel?: string
    routes?: { unit: string; namespace?: string; project?: string }[]
    commentInterval?: string
    dailyLimit?: number
  }
  status?: {
    /** Ready, as Receiving, SecretMissing or ReceiverOff. */
    conditions?: Condition[]
    /** Where the tool sends inside the cluster; the address outside is the UI's to know (UI_ALERTS_URL). */
    url?: string
    deliveries?: number
    lastDeliveryTime?: string
    /** Alerts that named no known part, and deliveries that could not be read. */
    unmatched?: { count?: number; lastTime?: string; message?: string }
    unread?: { count?: number; lastTime?: string }
    alerts?: { key: string; unit?: string; name?: string; issue?: number; resolved?: boolean; filedAt?: string }[]
  }
}

/** Plural resource names, as used in API paths. */
export const RESOURCES = {
  projects: 'projects',
  units: 'units',
  sessions: 'sessions',
  frameworks: 'frameworks',
  connectors: 'connectors',
  standards: 'standards',
  computes: 'computes',
  deployments: 'deployments',
  bundles: 'bundles',
  domains: 'domains',
  gitProviders: 'gitproviders',
  deployTargets: 'deploytargets',
  tasks: 'tasks',
  agents: 'agents',
  crews: 'crews',
  problems: 'problems',
  chats: 'chats',
  benchmarks: 'benchmarks',
  scorers: 'scorers',
  testEnvironments: 'testenvironments',
  alertSources: 'alertsources',
} as const

/** API path of a factory.thopus.io resource, in one namespace or across all of them. */
export function resourcePath(plural: string, namespace?: string): string {
  const ns = namespace ? `/namespaces/${encodeURIComponent(namespace)}` : ''
  return `/apis/${GROUP}/${VERSION}${ns}/${plural}`
}

/** The condition of the given type, if the object has reported it. */
export function findCondition(conditions: Condition[] | undefined, type: string): Condition | undefined {
  return conditions?.find((c) => c.type === type)
}

export type TaskPhase =
  | 'Pending'
  | 'Implementing'
  | 'Checking'
  | 'Reviewing'
  | 'Verifying'
  | 'AwaitingApproval'
  | 'Blocked'
  | 'Merged'
  | 'Failed'
  /** A Benchmark's run whose change passed its checks and review: it would have merged, and never does. */
  | 'Approved'

/** One step in a Task's timeline: from `at` on, the Task was in phase and round, for reason. */
export interface TaskTransition {
  at: string
  phase: TaskPhase
  round?: number
  reason?: string
  message?: string
}

/** What a Task keeps of one agent run once it ended: its round, role, cost, tokens and handoff sizes. */
export interface TaskAgentRun {
  round: number
  /** implement, review, verify or plan; omitted when neither thopus-agent nor the sandbox's name said. */
  role?: string
  sandbox?: string
  /** The Agent, harness and model the run ran on, as they were then; omitted for runs from before they were recorded. */
  agent?: string
  /** external for a run outside the cluster, which records no cost. */
  harness?: string
  model?: string
  /** The Agent's approach (default or lean); omitted for a run from before approaches, or one the factory didn't run. */
  approach?: string
  /** When the Task saw the run end. */
  endedAt: string
  /** What the run cost, in thousandths of a US dollar; omitted when the agent didn't say and its model has no price. */
  costMilliUSD?: number
  /** Whether costMilliUSD was worked out from the run's tokens and its model's price, not reported by the agent. */
  costEstimated?: boolean
  tokens?: TokenUsage
  /** The sizes, in tokens, at which the run's sessions handed off to fresh ones. */
  sessionHandoffs?: number[]
  /** What its first main session held before the agent did anything; omitted when the harness said none of it. */
  context?: TaskRunContext
}

/**
 * What an agent run's first main session held before its agent did anything
 * (docs/plans/done/harness-choice.md, decision 6): the first turn is measured, and
 * the harness's own share of it, firstTurnTokens less promptBytes/4, an estimate.
 */
export interface TaskRunContext {
  /** The prompt of the session's first assistant turn: input, cache read and cache write. */
  firstTurnTokens?: number
  /** The size of the prompt thopus-agent wrote to the agent. */
  promptBytes?: number
  /** How many tools and MCP servers the harness offered. */
  tools?: number
  mcpServers?: number
  harnessVersion?: string
}

export interface CheckStatus {
  commit?: string
  /** pending, success, failure or error. */
  state?: string
  url?: string
}

/** Labels on the Tasks a Crew starts: the Crew's name, and the issue number. */
export const LABEL_CREW = 'factory.thopus.io/crew'
export const LABEL_ISSUE = 'factory.thopus.io/issue'

/** Who approves a spec's pull request: a person on the Git host, or the reviewer Agent alone. */
export type SpecApproval = 'Person' | 'Reviewer'

/**
 * A median with its distribution-free 95% interval (docs/plans/done/harness-choice.md,
 * decision 8): below six values (of) the interval is the whole range.
 */
export interface BenchmarkMedian {
  of?: number
  median?: number
  low?: number
  high?: number
}

/** What a variant's runs of one role came to: what they ran on, its first turn, about its overhead, and its tokens. */
export interface BenchmarkRole {
  /** implement, review or verify. */
  role: string
  agent?: string
  harness?: string
  approach?: string
  model?: string
  runs?: number
  firstTurnTokens?: BenchmarkMedian
  /** About how much of the median first turn was the harness's own: an estimate. */
  overheadTokens?: number
  tokens?: BenchmarkMedian
}

/** A share with its 95% Wilson interval, in whole percent. */
export interface BenchmarkRate {
  of?: number
  percent?: number
  low?: number
  high?: number
}

/** Judges finished Tasks against criteria (docs/plans/done/measure-and-improve.md): what Settings reads of it. */
export interface Scorer extends K8sObject {
  spec: { criteria: string[]; judgeRef: LocalRef }
}

/** The same goals from one pinned commit under two or more Agent variants (docs/plans/done/measure-and-improve.md). */
export interface Benchmark extends K8sObject {
  spec: {
    unitRef: LocalRef
    base: string
    goals: { goal?: string; issue?: number }[]
    variants: { name: string; implementerRef: LocalRef; reviewerRef?: LocalRef; verifierRef?: LocalRef }[]
    repetitions?: number
    scorerRefs?: LocalRef[]
    parallel?: number
    budgetUSD: number
  }
  status?: {
    goals?: string[]
    costMilliUSD?: number
    variants?: {
      name: string
      tasks?: number
      finished?: number
      approval?: BenchmarkRate
      meanRounds?: string
      /** Superseded by minutes, and kept. */
      medianMinutes?: number
      /** Superseded by costMilliUSD, and kept. */
      medianCostMilliUSD?: number
      minutes?: BenchmarkMedian
      costMilliUSD?: BenchmarkMedian
      tokens?: BenchmarkMedian
      roles?: BenchmarkRole[]
      criteria?: { scorer: string; criterion: string; rate?: BenchmarkRate; unclear?: number }[]
    }[]
    comparison?: string
    cleaned?: string[]
    conditions?: Condition[]
  }
}

/** A lease of a test environment a Task's run holds: the TestEnvironment, the lease's ID, the run and since when. */
export interface TaskEnvironmentLease {
  name: string
  lease: string
  sandbox: string
  since?: string
}

/** The Agent configuration an agent run ran on. */
export interface RunConfig {
  agent?: string
  harness?: string
  model?: string
  approach?: string
}

/** What a Score Task judges (docs/plans/done/measure-and-improve.md). */
export interface TaskScoreSpec {
  scorerRef: LocalRef
  scorerGeneration: number
  taskRef: LocalRef
  criteria: string[]
  /** The judged Task's implementer's configuration. */
  config?: RunConfig
}

export type ScoreVerdict = 'Pass' | 'Fail' | 'Unclear'

/** A judge's verdict on one criterion, and why. */
export interface ScoreCriterion {
  criterion: string
  verdict: ScoreVerdict
  reason?: string
}

export interface Task extends K8sObject {
  spec: {
    /**
     * Implement (the default), Plan: a planning round of a Problem, Triage: a
     * triager's decision on a proposed issue, Spec: an issue's spec, written
     * in a pull request a person approves, or Score: a Scorer's judge run on
     * another Task's finished change.
     */
    kind?: 'Implement' | 'Plan' | 'Triage' | 'Spec' | 'Score'
    /** Every Task but a Plan Task names its Unit. */
    unitRef?: LocalRef
    /** A Plan Task names its Problem in place of a Unit. */
    problemRef?: LocalRef
    /** Implements the goal, and reviews it when there is no reviewerRef. */
    agentRef: LocalRef
    reviewerRef?: LocalRef
    /** Builds, starts and checks the change once the reviewer approved it, before it merges (phase Verifying). */
    verifierRef?: LocalRef
    /** A Task has either a goal or an issue of its Unit's repository. */
    goal?: string
    issue?: number
    /** The protected paths a gated Task may change. */
    allowedProtectedPaths?: string[]
    /** A Score Task's Scorer, the Task it judges and the criteria, as they were. */
    score?: TaskScoreSpec
    /** A Benchmark's run: which Benchmark, variant, goal (from 0) and repetition, and the base it branches from. */
    benchmark?: { benchmarkRef: LocalRef; variant: string; goal?: number; repetition: number; base: string }
  }
  status?: {
    phase?: TaskPhase
    round?: number
    reviewAttempts?: number
    /** spec.issue's title when the Task last read it, and where the issue is. */
    issueTitle?: string
    issueURL?: string
    /** The issues filed from the reviewer's suggestions on merge, as URLs. */
    followUps?: string[]
    /** A Triage Task's decision, its reason, and what the operator did with it. */
    /** A Score Task's verdicts, one per criterion; a failed run leaves each Unclear. */
    score?: { criteria?: ScoreCriterion[] }
    triage?: {
      decision: 'ready' | 'spec' | 'park' | 'duplicate'
      reason?: string
      criteria?: string[]
      question?: string
      duplicate?: number
      applied?: string
    }
    /** A Spec Task's spec: its file, who approves it, and what the operator did to the issue once it merged. */
    spec?: {
      path: string
      approval?: SpecApproval
      approvedBy?: string
      criteria?: string[]
      applied?: string
    }
    /** The last time a person asked for changes to a plan: its round, the commit it was about and who asked. */
    changesAsked?: { round: number; commit: string; by?: string }
    /** What the Crew's approval rules ask of the change, which rule and why, and who approved it. */
    approval?: {
      require: ApprovalRequirement
      rule?: number
      reason?: string
      commit?: string
      /** Names the rules and the labels the answer came from (model/approvalOutlook.ts). */
      rules?: string
      approvedBy?: string
      approvedInChat?: boolean
      /** The reviewer, and no rule, asked for the person: it called the change high-risk. */
      raisedByReviewer?: boolean
    }
    /** The Standard change the Task waits for while Blocked. */
    standardChange?: {
      issue: number
      issueURL?: string
      paths: string[]
      branch?: string
      count: number
      resumedRound?: number
    }
    branch?: string
    commit?: string
    pullRequest?: number
    pullRequestURL?: string
    /** The merged pull request's size, read once it merged; omitted before, or when it couldn't be read. */
    pullRequestSize?: { additions?: number; deletions?: number; files?: number }
    /** How many of the merged pull request's commits a person wrote; 0 means the factory alone. Omitted when not read. */
    personCommits?: number
    checks?: CheckStatus
    review?: {
      verdict?: string
      summary?: string
      /** Kept while a verifier runs the approved change, for the merge to file. */
      followUps?: { title: string; body?: string; criteria?: string[] }[]
      open?: OpenCriterion[]
    }
    /** The verifier's latest verdict: what it ran and found, and the criteria it left open for a person. */
    verification?: { verdict?: string; summary?: string; commit?: string; open?: OpenCriterion[] }
    summary?: string
    feedback?: string
    /** What the Task's agent runs cost over all rounds, in thousandths of a US dollar. */
    costMilliUSD?: number
    /** The Task's agent runs whose agent didn't report their cost. */
    runsWithoutCost?: number
    /** What the Task's agent runs used, in tokens, over all rounds. */
    tokens?: TokenUsage
    sandbox?: string
    sandboxPod?: string
    /** When an unavailable agent is tried again; Progressing's reason is then AgentUnavailable. */
    agentBackAt?: string
    slotWaitSince?: string
    /**
     * The test environments the current run holds, a lease each, taken before
     * its sandbox and returned when it ends or is suspended.
     */
    environments?: TaskEnvironmentLease[]
    /** The test environments any run of the Task leased, by name. */
    leasedEnvironments?: string[]
    phaseChangedAt?: string
    completedAt?: string
    /** The Task's agent runs as each ended, oldest first; the newest 64. */
    runs?: TaskAgentRun[]
    history?: TaskTransition[]
    conditions?: Condition[]
  }
}

export type AgentHarness = 'claude-code' | 'codex' | 'opencode' | 'gemini-cli' | 'stand-in' | 'external'

/** A spot an external Agent may fill. */
export type ExternalRole = 'implementer' | 'specWriter' | 'triager'

/**
 * An Agent the factory does not run (harness external): its own account on
 * the Git host, the spots it may fill, and the person it is a delegate of.
 */
export interface AgentExternal {
  account: string
  /** The spots of a Crew it may fill, and whether it may plan apps (#962). */
  roles: (ExternalRole | 'planner')[]
  delegateOf: string
  /** How long a claim or a renewal holds its run; the API server defaults it to 60. */
  leaseMinutes?: number
  /** How long past its lease a silent run is given; the API server defaults it to 5. */
  graceMinutes?: number
  /** A person stopped it: it gets no work and no access. */
  stopped?: boolean
  /** The Secret of the one-time code it was last connected with; none for an account of its holder's own (#962). */
  codeSecretRef?: LocalRef
}

/** How an Agent's harness is run for its role (docs/plans/done/harness-choice.md). */
export type AgentApproach = 'default' | 'lean'

export interface Agent extends K8sObject {
  spec: {
    displayName?: string
    description?: string
    /** The sandbox's image; an external Agent has none. */
    image?: string
    /** The agent program; the API server defaults it to claude-code. external: the agent runs outside the cluster. */
    harness?: AgentHarness
    /** The model proxy's upstream the harness calls on the shared key, such as local; empty is the harness's own. */
    upstream?: string
    /** Set exactly when the harness is external. */
    external?: AgentExternal
    /**
     * How the harness is run for its role: default (every tool, setting source and MCP server it finds) or lean (each
     * role only the tools it needs, the project's settings, no MCP server); the API server defaults it to default.
     */
    approach?: AgentApproach
    /** Such as claude-sonnet-5-5; empty means the harness's default. */
    model?: string
    /** The Secret with its model credential: the shared one the model proxy reads, or the Agent's own. */
    credentialsSecretRef?: LocalRef
    maxRounds?: number
    /** How large, in tokens, one agent run may grow before it hands off; the API server fills in its default. */
    sessionTokenLimit?: number
    timeoutMinutes?: number
  }
  status?: {
    /** The image its next run is made with: spec.image, or without one the release's (#941). */
    image?: string
    /** What is known of an external Agent's account: when it was connected, and its last sign on the Git host. */
    external?: {
      account?: string
      /** thopus made the account, and closes it. */
      accountMade?: boolean
      /** The code last taken up, by its Secret, and until when it works while nobody has used it. */
      codeSecret?: string
      codeExpiresAt?: string
      connectedAt?: string
      lastSignAt?: string
    }
    conditions?: Condition[]
  }
}

export type CrewPhase = 'Waiting' | 'Idle' | 'Working' | 'Paused'

/** Who works on a Unit's issues: up to spec.parallel Tasks at a time, lowest ready issue first. */
export interface Crew extends K8sObject {
  spec: {
    unitRef: LocalRef
    displayName?: string
    description?: string
    implementer: LocalRef
    reviewer: LocalRef
    /** Stops picking up new issues; a Task already started runs to its end. */
    paused?: boolean
    /** With paused, also pauses its running Tasks at their next tool boundary; unset, each resumes where it stopped. */
    pauseRuns?: boolean
    /** How many Tasks run at once; the API server fills in its default. */
    parallel?: number
    /** Lets the Crew tag a release once its milestone is done; off, a person tags it. */
    tagReleases?: boolean
    /** Lets the Crew file each release's prepare issue. */
    prepareReleases?: boolean
    /** Copies each release the Crew tags to another repository once its runs succeed. */
    publishReleases?: {
      github: { repository: string; tokenSecretRef: LocalRef }
      tagPrefix?: string
      latest?: boolean
      source?: PublishSource
    }
    /**
     * Sends the issues with a label to other Agents: per role, the first route
     * whose label the issue has and that names an Agent for it decides; with
     * none, the Crew's own Agent takes it.
     */
    routes?: CrewRoute[]
    /** The Agent that triages the proposed issues, one at a time; unset, people triage. */
    triager?: LocalRef
    /** The Agent that writes the specs of the issues labelled status/needs-spec; unset, people write them. */
    specWriter?: LocalRef
    /** Who approves a spec's pull request before it merges; unset means Person. */
    specApproval?: SpecApproval
    /** The Agent that builds, starts and checks each approved change before it merges; unset, the review merges it. */
    verifier?: LocalRef
    /** Recurring goals: when one comes due, the Crew files an issue with its goal and works it. */
    schedules?: CrewSchedule[]
    /** How often its releases go out; an app writes its own on the crews it made. Unset: each once it is done. */
    releaseCadence?: ReleaseCadence
    /**
     * Which changes wait for a person and which merge on CI alone: each changed
     * file takes the first rule that matches it, and the change needs the
     * strictest of what its files need. Unset, the reviewer's approval merges.
     */
    approval?: ApprovalRule[]
    /** The rules other crews had when code of their parts came here: they hold beside the crew's, or its app's. */
    inheritedApproval?: InheritedApproval[]
    /** The most one Task may cost, in whole US dollars; at it, the Task waits. Unset, no limit but its app's. */
    taskBudgetUSD?: number
  }
  status?: {
    phase?: CrewPhase
    /** Names of the Crew's running Tasks, in its namespace. */
    activeTasks?: string[]
    /** Ready issues the Crew can start, in pick-up order. */
    ready?: number[]
    /** Ready issues blocked by open dependencies. */
    waiting?: number[]
    /** The release the Crew tagged last, and how its runs and publishing went. */
    lastRelease?: CrewRelease
    /** The GitHub repository the Crew published to, by GitHub's id: a renamed or replaced one isn't published to. */
    publishTarget?: { repository: string; id: number }
    /** factory.thopus.io/rerun-release value the Crew answered last. */
    rerunRelease?: string
    lastPolled?: string
    observedGeneration?: number
    /** Ready: whether the Crew can pick up issues, and why not; Released: whether its next release went out, and why not. */
    conditions?: Condition[]
    /** Where each of spec.schedules stands. */
    schedules?: CrewScheduleStatus[]
    /** With a cadence of Day or Week: when a release went out by it last, or when it began; the next comes after that. */
    lastCut?: string
    /** When the next one goes out, and which release that is; no release while none holds work. */
    nextCut?: { time: string; release?: string; merged?: number }
    /** The issue the Crew filed, once, on a repository it adopted: write AGENTS.md and say what it found. */
    onboarding?: { issue: number; filed: string }
  }
}

/** The rules a crew had when code of its part went to another part, in a split or a merge. */
export interface InheritedApproval {
  crew: string
  approval: ApprovalRule[]
}

/** What a change needs before it merges: a person's approval, the reviewer's, or CI alone. */
export type ApprovalRequirement = 'Person' | 'Reviewer' | 'None'

/**
 * One rule of a Crew's approval: for the changes whose issue has one of labels
 * and that change more than changedLinesOver lines (either unset is any), it
 * matches the files under paths (unset is every file) and asks require of them.
 */
export interface ApprovalRule {
  paths?: string[]
  labels?: string[]
  changedLinesOver?: number
  require: ApprovalRequirement
}

/** How often releases go out: each once it is done, or daily or weekly at a time (18:00 and Friday unset) in timeZone (UTC unset). */
export interface ReleaseCadence {
  every: 'Release' | 'Day' | 'Week'
  at?: string
  timeZone?: string
  weekday?: string
}

/** One recurring goal of a Crew: a five-field cron expression in timeZone (UTC unset), and what its issue asks for. */
export interface CrewSchedule {
  name: string
  cron: string
  timeZone?: string
  goal: string
}

/** A schedule's next time, and the issue it filed last. */
export interface CrewScheduleStatus {
  name: string
  since: string
  lastFiled?: string
  lastIssue?: number
  next?: string
}

/**
 * The folder of the GitHub repository a release's source goes to; "." is the
 * whole repository. tagPrefix goes before the release's tag in the source's
 * tag; unset, it is path + "/", and nothing for ".".
 */
export interface PublishSource {
  path: string
  tagPrefix?: string
}

/** A Crew route: the issues with the label go to these Agents; a role it leaves out stays with the Crew's. */
export interface CrewRoute {
  /** An issue label, such as kind/docs, matched exactly. */
  label: string
  implementer?: LocalRef
  reviewer?: LocalRef
  /** Verifies the label's issues, even in a Crew without a verifier. */
  verifier?: LocalRef
}

/** An acceptance criterion an approval left open for a person, and why. */
export interface OpenCriterion {
  criterion: string
  why?: string
}

/** A release a Crew tagged. */
export interface CrewRelease {
  tag: string
  commit: string
  time: string
  /** How the CI runs the tag started went. */
  run?: 'Waiting' | 'Running' | 'Succeeded' | 'Failed'
  /** The failed run, else the newest one. */
  runURL?: string
  /** When the operator last re-ran the release's failed runs. */
  rerunTime?: string
  /** The bump issues filed in the Units that bundle this one. */
  bumps?: { unit: string; issueURL?: string }[]
  publish?: {
    state: 'Pending' | 'Publishing' | 'Published' | 'Failed'
    url?: string
    message?: string
    /** The release's source on GitHub, once it is out. */
    source?: { commit: string; tag: string; url?: string; private?: boolean }
  }
  goModule?: {
    state: 'Published' | 'NotGo' | 'Invalid' | 'Failed' | 'Waiting' | 'NotFetchable'
    path?: string
    version?: string
    message?: string
    /** When the Go proxy was last asked about the version. */
    checkedTime?: string
  }
}

export type ProblemPhase = 'HandWritten' | 'Pending' | 'Planning' | 'Applying' | 'Planned' | 'NeedsInput' | 'Failed'

/** A Unit the Problem made, or one spec.releases names, and how its releases go: copied from its Crew. */
export interface ProblemApp {
  unit: string
  /** The Unit's Crew; empty while it has none. */
  crew?: string
  /** On when the Crew tags releases. */
  releases: 'On' | 'Off'
  /** How many issues the Crew works on at once; 0 or unset while it has no Crew. */
  parallel?: number
  /** The GitHub repository, owner/name, the Crew publishes its releases to; empty when it publishes none. */
  publishTo?: string
  /** The Crew's latest release. */
  lastRelease?: {
    tag: string
    /** The release's page on the Git host. */
    url?: string
    time?: string
    /** How the tag's CI runs went. */
    run?: 'Waiting' | 'Running' | 'Succeeded' | 'Failed'
    /** How publishing it went; empty when the Crew publishes none. */
    publishState?: 'Pending' | 'Publishing' | 'Published' | 'Failed'
    /** The published release. */
    publishedURL?: string
    /** How publishing its Go module went, the Crew's goModule.state; empty when the Crew reports none. */
    moduleState?: 'Published' | 'NotGo' | 'Invalid' | 'Failed' | 'Waiting' | 'NotFetchable'
    /** The module path go.mod declares. */
    modulePath?: string
    /** Why the module isn't published, from the Crew. */
    moduleMessage?: string
  }
  /** The release the Crew's next cut ships, under a cadence of Day or Week; unset while none holds work. */
  nextRelease?: {
    tag: string
    /** When the cut is. */
    time: string
    /** The cadence's time zone, an IANA name, to say the time as the person set it. */
    timeZone?: string
    /** How many of its issues a Task merged so far. */
    merged?: number
  }
  /** One plain sentence on how the app's releases go. */
  message?: string
}

/** Why an issue was handed back: no acceptance criteria, merged already, tried as often as a Crew does, its last Task failed, or a person did. */
export type ProblemFailedKind = 'unclear' | 'merged' | 'exhausted' | 'failed' | 'person' | 'byHand'

/** An issue handed back to a person in the repository of a Unit the Problem made, and why. */
export interface ProblemFailedIssue {
  unit: string
  number: number
  title?: string
  url?: string
  kind: ProblemFailedKind
  /** Why, in a sentence, such as the failed Task's message. */
  reason?: string
  /** How many Tasks the issue has had. */
  tries?: number
}

/** A Unit whose releases the person asks for, and the GitHub repository they are published to. */
export interface ProblemRelease {
  /** The Unit, a DNS label. */
  unit: string
  github: {
    /** owner/name */
    repository: string
    /** The Secret in the Problem's namespace with the GitHub token. */
    tokenSecretRef: LocalRef
  }
  tagPrefix?: string
  /** False keeps its releases from taking Latest on a repository other apps publish to. */
  latest?: boolean
  /** The folder its source goes to with each release; unset publishes none. */
  source?: PublishSource
  /** Whether the Problem takes requests from the repository's GitHub issues, and whose; unset takes none. */
  requests?: ProblemRequests
}

/** How a Problem takes requests: Off reads no issue, Ask waits for a person's yes, On lets each through. */
export type ProblemRequestsMode = 'Off' | 'Ask' | 'On'

/** Requests from a releases repository's GitHub issues: an open issue of one of authors, or of a member of teams. */
export interface ProblemRequests {
  /** Unset is Off. */
  mode?: ProblemRequestsMode
  /** GitHub logins. */
  authors?: string[]
  /** GitHub teams, org/slug. */
  teams?: string[]
  /** Ask: the issue numbers a person let through. */
  accepted?: number[]
  /** The issue numbers a person turned down; the Problem says so on each and closes it. */
  declined?: number[]
}

/** A Linear team and the label that makes its items requests. */
export interface ProblemLinearSource {
  /** The team's key, the prefix of its items' keys (ENG in ENG-412). */
  team: string
  label: string
}

/** A Jira Cloud project and the label that makes its items requests. */
export interface ProblemJiraSource {
  /** The https address people open, with no path. */
  site: string
  /** The site's ID at Atlassian. */
  cloudID: string
  /** The project's key, the prefix of its items' keys (SHOP in SHOP-412). */
  project: string
  label: string
  /** How the Problem closes an item, when the site's workflow differs from Jira's defaults. */
  close?: {
    completed?: { status?: string; resolution?: string }
    notPlanned?: { status?: string; resolution?: string }
  }
}

/**
 * A tracker a Problem takes requests from (spec.requestSources): exactly one of
 * linear and jira. A request from it is named <name>:<key>, such as product:ENG-412.
 */
export interface ProblemRequestSource {
  /** A DNS label. */
  name: string
  linear?: ProblemLinearSource
  jira?: ProblemJiraSource
  /** The Secret in the Problem's namespace that only the operator reads. */
  credentialsSecretRef: LocalRef
  /** Unset is Ask, the CRD's default. */
  mode?: ProblemRequestsMode
  /** Ask: the item numbers a person let through (412 for ENG-412). */
  accepted?: number[]
  /** The item numbers a person turned down; the Problem says so on each and closes it. */
  declined?: number[]
}

/** How far a request got: waiting for a person (Ask), for a round, in one, and after. */
export type ProblemRequestStage = 'Waiting' | 'Accepted' | 'Planning' | 'Planned' | 'Skipped' | 'Declined' | 'Released'

/**
 * A GitHub issue, or an item of a spec.requestSources entry, taken as a request,
 * its text as it was when let through, and how far it got. It names either its
 * repository, or its source and key and no repository.
 */
export interface ProblemRequest {
  /** owner/name on github.com, for a GitHub issue; unset for an item of a source. */
  repository?: string
  /** The name of the spec.requestSources entry the item is from. */
  source?: string
  /** The item's key on its tracker, such as ENG-412. */
  key?: string
  /** The issue's number, or the digits of the item's key. */
  number: number
  /** A GitHub login, or the display name of whoever made the item; unset when the tracker names nobody. */
  author?: string
  title: string
  /** Empty while it waits in Ask. */
  body?: string
  url?: string
  stage: ProblemRequestStage
  /** The round that took it; 0 or unset before one did. */
  round?: number
  /** The issues it became, unit#number. */
  issues?: string[]
  /** The release its issues are filed in, such as v0.3.0. */
  release?: string
  /** The round's reason for skipping it. */
  why?: string
  since?: string
}

/** Whether a Problem tends its handed-back work by itself: Off, Ask (decides and asks you) or On (applies). */
export type ProblemAutopilot = 'Off' | 'Ask' | 'On'

/** What a Problem's item is: a failed issue, a Task, Crew or Unit it made, a request from GitHub, a preference the planner learned, the Problem itself, its daily budget spent, or a question the plan went ahead on an assumption for, or a template an agent drafted. */
export type ProblemItemKind =
  'Issue' | 'Task' | 'Crew' | 'Unit' | 'Request' | 'Preference' | 'Reshape' | 'Problem' | 'Question' | 'Template'

/** A preference the planner inferred from what the person accepted, rejected and re-prompted. */
export interface ProblemPreference {
  name: string
  sentence: string
  evidence?: string
  round?: number
  proposedAt?: string
}

/** An item the Problem leaves alone for now, as it may heal by itself, and when it acts if it hasn't. */
export interface ProblemHealing {
  kind: ProblemItemKind
  /** The item's name; unit#number for an issue. */
  name: string
  reason?: string
  /** When the Problem acts if it hasn't healed; unset when it acts only once the item changes. */
  actsAt?: string
}

/** A template agents drafted for a part nothing installed fits, as far as a page shows it. */
export interface ProblemDraft {
  framework: string
  state: 'Drafting' | 'Waiting' | 'Accepted' | 'Declined' | 'Unproven'
  /** The branch of the Problem's repository a person reads it on. */
  branch?: string
  /** The files a yes is to. */
  digest?: string
  /** Its files that other agents follow. */
  guides?: string[]
  /** What no proof can show. */
  forAPerson?: { needs: string; what: string }[]
  /** Why an accepted one isn't installed yet, or none was proven. */
  why?: string
  /** The entry of the list of shared templates it is, unless that one was refused and an agent drafted it (#816). */
  listed?: { template: string; list: string; repository: string; refused?: string }
}

/** An item only the person can decide: the question, what the Problem would do and why. */
export interface ProblemNeedsYou {
  kind: ProblemItemKind
  /** The item's name; unit#number for an issue, owner/name#number for a request. */
  name: string
  question: string
  recommend?: string
  why?: string
  since?: string
}

/**
 * What the plan of a planner outside the cluster would do, as the operator worked it out from the checked plan
 * (#962). Every word in it but `waits` and the facts is that planner's: a stranger's.
 */
export interface ProblemProposal {
  round: number
  /** The Plan Task that waits, which takes the person's word. */
  task: string
  /** The commit that was checked: an approval counts for it alone. */
  commit: string
  /** The plan's whole text on the Git host, at commit. */
  url?: string
  agent: string
  account?: string
  since?: string
  summary?: string
  /** The parts it takes away; never left out. */
  removes?: { unit: string; into: string; why?: string }[]
  parts?: {
    name: string
    change: 'New' | 'Changed'
    type: string
    builtOn?: string
    description?: string
    differs?: string[]
  }[]
  issues?: { n: number; unit: string; title: string; criteria?: string[] }[]
  /** What else applying it does; never left out. */
  effects?: string[]
  choices?: string[]
  questions?: ProblemNeedsYou[]
  context?: ProblemContextItem[]
  /** Why building won't start after the approval, or why nothing of it can be made. */
  waits?: string
  /** How many entries didn't fit, per list. */
  leftOut?: { parts?: number; issues?: number; choices?: number; questions?: number; context?: number }
  /** Set while an approved plan is being applied. */
  mergedAs?: string
}

/** A failed issue a round answered, as the Problem remembers it. */
export interface ProblemTendedIssue {
  unit: string
  number: number
  answer: 'retry' | 'close' | 'wait' | 'ask'
  why?: string
  recommend?: { answer: 'retry' | 'close' | 'wait'; why?: string; clarify?: string }
  tries?: number
  at: string
  round: number
}

/**
 * What a person wants solved. With an idea, in plain words and steered by
 * follow-up prompts, a planner Agent turns it into Units, round by round;
 * without one it is hand-written: its Units are written by hand and no planner runs.
 */
export interface Problem extends K8sObject {
  spec: {
    /** What the app is for and who uses it; it can't change. Unset: hand-written. */
    idea?: string
    displayName?: string
    description?: string
    /** The Domains it is about, rendered into each of its Units at their scaffold. */
    domainRefs?: string[]
    /** The one repository it is made from, that was there already (#994); set when it is made or never, and not with an idea. */
    adopt?: { repository: string; checkCommand?: string; checkContexts?: string[] }
    /** How its Units are laid out in repositories; the Project's, else monorepo, when unset. */
    layout?: Layout
    /** How the person likes it built, in plain sentences, for its planner. */
    preferences?: string[]
    /** Follow-ups, oldest first; only ever appended, the oldest planned ones retired by the write that appends to a full list. */
    prompts?: string[]
    /** How many of the oldest prompts were taken out of prompts once planned; only grows. */
    promptsRetired?: number
    /** Changes a person asks of the open context, which the operator makes; oldest first, at most 20. */
    contextChanges?: ProblemContextChange[]
    /** A person's answer about the template in status.draft: to the files with this digest. */
    templateAnswer?: { digest: string; answer: 'Yes' | 'No' }
    agents?: { planner?: LocalRef; implementer?: LocalRef; reviewer?: LocalRef }
    gitProviderRef?: LocalRef
    /** Whether it tends its handed-back work by itself; unset is the operator's default. */
    autopilot?: ProblemAutopilot
    /** How many issues each Crew the Problem made works on at once; unset is the operator's default. */
    parallel?: number
    /** The Units whose releases are published to GitHub; each entry turns releases on for its Unit's Crew. */
    releases?: ProblemRelease[]
    /** How often its parts' releases go out, for each crew it made; unset: every day at 18:00 UTC. */
    releaseCadence?: ReleaseCadence
    /** Trackers the Problem takes requests from, besides the GitHub issues of a releases repository: a Linear team or a Jira project each. */
    requestSources?: ProblemRequestSource[]
    /** What a Crew it made has where the Crew says nothing itself: the approval rules, and what one Task may cost. */
    crewDefaults?: { approval?: ApprovalRule[]; taskBudgetUSD?: number }
    /** Pauses the Problem and every Crew it made; a Task already started runs to its end. The Paused condition says what still runs. */
    /** The most its agent runs may cost in a UTC day, in US dollars; unset, no daily budget. */
    dailyBudgetUSD?: number
    paused?: boolean
    /** With paused, also pauses running Tasks, its Crews' and its planner's, at their next tool boundary; unset, each resumes where it stopped. */
    pauseRuns?: boolean
  }
  status?: {
    phase?: ProblemPhase
    /** Of spec.adopt: the repository's page, the text of the .thopus.yaml to commit, and the checks proposed for its main. */
    adoption?: { repositoryURL?: string; identity?: string; checkContexts?: string[] }
    /** The Domains it names that exist, by name. */
    domains?: string[]
    /** The mode the Problem runs in, set every reconcile: spec.autopilot, or the operator's default when that is unset. */
    autopilot?: ProblemAutopilot
    /** The round running now or last run; 0 before the first. */
    round?: number
    /** How many of spec.prompts the running or last round took. */
    roundPrompts?: number
    /** How many of spec.prompts the last applied round took; the rest wait for the next round. */
    promptsPlanned?: number
    /** What the planner chose in the last round, in plain words. */
    choices?: string[]
    /** The objects the Problem made, over all rounds. */
    created?: { kind: string; name: string }[]
    /** The issues the Problem filed, over all rounds. */
    issues?: { repository: string; number: number; url?: string; title?: string; round?: number; n?: number }[]
    /** Reviewers' suggestions waiting in the repositories of the Units the Problem made: at most 50, by unit then number. */
    suggestions?: { unit: string; number: number; title?: string; url?: string; criteria?: boolean }[]
    /** How many reviewer suggestions wait in all; can exceed the listed ones. */
    suggestionsWaiting?: number
    /** Issues handed back to a person (status/needs-human) in the repositories of the Units the Problem made: at most 50, by unit then number. */
    failed?: ProblemFailedIssue[]
    /** How many failed issues wait for an answer in all; can exceed the listed ones. */
    failedWaiting?: number
    /** What the Problem made that it leaves alone for now, and when it acts; empty while autopilot is Off. */
    attention?: ProblemHealing[]
    /** What only the person can decide, oldest first, at most 50; empty while autopilot is Off. */
    needsYou?: ProblemNeedsYou[]
    /** The last template agents drafted because nothing installed fit (#814). */
    draft?: ProblemDraft
    /** What the plan that waits for a person would do; unset when none waits. */
    proposal?: ProblemProposal
    /** How many items need the person in all; can exceed the listed ones. */
    needsYouWaiting?: number
    /** What its agent runs cost today, while spec.dailyBudgetUSD is set. */
    dailySpend?: {
      /** The UTC day, YYYY-MM-DD. */
      day: string
      /** When the next day starts, and what waits goes on. */
      resetsAt: string
      costMilliUSD?: number
      /** Runs whose cost isn't known; costMilliUSD leaves them out. */
      runsWithoutCost?: number
      /** How many Tasks wait for the next day or a higher budget. */
      waitingTasks?: number
    }
    /** The preferences the planner proposed and the person said yes to, oldest first. */
    learnedPreferences?: ProblemPreference[]
    /** The preferences the planner proposed that wait for the person's yes or no. */
    preferenceProposals?: ProblemPreference[]
    /** The proposals the person said no to, newest last. */
    refusedPreferences?: ProblemPreference[]
    /** The GitHub issues taken as requests and still open, oldest first, at most 50. */
    requests?: ProblemRequest[]
    /** How many requests are open in all; can exceed the listed ones. */
    requestsWaiting?: number
    /**
     * Per repository, the numbers in its entry's accepted and declined whose
     * issues are closed: they do nothing more, and an answer drops them.
     */
    requestsSettled?: { repository: string; numbers?: number[] }[]
    /** The same per spec.requestSources entry, by its name. */
    requestSourcesSettled?: { source: string; numbers?: number[] }[]
    /** The requests the running or last round took, owner/name#number. */
    roundRequests?: string[]
    /** The failed issues rounds answered, at most 50. */
    tended?: ProblemTendedIssue[]
    /** The last tending round: a round with no new prompt that decides the failed issues. */
    tendRound?: number
    lastTendTime?: string
    /** A line per Unit the Problem made, then one per spec.releases entry naming none it made. */
    apps?: ProblemApp[]
    /** One entry per round, oldest first. */
    history?: {
      round: number
      summary?: string
      choices?: string[]
      /** The reviewers' suggestions a prompt named that the round couldn't answer, in the operator's words. */
      unanswered?: string[]
      costMilliUSD?: number
      /** The round's planner runs whose agent didn't report their cost. */
      runsWithoutCost?: number
      /** What the round's planner runs used, in tokens. */
      tokens?: TokenUsage
      /** Applied, PlannerNeedsInput or RoundFailed; Tended for a tending round that applied. */
      outcome?: 'Applied' | 'PlannerNeedsInput' | 'RoundFailed' | 'Tended'
      /** The planner's question, when the round asked for input. */
      needsInput?: string
    }[]
    /** The open context on its repository's main, as the last round found or left it: each file's form, no text; the first 300 by name. */
    context?: ProblemContextItem[]
    /** How many files the context holds, those not listed too. */
    contextFiles?: number
    /** The commit of main the context was read at: what a change of it names as read. */
    contextCommit?: string
    /** What came of each spec.contextChanges, oldest first. */
    contextChanges?: ProblemContextChangeStatus[]
    /** How many things the context doesn't say yet, those about a Unit too; gaps.md lists them. */
    contextGaps?: number
    /** What the checks on the Units' main saw of it: what fails now first, then what nobody planned, then what works. */
    contextSeen?: ProblemContextSighting[]
    /** How many there are, those not listed too. */
    contextSeenTotal?: number
    /** The Problem's own repository, where every round's plan is kept. */
    repositoryURL?: string
    /** What planning cost over all rounds, in thousandths of a US dollar. */
    costMilliUSD?: number
    /** The planner runs, over all rounds, whose agent didn't report their cost. */
    runsWithoutCost?: number
    /** What the planner runs used, in tokens, over all rounds. */
    tokens?: TokenUsage
    observedGeneration?: number
    /** Planned, and NeedsInput: while True, its message says what the Problem waits for; Requests: whether the issues of the repositories that take requests can be read. */
    conditions?: Condition[]
  }
}

/** A change a person asks of the open context; only the operator makes it. */
export interface ProblemContextChange {
  id: string
  /** The commit of main the person saw the context at. */
  read: string
  /** The changes, in YAML, as plan/changes.yaml says them. */
  text: string
  /** Who sent it, as the client says. */
  by?: string
}

/** The operator's answer to a change of the open context. */
export interface ProblemContextChangeStatus {
  id: string
  state: 'Applied' | 'Refused'
  message?: string
  /** The commit on main that made it. */
  commit?: string
  time: string
}

/** One file of a Problem's open context: its kind (any word), name, links and the Units it names. */
export interface ProblemContextItem {
  kind: string
  name: string
  /** Other context files or Units of the Problem; as says how. */
  links?: {
    to: string
    as?: string
    when?: string
    effect?: string
    verb?: string
    affects?: string
    sign?: string
    standing?: string
  }[]
  units?: string[]
  /** What a typed file is, such as goal, action or rule; unset on a free note. */
  core?: string
  scope?: string
  /** How sure a typed file is: stated, assumed or checked. */
  standing?: string
  /** Where a typed thing or actor comes from, such as computed or outside. */
  origin?: string
  /** The facts a rule rests on. */
  because?: string[]
  /** The files and links (from/word/to) a rule, fact, question or example is on. */
  about?: string[]
  /** What nobody has said yet about it or a link it starts. */
  gaps?: { key: string; text: string }[]
  /** What is wrong in the file. */
  wrong?: string
}

/** One thing the checks on a Unit's main saw: a link that worked (confirmed) or fails now (missing), or something unplanned. */
export interface ProblemContextSighting {
  /** The link, from/word/to; unset for something unplanned. */
  about?: string
  seen: string
  /** Such as ci/ and the Unit. */
  where: string
  at: string
  commit?: string
  /** The CI run's address. */
  run?: string
  id?: string
  say?: string
  near?: string[]
}

/** What agent runs used, in tokens, as the agents reported it; every field is omitted when zero. */
export interface TokenUsage {
  /** Prompt tokens neither read from nor written to the cache. */
  input?: number
  /** Tokens the agents wrote. */
  output?: number
  /** Prompt tokens read from the cache. */
  cacheRead?: number
  /** Prompt tokens written to the cache. */
  cacheWrite?: number
  /** How large the largest agent run got: the prompt of its biggest turn. */
  largestSession?: number
  /** The agent runs whose agent didn't report their tokens; the other fields leave them out. */
  runsWithout?: number
  /** The agent runs that handed their work to a fresh one. */
  sessionHandoffs?: number
}
