# Cross-language principles

What holds in any language. GDScript specifics live in `gdscript.md`; where it is
stricter, it wins. The keys at the bottom name the sources.

## Consistency

- **Match the surrounding code**, even if you would choose differently. [LLVM]
- **Look different only when different.** Same idea, same shape and name. [Rust]
- **Warnings are errors.** Fix the code instead of silencing the tool. [LLVM]

## Naming

- **Names are documentation:** English, descriptive, no cryptic abbreviations.
  [GNU], [Kernel]
- **Short names only for short scopes.** [Kernel]
- **Verbs for actions, nouns for values.** Booleans read as claims. [LLVM]
- **No `util`, `common`, `helpers`, `manager`.** Name the actual idea. [review]
- **Don't repeat context** the reader already has. [review]

## Small units

- **One function, one job.** If it needs "and" to describe it, split it.
  [Kernel], [CppCG]
- **Short functions:** about one screen, at most 3 levels of nesting. [Kernel]
- **Early return over nesting; no `else` after `return`.** [LLVM]
- **Prefer pure functions**, which take what they need and return the result.
  [CppCG]

## Comments

- **Comments say why, code says what.** [CppCG], [Kernel]
- **Don't explain bad code; rewrite it.** [Kernel]
- **Document what isn't obvious:** units, edge cases, who frees what. [GNU]
- **No TODO without an issue number.** [review]

## State and resources

- **No hidden global state.** Pass in the clock, the seed and the settings.
  [CppCG]
- **No magic numbers.** Name them. [CppCG]
- **Every resource has one owner that releases it.** [CppCG]
- **One source of truth.** Don't copy live state; work it out. [review]

## Errors

- **Fail loudly and early.** Never swallow an error. [GNU]
- **Useful messages:** what happened, with which input, what to do next. [GNU]
- **Handle all input:** empty, huge, malformed. [GNU]

## Simplicity

- **Write what you need and no more, but do it right.** [review]
- **No dead or commented-out code.** Version control remembers. [review]
- **Don't rebuild what the engine has.** [Kernel], [CppCG]

## Tests

- **Write the failing test first**; every feature ships with tests. [review]
- **Tests stand alone**; repeating yourself in tests is fine. [review]

## Source keys

- [LLVM] https://llvm.org/docs/CodingStandards.html
- [Kernel] https://docs.kernel.org/process/coding-style.html
- [CppCG] https://isocpp.github.io/CppCoreGuidelines/CppCoreGuidelines
- [Rust] https://rust-lang.github.io/api-guidelines/naming.html
- [GNU] https://www.gnu.org/prep/standards/standards.html
- [review] thopus's own, for the reviewer to judge
