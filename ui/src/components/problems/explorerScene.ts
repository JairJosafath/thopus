// The explorer's drawing (#818) as a scene in three.js: see-through plates one
// under the other, a solid for each thing on its layer's plate, links as cables
// that leave straight up or down between plates and arc within one, and a
// camera that turns, zooms and moves so that what is asked fits. It only draws
// and reports what was picked: where things stand is model/explorerSpace.ts,
// and the names are ExplorerSpace.tsx's buttons, which it moves along.
//
// Nothing is drawn while nothing moves, so a page left open costs nothing.

import {
  BackSide,
  Box3,
  BoxGeometry,
  BufferGeometry,
  CatmullRomCurve3,
  CircleGeometry,
  Color,
  ConeGeometry,
  CubicBezierCurve3,
  type Curve,
  CylinderGeometry,
  DirectionalLight,
  EdgesGeometry,
  Float32BufferAttribute,
  Group,
  HemisphereLight,
  LineBasicMaterial,
  LineDashedMaterial,
  LineSegments,
  type Material,
  Mesh,
  MeshBasicMaterial,
  MeshLambertMaterial,
  OctahedronGeometry,
  PerspectiveCamera,
  QuadraticBezierCurve3,
  Quaternion,
  Scene,
  SphereGeometry,
  SRGBColorSpace,
  TorusGeometry,
  TubeGeometry,
  Vector3,
  WebGLRenderer,
} from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import type { How, Lit } from '../../model/explorer'
import { lineTo, meaningOf, placeTags, type Meaning, type Solid, type Space, type Tag } from '../../model/explorerSpace'

export interface SceneBox {
  id: string
  layer: string
  /** Nobody said so: drawn hollow. */
  assumed: boolean
  mark?: 'gap' | 'wrong'
  how?: How
}

export interface SceneLink {
  id: string
  from: string
  to: string
  as: string
  word: string
  assumed: boolean
  /** It holds only sometimes. */
  when: boolean
  how?: How
  /** Drawn with its word at rest too, as it worked before and fails now. */
  fails: boolean
}

export interface SceneInput {
  space: Space
  boxes: SceneBox[]
  links: SceneLink[]
  pick?: string
  light?: Lit
  /** What a trace reaches goes outward: how many steps away each box and link is. */
  steps?: Map<string, number>
  /** The one plate to show, from above. */
  only?: number
  flat: boolean
  /** What lies over the drawing: it keeps clear of these. */
  pad: { right: number; bottom: number }
}

export interface SceneEvents {
  onPick: (id: string | undefined) => void
  /** Whether the camera stands elsewhere than where the drawing put it. */
  onMoved: (moved: boolean) => void
}

export interface ExplorerScene {
  draw: (input: SceneInput) => void
  /** Lights a box and what it touches; undefined lights nothing. */
  point: (id: string | undefined) => void
  turn: (by: number) => void
  zoom: (by: number) => void
  home: () => void
  /** Where each solid and some points of each cable, its middle first, are on the screen: what a test points at. */
  solids: () => Solid[]
  cables: () => { id: string; points: { x: number; y: number }[] }[]
  dispose: () => void
}

/** The colours, from the page's tokens, so the drawing follows the theme. */
const INKS = {
  ink: '--text-primary',
  soft: '--border-strong',
  canvas: '--canvas',
  edge: '--exp-plate-edge',
  even: '--exp-plate-even',
  odd: '--exp-plate-odd',
  gap: '--status-waiting-fg',
  wrong: '--status-error-fg',
  added: '--status-ok-fg',
  removed: '--status-error-fg',
  changed: '--accent-fg',
  aim: '--exp-aim',
  act: '--exp-act',
  read: '--exp-read',
  change: '--exp-change',
  tie: '--exp-tie',
} as const satisfies Record<string, string>
type Inks = Record<keyof typeof INKS, Color>

const STEP_MS = 620
/** Beads run along the cables for this long after a pick: what moves for longer needs a button to stop it. */
const BEADS_MS = 4800
const REACH = { touch: { solid: 26, cable: 24 }, mouse: { solid: 16, cable: 10 } }
/** From this many boxes on, a pick brings the camera nearer. */
const MANY = 60
/** From this many links on, those at rest are thinner and fainter. */
const MANY_LINKS = 160
/** Up to this many, they show their arrowheads at rest too. */
const FEW_LINKS = 40
const FOV = { stack: 30, flat: 7 }
const LIFT = 0.3

const v3 = (x: number, y: number, z: number) => new Vector3(x, y, z)
const clamp = (n: number, low: number, high: number) => Math.min(high, Math.max(low, n))

function bodies(): Record<string, BufferGeometry> {
  const block = new BoxGeometry(0.42, 0.4, 0.42)
  const stack = mergeGeometries([
    new BoxGeometry(0.44, 0.16, 0.44).translate(0, -0.12, 0),
    new BoxGeometry(0.44, 0.16, 0.44).translate(0, 0.1, 0),
  ])
  return {
    goal: new OctahedronGeometry(0.29),
    actor: new SphereGeometry(0.24, 28, 18),
    action: block,
    thing: new CylinderGeometry(0.25, 0.25, 0.3, 32),
    unit: stack,
    note: new BoxGeometry(0.4, 0.05, 0.3),
  }
}

/** Where the camera is: its direction from what it looks at, how far, and how wide it sees. */
interface View {
  at: Vector3
  /** Round the plates, and up from level. */
  round: number
  up: number
  /** Half of what it sees from top to bottom, there. */
  half: number
  fov: number
}

interface Drawn {
  parts: { mesh: Mesh | LineSegments; opacity: number }[]
  step?: number
}
interface DrawnBox extends Drawn {
  id: string
  at: Vector3
  on: boolean
  group: Group
  scale: number
  to: number
}
interface DrawnCable extends Drawn {
  id: string
  link: SceneLink
  curve: Curve<Vector3>
  word?: HTMLElement
  words?: { w: number; h: number; held?: number }
}

