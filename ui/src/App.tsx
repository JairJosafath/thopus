// The page: the shell's eight areas (Needs you, Overview, Loop, Problems, Story,
// Work, Factory and About) and the object pages, in a drawer over the area or full width, with
// the sources each one watches. Only what is on screen watches the cluster: the
// area, the object open over it, and the work of every project, which the
// sidebar's Needs you count and Search or jump read.

import { useCallback, useEffect, useMemo, useState } from 'react'
import './app.css'
import { Problems } from './components/Problems'
import { ProblemList } from './components/ProblemList'
import { StoryLine } from './components/StoryLine'
import { FactoryPage } from './components/Factory'
import { PlusIcon } from './components/icons'
import { LoopArea } from './components/Loop'
import { NeedsArea } from './components/Needs'
import { OverviewArea } from './components/Overview'
import { FactoryArea, Shell } from './components/Shell'
import { pageHref } from './components/objects/links'
import { ObjectPage } from './components/objects/ObjectPage'
import { NewProblem } from './components/problems/NewProblem'
import { Modal } from './components/ui/Modal'
import { TroublesBanner, ReadTroubles, WarningsBanner } from './components/Status'
import { PanelState } from './components/PanelState'
import { PanelToggle, SessionsPanel, StoryWorkspace } from './components/Panels'
import { LiveProblemWriter, type ProblemWriter } from './k8s/problems'
import { LiveUnitWriter } from './k8s/units'
import { LiveCrewWriter } from './k8s/crews'
import { LiveStandardWriter } from './k8s/standards'
import { HealthSource, type FactoryHealth } from './k8s/health'
import { fetchSession, signOut, type UiSession } from './k8s/session'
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
import { RefreshSession, SessionContext, UrlContext, useSource, useUrlState } from './lib/hooks'
import { STORED_KEYS, useStoredFlag } from './lib/prefs'
import { areaLabel, inNamespace } from './model/areas'
import { paletteActions, paletteItems } from './model/search'
import { titleOf } from './model/describe'
import { factoryVersions } from './model/versions'
import { hasPage } from './model/lifecycle'
import { activeCrewTasks } from './model/crews'
import { needs } from './model/needs'
import { projectNeeds } from './model/overview'
import { chatOf } from './model/chat'
import { problemGroups, unitCards, workingNow } from './model/units'
import { compareText } from './model/order'
import { Button } from './components/ui/kit'

/**
 * Where the Kubernetes API is proxied, relative to the page (see server.mjs).
 * All watches of the page share connections through one WatchMux.
 */
const API: Api = { baseUrl: 'k8s', mux: new WatchMux({ url: 'k8s-watch' }) }
/** The Problem writes, through the same proxy: create a Problem, add a prompt to one, pause or resume one. */
const LIVE_WRITER = new LiveProblemWriter(API.baseUrl)
/** With UI actions on: a Unit's scaffold retry, its answer to the Standard's files left out and a Task from a goal. */
const UNIT_WRITER = new LiveUnitWriter(API.baseUrl)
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

/** The kinds the Story's list reads, and those of who is working, by their plurals. */
const LIST_KINDS = [RESOURCES.projects, RESOURCES.problems, RESOURCES.units]
const WORKING_KINDS = [RESOURCES.units, RESOURCES.sessions, RESOURCES.crews, RESOURCES.tasks, RESOURCES.agents]

