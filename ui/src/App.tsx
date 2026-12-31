// The page: the shell's areas (Decisions, Apps, the operator's Health, Agents &
// models and Cost & performance, Kubernetes in Advanced mode, and About), which
// each role's places open (model/roles.ts), and the object pages, in a drawer over the area or full width, with
// the sources each one watches. Only what is on screen watches the cluster: the
// area, the object open over it, and the work of every project, which the
// sidebar's Decisions count and Search or jump read.

import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import './app.css'
import { Problems } from './components/Problems'
import { MyApps } from './components/MyApps'
import { Shipped } from './components/Shipped'
import { AgentsArea, CostArea, HealthArea } from './components/Operator'
import { PlusIcon } from './components/icons'
import { DecisionsArea } from './components/Decisions'
import { useSession } from './lib/useSession'
import { SignIn } from './components/SignIn'
import { AccountSettings } from './components/AccountSettings'
import { Settings } from './components/Settings'
import { RemovingLine, SetupLine } from './components/settings/SetUp'
import { LIVE_KEYS, useModelKeys } from './components/settings/useModelKeys'
import { Shell } from './components/Shell'
import { KubernetesArea } from './components/Kubernetes'
import { pageHref } from './components/objects/links'
import { plannersOf } from './model/planners'
import { ObjectPage } from './components/objects/ObjectPage'
import { NewProblem, type AppFrom } from './components/problems/NewProblem'
import { Modal } from './components/ui/Modal'
import { TroublesBanner, ReadTroubles, WarningsBanner } from './components/Status'
import { LiveProblemWriter, type ProblemWriter } from './k8s/problems'
import { LiveTaskWriter } from './k8s/tasks'
import { LiveUnitWriter } from './k8s/units'
import { LiveCrewWriter } from './k8s/crews'
import { LiveStandardWriter } from './k8s/standards'
import { HealthSource, type FactoryHealth } from './k8s/health'
import { LIVE_SERVERS } from './k8s/modelServers'
import { LIVE_SETTINGS } from './k8s/settings'
import { signInState } from './k8s/session'
import { withPublicLinks } from './lib/gitLinks'
import { WatchMux } from './k8s/mux'
import {
  emptyFactory,
  emptyStory,
  LiveFactorySource,
  LiveProjectsSource,
  LiveStorySource,
  mergeConnections,
  troublesOf,
  readOf,
  type Api,
  type FactoryData,
  type Snapshot,
  type Source,
  type StoryData,
} from './k8s/sources'
import { GROUP, RESOURCES, VERSION, type Project } from './k8s/types'
import { useDemo } from './lib/demo'
import { hrefFor, RefreshSession, SessionContext, UrlContext, useSource, useUrlState, type UrlState } from './lib/hooks'
import { inNamespace, type Area } from './model/areas'
import { homeOf, isRole, placeLabel } from './model/roles'
import { STORED_KEYS, usePrefs, useStoredSet } from './lib/prefs'
import { paletteActions, paletteItems } from './model/search'
import { titleOf } from './model/describe'
import { factoryVersions } from './model/versions'
import { hasPage } from './model/lifecycle'
import { decisions } from './model/decisions'
import { removingSince } from './model/removing'
import { setupReport } from './model/setup'
import { needOf } from './model/needs'
import { chatOf } from './model/chat'
import { compareText } from './model/order'
import { capitalized, KIND_WORDS, WORDS } from './model/words'
import { Button, ButtonLink } from './components/ui/kit'

/**
 * Where the Kubernetes API is proxied, relative to the page (see server.mjs).
 * All watches of the page share connections through one WatchMux.
 */