/** The scene in `host`, or undefined where the browser has no WebGL. */
export function createScene(host: HTMLElement, events: SceneEvents): ExplorerScene | undefined {
  let gl: WebGLRenderer
  try {
    gl = new WebGLRenderer({ antialias: true, alpha: true })
  } catch {
    return undefined
  }
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  gl.setPixelRatio(Math.min(2, window.devicePixelRatio))
  gl.domElement.className = 'exp-gl'
  gl.domElement.setAttribute('aria-hidden', 'true')
  host.prepend(gl.domElement)
  const words = document.createElement('div')
  words.setAttribute('aria-hidden', 'true')
  host.append(words)
  const probe = document.createElement('i')
  probe.style.display = 'none'
  host.append(probe)

  const scene = new Scene()
  const camera = new PerspectiveCamera(FOV.stack, 1, 0.1, 900)
  const world = new Group()
  const over = new Group()
  const sun = new DirectionalLight(0xffffff, 1.7)
  sun.position.set(6, 14, 9)
  scene.add(world, over, new HemisphereLight(0xffffff, 0x8890a0, 2.3), sun)
  const solids = bodies()
  const shared = new Set<BufferGeometry>(Object.values(solids))

  let input: SceneInput | undefined
  let inks: Inks | undefined
  let [width, height] = [1, 1]
  let boxes = new Map<string, DrawnBox>()
  let cables = new Map<string, DrawnCable>()
  let pointed: DrawnCable[] = []
  let hover: string | undefined
  let beads: { mesh: Mesh; curve: Curve<Vector3>; phase: number; speed: number; end: number; over: boolean }[] = []
  let born = 0
  let wave = ''
  let framed = ''
  let farthest = 40
  let view: View = { at: v3(0, 0, 0), round: 0.4, up: 0.35, half: 10, fov: FOV.stack }
  let flight: { from: View; to: View; start: number; ms: number } | undefined
  let frame = 0
  let stale = true
  const held = new Map<string, number>()
  const sizes = new Map<string, { w: number; h: number }>()
  const buttons = new Map<string, HTMLElement>()
  let plateNames: HTMLElement[] = []
  let scopeNames: HTMLElement[] = []

  const narrow = () => width < 620
  const wake = () => {
    stale = true
    frame ||= requestAnimationFrame(loop)
  }

  function readInks(): Inks {
    return Object.fromEntries(
      Object.entries(INKS).map(([name, token]) => {
        probe.style.color = `var(${token})`
        const said = getComputedStyle(probe).color
        const n = (said.match(/-?[\d.]+(e-?\d+)?/g) ?? ['0', '0', '0']).map(Number)
        // rgb() counts to 255, and color(srgb …), which a mix gives, to 1.
        const by = said.startsWith('color(') ? 1 : 255
        return [name, new Color().setRGB(n[0] / by, n[1] / by, n[2] / by, SRGBColorSpace)]
      }),
    ) as Inks
  }

  function empty(group: Group) {
    group.traverse((o) => {
      const { geometry, material } = o as Mesh
      if (geometry && !shared.has(geometry)) geometry.dispose()
      if (material) (material as Material).dispose()
    })
    group.clear()
  }

  /* Cables */

  const yOf = (plate: number) => input!.space.plates[plate] ?? 0

  function curveOf(link: SceneLink, nth: number): Curve<Vector3> | undefined {
    const [p, q] = [input!.space.boxes.get(link.from), input!.space.boxes.get(link.to)]
    if (!p || !q) return undefined
    const a = v3(p.x, p.y + LIFT, p.z)
    const b = v3(q.x, q.y + LIFT, q.z)
    if (link.from === link.to)
      return new CubicBezierCurve3(a, v3(a.x + 1.5, a.y, a.z - 0.5), v3(a.x + 1.5, a.y, a.z + 1), b)
    if (p.plate === q.plate) {
      const y = p.y + 0.14
      const along = b.clone().sub(a)
      const aside = v3(-along.z, 0, along.x)
        .normalize()
        .multiplyScalar(0.14 * along.length() + nth * 0.35)
      const m = a.clone().add(b).multiplyScalar(0.5).add(aside)
      return new QuadraticBezierCurve3(v3(a.x, y, a.z), v3(m.x, y, m.z), v3(b.x, y, b.z))
    }
    const pull = (b.y - a.y) * 0.42
    const aside = nth * 0.3
    return new CubicBezierCurve3(a, v3(a.x + aside, a.y + pull, a.z), v3(b.x + aside, b.y - pull, b.z), b)
  }

  function tube(curve: Curve<Vector3>, r: number, dashed: boolean, from = 0, to = 1, fine = true): BufferGeometry {
    const part = (a: number, b: number, n: number) => {
      const points = Array.from({ length: n + 1 }, (_, i) => curve.getPointAt(a + ((b - a) * i) / n))
      return new TubeGeometry(new CatmullRomCurve3(points), n, r, fine ? 8 : 5)
    }
    if (!dashed) return part(from, to, fine ? 40 : 18)
    const n = Math.max(3, Math.round((curve.getLength() * (to - from)) / 0.5))
    const at = (i: number) => from + ((to - from) * i) / n
    return mergeGeometries(Array.from({ length: n }, (_, i) => part(at(i), at(i + 0.72), 6)))
  }

  const colorOf = (link: SceneLink) =>
    link.how === 'added' ? inks!.added : link.how === 'removed' ? inks!.removed : inks![meaningOf(link.as) as Meaning]

  /** A lit cable: thick, with its arrowhead, a ring where it goes through a plate, and its word. */
  function cable(link: SceneLink, curve: Curve<Vector3>, into: Group, step?: number): DrawnCable {
    const picked = link.id === input!.pick
    const color = colorOf(link)
    const size = input!.space.size
    const length = Math.max(0.8, curve.getLength())
    const r = (picked ? 0.075 : 0.042) * Math.max(0.6, size)
    const start = Math.min(0.3, (0.3 * size) / length)
    const end = Math.max(0.6, 1 - (0.46 * size) / length)
    const drawn: DrawnCable = { id: link.id, link, curve, parts: [], step }
    const add = (geometry: BufferGeometry, at?: Vector3, tint = color) => {
      const mesh = new Mesh(geometry, new MeshLambertMaterial({ color: tint, transparent: true }))
      if (at) mesh.position.copy(at)
      into.add(mesh)
      drawn.parts.push({ mesh, opacity: 1 })
      return mesh
    }
    const tip = 0.34 * Math.max(0.6, size)
    add(tube(curve, r, link.assumed || link.how === 'removed', start, end - (tip * 0.45) / length))
    const head = add(new ConeGeometry(r * 3.1, tip, 18), curve.getPointAt(end - (tip * 0.35) / length))
    head.quaternion.copy(new Quaternion().setFromUnitVectors(v3(0, 1, 0), curve.getTangentAt(end).normalize()))
    const [p, q] = [input!.space.boxes.get(link.from)!, input!.space.boxes.get(link.to)!]
    for (let plate = Math.min(p.plate, q.plate) + 1; plate < Math.max(p.plate, q.plate); plate++) {
      let [a, b] = [0, 1]
      for (let i = 0; i < 24; i++) {
        const t = (a + b) / 2
        if (curve.getPointAt(t).y < yOf(plate) === q.y > p.y) a = t
        else b = t
      }
      const ring = add(new TorusGeometry(0.15, 0.035, 10, 28), curve.getPointAt(a).setY(yOf(plate) + 0.08))
      ring.rotation.x = Math.PI / 2
    }
    if (link.when) {
      const middle = curve.getPointAt(0.5)
      const gem = add(new OctahedronGeometry(picked ? 0.24 : 0.17), middle, link.assumed ? inks!.canvas : color)
      const edges = new LineSegments(new EdgesGeometry(gem.geometry), new LineBasicMaterial({ color }))
      edges.material.transparent = true
      edges.position.copy(middle)
      into.add(edges)
      drawn.parts.push({ mesh: edges, opacity: 1 })
    }
    if (!calm) {
      const n = clamp(Math.round(length / 3), 1, 3)
      for (let i = 0; i < n; i++) {
        const bead = new Mesh(new SphereGeometry(r * 2.1, 12, 10), new MeshBasicMaterial({ color, transparent: true }))
        into.add(bead)
        drawn.parts.push({ mesh: bead, opacity: 1 })
        beads.push({ mesh: bead, curve, phase: i / n, speed: 1.6 / length, end, over: into === over })
      }
    }
    const word = document.createElement('span')
    word.className = `exp-tag exp-verb exp-verb-${link.how ?? meaningOf(link.as)}`
    word.textContent = link.word
    words.append(word)
    drawn.word = word
    return drawn
  }

  /** Every cable at rest, as one mesh: hundreds of them draw as fast as one. */
  function threads(all: DrawnCable[]) {
    const { r, opacity, heads } = restingLook(all.length)
    const parts = all.map(({ link, curve }) => {
      let g = tube(curve, r, false, 0, 1, false)
      if (heads && link.from !== link.to) {
        // Which way it goes, where there are few enough to see it.
        const end = 1 - (0.42 * input!.space.size) / curve.getLength()
        const turn = new Quaternion().setFromUnitVectors(v3(0, 1, 0), curve.getTangentAt(end).normalize())
        const p = curve.getPointAt(end)
        const head = new ConeGeometry(r * 3.4, r * 9, 10).applyQuaternion(turn).translate(p.x, p.y, p.z)
        const stem = g
        g = mergeGeometries([stem, head])
        stem.dispose()
        head.dispose()
      }
      const color = colorOf(link)
      const n = g.getAttribute('position').count
      const tint = new Float32Array(n * 3)
      for (let i = 0; i < n; i++) tint.set([color.r, color.g, color.b], i * 3)
      return g.setAttribute('color', new Float32BufferAttribute(tint, 3))
    })
    if (!parts.length) return
    const material = new MeshBasicMaterial({ vertexColors: true, transparent: true, opacity })
    const mesh = new Mesh(mergeGeometries(parts), material)
    parts.forEach((g) => g.dispose())
    world.add(mesh)
    rest = { mesh, opacity, full: opacity }
  }
  /** The more there are, the thinner and fainter. */
  const restingLook = (n: number) =>
    n <= FEW_LINKS
      ? { r: 0.03, opacity: 0.8, heads: true }
      : n <= MANY_LINKS
        ? { r: 0.018, opacity: 0.55, heads: false }
        : { r: 0.012, opacity: 0.32, heads: false }
  let rest: { mesh: Mesh; opacity: number; full: number } | undefined

  /* The whole drawing */

  const shown = (plate: number) => input!.only === undefined || input!.only === plate

  function build() {
    const { space, links, light, pick } = input!
    inks = readInks()
    empty(world)
    empty(over)
    words.textContent = ''
    boxes = new Map()
    cables = new Map()
    pointed = []
    beads = []
    rest = undefined
    hover = undefined

    const slab = new BoxGeometry(space.width, 0.12, space.depth)
    const outline = new EdgesGeometry(slab)
    space.plates.forEach((y, i) => {
      if (!shown(i)) return
      const used = !light || [...light.boxes].some((id) => space.boxes.get(id)?.plate === i)
      const plate = new Mesh(
        slab.clone(),
        new MeshBasicMaterial({
          color: i % 2 ? inks!.odd : inks!.even,
          transparent: true,
          opacity: used ? 0.62 : 0.45,
          depthWrite: false,
        }),
      )
      plate.position.y = y
      // After what is on and under it, so that it veils what is under it.
      plate.renderOrder = 1
      const rim = new LineSegments(outline.clone(), new LineBasicMaterial({ color: inks!.edge }))
      rim.position.y = y
      world.add(plate, rim)
      const between = space.scopes
        .slice(1)
        .flatMap((s) => [v3(s.from, y + 0.07, -space.depth / 2), v3(s.from, y + 0.07, space.depth / 2)])
      if (between.length) {
        const dashes = new LineSegments(
          new BufferGeometry().setFromPoints(between),
          new LineDashedMaterial({ color: inks!.edge, dashSize: 0.12, gapSize: 0.14 }),
        )
        dashes.computeLineDistances()
        world.add(dashes)
      }
    })
    slab.dispose()
    outline.dispose()

    const grey = inks.ink.clone().lerp(inks.canvas, 0.26)
    const shadows: BufferGeometry[] = []
    for (const b of input!.boxes) {
      const p = space.boxes.get(b.id)
      if (!p || !shown(p.plate)) continue
      const on = !light || light.boxes.has(b.id)
      const picked = b.id === pick
      const color = !on
        ? inks.soft
        : b.how
          ? inks[b.how]
          : b.mark === 'wrong'
            ? inks.wrong
            : b.mark
              ? inks.gap
              : b.assumed
                ? inks.canvas
                : grey
      const group = new Group()
      const at = v3(p.x, p.y + LIFT, p.z)
      group.position.copy(at)
      const body = solids[b.layer] ?? solids.note
      const drawn: DrawnBox = { id: b.id, at, on, group, parts: [], scale: 1, to: 1, step: input!.steps?.get(b.id) }
      const add = (material: MeshLambertMaterial | MeshBasicMaterial) => {
        const mesh = new Mesh(body, material)
        if (b.layer === 'action' || b.layer === 'unit') mesh.rotation.y = 0.3
        group.add(mesh)
        drawn.parts.push({ mesh, opacity: 1 })
        return mesh
      }
      add(new MeshLambertMaterial({ color, transparent: true }))
      // Hollow, with an outline: assumed shows without its colour, and without its name.
      if (b.assumed && on)
        add(new MeshBasicMaterial({ color: b.mark || b.how ? color : grey, side: BackSide, transparent: true }))
          .scale //
          .setScalar(1.16)
      drawn.to = space.size * (picked ? 1.6 : on ? 1.2 : 0.62)
      drawn.scale = drawn.to
      group.scale.setScalar(drawn.scale)
      world.add(group)
      boxes.set(b.id, drawn)
      const shadow = new CircleGeometry((on ? 0.38 : 0.2) * space.size, 24)
      shadows.push(shadow.rotateX(-Math.PI / 2).translate(p.x, p.y + 0.07, p.z))
      if (picked) {
        const ring = new Mesh(
          new TorusGeometry(0.64 * space.size, 0.045 * space.size, 10, 48),
          new MeshBasicMaterial({ color: inks.ink }),
        )
        ring.position.set(p.x, p.y + 0.1, p.z)
        ring.rotation.x = Math.PI / 2
        world.add(ring)
      }
    }
    if (shadows.length) {
      const ground = new Mesh(
        mergeGeometries(shadows),
        new MeshBasicMaterial({ color: 0x000000, transparent: true, opacity: 0.16, depthWrite: false }),
      )
      ground.renderOrder = 2
      shadows.forEach((g) => g.dispose())
      world.add(ground)
    }

    const between = new Map<string, number>()
    const quiet: DrawnCable[] = []
    for (const link of links) {
      if (!boxes.has(link.from) || !boxes.has(link.to)) continue
      const pair = [link.from, link.to].sort().join('\n')
      const nth = between.get(pair) ?? 0
      between.set(pair, nth + 1)
      const curve = curveOf(link, nth)
      if (!curve) continue
      // What a proposal does shows at rest too, and what stopped working.
      if (light ? light.links.has(link.id) : link.how || link.fails) {
        cables.set(link.id, cable(link, curve, world, input!.steps?.get(link.id)))
      } else {
        const drawn = { id: link.id, link, curve, parts: [] }
        cables.set(link.id, drawn)
        // Those that have nothing to do with the pick are only in its way.
        if (!light) quiet.push(drawn)
      }
    }
    threads(quiet)
    measure()
  }

  function measure() {
    buttons.clear()
    for (const el of host.querySelectorAll<HTMLElement>('[data-box]')) buttons.set(el.dataset.box!, el)
    plateNames = [...host.querySelectorAll<HTMLElement>('[data-plate]')]
    scopeNames = [...host.querySelectorAll<HTMLElement>('[data-scope]')]
    sizes.clear()
    for (const [id, el] of buttons) sizes.set(id, { w: el.offsetWidth, h: el.offsetHeight })
    for (const el of [...plateNames, ...scopeNames]) sizes.set(nameOf(el), { w: el.offsetWidth, h: el.offsetHeight })
    for (const c of [...cables.values(), ...pointed])
      if (c.word) c.words = { w: c.word.offsetWidth, h: c.word.offsetHeight }
  }
  const nameOf = (el: HTMLElement) => (el.dataset.plate ? `plate ${el.dataset.plate}` : `scope ${el.dataset.scope}`)

  /* The camera */

  const direction = (round: number, up: number) =>
    v3(Math.sin(round) * Math.cos(up), Math.sin(up), Math.cos(round) * Math.cos(up))

  function aim(to: PerspectiveCamera, { at, round, up, half, fov }: View) {
    to.fov = fov
    to.aspect = width / height
    to.position.copy(at).addScaledVector(direction(round, up), half / Math.tan((fov * Math.PI) / 360))
    to.lookAt(at)
    to.updateProjectionMatrix()
    to.updateMatrixWorld()
  }

  const project = (p: Vector3, by = camera): [number, number] => {
    const q = p.clone().project(by)
    return [((q.x + 1) / 2) * width, ((1 - q.y) / 2) * height]
  }

  /** The view from there in which all the points are inside of the padding. */
  function fit(points: Vector3[], from: Pick<View, 'round' | 'up' | 'fov'>, pad: number[]): View {
    const [top, right, bottom, left] = pad
    const at = new Box3().setFromPoints(points).getCenter(v3(0, 0, 0))
    const next: View = { ...from, at, half: 12 }
    const trial = new PerspectiveCamera()
    for (let i = 0; i < 16; i++) {
      aim(trial, next)
      const all = points.map((p) => project(p, trial))
      const xs = all.map((p) => p[0])
      const ys = all.map((p) => p[1])
      const [x0, x1, y0, y1] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)]
      const unit = (2 * next.half) / height
      const dx = (x0 + x1) / 2 - (left + width - right) / 2
      const dy = (y0 + y1) / 2 - (top + height - bottom) / 2
      at.addScaledVector(v3(1, 0, 0).applyQuaternion(trial.quaternion), dx * unit)
      at.addScaledVector(v3(0, 1, 0).applyQuaternion(trial.quaternion), -dy * unit)
      const full = Math.max(
        (x1 - x0) / Math.max(80, width - left - right),
        (y1 - y0) / Math.max(80, height - top - bottom),
      )
      next.half = clamp(next.half * (1 + (full - 1) * 0.85), 1.2, 60)
    }
    return next
  }

  const corners = (plates: number[]) => {
    const { width: w, depth: d } = input!.space
    return plates.flatMap((y) => [-1, 1].flatMap((x) => [-1, 1].map((z) => v3((x * w) / 2, y, (z * d) / 2))))
  }

  /** From where the drawing is seen when nobody turned it. */
  function rested(): Pick<View, 'round' | 'up' | 'fov'> {
    const { flat, only, space } = input!
    if (only !== undefined) return { round: 0, up: 1.26, fov: FOV.stack }
    // Straight on, and so low that no plate comes over the next.
    if (flat) return { round: 0, up: Math.atan(space.gap / space.depth) * 0.86, fov: FOV.flat }
    return { round: 0.4, up: narrow() ? 0.43 : 0.35, fov: FOV.stack }
  }

  function wanted(from = rested()): View {
    const { space, only, light, pad } = input!
    const { right, bottom } = pad
    // The names of the layers stand beside the plates, or under their corners where that takes too much.
    const named = right ? 22 : input!.flat ? 150 : 128
    if (only !== undefined)
      return fit(corners([yOf(only)]), from, narrow() ? [56, 12, 24 + bottom, 12] : [60, 40 + right, 48, 40])
    const whole = fit(
      corners([space.plates[0], space.plates[space.plates.length - 1]]),
      from,
      narrow() ? [48, 10, 30 + bottom, 10] : [46, 26 + right, 40, named],
    )
    farthest = whole.half
    const lit = light && [...light.boxes].flatMap((id) => boxes.get(id)?.at ?? [])
    // Where all of it can be read at once, it stays in view, in the space that the panel leaves.
    if (!lit?.length || space.boxes.size <= MANY) return whole
    const near = fit(lit, from, [84, 70 + right, 60 + bottom, 70])
    // Not so near that one loses sight of where it is.
    near.half = clamp(near.half, whole.half * 0.4, whole.half)
    return filled(near, [64, 26 + right, 30 + bottom, narrow() ? 10 : 26])
  }

  /** Moved so that no side of the frame is empty while there is more of the drawing beyond the other. */
  function filled(near: View, pad: number[]): View {
    const [top, right, bottom, left] = pad
    const { plates } = input!.space
    const trial = new PerspectiveCamera()
    aim(trial, near)
    const all = corners([plates[0], plates[plates.length - 1]]).map((p) => project(p, trial))
    /** How far it can go towards the empty side: no further than fills it. */
    const by = (at: number[], from: number, to: number) => {
      const [before, after] = [Math.min(...at) - from, to - Math.max(...at)]
      if (after > 0 && before < 0) return Math.min(after, -before)
      if (before > 0 && after < 0) return -Math.min(before, -after)
      return 0
    }
    const dx = by(
      all.map((p) => p[0]),
      left,
      width - right,
    )
    const dy = by(
      all.map((p) => p[1]),
      top,
      height - bottom,
    )
    const unit = (2 * near.half) / height
    const at = near.at.clone()
    at.addScaledVector(v3(1, 0, 0).applyQuaternion(trial.quaternion), -dx * unit)
    at.addScaledVector(v3(0, 1, 0).applyQuaternion(trial.quaternion), dy * unit)
    return { ...near, at }
  }

  function go(to: View, ms: number) {
    if (calm || !ms) {
      flight = undefined
      view = to
    } else flight = { from: { ...view, at: view.at.clone() }, to, start: performance.now(), ms }
    wake()
  }

  /** The side from which the drawing was seen before anyone turned it. */
  let side: Pick<View, 'round' | 'up' | 'fov'> = { round: 0, up: 0, fov: FOV.stack }

  /** Frames what is asked, when that is something else than before. */
  function reframe() {
    const { only, flat, pad, light, space } = input!
    const place = [only, flat, width, height, space.boxes.size, space.width].join()
    const what = [...(light?.boxes ?? [])].sort().join()
    const now = [place, pad.right, pad.bottom, what].join('|')
    if (now === framed) return
    const [first, turnedBefore] = [!framed, framed.split('|')[0] === place]
    framed = now
    // The same plates keep the side to which one has turned them.
    const last = flight?.to ?? view
    const turned = Math.abs(last.round - side.round) > 0.01 || Math.abs(last.up - side.up) > 0.01
    side = rested()
    const target = wanted(turnedBefore && turned ? { round: last.round, up: last.up, fov: last.fov } : side)
    go(target, first ? 0 : 620)
    events.onMoved(turnedBefore && turned)
  }

  /* Names */

  const show = (el: HTMLElement, x: number, y: number, w: number, h: number) => {
    el.style.transform = `translate(${(x - w / 2).toFixed(1)}px, ${(y - h / 2).toFixed(1)}px)`
    el.style.visibility = 'visible'
  }

  function place(now: number) {
    const { space, pick, only } = input!
    const tags: Tag[] = []
    const els: (HTMLElement | undefined)[] = []
    const push = (tag: Tag, el?: HTMLElement) => {
      tags.push({ ...tag, held: held.get(tag.id) })
      els.push(el)
    }
    // The buttons in the corner, which no name may go under.
    const lens = host.parentElement?.querySelector<HTMLElement>('.exp-lens')
    if (lens) {
      const [w, h] = [lens.offsetWidth, lens.offsetHeight]
      push({ id: 'lens', w, h, spots: [[lens.offsetLeft + w / 2, lens.offsetTop + h / 2]], rank: -9 })
    }
    for (const el of plateNames) {
      const i = Number(el.dataset.plate)
      if (!shown(i)) continue
      const { w, h } = sizes.get(nameOf(el))!
      const left = corners([yOf(i)])
        .map((c) => project(c))
        .reduce((a, b) => (a[0] <= b[0] ? a : b))
      const beside: [number, number] = [left[0] - w / 2 - 10, left[1]]
      const under: [number, number] = [Math.max(w / 2 + 6, left[0] + w / 2 - 4), left[1] + h / 2 + 5]
      const spots: [number, number][] =
        only !== undefined
          ? [[w / 2 + 12, h / 2 + 12]]
          : [beside, under, ...[-12, 22, -34, 44].map((by): [number, number] => [under[0], left[1] + by])]
      push({ id: nameOf(el), w, h, spots, rank: -4, must: true }, el)
    }
    for (const el of scopeNames) {
      const s = space.scopes[Number(el.dataset.scope)]
      const { w, h } = sizes.get(nameOf(el))!
      // Where all things have a name, those come first: a scope's moves along its column, or up, for theirs.
      const spots = [0, -h, -2 * h, -3 * h].flatMap((by) =>
        [0, 0.2, -0.2, 0.4, -0.4].map((t): [number, number] => {
          const [x, y] = project(v3((s.from + s.to) / 2 + t * (s.to - s.from), yOf(only ?? 0) + 0.1, -space.depth / 2))
          return [x, y - h / 2 - 5 + by]
        }),
      )
      push({ id: nameOf(el), w, h, spots, rank: space.boxes.size > MANY ? 0 : 4 }, el)
    }
    const near = hover ? touching(hover) : undefined
    const balls: Solid[] = []
    const scale = height / (2 * view.half)
    // A name rather keeps clear of where a cable arrives, so one sees which way it goes.
    const arriving = (c: DrawnCable) => {
      const [x, y] = project(c.curve.getPointAt(Math.max(0.6, 1 - (0.46 * space.size) / c.curve.getLength())))
      balls.push({ id: `tip ${c.id}`, x, y, r: 5, soft: true })
    }
    if (cables.size < FEW_LINKS * 5) for (const c of [...cables.values(), ...pointed]) if (c.word) arriving(c)
    for (const b of boxes.values()) {
      const [x, y] = project(b.at)
      const r = 0.24 * b.to * scale
      if (b.on || near?.boxes.has(b.id)) balls.push({ id: b.id, x, y, r })
      const el = buttons.get(b.id)
      const size = sizes.get(b.id)
      if (!el || !size) continue
      if (b.step !== undefined && !calm && now < born + b.step * STEP_MS) {
        wake()
        continue
      }
      const mine = b.id === pick || b.id === hover
      if (!b.on && !mine && !near?.boxes.has(b.id) && only === undefined) continue
      const { w, h } = size
      const d = r + h / 2 + 5
      const side = w / 2 + r + 5
      const spots: [number, number][] = [
        [x, y - d],
        [x, y + d],
        [x + side, y],
        [x - side, y],
        [x + w / 2 - 6, y - d],
        [x - w / 2 + 6, y - d],
        [x + w / 2 - 6, y + d],
        [x - w / 2 + 6, y + d],
        [x, y + d + h],
      ]
      if (space.boxes.size <= MANY) {
        spots.push([x, y - d - h])
        const beside = [-0.7, 0.7].flatMap((by): [number, number][] => [
          [x - side, y + by * h],
          [x + side, y + by * h],
        ])
        const further = [-0.3, 0.3, -0.45, 0.45].flatMap((by): [number, number][] => [
          [x + by * w, y - d - h],
          [x + by * w, y + d + h],
        ])
        spots.push(...beside, ...further)
      }
      // Under the picked one, whose cables come mostly from above.
      if (b.id === pick) spots.unshift([x, y + d + 8 * space.size])
      const rank = b.id === hover ? -3 : b.id === pick ? -2 : near ? (near.boxes.has(b.id) ? 1 : 8) : b.on ? 3 : 9
      push({ id: b.id, w, h, spots, rank, must: mine }, el)
    }
    for (const c of [...cables.values(), ...pointed]) {
      if (!c.word || !c.words) continue
      if (c.step !== undefined && !calm && now < born + (c.step - 0.55) * STEP_MS) continue
      const { w, h } = c.words
      const spots = [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8].flatMap((t): [number, number][] => {
        const [x, y] = project(c.curve.getPointAt(t))
        return [
          [x, y - h / 2 - 5],
          [x + w / 2 + 8, y],
          [x - w / 2 - 8, y],
        ]
      })
      const rank = c.id === pick ? -1 : pointed.includes(c) ? 2 : near ? 9 : 6
      push({ id: `word ${c.id}`, w, h, spots, rank }, c.word)
    }
    const at = placeTags(tags, { w: width - input!.pad.right, h: height - input!.pad.bottom }, balls)
    const seen = new Set<HTMLElement>()
    held.clear()
    tags.forEach((t, i) => {
      if (at[i] < 0) return
      held.set(t.id, at[i])
      const el = els[i]
      if (!el) return
      const [x, y] = t.spots[at[i]]
      show(el, x, y, t.w, t.h)
      // A name that found room only further off gets a line to its thing.
      const solid = boxes.has(t.id) ? balls.find((b) => b.id === t.id) : undefined
      const off = solid && lineTo(solid, [x, y], t.w, t.h)
      el.toggleAttribute('data-off', off !== undefined)
      if (solid && off !== undefined) {
        el.dataset.off = solid.y > y ? 'below' : 'above'
        el.style.setProperty('--off', `${off.toFixed(1)}px`)
        el.style.setProperty('--off-x', `${(solid.x - x + t.w / 2).toFixed(1)}px`)
      }
      seen.add(el)
    })
    const all = [...buttons.values(), ...plateNames, ...scopeNames, ...(words.children as Iterable<HTMLElement>)]
    for (const el of all) if (!seen.has(el)) el.style.visibility = 'hidden'
  }

  /* Pointing at something */

  function touching(id: string): Lit {
    const out: Lit = { boxes: new Set(), links: new Set() }
    if (boxes.has(id)) out.boxes.add(id)
    for (const c of cables.values()) {
      if (c.id !== id && c.link.from !== id && c.link.to !== id) continue
      out.links.add(c.id)
      out.boxes.add(c.link.from).add(c.link.to)
    }
    return out
  }

  function point(id: string | undefined) {
    const next = id !== undefined && (boxes.has(id) || cables.has(id)) ? id : undefined
    if (next === hover || !input) return
    hover = next
    empty(over)
    pointed.forEach((c) => c.word?.remove())
    pointed = []
    beads = beads.filter((b) => !b.over)
    const near = hover ? touching(hover) : undefined
    for (const linkId of near?.links ?? []) {
      const c = cables.get(linkId)!
      if (!c.parts.length) pointed.push(cable(c.link, c.curve, over))
    }
    for (const c of pointed) if (c.word) c.words = { w: c.word.offsetWidth, h: c.word.offsetHeight }
    for (const b of boxes.values()) {
      const on = !near || near.boxes.has(b.id)
      b.parts.forEach((p) => (p.opacity = on ? 1 : 0.25))
      const { light, pick, space } = input
      const base = space.size * (b.id === pick ? 1.6 : !light || light.boxes.has(b.id) ? 1.2 : 0.62)
      b.to = b.id === hover ? Math.max(base, space.size * 1.6) : near && on ? Math.max(base, space.size * 1.2) : base
      buttons.get(b.id)?.toggleAttribute('data-dim', !on)
    }
    for (const c of cables.values()) c.parts.forEach((p) => (p.opacity = !near || near.links.has(c.id) ? 1 : 0.12))
    if (rest) rest.opacity = rest.full * (near ? 0.25 : 1)
    wake()
  }

  /* What is under a finger */

  function cablesAt(x: number, y: number, reach: number): string[] {
    // Beside a picked cable the next one is as near; round a picked box, those of the box come first.
    const { light, pick } = input!
    const among = light && !cables.has(pick!) ? light.links : undefined
    return [...cables.values()]
      .filter((c) => !among || among.has(c.id))
      .map((c) => {
        let far = Infinity
        let last: [number, number] | undefined
        for (let i = 0; i <= 24; i++) {
          const p = project(c.curve.getPointAt(0.04 + (0.92 * i) / 24))
          if (last) far = Math.min(far, toSegment([x, y], last, p))
          last = p
        }
        return { id: c.id, far }
      })
      .filter((c) => c.far <= reach)
      .sort((a, b) => a.far - b.far)
      .map((c) => c.id)
  }

  function solidAt(x: number, y: number, reach: number): string | undefined {
    let best: { id: string; far: number } | undefined
    for (const b of boxes.values()) {
      const p = project(b.at)
      const far = Math.hypot(p[0] - x, p[1] - y) - (b.on ? 6 : 0)
      if (far < Math.max(reach * Math.max(0.5, input!.space.size), 10) && (!best || far < best.far))
        best = { id: b.id, far }
    }
    return best?.id
  }

  const local = (e: { clientX: number; clientY: number }): [number, number] => {
    const r = host.getBoundingClientRect()
    return [e.clientX - r.left, e.clientY - r.top]
  }

  const fingers = new Map<number, [number, number]>()
  let hold: { x: number; y: number; moved: boolean; tag: boolean } | undefined
  let swallow = false

  /** Given to a name and yet beside it: a phone's browser moves a tap to the nearest button. */
  const onTag = (e: PointerEvent) => {
    const r = (e.target as Element).closest('button')?.getBoundingClientRect()
    return Boolean(r && e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom)
  }

  const onDown = (e: PointerEvent) => {
    if (e.button) return
    fingers.set(e.pointerId, local(e))
    flight = undefined
    if (fingers.size > 1) {
      if (hold) hold.moved = true
      return
    }
    const [x, y] = local(e)
    hold = { x, y, moved: false, tag: onTag(e) }
    swallow = !hold.tag
  }

  const moved = () => events.onMoved(true)

  function pan(dx: number, dy: number) {
    const unit = (2 * view.half) / height
    const at = view.at
      .clone()
      .addScaledVector(v3(1, 0, 0).applyQuaternion(camera.quaternion), -dx * unit)
      .addScaledVector(v3(0, 1, 0).applyQuaternion(camera.quaternion), dy * unit)
    const { width: w, depth: d, plates } = input!.space
    // Never so far that nothing is left to see.
    at.set(clamp(at.x, -w / 2, w / 2), clamp(at.y, plates[plates.length - 1], plates[0]), clamp(at.z, -d, d))
    view = { ...view, at }
  }

  function zoomAt(by: number, x = width / 2, y = height / 2) {
    const half = clamp(view.half * by, 1.2, farthest * 1.25)
    const k = 1 - half / view.half
    const [cx, cy] = [width / 2, height / 2]
    pan((cx - x) * k, (cy - y) * k)
    view = { ...view, half }
    moved()
    wake()
  }

  function turnBy(round: number, up = 0) {
    if (input!.flat || input!.only !== undefined) return
    view = { ...view, round: view.round + round, up: clamp(view.up + up, 0.06, 1.35) }
    moved()
    wake()
  }

  const onMove = (e: PointerEvent) => {
    if (!input) return
    const [x, y] = local(e)
    const was = fingers.get(e.pointerId)
    if (!was) {
      if (e.pointerType !== 'mouse') return
      const tag = (e.target as Element).closest<HTMLElement>('[data-box]')?.dataset.box
      const { solid, cable: line } = REACH.mouse
      const id = tag ?? solidAt(x, y, solid) ?? cablesAt(x, y, line)[0]
      host.toggleAttribute('data-over', Boolean(id))
      point(id)
      return
    }
    fingers.set(e.pointerId, [x, y])
    const [dx, dy] = [x - was[0], y - was[1]]
    if (fingers.size === 2) {
      const other = [...fingers].find(([id]) => id !== e.pointerId)![1]
      const before = Math.hypot(was[0] - other[0], was[1] - other[1])
      const after = Math.hypot(x - other[0], y - other[1])
      pan(dx / 2, dy / 2)
      zoomAt(clamp(before / Math.max(20, after), 0.8, 1.25), (x + other[0]) / 2, (y + other[1]) / 2)
      return
    }
    if (!hold) return
    if (!hold.moved) {
      if (Math.hypot(x - hold.x, y - hold.y) < 7) return
      hold.moved = true
      swallow = true
      // So that a drag goes on outside of the drawing.
      host.setPointerCapture(e.pointerId)
      host.setAttribute('data-turning', '')
      point(undefined)
    }
    // Seen flat or from above there is nothing to turn, so a drag moves it along.
    if (e.shiftKey || input.flat || input.only !== undefined) {
      pan(dx, e.pointerType === 'mouse' ? dy : 0)
      moved()
      wake()
    } else turnBy(-dx * 0.006, e.pointerType === 'mouse' ? dy * 0.005 : 0)
  }

  const onUp = (e: PointerEvent) => {
    fingers.delete(e.pointerId)
    const was = hold
    if (fingers.size) return
    hold = undefined
    host.removeAttribute('data-turning')
    if (e.type === 'pointercancel' || !was || was.moved || was.tag || !input) return
    const [x, y] = local(e)
    const reach = e.pointerType === 'mouse' ? REACH.mouse : REACH.touch
    const solid = solidAt(x, y, reach.solid)
    if (solid) return events.onPick(solid === input.pick ? undefined : solid)
    // Cables that lie close: another tap there picks the next.
    const lines = cablesAt(x, y, reach.cable)
    events.onPick(lines.length ? lines[(lines.indexOf(input.pick ?? '') + 1) % lines.length] : undefined)
  }

  // A drag that ends on a name isn't a click on it; a key's click has no detail.
  const onClick = (e: MouseEvent) => {
    if (e.detail && swallow) {
      e.stopPropagation()
      e.preventDefault()
    }
  }
  // The wheel scrolls the page, as anywhere; with Ctrl, or two fingers on a trackpad, it zooms.
  const onWheel = (e: WheelEvent) => {
    if (!e.ctrlKey && !e.metaKey) return
    e.preventDefault()
    zoomAt(Math.exp(clamp(e.deltaY, -60, 60) * 0.006), ...local(e))
  }
  const onLeave = () => {
    host.removeAttribute('data-over')
    if (!fingers.size && !host.contains(document.activeElement)) point(undefined)
  }

  const listening = new AbortController()
  const on = { signal: listening.signal }
  host.addEventListener('pointerdown', onDown, on)
  host.addEventListener('pointermove', onMove, on)
  host.addEventListener('pointerup', onUp, on)
  host.addEventListener('pointercancel', onUp, on)
  host.addEventListener('pointerleave', onLeave, on)
  host.addEventListener('click', onClick, { ...on, capture: true })
  host.addEventListener('wheel', onWheel, { ...on, passive: false })
  gl.domElement.addEventListener('webglcontextrestored', wake, on)

  /* Time */

  function loop(now: number) {
    frame = 0
    if (!input || width < 2) return
    let busy = false
    if (flight) {
      const { from, to, start, ms } = flight
      const t = clamp((now - start) / ms, 0, 1)
      const k = t < 0.5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2
      const mix = (a: number, b: number) => a + (b - a) * k
      view = {
        at: from.at.clone().lerp(to.at, k),
        round: mix(from.round, to.round),
        up: mix(from.up, to.up),
        half: mix(from.half, to.half),
        fov: mix(from.fov, to.fov),
      }
      if (t >= 1) flight = undefined
      busy = true
    }
    const ease = (mesh: Mesh | LineSegments, opacity: number) => {
      const m = mesh.material as Material
      const gap = opacity - m.opacity
      if (Math.abs(gap) < 0.01) m.opacity = opacity
      else {
        m.opacity = calm ? opacity : m.opacity + gap * 0.22
        busy = true
      }
    }
    for (const d of [...boxes.values(), ...cables.values(), ...pointed]) {
      const due = d.step === undefined ? 0 : born + ('link' in d ? d.step - 0.55 : d.step) * STEP_MS
      const wait = !calm && now < due
      if (wait) busy = true
      for (const p of d.parts) {
        if (wait) (p.mesh.material as Material).opacity = 0
        else ease(p.mesh, p.opacity)
      }
      if ('group' in d && Math.abs(d.to - d.scale) > 0.004) {
        d.scale = calm ? d.to : d.scale + (d.to - d.scale) * 0.25
        d.group.scale.setScalar(d.scale)
        busy = true
      }
    }
    if (rest) ease(rest.mesh, rest.opacity)
    const run = now < born + beadsFor
    for (const b of beads) {
      b.mesh.visible = run
      if (run) b.mesh.position.copy(b.curve.getPointAt((((now / 1000) * b.speed + b.phase) % 1) * b.end))
    }
    if (beads.length && run) busy = true
    if (busy || stale) {
      stale = false
      aim(camera, view)
      gl.render(scene, camera)
      place(now)
    }
    if (busy || stale) frame ||= requestAnimationFrame(loop)
  }
  let beadsFor = BEADS_MS

  function resize() {
    const [w, h] = [host.clientWidth, host.clientHeight]
    if (!w || !h || (w === width && h === height)) return false
    ;[width, height] = [w, h]
    gl.setSize(w, h, false)
    return true
  }
  const watch = new ResizeObserver(() => {
    if (resize() && input) {
      reframe()
      wake()
    }
  })
  watch.observe(host)

  // The theme can change under it: by the switch, or with the system.
  const repaint = () => {
    if (!input) return
    build()
    wake()
  }
  const themed = new MutationObserver(repaint)
  themed.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', repaint, on)
  // The names are measured again once their font is there.
  void document.fonts?.ready.then(() => {
    if (!input || listening.signal.aborted) return
    measure()
    wake()
  })

  return {
    draw(next) {
      input = next
      resize()
      build()
      const now = [next.pick, next.steps && [...next.steps.keys()].join()].join('|')
      if (now !== wave) {
        wave = now
        born = performance.now()
        beadsFor = BEADS_MS + Math.max(0, ...(next.steps?.values() ?? [])) * STEP_MS
      }
      reframe()
      wake()
    },
    point(id) {
      point(id)
      // At once: what is about to get the focus has to be there for it.
      if (input && width > 1) place(performance.now())
    },
    turn(by) {
      if (input) turnBy(by)
    },
    zoom(by) {
      if (!input) return
      const half = clamp(view.half * by, 1.2, farthest * 1.25)
      go({ ...view, half }, 200)
      moved()
    },
    home() {
      if (!input) return
      side = rested()
      go(wanted(), 520)
      events.onMoved(false)
    },
    solids: () => {
      // Where the camera goes with the next frame, if it has moved since the last.
      aim(camera, view)
      return [...boxes.values()].map((b) => {
        const [x, y] = project(b.at)
        return { id: b.id, x, y, r: (0.24 * b.to * height) / (2 * view.half) }
      })
    },
    cables: () => {
      aim(camera, view)
      return [...cables.values()]
        .filter((c) => !input?.light || input.light.links.has(c.id))
        .map((c) => ({
          id: c.id,
          points: [0.5, 0.35, 0.65, 0.2, 0.8].map((t) => {
            const [x, y] = project(c.curve.getPointAt(t))
            return { x, y }
          }),
        }))
    },
    dispose() {
      listening.abort()
      watch.disconnect()
      themed.disconnect()
      cancelAnimationFrame(frame)
      empty(world)
      empty(over)
      shared.forEach((g) => g.dispose())
      gl.dispose()
      gl.domElement.remove()
      words.remove()
      probe.remove()
      input = undefined
    },
  }
}

function toSegment(p: [number, number], a: [number, number], b: [number, number]): number {
  const [dx, dy] = [b[0] - a[0], b[1] - a[1]]
  const len = dx * dx + dy * dy
  const t = len ? clamp(((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / len, 0, 1) : 0
  return Math.hypot(p[0] - a[0] - t * dx, p[1] - a[1] - t * dy)
}
