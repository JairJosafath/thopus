// The object page the URL names, from the watched data of its namespace: the
// page of its kind once it is loaded, or what keeps it from showing (not
// there, still loading, or a read the API server refused).

import type { ProblemWriter } from '../../k8s/problems'
import type { UnitWriter } from '../../k8s/units'
import type { CrewWriter } from '../../k8s/crews'
import type { StandardWriter } from '../../k8s/standards'
import type { SettingsWriter } from '../../k8s/settings'
import type { TaskWriter } from '../../k8s/tasks'
import { RESOURCES, type K8sObject, type Problem } from '../../k8s/types'
import { readOf, troublesOf, type Connection, type StoryData } from '../../k8s/sources'
import type { LifecycleKind } from '../../model/lifecycle'
import type { Decision } from '../../model/decisions'
import { outsideOf } from '../../model/outside'
import { outsidePlan, plansOutside } from '../../model/planOutside'
import { unitsOf } from '../../model/units'
import type { AppPlan } from './appPlan'
import { ProblemPage } from './ProblemPage'
import { AppPage } from './AppPage'
import { LiveNow } from '../Shipped'
import { AppReleases } from '../crews/WhenReleases'
import { PartGoes, WhereItGoes } from '../problems/WhereItGoes'
import { Adoption } from '../problems/Adoption'
import { AppCrews } from '../problems/AppCrews'
import { HowWritten } from '../problems/HowWritten'
import { RemoveApp } from '../problems/RemoveApp'
import { ReleasesToGitHub } from '../problems/ReleasesToGitHub'
import { RequestSources } from '../problems/RequestSources'
import { WhatWaits } from '../problems/WhatWaits'
import { PlannerSetting } from '../problems/ChangePlanner'
import { PlannedBy, PlanOutside } from '../problems/PlanOutside'
import { AgentPage } from './AgentPage'
import { BundlePage, CatalogPage, DomainPage, GitProviderPage } from './CatalogPages'
import { UnitPage } from './UnitPage'
import { DeployTargetPage } from './DeployPages'
import { CrewPage } from './CrewPage'
import { ProjectPage, SessionPage } from './ModelPages'
import { ReadTroubles } from '../Status'
import { StandardActions } from './StandardActions'
import { BenchmarkPage } from './BenchmarkPage'
import { TaskPage } from './TaskPage'
import { TestEnvironmentPage } from './TestEnvironmentPages'
import { useAdvanced } from '../../lib/prefs'
import { capitalized, hasPage, plainKind, WORDS } from '../../model/words'
import { Button } from '../ui/kit'
import '../objects.css'

/** Where each kind's objects are in the story data, and the plural its read is reported under. */
const WHERE: Record<LifecycleKind, { list: (d: StoryData) => K8sObject[]; resource: string }> = {
  Problem: { list: (d) => d.problems, resource: RESOURCES.problems },
  Unit: { list: (d) => d.units, resource: RESOURCES.units },
  Crew: { list: (d) => d.crews, resource: RESOURCES.crews },
  Task: { list: (d) => d.tasks, resource: RESOURCES.tasks },
  Project: { list: (d) => (d.project ? [d.project] : []), resource: RESOURCES.projects },
  Session: { list: (d) => d.sessions, resource: RESOURCES.sessions },
  Standard: { list: (d) => d.standards, resource: RESOURCES.standards },
  Compute: { list: (d) => d.computes, resource: RESOURCES.computes },
  Deployment: { list: (d) => d.deployments, resource: RESOURCES.deployments },
  Bundle: { list: (d) => d.bundles, resource: RESOURCES.bundles },
  Domain: { list: (d) => d.domains, resource: RESOURCES.domains },
  GitProvider: { list: (d) => d.gitProviders, resource: RESOURCES.gitProviders },
  DeployTarget: { list: (d) => d.deployTargets, resource: RESOURCES.deployTargets },
  Benchmark: { list: (d) => d.benchmarks, resource: RESOURCES.benchmarks },
  TestEnvironment: { list: (d) => d.testEnvironments, resource: RESOURCES.testEnvironments },
  Agent: { list: (d) => d.agents, resource: RESOURCES.agents },
}

