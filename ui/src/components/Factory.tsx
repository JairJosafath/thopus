// The type of an object's link the factory's panels take. The Work area that
// used it became the operator's homes (components/Operator.tsx, #571), and the
// Overview's headline numbers left with the Overview (#576).

/** The page of an object, by namespace, kind and name; undefined for a kind without one. */
export type ObjectHref = (ns: string, kind: string, name: string) => string | undefined