const API: Api = { baseUrl: 'k8s', mux: new WatchMux({ url: 'k8s-watch' }) }
/** The Problem writes, through the same proxy: create a Problem, add a prompt to one, pause or resume one. */
const LIVE_WRITER = new LiveProblemWriter(API.baseUrl)
/** With UI actions on: a Unit's scaffold retry, its answer to the Standard's files left out and a Task from a goal. */
const UNIT_WRITER = new LiveUnitWriter(API.baseUrl)
/** With OIDC: a person's approval of a spec or a held change, or the changes they ask of it (#574). */
const TASK_WRITER = new LiveTaskWriter(API.baseUrl)
/** A Crew page's writes, taken only with the UI server's actions on. */
const CREW_WRITER = new LiveCrewWriter(API.baseUrl)
/** With UI actions on: a Standard's ref bump. */
const STANDARD_WRITER = new LiveStandardWriter(API.baseUrl)

/** A source with nothing in it: for a view that is not shown, or no project yet. */
class Idle<T> implements Source<T> {
  private readonly snapshot: Snapshot<T>
  constructor(data: T) {
    this.snapshot = { data, connection: { phase: 'connecting', loaded: false, troubles: [] } }
  }
  subscribe() {
    return () => undefined
  }
  getSnapshot() {
    return this.snapshot
  }
  start() {}
  stop() {}
}
const NO_PROJECTS = new Idle<Project[]>([])
const NO_STORY = new Idle<StoryData>(emptyStory(''))
const NO_FACTORY = new Idle<FactoryData>(emptyFactory())
const NO_HEALTH = new Idle<FactoryHealth | undefined>(undefined)

/** What Shipped reads (#573): the apps, their parts and where they ship, and the work that changed them. */
const SHIPPED_KINDS = [RESOURCES.problems, RESOURCES.tasks, RESOURCES.units, RESOURCES.crews, RESOURCES.deployTargets]

/** Leaves an object's page. */
const NO_PAGE: Partial<UrlState> = { ns: undefined, kind: undefined, name: undefined, full: undefined }

/** The roles' homes, which say how much of Set up is left. */
const HOMES: Area[] = ['decisions', 'problems', 'health']

/** What Set up is worked out from (model/setup.ts), the Git hosts aside: those the page can do without. */
const SETUP_KINDS = [RESOURCES.projects, RESOURCES.agents, RESOURCES.problems, RESOURCES.crews, RESOURCES.tasks]