export function ObjectPage({
  kind,
  name,
  data,
  connection,
  writer,
  unitWriter,
  crewWriter,
  standardWriter,
  settingsWriter,
  taskWriter,
  appPage = false,
  decisions,
}: {
  kind: LifecycleKind
  name: string
  data: StoryData
  connection: Connection
  writer: ProblemWriter
  unitWriter: UnitWriter
  /** Says a person's word on a plan that waits (#962). */
  taskWriter: TaskWriter
  crewWriter: CrewWriter
  standardWriter: StandardWriter
  settingsWriter: SettingsWriter
  /** A Problem shows as the idea owner's app page (#570): the owner's role, with Advanced mode off. */
  appPage?: boolean
  /** Every decision, the list Decisions shows (#569): the app page pins its app's next one. */
  decisions?: Decision[]
}) {
  const [advanced, setAdvanced] = useAdvanced()
  const page = pageFor(
    kind,
    name,
    data,
    connection,
    writer,
    unitWriter,
    crewWriter,
    standardWriter,
    settingsWriter,
    taskWriter,
    appPage,
    decisions,
  )
  // A kind without a word is the factory's own setup: its page is Advanced's (#572, D1).
  if (!advanced && !hasPage(kind)) return <AdvancedPage kind={kind} name={name} onTurnOn={() => setAdvanced(true)} />
  if (page) return page
  const failed = troublesOf(connection, WHERE[kind].resource)
  const word = advanced ? kind : plainKind(kind)
  return (
    <div className="shell-page">
      <section className="panel" aria-label={`${word} ${name}`}>
        <div className="eyebrow">{advanced ? `${kind} · ${data.namespace}` : capitalized(word)}</div>
        <h1 className="panel-title mono">{name}</h1>
        {failed.length ? (
          <ReadTroubles troubles={failed} />
        ) : (
          <p className="panel-text">
            {/* An optional kind's list may come after the required ones. */}
            {(connection.settled ?? connection.loaded)
              ? advanced
                ? `There is no ${kind} named ${name} in ${data.namespace}: it may have been deleted.`
                : `There is no ${word} named ${name}: it may have been deleted.`
              : `Loading the ${word}…`}
          </p>
        )}
      </section>
    </div>
  )
}

/**
 * The page of a kind only Advanced shows (a Standard, a Compute, a Git host...)
 * opened by a link while Advanced mode is off (#572): it says what it is in
 * words and offers to turn Advanced on, as Advanced ▸ Kubernetes does (D1, D6:
 * hidden, never forbidden).
 */
function AdvancedPage({ kind, name, onTurnOn }: { kind: string; name: string; onTurnOn: () => void }) {
  const word = plainKind(kind)
  return (
    <div className="shell-page">
      <section className="panel" aria-label={`${capitalized(word)} ${name}`}>
        <div className="eyebrow">{capitalized(word)}</div>
        <h1 className="panel-title mono">{name}</h1>
        <p className="panel-text">
          This {word} is part of how the factory is set up. Its page is part of {WORDS.advancedMode}, which is off in
          this browser. Anyone can turn it on, here or in {WORDS.accountSettings}.
        </p>
        <Button variant="secondary" size="s" onClick={onTurnOn}>
          Turn on {WORDS.advancedMode}
        </Button>
      </section>
    </div>
  )
}

