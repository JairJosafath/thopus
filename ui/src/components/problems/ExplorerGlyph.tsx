// The little solid of each of the explorer's layers (#818), so what a box is
// shows without its plate or its colour: a goal a diamond, an actor a ball,
// what happens a cube, what exists a drum, a part a stack, a note a sheet.

const SHAPES: Record<string, { body: string; top: string }> = {
  goal: { body: 'M8 1 L14 7 L8 15 L2 7 Z', top: 'M8 1 L14 7 L8 9 L2 7 Z' },
  actor: { body: 'M8 1.5 A6.5 6.5 0 1 1 7.99 1.5 Z', top: 'M6 3.4 A2.4 1.8 0 1 1 5.99 3.4 Z' },
  action: { body: 'M8 1 L14.5 4.5 V11.5 L8 15 L1.5 11.5 V4.5 Z', top: 'M8 1 L14.5 4.5 L8 8 L1.5 4.5 Z' },
  thing: {
    body: 'M2 4 V12 A6 2.6 0 0 0 14 12 V4 A6 2.6 0 0 0 2 4 Z',
    top: 'M2 4 A6 2.6 0 0 1 14 4 A6 2.6 0 0 1 2 4 Z',
  },
  unit: {
    body: 'M8 1 L15 4.5 L12.6 5.7 L15 7 L12.6 8.3 L15 9.8 L8 14.5 L1 9.8 L3.4 8.3 L1 7 L3.4 5.7 L1 4.5 Z',
    top: 'M8 1 L15 4.5 L8 8 L1 4.5 Z',
  },
  note: { body: 'M3 1.5 H10 L13.5 5 V14.5 H3 Z', top: 'M10 1.5 V5 H13.5 Z' },
}

export function Glyph({ layer }: { layer: string }) {
  const shape = SHAPES[layer] ?? SHAPES.note
  return (
    <svg className="exp-glyph" width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
      <path className="exp-glyph-body" d={shape.body} />
      <path className="exp-glyph-top" d={shape.top} />
    </svg>
  )
}