/** The kinds the Loop area's stages read. */
const LOOP_KINDS = [RESOURCES.problems, RESOURCES.tasks, RESOURCES.units, RESOURCES.crews]
/** The kinds the Overview reads: the loop's, and the Agents it counts. */
const OVERVIEW_KINDS = [...LOOP_KINDS, RESOURCES.agents]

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
  // Without an area, the shell opens on Needs you while it loads, then stays
  // there if anything waits on a person, else goes to the project's Overview
  // (the effect below; docs/plans/done/ui-overhaul.md, wave 5).
  const area = url.area ?? 'needs'
  const objectPage = Boolean(url.kind && url.name)
  // An object's full page takes the area's place; in the drawer, the area stays behind it.
  const objectFull = objectPage && Boolean(url.full)
  // Overview, Story, Problems and Loop show one project; Needs you, Work and Factory every one.
  const factoryView = !objectFull && (area === 'work' || area === 'factory')
  // The Overview also reads the factory's health, for the agent slots.
  const overviewView = !objectFull && area === 'overview'
  const needsView = !objectFull && area === 'needs'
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
    if (!factoryView && !overviewView) return NO_HEALTH
    if (!demo) return new HealthSource()
    return demoModule ? new demoModule.DemoHealthSource() : NO_HEALTH
  }, [demo, demoModule, factoryView, overviewView])
  const { session, onSignOut, refresh: refreshSession } = useSession(demo)
  const factory = useSource(factorySource)
  const health = useSource(healthSource)
  const story = useSource(storySource)
  // Repository, issue and pull request links open at the Git host's public address, when it has one (#121).
  const gitLinks = session?.gitLinks
  const data = useMemo(() => withPublicLinks(story.data, gitLinks), [story.data, gitLinks])
  const factoryData = useMemo(() => withPublicLinks(factory.data, gitLinks), [factory.data, gitLinks])
  const needItems = useMemo(() => needs(factoryData), [factoryData])
  // Every list, Problems and Crews included, so a late one can't hide its items;
  // a factory that can't be read goes to the Overview rather than waiting on it.
  const factoryRead = factory.connection.settled ?? factory.connection.loaded
  const factoryBroken = factory.connection.troubles.length > 0 || Boolean(demoTrouble)
  // An object's link without an area picks one too, for behind its drawer.
  const pickArea = !url.area && ((factory.connection.loaded && factoryRead) || factoryBroken)
  const firstArea = needItems.length > 0 ? 'needs' : 'overview'
  useEffect(() => {
    // Once, so the area doesn't change under the person as items come and go.
    if (pickArea) setUrl({ area: firstArea }, true)
  }, [pickArea, firstArea, setUrl])
  // Demo mode writes into its own fixture; live mode through the proxy.
  const writer: ProblemWriter =
    demoModule && storySource instanceof demoModule.DemoStorySource ? storySource : LIVE_WRITER

  // A Task, as namespace/name, opens its page.
  const openTask = useCallback(
    (task: string) => {
      const [ns, name] = task.split('/')
      if (name) setUrl({ ns, kind: 'Task', name })
    },
    [setUrl],
  )

  const groups = useMemo(() => problemGroups(data), [data])
  // The Story's side panel (who's working), remembered in this browser.
  const [panelOpen, setPanelOpen] = useStoredFlag(STORED_KEYS.storyPanel, true)
  const listHref = useMemo(
    () => (namespace ? (kind: string, name: string) => pageHref(namespace, kind, name) : undefined),
    [namespace],
  )

  const sessionUnits = useMemo(() => unitCards(data), [data])

  const crewTasks = useMemo(
    () =>
      activeCrewTasks(
        data.crews,
        data.tasks,
        data.agents,
        sessionUnits.map((c) => c.name),
      ),
    [data, sessionUnits],
  )

  const project = data.project
  const pageTitle = `${objectPage ? `${url.kind} ${url.name}` : areaLabel(area)}${demo ? ' (demo)' : ''} · thopus`
  useEffect(() => {
    document.title = pageTitle
  }, [pageTitle])
  const shownConnection = needsView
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
  const canCreateProblem = Boolean(namespace && data.project)
  const openNewProblem = useCallback(() => setProblemOpen(true), [])
  // Search or jump's Actions: New problem in a project's areas, and with actions
  // on, the writes a page offers for what waits on a person (each opens its page).
  const acts = Boolean(session?.actions) && !(session?.mode === 'oidc' && !session.user)
  const searchItems = useMemo(
    () => [
      ...paletteItems({
        projects: sortedProjects,
        story: storyView ? data : undefined,
        factory: factoryData,
        area,
      }),
      ...paletteActions({
        newProblem: canCreateProblem && inNamespace(area) && namespace ? { namespace } : undefined,
        needs: needItems,
        acts,
      }),
    ],
    [sortedProjects, storyView, data, factoryData, area, canCreateProblem, namespace, needItems, acts],
  )
  const searchLoading =
    (!factory.connection.loaded && !factory.connection.troubles.length) ||
    (storyView && Boolean(namespace) && !story.connection.loaded && !story.connection.troubles.length)
  const primaryAction =
    canCreateProblem && inNamespace(area) ? (
      // Secondary and small, as the UX review's R-007 has it: Primary is the view's own decision.
      <Button
        variant="secondary"
        size="s"
        className="topbar-action"
        icon={<PlusIcon size={16} />}
        onClick={openNewProblem}
      >
        <span>New problem</span>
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
    </>
  )
  // Every list read or failed: a failed one doesn't hold up the rest of the story.
  const storyRead = story.connection.settled ?? story.connection.loaded
  // The failed reads behind a Story panel.
  const storyTroubles = (...resources: string[]) => troublesOf(story.connection, ...resources)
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
  const storyBody = noProjects ? (
    <EmptyProjects />
  ) : (
    <>
      <ProjectHeader data={data} namespace={namespace} loaded={storyRead} />
      {storyRead ? <StoryLine data={data} /> : null}
      <div className="tabs story-bar">
        <div className="tabs-tools">
          <PanelToggle open={panelOpen} onToggle={setPanelOpen} />
        </div>
      </div>

      <StoryWorkspace
        open={panelOpen}
        stage={
          <section className="stage" aria-label="Problems and their units">
            <div className="view-head">
              <h2 className="view-title">Problems and their units</h2>
              <p className="view-caption">
                Each problem is something to solve; its units are the applications that solve it, each with its own
                place in Git, started from templates. Open a problem or a unit for its page.
              </p>
            </div>
            <PanelState
              loaded={readOf(story.connection, ...LIST_KINDS)}
              troubles={storyTroubles(...LIST_KINDS)}
              empty={groups.length === 0}
              loading="Loading the story…"
              emptyText="This project has no problems yet. They appear here as soon as they are added."
            >
              <ProblemList groups={groups} pageHref={listHref} />
            </PanelState>
          </section>
        }
        side={
          <SessionsPanel
            units={sessionUnits}
            tasks={crewTasks}
            scope={project ? titleOf(project) : 'this project'}
            loaded={readOf(story.connection, ...WORKING_KINDS)}
            troubles={storyTroubles(...WORKING_KINDS)}
          />
        }
      />
    </>
  )
  const page = (
    <Shell
      url={url}
      area={area}
      setUrl={setUrl}
      connection={connection}
      namespace={namespace}
      versions={versions}
      onSignOut={onSignOut}
      projects={switchable}
      needsCount={needsCount}
      banners={banners}
      primaryAction={primaryAction}
      paletteItems={searchItems}
      paletteLoading={searchLoading}
      onPaletteCommand={(command) => command === 'new-problem' && openNewProblem()}
      chat={chatOf(factoryData.chats, namespace)}
      chatTroubles={troublesOf(factory.connection, RESOURCES.chats)}
      areas={{
        needs: (
          <NeedsArea
            items={needItems}
            projects={factoryData.projects}
            // An optional list read late may still add items.
            loaded={factory.connection.loaded && factoryRead}
            troubles={[...factory.connection.troubles, ...(factory.connection.unread ?? [])]}
            setUrl={setUrl}
            writer={UNIT_WRITER}
            tasks={factoryData.tasks}
            crews={factoryData.crews}
            // Needs you reads no project's story, so New problem goes to Problems, whose form it opens.
            onNewProblem={
              namespace && factoryData.projects.some((p) => p.metadata.namespace === namespace)
                ? () => {
                    setUrl({ area: 'problems' })
                    openNewProblem()
                  }
                : undefined
            }
          />
        ),
        overview: noProjects ? (
          <EmptyProjects />
        ) : (
          (projectsFailed ??
          (namespace ? (
            <OverviewArea
              title={project ? titleOf(project) : namespace}
              namespace={namespace}
              data={data}
              needs={projectNeeds(needItems, namespace)}
              needsLoaded={needsCount !== undefined}
              allTasks={factoryData.tasks}
              health={health.data}
              loaded={readOf(story.connection, ...OVERVIEW_KINDS)}
              troubles={troublesOf(story.connection, ...OVERVIEW_KINDS)}
              setUrl={setUrl}
            />
          ) : (
            <div className="placeholder" role="status">
              Loading the projects…
            </div>
          )))
        ),
        loop: noProjects ? (
          <EmptyProjects />
        ) : (
          (projectsFailed ??
          (namespace ? (
            <LoopArea
              data={data}
              title={project ? titleOf(project) : namespace}
              loaded={readOf(story.connection, ...LOOP_KINDS)}
              troubles={troublesOf(story.connection, ...LOOP_KINDS)}
              setUrl={setUrl}
            />
          ) : (
            <div className="placeholder" role="status">
              Loading the projects…
            </div>
          )))
        ),
        problems: noProjects ? (
          <EmptyProjects />
        ) : (
          (projectsFailed ??
          (namespace ? (
            <Problems
              problems={data.problems}
              canCreate={Boolean(data.project)}
              onNewProblem={openNewProblem}
              agents={data.agents}
              pageHref={(name) => pageHref(namespace, 'Problem', name)!}
              loaded={readOf(story.connection, RESOURCES.problems, RESOURCES.projects)}
              troubles={troublesOf(story.connection, RESOURCES.problems, RESOURCES.projects)}
            />
          ) : (
            <div className="placeholder" role="status">
              Loading the projects…
            </div>
          )))
        ),
        story: projectsFailed ?? storyBody,
        work: (
          <FactoryPage
            data={factoryData}
            connection={factory.connection}
            health={health.data}
            healthLoaded={health.connection.loaded}
            onSelectTask={openTask}
            pageHref={pageHref}
          />
        ),
        factory: (
          <FactoryArea
            data={factoryData}
            connection={factory.connection}
            health={health.data}
            healthLoaded={health.connection.loaded}
            healthTroubles={health.connection.troubles}
            onSelectTask={openTask}
          />
        ),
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
              title="Describe an app"
              description="A planner agent turns it into units, crews and issues, round by round."
              size="wide"
            >
              <NewProblem
                key={namespace}
                namespace={namespace}
                taken={data.problems.map((b) => b.metadata.name)}
                writer={writer}
                bare
              />
            </Modal>
          ) : null}
        </UrlContext.Provider>
      </RefreshSession.Provider>
    </SessionContext.Provider>
  )
}