function pageFor(
  kind: LifecycleKind,
  name: string,
  data: StoryData,
  connection: Connection,
  writer: ProblemWriter,
  unitWriter: UnitWriter,
  crewWriter: CrewWriter,
  standardWriter: StandardWriter,
  settingsWriter: SettingsWriter,
  taskWriter: TaskWriter,
  appPage: boolean,
  decisions: Decision[] | undefined,
) {
  const named = <T extends K8sObject>(list: T[]) => list.find((o) => o.metadata.name === name)
  // Where an app and a part go, and when (#994).
  const places = { targets: data.deployTargets, frameworks: data.frameworks }
  const goesBy = { places, placesRead: readOf(connection, RESOURCES.deployTargets), writer: unitWriter, crewWriter }
  const appGoes = (problem: Problem) => (
    <>
      <WhereItGoes problem={problem} units={unitsOf(problem, data.units)} crews={data.crews} {...goesBy} />
      <AppReleases problem={problem} units={unitsOf(problem, data.units)} crews={data.crews} writer={writer} />
    </>
  )
  const changesRead =
    readOf(connection, RESOURCES.tasks, RESOURCES.crews) &&
    !troublesOf(connection, RESOURCES.tasks, RESOURCES.crews).length
  const appWaits = (problem: Problem) => (
    <WhatWaits
      problem={problem}
      project={data.project}
      units={unitsOf(problem, data.units)}
      crews={data.crews}
      tasks={changesRead ? data.tasks : undefined}
      agents={data.agents}
      writer={writer}
      crewWriter={crewWriter}
      settings={settingsWriter}
    />
  )
  // A round that a person's own AI plans (#962): what waits, who plans, and the form that names another.
  const appPlan = (problem: Problem): AppPlan => {
    const plan = outsidePlan(problem, data.tasks, data.agents)
    const by = { problem, agents: data.agents, project: data.project, writer, settings: settingsWriter }
    const planner = data.agents.find((a) => a.metadata.name === plan?.agent) ?? plansOutside(problem, data.agents)
    return {
      plan,
      waits: plan && <PlanOutside {...by} plan={plan} units={unitsOf(problem, data.units)} taskWriter={taskWriter} />,
      by: planner && outsideOf(planner) ? <PlannedBy agent={planner} /> : undefined,
      setting: problem.spec.idea ? <PlannerSetting {...by} /> : undefined,
    }
  }
  const appAdoption = (problem: Problem) =>
    problem.spec.adopt ? (
      <Adoption
        problem={problem}
        units={data.units}
        hosts={data.gitProviders}
        project={data.project}
        writer={unitWriter}
        settings={settingsWriter}
      />
    ) : undefined
  const appCrews = (problem: Problem) => (
    <AppCrews
      problem={problem}
      project={data.project}
      units={unitsOf(problem, data.units)}
      crews={data.crews}
      agents={data.agents}
      tasks={changesRead ? data.tasks : undefined}
      writer={crewWriter}
      settings={settingsWriter}
    />
  )
  const appRequests = (problem: Problem) => (
    <RequestSources problem={problem} project={data.project} settings={settingsWriter} />
  )
  const appReleases = (problem: Problem) => (
    <ReleasesToGitHub
      problem={problem}
      project={data.project}
      crews={data.crews}
      settings={settingsWriter}
      writer={writer}
    />
  )
  const appRemove = (problem: Problem) => (
    <RemoveApp
      problem={problem}
      project={data.project}
      units={unitsOf(problem, data.units)}
      tasks={data.tasks}
      settings={settingsWriter}
    />
  )
  switch (kind) {
    case 'Problem': {
      const problem = named(data.problems)
      if (problem && appPage)
        return (
          <AppPage
            problem={problem}
            data={data}
            decisions={decisions}
            writer={writer}
            sessionTroubles={troublesOf(connection, RESOURCES.sessions)}
            goes={appGoes(problem)}
            waits={appWaits(problem)}
            planned={appPlan(problem)}
            adoption={appAdoption(problem)}
            crews={appCrews(problem)}
            releases={appReleases(problem)}
            requests={appRequests(problem)}
            written={<HowWritten problem={problem} project={data.project} />}
            remove={appRemove(problem)}
            shipped={
              <LiveNow
                problem={problem}
                units={data.units}
                crews={data.crews}
                tasks={data.tasks}
                deployTargets={data.deployTargets}
              />
            }
          />
        )
      return (
        problem && (
          <ProblemPage
            problem={problem}
            agents={data.agents}
            units={data.units}
            sessions={data.sessions}
            sessionTroubles={troublesOf(connection, RESOURCES.sessions)}
            goes={appGoes(problem)}
            waits={appWaits(problem)}
            planned={appPlan(problem)}
            adoption={appAdoption(problem)}
            crews={appCrews(problem)}
            releases={appReleases(problem)}
            requests={appRequests(problem)}
            written={<HowWritten problem={problem} project={data.project} />}
            remove={appRemove(problem)}
            writer={writer}
          />
        )
      )
    }
    case 'Unit': {
      const unit = named(data.units)
      return (
        unit && (
          <UnitPage
            key={`${data.namespace}/${name}`}
            unit={unit}
            problem={data.problems.find((p) => p.metadata.name === unit.spec.problemRef?.name)}
            sessions={data.sessions}
            frameworks={data.frameworks}
            crews={data.crews}
            agents={data.agents}
            deployTargets={data.deployTargets}
            domains={data.domains}
            project={data.project}
            goes={
              <PartGoes
                unit={unit}
                crews={data.crews}
                planned={Boolean(data.problems.find((p) => p.metadata.name === unit.spec.problemRef?.name)?.spec.idea)}
                {...goesBy}
              />
            }
            writer={unitWriter}
          />
        )
      )
    }
    case 'Crew': {
      const crew = named(data.crews)
      return (
        crew && (
          <CrewPage
            key={`${data.namespace}/${name}`}
            crew={crew}
            crews={data.crews}
            agents={data.agents}
            tasks={data.tasks}
            units={data.units}
            standards={data.standards}
            problems={data.problems}
            project={data.project}
            changes={changesRead ? data.tasks : undefined}
            settings={settingsWriter}
            writer={crewWriter}
            problemWriter={writer}
          />
        )
      )
    }
    case 'Agent': {
      const agent = named(data.agents)
      return agent && <AgentPage agent={agent} tasks={data.tasks} />
    }
    case 'Task': {
      const task = named(data.tasks)
      return task && <TaskPage task={task} agents={data.agents} tasks={data.tasks} />
    }
    case 'Project': {
      const project = data.project?.metadata.name === name ? data.project : undefined
      return project && <ProjectPage project={project} data={data} connection={connection} />
    }
    case 'Session': {
      const session = named(data.sessions)
      return session && <SessionPage session={session} data={data} />
    }
    case 'Standard': {
      const standard = named(data.standards)
      return (
        standard && (
          <CatalogPage
            kind="Standard"
            entry={standard}
            units={data.units}
            crews={data.crews}
            connection={connection}
            actions={<StandardActions standard={standard} units={data.units} writer={standardWriter} />}
          />
        )
      )
    }
    case 'Compute': {
      const compute = named(data.computes)
      return compute && <CatalogPage kind="Compute" entry={compute} units={data.units} />
    }
    case 'Deployment': {
      const deployment = named(data.deployments)
      return deployment && <CatalogPage kind="Deployment" entry={deployment} units={data.units} />
    }
    case 'Bundle': {
      const bundle = named(data.bundles)
      return bundle && <BundlePage bundle={bundle} catalog={data} units={data.units} connection={connection} />
    }
    case 'Domain': {
      const domain = named(data.domains)
      return domain && <DomainPage domain={domain} problems={data.problems} units={data.units} />
    }
    case 'GitProvider': {
      const provider = named(data.gitProviders)
      return provider && <GitProviderPage provider={provider} units={data.units} />
    }
    case 'DeployTarget': {
      const target = named(data.deployTargets)
      return target && <DeployTargetPage target={target} units={data.units} />
    }
    case 'Benchmark': {
      const bench = named(data.benchmarks)
      return bench && <BenchmarkPage bench={bench} tasks={data.tasks} />
    }
    case 'TestEnvironment': {
      const env = named(data.testEnvironments)
      return env && <TestEnvironmentPage env={env} />
    }
  }
}
