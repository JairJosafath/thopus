// Advanced ▸ Kubernetes (docs/plans/done/ui-v2-roles.md, decision 7; #567): one
// project's custom resources by kind, each linking to its object page. Only
// Advanced mode shows it (D1); the Shell says so when it is off.

import type { Trouble } from '../k8s/sources'
import type { StoryData } from '../k8s/sources'
import { hrefFor } from '../lib/hooks'
import { kindLists } from '../model/kubernetes'
import { PanelState } from './PanelState'
import { Badge } from './ui/kit'

export function KubernetesArea({
  title,
  data,
  loaded,
  troubles,
}: {
  /** The project's title. */
  title: string
  data: StoryData
  loaded: boolean
  troubles: Trouble[]
}) {
  const kinds = kindLists(data)
  return (
    <div className="shell-page kubernetes">
      <header className="kubernetes-head">
        <div className="type-overline">Advanced</div>
        <h1 className="panel-title">Kubernetes objects of {title}</h1>
        <p className="panel-text">
          The custom resources in namespace <code>{data.namespace}</code>, by kind. Each opens its object page.
        </p>
      </header>
      <PanelState
        loaded={loaded}
        troubles={troubles}
        empty={kinds.length === 0}
        loading="Loading the objects…"
        emptyText="No objects in this namespace yet."
      >
        <div className="kubernetes-kinds">
          {kinds.map((k) => (
            <section key={k.kind} className="panel kubernetes-kind" aria-labelledby={`kind-${k.kind}`}>
              <h2 className="panel-title" id={`kind-${k.kind}`}>
                {k.kind} <span className="count">{k.objects.length}</span>
              </h2>
              <ul className="kubernetes-objects">
                {k.objects.map((o) => (
                  <li key={o.name}>
                    <a className="mono" href={hrefFor(o.target)}>
                      {o.name}
                    </a>
                    {o.title ? <span className="kubernetes-title">{o.title}</span> : null}
                    {o.status ? <Badge tone={o.status.tone}>{o.status.label}</Badge> : null}
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      </PanelState>
    </div>
  )
}