/**
 * The UI server's session answer (none in demo mode), asked when the page
 * opens and again on refresh, such as after a write refused with 401; and a
 * sign-out. Without an answer the page shows no account.
 */
function useSession(demo: boolean): {
  session: UiSession | undefined
  onSignOut: () => Promise<void>
  refresh: () => void
} {
  const [session, setSession] = useState<UiSession>()
  const [asked, setAsked] = useState(0)
  useEffect(() => {
    if (demo) return
    let live = true
    fetchSession().then(
      (answer) => live && setSession(answer),
      () => live && setSession(undefined),
    )
    return () => {
      live = false
    }
  }, [demo, asked])
  const refresh = useCallback(() => setAsked((n) => n + 1), [])
  const onSignOut = useCallback(async () => {
    if (!session?.logout) return
    await signOut(session.logout)
    setSession({ ...session, user: null })
  }, [session])
  return { session: demo ? undefined : session, onSignOut, refresh }
}

function ProjectHeader({ data, namespace, loaded }: { data: StoryData; namespace?: string; loaded: boolean }) {
  const project = data.project
  const ready = data.units.filter((c) => c.status?.phase === 'Ready').length
  const active = workingNow(data)
  return (
    <section className="hero hero-compact">
      <div className="hero-main">
        <div className="eyebrow">Project{namespace ? ` · ${namespace}` : ''}</div>
        <h1 className="hero-title">{project ? titleOf(project) : (namespace ?? 'Loading…')}</h1>
        {project?.spec?.description ? <p className="hero-desc">{project.spec.description}</p> : null}
      </div>
      <dl className="stats">
        <div className="stat">
          <dt>Problems</dt>
          <dd>{loaded ? data.problems.length : '…'}</dd>
        </div>
        <div className="stat">
          <dt>Units</dt>
          <dd>
            {data.units.length}
            <span className="stat-sub">{ready} ready</span>
          </dd>
        </div>
        <div className="stat">
          <dt>Working now</dt>
          <dd>{active}</dd>
        </div>
      </dl>
    </section>
  )
}

function EmptyProjects() {
  return (
    <div className="empty">
      <h1>No projects yet</h1>
      <p>
        A project is the whole story of a piece of software: who uses it, what it is made of, and who is working on it.
        When one is added to the cluster, it shows up here by itself.
      </p>
    </div>
  )
}