export default function App() {
  const [url, setUrl] = useUrlState()
  const demo = url.demo
  const { module: demoModule, trouble: demoTrouble } = useDemo(demo)

  const projectsSource = useMemo<Source<Project[]>>(() => {
    if (!demo) return new LiveProjectsSource(API)
    return demoModule ? new demoModule.DemoProjectsSource() : NO_PROJECTS
  }, [demo, demoModule])
  const projects = useSource(projectsSource)
  // Oldest first, so the default is the project the cluster started with.
  const sortedProjects = useMemo(
    () =>
      [...projects.data].sort(
        (a, b) =>
          compareText(a.metadata.creationTimestamp ?? '', b.metadata.creationTimestamp ?? '') ||
          compareText(a.metadata.namespace ?? '', b.metadata.namespace ?? ''),
      ),
    [projects.data],
  )
  // An object page of a kind that has one watches the object's namespace.
  const objectKind = url.kind && url.name && hasPage(url.kind) ? url.kind : undefined
  const namespace = (objectKind ? url.ns : undefined) ?? url.project ?? sortedProjects[0]?.metadata.namespace
  const versions = useMemo(
    () => factoryVersions(sortedProjects, __C4_UI_VERSION__, `${GROUP}/${VERSION}`),
    [sortedProjects],
  )
  // Without an area, the shell opens on the role's home (#567); so does an
  // Overview link (#576). Before a role is chosen, it opens on Decisions while it
  // loads, then stays there if anything waits on a person, else goes to the
  // project's apps (the effect below).
  const prefs = usePrefs()
  const role = isRole(prefs.role) ? prefs.role : undefined
  const advanced = prefs.advanced === 'on'
  const home = role ? homeOf(role) : undefined
  // The state holds no old area: parseUrl and mergeUrl redirect one to its home (#571).
  const area = (url.area ?? home?.area ?? 'decisions') as Area
  const objectPage = Boolean(url.kind && url.name)
  // An object's full page takes the area's place; in the drawer, the area stays behind it.
  const objectFull = objectPage && Boolean(url.full)
  // Apps shows one project; Decisions and the operator's homes every one.
  const factoryView = !objectFull && (area === 'health' || area === 'agents' || area === 'cost')
  const needsView = !objectFull && area === 'decisions'
  const storyView = Boolean(objectKind) || (!objectFull && inNamespace(area))

  // Only the area on screen watches the cluster.
  const storySource = useMemo<Source<StoryData>>(() => {
    if (!namespace || !storyView) return NO_STORY
    if (!demo) return new LiveStorySource(namespace, API)
    return demoModule ? new demoModule.DemoStorySource() : NO_STORY
  }, [namespace, demo, demoModule, storyView])
  // Every area: the sidebar counts what waits on a person, and search finds any Task or Crew.
  const factorySource = useMemo<Source<FactoryData>>(() => {
    if (!demo) return new LiveFactorySource(API)
    return demoModule ? new demoModule.DemoFactorySource() : NO_FACTORY
  }, [demo, demoModule])
  const healthSource = useMemo<Source<FactoryHealth | undefined>>(() => {
    if (!factoryView) return NO_HEALTH
    if (!demo) return new HealthSource()
    return demoModule ? new demoModule.DemoHealthSource() : NO_HEALTH
  }, [demo, demoModule, factoryView])
  const { session, answered: sessionAnswered, onSignOut, refresh: refreshSession } = useSession(demo)
  const factory = useSource(factorySource)
  const health = useSource(healthSource)
  const story = useSource(storySource)
  // Repository, issue and pull request links open at the Git host's public address, when it has one (#121).
  const gitLinks = session?.gitLinks
  const data = useMemo(() => withPublicLinks(story.data, gitLinks), [story.data, gitLinks])
  // What waits on a person in the open project, for its Problem cards: the list Needs you counts (#568).
  const storyDecisions = useMemo(() => decisions(data), [data])
  const factoryData = useMemo(() => withPublicLinks(factory.data, gitLinks), [factory.data, gitLinks])
  // Every decision across projects: Decisions lists them, Search or jump ranks what they are about first
  // for the approver (#575), and the rest count them as needs (#568, #569).
  const factoryDecisions = useMemo(() => decisions(factoryData), [factoryData])
  const needItems = useMemo(() => factoryDecisions.map(needOf), [factoryDecisions])
  // Every list, Problems and Crews included, so a late one can't hide its items;
  // a factory that can't be read goes to the apps rather than waiting on it.
  const factoryRead = factory.connection.settled ?? factory.connection.loaded
  const factoryBroken = factory.connection.troubles.length > 0 || Boolean(demoTrouble)
  // What is missing before a first real app (#933): Settings' Set up lists it, and a line on each home counts it.
  // Reading the keys makes a missing Secret, so only a person signed in, or Settings on screen, asks for them.
  const signedIn = signInState(session) === 'in'
  const wantsKeys = Boolean(session?.credentials?.length) && (signedIn || area === 'settings')
  const keyStore = useMemo(() => {
    if (!wantsKeys) return undefined
    if (!demo) return LIVE_KEYS
    return demoModule ? new demoModule.DemoKeyStore() : undefined
  }, [wantsKeys, demo, demoModule])
  const modelKeys = useModelKeys(keyStore)
  const serverStore = useMemo(() => {
    if (!demo) return LIVE_SERVERS
    return demoModule ? new demoModule.DemoModelServers() : undefined
  }, [demo, demoModule])
  const [noLimit, setNoLimit] = useStoredSet(STORED_KEYS.noLimit)
  const setupTrouble = troublesOf(factory.connection, ...SETUP_KINDS).length > 0
  const keysRead = !keyStore || Boolean(modelKeys.credentials || modelKeys.trouble)
  const gitHostsUnread = troublesOf(factory.connection, RESOURCES.gitProviders).length > 0
  const setupRead =
    sessionAnswered &&
    readOf(factory.connection, ...SETUP_KINDS) &&
    (gitHostsUnread || readOf(factory.connection, RESOURCES.gitProviders))
  const setup = useMemo(
    () =>
      setupRead && keysRead && !setupTrouble
        ? setupReport({
            ...factoryData,
            gitProviders: gitHostsUnread ? undefined : factoryData.gitProviders,
            signIn: signInState(session),
            me: session?.user?.name,
            builtIn: session?.mode === 'account',
            secrets: modelKeys.credentials?.secrets,
            settings: session?.settings,
            noLimit,
            namespace,
          })
        : undefined,
    [
      setupRead,
      keysRead,
      setupTrouble,
      gitHostsUnread,
      factoryData,
      session,
      modelKeys.credentials,
      noLimit,
      namespace,
    ],
  )
  // Until the list is done, it is the first thing a signed-in person sees; so their first area waits for it.
  const setupKnown = sessionAnswered && (!signedIn || Boolean(setup) || setupTrouble || factoryBroken)
  // An object's link without an area picks one too, for behind its drawer.
  // A role's home needs nothing else loaded.
  const pickArea =
    !url.area && setupKnown && (Boolean(home) || (factory.connection.loaded && factoryRead) || factoryBroken)
  const setupFirst = signedIn && Boolean(setup?.left) && !objectPage
  const firstArea = setupFirst ? 'settings' : (home?.area ?? (needItems.length > 0 ? 'decisions' : 'problems'))
  const firstTab = setupFirst ? 'setup' : home?.tab
  useEffect(() => {
    // Once, so the area doesn't change under the person as items come and go.
    if (pickArea) setUrl(firstTab ? { area: firstArea, tab: firstTab } : { area: firstArea }, true)
  }, [pickArea, firstArea, firstTab, setUrl])
  // Demo mode writes into its own fixture; live mode through the proxy.
  const writer: ProblemWriter =
    demoModule && storySource instanceof demoModule.DemoStorySource ? storySource : LIVE_WRITER

  const settingsWriter = useMemo(
    () =>
      demoModule && factorySource instanceof demoModule.DemoFactorySource
        ? new demoModule.DemoSettings(
            factorySource,
            storySource instanceof demoModule.DemoStorySource ? storySource : undefined,
          )
        : LIVE_SETTINGS,
    [demoModule, factorySource, storySource],
  )

  // A Task, as namespace/name, opens its page.
  const openTask = useCallback(
    (task: string) => {
      const [ns, name] = task.split('/')
      if (name) setUrl({ ns, kind: 'Task', name })
    },
    [setUrl],
  )

  // Signed in on the page: back to the page the person came from; the first time, to what is still missing.
  const cameFrom = useRef<UrlState>(undefined)
  useEffect(() => {
    if (url.area !== 'signin') cameFrom.current = url
  }, [url])
  const onSignedIn = useCallback(
    (first: boolean) =>
      setUrl(
        first ? { area: 'settings', tab: 'setup' } : (cameFrom.current ?? { area: undefined, tab: undefined }),
        true,
      ),
    [setUrl],
  )

  const project = data.project
  // The idea owner reads apps, not Problems (#570): My apps is their home and a Problem's page their app page,
  // until Advanced mode shows the Problem's full page.
  const ownerViews = role === 'owner' && !advanced
  const objectTitle =
    ownerViews && url.kind === 'Problem'
      ? `${capitalized(KIND_WORDS.Problem.one)} ${url.name}`
      : `${url.kind} ${url.name}`
  const pageTitle = `${objectPage ? objectTitle : placeLabel(prefs.role, advanced, area, url.tab)}${demo ? ' (demo)' : ''} · thopus`
  useEffect(() => {
    document.title = pageTitle
  }, [pageTitle])
  const shownConnection =
    needsView || area === 'settings' || area === 'account' || area === 'signin'
      ? factory.connection
      : factoryView
        ? demo
          ? factory.connection
          : mergeConnections(factory.connection, health.connection)
        : demo || !storyView
          ? projects.connection
          : mergeConnections(projects.connection, story.connection)
  const connection = demoTrouble
    ? { ...shownConnection, troubles: [...shownConnection.troubles, demoTrouble] }
    : shownConnection
  const noProjects = !demo && projects.connection.loaded && sortedProjects.length === 0

  const switchable = useMemo(
    () =>
      sortedProjects
        .filter((p) => p.metadata.namespace)
        .map((p) => ({ namespace: p.metadata.namespace!, title: titleOf(p) })),
    [sortedProjects],
  )
  const needsCount = factory.connection.loaded && factoryRead ? needItems.length : undefined
  // New problem, in a modal: where the Problems form showed, a namespace with a
  // Project, from the top bar of the project's areas, the Problems area and Search or jump.
  const [problemOpen, setProblemOpen] = useState(false)
  const [appFrom, setAppFrom] = useState<AppFrom>('idea')
  const canCreateProblem = Boolean(namespace && data.project && !removingSince(data.project))
  // A list read before a read failed still says where an app can go.
  const hostsUnread = !data.gitProviders.length && troublesOf(story.connection, RESOURCES.gitProviders).length > 0
  const openNewProblem = useCallback(() => {
    setAppFrom('idea')
    setProblemOpen(true)
  }, [])
  // From an area that reads no project's story: its form opens over the apps.
  const newProblemFromElsewhere = () => {
    setUrl({ area: 'problems', tab: undefined })
    openNewProblem()
  }
  // Search or jump's Actions: New problem in a project's areas, and with actions
  // on, the writes a page offers for what waits on a person (each opens its page).
  // The role's own places, objects and actions rank first (#575).
  const acts = Boolean(session?.actions) && signInState(session) !== 'out'
  const searchItems = useMemo(
    () => [
      ...paletteItems({
        projects: sortedProjects,
        story: storyView ? data : undefined,
        factory: factoryData,
        area,
        advanced,
        role: prefs.role,
        decisions: factoryDecisions,
      }),
      ...paletteActions({
        newProblem: canCreateProblem && inNamespace(area) && namespace ? { namespace } : undefined,
        needs: needItems,
        acts,
        advanced,
        role: prefs.role,
      }),
    ],
    [
      sortedProjects,
      storyView,
      data,
      factoryData,
      area,
      advanced,
      prefs.role,
      factoryDecisions,
      canCreateProblem,
      namespace,
      needItems,
      acts,
    ],
  )
  const searchLoading =
    (!factory.connection.loaded && !factory.connection.troubles.length) ||
    (storyView && Boolean(namespace) && !story.connection.loaded && !story.connection.troubles.length)
  // My apps has its own primary action, New idea: the top bar's would be a second.
  const primaryAction =
    canCreateProblem && inNamespace(area) && !(role === 'owner' && area === 'problems') ? (
      // Secondary and small, as the UX review's R-007 has it: Primary is the view's own decision.
      <Button
        variant="secondary"
        size="s"
        className="topbar-action"
        icon={<PlusIcon size={16} />}
        onClick={openNewProblem}
      >
        <span>{WORDS.newApp}</span>
      </Button>
    ) : undefined

  const banners = (
    <>
      {/* Each panel says the reads behind it that failed; only demo mode's own failure is the page's. */}
      <TroublesBanner troubles={demoTrouble ? [demoTrouble] : []} />
      {/* A deprecation the API server put in a Warning header on a list of the model behind the page (#1618); the health read is not one. */}
      <WarningsBanner
        warnings={[
          ...(projects.connection.warnings ?? []),
          ...(story.connection.warnings ?? []),
          ...(factory.connection.warnings ?? []),
        ]}
      />
      {data.project && removingSince(data.project) && storyView ? <RemovingLine title={titleOf(data.project)} /> : null}
      {!objectFull && HOMES.includes(area) ? <SetupLine report={setup} /> : null}
    </>
  )
  // Without the list of projects there is no project to show.
  const projectsFailed =
    !namespace && projects.connection.troubles.length ? (
      <div className="shell-page">
        <section className="panel">
          <h1 className="panel-title">Projects</h1>
          <ReadTroubles troubles={projects.connection.troubles} />
        </section>
      </div>
    ) : null
  const page = (
    <Shell
      url={url}
      area={area}
      setUrl={setUrl}
      connection={connection}
      namespace={namespace}
      versions={versions}
      projects={switchable}
      needsCount={needsCount}
      banners={banners}
      primaryAction={primaryAction}
      paletteItems={searchItems}
      paletteLoading={searchLoading}
      onNewProject={
        session?.settings ? () => setUrl({ ...NO_PAGE, area: 'settings', tab: 'projects', make: true }) : undefined
      }
      onPaletteCommand={(command) => command === 'new-problem' && openNewProblem()}
      chat={chatOf(factoryData.chats, namespace)}
      chatTroubles={troublesOf(factory.connection, RESOURCES.chats)}
      areas={{
        decisions: (
          <DecisionsArea
            items={factoryDecisions}
            problems={factoryData.problems}
            projects={factoryData.projects}
            selectedKey={url.tab}
            // An optional list read late may still add items.
            loaded={factory.connection.loaded && factoryRead}
            troubles={[...factory.connection.troubles, ...(factory.connection.unread ?? [])]}
            setUrl={setUrl}
            writer={UNIT_WRITER}
            taskWriter={TASK_WRITER}
            problemWriter={writer}
            tasks={factoryData.tasks}
            crews={factoryData.crews}
            // Decisions reads no project's story, so New problem goes to Problems, whose form it opens.
            onNewProblem={
              namespace && factoryData.projects.some((p) => p.metadata.namespace === namespace)
                ? newProblemFromElsewhere
                : undefined
            }
          />
        ),
        problems: noProjects ? (
          <EmptyProjects />
        ) : (
          (projectsFailed ??
          (namespace ? (
            role === 'owner' && url.tab === 'shipped' ? (
              <Shipped
                problems={data.problems}
                units={data.units}
                crews={data.crews}
                tasks={data.tasks}
                deployTargets={data.deployTargets}
                pageHref={(name) => pageHref(namespace, 'Problem', name)!}
                loaded={readOf(story.connection, ...SHIPPED_KINDS)}
                troubles={troublesOf(story.connection, ...SHIPPED_KINDS)}
              />
            ) : role === 'owner' ? (
              <MyApps
                problems={data.problems}
                // The one list Decisions shows and counts (#569): each card names its app's first.
                decisions={factoryDecisions}
                units={data.units}
                tasks={data.tasks}
                canCreate={canCreateProblem}
                onNewIdea={openNewProblem}
                pageHref={(name) => pageHref(namespace, 'Problem', name)!}
                loaded={readOf(story.connection, RESOURCES.problems, RESOURCES.projects)}
                troubles={troublesOf(story.connection, RESOURCES.problems, RESOURCES.projects)}
              />
            ) : (
              <Problems
                problems={data.problems}
                canCreate={canCreateProblem}
                onNewProblem={openNewProblem}
                agents={data.agents}
                pageHref={(name) => pageHref(namespace, 'Problem', name)!}
                decisions={storyDecisions}
                loaded={readOf(story.connection, RESOURCES.problems, RESOURCES.projects)}
                troubles={troublesOf(story.connection, RESOURCES.problems, RESOURCES.projects)}
              />
            )
          ) : (
            <div className="placeholder" role="status">
              Loading the projects…
            </div>
          )))
        ),
        kubernetes: noProjects ? (
          <EmptyProjects />
        ) : (
          (projectsFailed ??
          (namespace ? (
            <KubernetesArea
              title={project ? titleOf(project) : namespace}
              data={data}
              loaded={story.connection.loaded}
              troubles={story.connection.troubles}
            />
          ) : (
            <div className="placeholder" role="status">
              Loading the projects…
            </div>
          )))
        ),
        health: (
          <HealthArea
            data={factoryData}
            connection={factory.connection}
            health={health.data}
            healthLoaded={health.connection.loaded}
            healthTroubles={health.connection.troubles}
            onSelectTask={openTask}
            pageHref={pageHref}
            advanced={advanced}
          />
        ),
        agents: (
          <AgentsArea
            data={factoryData}
            connection={factory.connection}
            onSelectTask={openTask}
            pageHref={pageHref}
            advanced={advanced}
          />
        ),
        cost: (
          <CostArea
            data={factoryData}
            connection={factory.connection}
            onSelectTask={openTask}
            pageHref={pageHref}
            advanced={advanced}
          />
        ),
        settings: (
          <Settings
            tab={url.tab}
            data={factoryData}
            connection={factory.connection}
            pageHref={pageHref}
            setup={setup}
            setupTrouble={setupTrouble}
            keys={modelKeys}
            serverStore={serverStore}
            writer={settingsWriter}
            problemWriter={writer}
            onNewIdea={newProblemFromElsewhere}
            onNoLimit={(project) => setNoLimit(project, true)}
            // The new project is the open one from here on; the demo's story has only its own.
            onMade={(project) => setUrl(demo ? { make: undefined } : { make: undefined, project }, true)}
          />
        ),
        account: (
          <AccountSettings
            tab={url.tab}
            make={url.make}
            onMake={() => setUrl({ make: undefined }, true)}
            data={factoryData}
            connection={factory.connection}
            pageHref={pageHref}
            writer={settingsWriter}
            onSignOut={onSignOut}
          />
        ),
        signin: <SignIn answered={sessionAnswered} onSignedIn={onSignedIn} />,
      }}
      objectPage={
        objectKind && url.name ? (
          <ObjectPage
            kind={objectKind}
            name={url.name}
            data={data}
            connection={story.connection}
            writer={writer}
            unitWriter={UNIT_WRITER}
            crewWriter={CREW_WRITER}
            standardWriter={STANDARD_WRITER}
            settingsWriter={settingsWriter}
            taskWriter={TASK_WRITER}
            appPage={ownerViews}
            decisions={factoryDecisions}
          />
        ) : undefined
      }
    />
  )
  const urlContext = useMemo(() => [url, setUrl] as const, [url, setUrl])
  return (
    <SessionContext.Provider value={session}>
      <RefreshSession.Provider value={refreshSession}>
        <UrlContext.Provider value={urlContext as [typeof url, typeof setUrl]}>
          {page}
          {namespace ? (
            <Modal
              open={problemOpen && canCreateProblem}
              onClose={() => setProblemOpen(false)}
              title={appFrom === 'idea' ? 'Describe an app' : 'Use a repository you have'}
              description={
                appFrom === 'idea'
                  ? 'A planner agent turns it into parts, crews and issues, round by round.'
                  : 'Agents work on its issues in pull requests, and you approve the changes.'
              }
              size="wide"
            >
              <NewProblem
                key={namespace}
                namespace={namespace}
                problems={data.problems}
                from={appFrom}
                onFrom={setAppFrom}
                onClose={() => setProblemOpen(false)}
                taken={data.problems.map((b) => b.metadata.name)}
                writer={writer}
                hosts={hostsUnread ? undefined : data.gitProviders}
                hostsLoading={!readOf(story.connection, RESOURCES.gitProviders)}
                planners={
                  readOf(story.connection, RESOURCES.agents) && !troublesOf(story.connection, RESOURCES.agents).length
                    ? plannersOf(data.agents, namespace, session?.user?.name)
                    : undefined
                }
                bare
              />
            </Modal>
          ) : null}
        </UrlContext.Provider>
      </RefreshSession.Provider>
    </SessionContext.Provider>
  )
}

function EmptyProjects() {
  return (
    <div className="empty">
      <h1>No projects yet</h1>
      <p>
        A project is the whole story of a piece of software: who uses it, what it is made of, and who is working on it.
        When one is added, it shows up here by itself.
      </p>
      <p>
        <ButtonLink variant="primary" href={hrefFor({ area: 'settings', tab: 'setup' })}>
          See what is missing
        </ButtonLink>
      </p>
    </div>
  )
}
