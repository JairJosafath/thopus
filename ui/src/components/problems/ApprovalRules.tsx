// The form of what waits for a person (#994): five switches for what most people want, and a list of rules of
// one's own. It works on any list of approval rules: the app's (WhatWaits.tsx), or one crew's. Fewer rules count
// at once, so a list that lets a waiting change merge, or may, says which and takes a second click.

import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError } from '../../k8s/watch'
import type { ApprovalRequirement, ApprovalRule, Task } from '../../k8s/types'
import type { Outlook } from '../../model/approvalOutlook'
import {
  addRule,
  ASKS,
  changeRule,
  forWords,
  hiddenBy,
  linesOf,
  MAX_RULES,
  missingFiles,
  ownRules,
  putBefore,
  readRule,
  removeRule,
  sameRules,
  switchesIn,
  textOf,
  turnOff,
  turnOn,
  USUAL_LINES,
  type DependencyFiles,
  type RuleFaults,
  type RuleText,
  type SwitchKey,
} from '../../model/approvalRules'
import { listed } from '../../model/whereItGoes'
import { pageHref } from '../objects/links'
import { Button } from '../ui/kit'
import { writeError, type WriteError } from './errors'
import { FormError } from './PromptForm'
import './whereItGoes.css'
import './approvalRules.css'

const NEW_RULE: RuleText = { paths: '', labels: '', lines: '', require: 'Person' }
const lower = (text: string) => text[0].toLowerCase() + text.slice(1)
/** The pattern as a person knows the file. */
const plain = (files: string[]) => listed(files.map((f) => f.replace(/^\*/, '')))
const changes = (n: number) => (n === 1 ? '1 change' : `${n} changes`)

/** The rules in words, in their order: what everybody sees, and all that who may not change them does. */
export function RulesInWords({ rules }: { rules: ApprovalRule[] }) {
  if (!rules.length)
    return (
      <p className="panel-text">
        <strong>No change waits for you.</strong> It merges once its checks are green and the reviewer approves it.
      </p>
    )
  if (switchesIn(rules).everything === 0)
    return (
      <p className="panel-text">
        <strong>Every change waits for you</strong>, once its checks are green and the reviewer approves it.
      </p>
    )
  return (
    <>
      <ol className="rules-words">
        {rules.map((rule, i) => (
          <li key={i}>
            {forWords(rule)}: <strong>{ASKS[rule.require]}</strong>
          </li>
        ))}
      </ol>
      <p className="field-hint">
        For each file the first line that fits counts, and the strictest answer holds for the whole change. A file that
        fits none needs only the reviewer.
      </p>
    </>
  )
}

export interface ApprovalRulesProps {
  /** The rules as they are now. */
  rules: ApprovalRule[]
  dependencies: DependencyFiles
  /** Said under the switch for risky changes: who puts the label on. */
  risk?: ReactNode
  /** Under that switch: the way to have an agent put it on. */
  riskMore?: ReactNode
  /** What a new list does to the changes that wait now. */
  outlook: (next: ApprovalRule[]) => Outlook
  /** Saves `next` where the rules are still `was`. */
  save: (was: ApprovalRule[], next: ApprovalRule[]) => Promise<void>
  onDone: (said: string) => void
  onCancel: () => void
  /** Opens the form anew, on the rules as they are now. */
  onAgain: () => void
}

export function ApprovalRules(props: ApprovalRulesProps) {
  const { dependencies, outlook, save, onDone, onCancel, onAgain } = props
  const id = useId()
  // As they were when it opened: the server refuses to save over rules that changed since.
  const [was] = useState(props.rules)
  const [rules, setRules] = useState(was)
  const [typedLines, setTypedLines] = useState<string>()
  const [editing, setEditing] = useState<{ at?: number; text: RuleText; faults: RuleFaults }>()
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [stale, setStale] = useState(false)
  // The list and what it lets go that the person was shown: another one asks again.
  const [shown, setShown] = useState<string>()

  const on = switchesIn(rules)
  const all = on.everything !== undefined
  const same = sameRules(rules, was)
  const moved = stale || !sameRules(props.rules, was)
  const after = outlook(rules)
  const lets = !same && Boolean(after.merges.length || after.maybe.length || after.unread)
  const names = (tasks: Task[]) => tasks.map((t) => t.metadata.name)
  const what = JSON.stringify([rules, names(after.merges), names(after.maybe), after.unread])
  const sure = lets && shown === what
  const linesFault = typedLines === undefined ? undefined : linesOf(typedLines)
  const full = rules.length >= MAX_RULES

  function set(next: ApprovalRule[]) {
    setError(undefined)
    setRules(next)
  }
  function flip(key: SwitchKey, to: boolean) {
    if (key === 'lines') setTypedLines(undefined)
    set(to ? turnOn(rules, key, was, dependencies.files) : turnOff(rules, key))
  }
  function setLines(text: string) {
    setTypedLines(text)
    const n = linesOf(text)
    if (typeof n === 'number' && on.lines !== undefined)
      set(changeRule(rules, on.lines, { ...rules[on.lines], changedLinesOver: n }))
  }
  function keep() {
    if (!editing) return
    const { at, text } = editing
    const read = readRule(text, at === undefined ? undefined : rules[at])
    if ('faults' in read) return setEditing({ ...editing, faults: read.faults })
    set(at === undefined ? addRule(rules, read.rule) : changeRule(rules, at, read.rule))
    leave()
  }
  async function submit(e: FormEvent) {
    e.preventDefault()
    if (editing) return keep()
    if (same || sending || moved || typeof linesFault === 'string') return
    if (lets && !sure) return setShown(what)
    setSending(true)
    setError(undefined)
    try {
      await save(was, rules)
      const merged = after.merges.length
      onDone(
        `Saved. This counts from now on.${merged ? ` ${changes(merged)} that waited for you will be merged.` : ''}`,
      )
    } catch (err) {
      setStale(err instanceof ApiError && err.code === 409)
      setError(writeError(err))
      setSending(false)
    }
  }

  // The buttons that open and close a rule's fields go with them, so the keyboard goes to the list's heading.
  const list = useRef<HTMLHeadingElement>(null)
  function leave() {
    setEditing(undefined)
    list.current?.focus()
  }

  const hidden = (at: number | undefined) =>
    at === undefined || all ? null : (
      <Hidden rules={rules} at={at} off={sending || Boolean(editing)} onFirst={(by) => set(putBefore(rules, at, by))} />
    )
  const tick = (key: SwitchKey, label: string, hint: ReactNode, off = false) => (
    <div className="rules-switch">
      <label>
        <input
          type="checkbox"
          checked={on[key] !== undefined}
          disabled={off || (key !== 'everything' && all) || (on[key] === undefined && full)}
          aria-describedby={`${id}-${key}`}
          onChange={(e) => flip(key, e.target.checked)}
        />
        <span>{label}</span>
      </label>
      <div className="field-hint" id={`${id}-${key}`}>
        {hint}
      </div>
      {hidden(on[key])}
    </div>
  )
  const { files, unknown } = dependencies
  const deps = on.dependencies === undefined ? files : (rules[on.dependencies].paths ?? [])
  const missing = missingFiles(rules, files)

  return (
    <form className="where-form" onSubmit={(e) => void submit(e)} aria-label="What waits for you">
      <fieldset disabled={sending || Boolean(editing)}>
        <legend className="field-label">Wait for me</legend>
        {tick('everything', 'Everything', 'Every change waits, also a small one.')}
        <div className={all ? 'rules-off' : undefined}>
          {tick(
            'dependencies',
            'New or updated dependencies',
            <>
              {deps.length
                ? `A change to ${plain(deps)}.`
                : 'Its parts have no files with dependencies that are known here.'}
              {unknown.length
                ? ` Which files those are in ${listed(unknown)} isn’t known here: add them as a rule of your own.`
                : null}
            </>,
            !deps.length,
          )}
          {missing.length && !all ? (
            <p className="where-fault rules-under">
              There is also {plain(missing)} now, which this leaves out.{' '}
              <Button
                variant="secondary"
                size="s"
                onClick={() =>
                  set(changeRule(rules, on.dependencies!, { ...rules[on.dependencies!], paths: [...deps, ...missing] }))
                }
              >
                Add {missing.length > 1 ? 'them' : 'it'}
              </Button>
            </p>
          ) : null}
          {tick(
            'risk',
            'What is called risky',
            <>
              A change for an issue with the label risk/high. {props.risk} It goes on counting when an agent takes the
              label off; you can take it back by taking it off yourself.
            </>,
          )}
          {props.riskMore}
          {tick(
            'lines',
            'Big changes',
            on.lines === undefined ? (
              `More than ${USUAL_LINES} lines, added and deleted. You can choose the number.`
            ) : (
              <span className="rules-lines">
                More than{' '}
                <input
                  className="input"
                  inputMode="numeric"
                  aria-label="Lines a change may have"
                  aria-invalid={typeof linesFault === 'string' || undefined}
                  disabled={all}
                  value={typedLines ?? rules[on.lines].changedLinesOver}
                  onChange={(e) => setLines(e.target.value)}
                />{' '}
                lines, added and deleted.
                {typeof linesFault === 'string' ? <span className="where-fault">{linesFault}</span> : null}
              </span>
            ),
          )}
        </div>
      </fieldset>
      <fieldset disabled={sending || Boolean(editing)} className={all ? 'rules-off' : undefined}>
        <legend className="field-label">Needs nobody</legend>
        {tick(
          'docs',
          'Documentation',
          'A change to files that end in .md, and to nothing else, merges on green checks alone: no agent reviews it either.',
        )}
      </fieldset>
      <div className={all ? 'rules-own rules-off' : 'rules-own'} role="group" aria-label="Rules of your own">
        <h3 className="field-label" ref={list} tabIndex={-1}>
          Rules of your own
        </h3>
        {ownRules(rules).length ? (
          <ol>
            {ownRules(rules).map((at) => (
              <li key={at}>
                {editing?.at === at ? (
                  <RuleEditor {...editing} onChange={setEditing} onKeep={keep} onCancel={leave} />
                ) : (
                  <>
                    <span className="rules-line">
                      {forWords(rules[at])}: <strong>{ASKS[rules[at].require]}</strong>
                    </span>
                    <span className="rules-line-buttons">
                      <Button
                        variant="ghost"
                        size="s"
                        aria-label={`Change the rule: ${forWords(rules[at])}`}
                        disabled={sending || Boolean(editing) || all}
                        onClick={() => setEditing({ at, text: textOf(rules[at]), faults: {} })}
                      >
                        Change
                      </Button>
                      <Button
                        variant="ghost"
                        size="s"
                        aria-label={`Take out the rule: ${forWords(rules[at])}`}
                        disabled={sending || Boolean(editing) || all}
                        onClick={() => {
                          set(removeRule(rules, at))
                          list.current?.focus()
                        }}
                      >
                        Take out
                      </Button>
                    </span>
                    {hidden(at)}
                  </>
                )}
              </li>
            ))}
          </ol>
        ) : editing ? null : (
          <p className="field-hint">None. For a folder, a kind of file or a label that the switches don’t have.</p>
        )}
        {editing && editing.at === undefined ? (
          <RuleEditor {...editing} onChange={setEditing} onKeep={keep} onCancel={leave} />
        ) : null}
        {editing ? null : full ? (
          <p className="field-hint">That is the most: {MAX_RULES} rules.</p>
        ) : (
          <div className="form-row">
            <Button
              variant="secondary"
              size="s"
              disabled={sending || all}
              onClick={() => setEditing({ text: NEW_RULE, faults: {} })}
            >
              Add a rule
            </Button>
          </div>
        )}
        {all && rules.length > 1 ? (
          <p className="field-hint">While everything waits, the rest makes no difference. It is kept for later.</p>
        ) : null}
      </div>
      <ul className="go-back-means">
        <li>What you save counts at once, also for work that is under way.</li>
        <li>The reviewer can still send you a change that no rule holds.</li>
        <li>
          No rule holds an agent’s change to the files that guard your app, such as its checks, or an update of its
          quality standard: those need the reviewer.
        </li>
      </ul>
      <div aria-live="polite">{lets ? <Lets after={after} /> : null}</div>
      <div className="form-row where-buttons">
        {moved ? (
          <Button variant="primary" size="s" onClick={onAgain}>
            Look again
          </Button>
        ) : (
          <Button
            variant="primary"
            size="s"
            type="submit"
            disabled={sending || same || Boolean(editing) || typeof linesFault === 'string'}
            // The second press of a double click is no second thought.
            onClick={(e) => {
              if (e.detail > 1) e.preventDefault()
            }}
          >
            {sending
              ? 'Saving…'
              : !sure
                ? 'Save'
                : after.merges.length
                  ? `Save, and merge ${changes(after.merges.length)}`
                  : 'Save anyway'}
          </Button>
        )}
        <Button variant="ghost" size="s" disabled={sending} onClick={onCancel}>
          Cancel
        </Button>
        {same && !moved ? <span className="field-hint">That is how it is now.</span> : null}
        {editing ? <span className="field-hint">Finish your rule first.</span> : null}
      </div>
      {moved && !error ? (
        <p className="where-fault">Somebody changed this while you had it open. Look at it as it is now.</p>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </form>
  )
}

/** The changes that a new list lets merge, and those it may. */
export function Lets({ after: { merges, maybe, unread } }: { after: Outlook }) {
  return (
    <div className="where-fault rules-lets">
      {merges.length ? (
        <>
          <p>
            <strong>
              {changes(merges.length)} that {merges.length > 1 ? 'wait' : 'waits'} for you now will be merged:
            </strong>
          </p>
          <Tasks tasks={merges} />
        </>
      ) : null}
      {maybe.length ? (
        <>
          <p>
            <strong>
              {changes(maybe.length)} that {maybe.length > 1 ? 'wait' : 'waits'} for you now may be merged.
            </strong>{' '}
            Whether another rule holds {maybe.length > 1 ? 'them' : 'it'} shows only once you save:
          </p>
          <Tasks tasks={maybe} />
        </>
      ) : null}
      {unread ? (
        <p>
          <strong>Which changes wait for you now can’t be read.</strong> Some of them may be merged.
        </p>
      ) : null}
    </div>
  )
}

function Tasks({ tasks }: { tasks: Task[] }) {
  return (
    <ul>
      {tasks.map(({ metadata, spec, status }) => (
        <li key={metadata.name}>
          <a href={pageHref(metadata.namespace ?? '', 'Task', metadata.name)}>
            {spec.issue ? `#${spec.issue} ` : ''}
            {status?.issueTitle?.trim() || metadata.name}
          </a>
        </li>
      ))}
    </ul>
  )
}

/** Why a rule doesn't count, or not for all its files, with the way out. */
function Hidden({
  rules,
  at,
  off,
  onFirst,
}: {
  rules: ApprovalRule[]
  at: number
  /** While a rule is being written, which is known by its place in the list. */
  off: boolean
  onFirst: (by: number) => void
}) {
  const hidden = hiddenBy(rules, at)
  if (!hidden) return null
  const by = rules[hidden.by]
  const words = `“${forWords(by)}: ${ASKS[by.require]}”`
  return (
    <p className="where-fault rules-under">
      {hidden.whole
        ? `This makes no difference: ${words} comes before it and is for the same.`
        : `Not for files that ${words} is for too: that comes first.`}{' '}
      {by.require === rules[at].require ? null : (
        <Button variant="secondary" size="s" disabled={off} onClick={() => onFirst(hidden.by)}>
          Put this first
        </Button>
      )}
    </p>
  )
}

interface Editing {
  at?: number
  text: RuleText
  faults: RuleFaults
}

const WHO: Record<ApprovalRequirement, string> = {
  Person: 'It waits for me',
  Reviewer: 'The reviewer is enough',
  None: 'Nobody: green checks are enough',
}

/** One rule: files, labels, size, and who. Each field left empty is any. */
function RuleEditor({
  at,
  text,
  faults,
  onChange,
  onKeep,
  onCancel,
}: Editing & { onChange: (next: Editing) => void; onKeep: () => void; onCancel: () => void }) {
  const id = useId()
  const first = useRef<HTMLTextAreaElement>(null)
  useEffect(() => first.current?.focus(), [])
  const set = (field: keyof RuleText, value: string) =>
    onChange({ at, text: { ...text, [field]: value } as RuleText, faults: { ...faults, [field]: undefined } })
  const field = (key: 'paths' | 'labels' | 'lines', label: string, hint: string, tall: boolean) => {
    const shared = {
      id: `${id}-${key}`,
      className: 'input',
      value: text[key],
      spellCheck: false,
      autoComplete: 'off',
      'aria-invalid': faults[key] ? true : undefined,
      'aria-describedby': `${id}-${key}-hint`,
    }
    return (
      <div className="rules-field">
        <label className="field-label" htmlFor={`${id}-${key}`}>
          {label}
        </label>
        {tall ? (
          <textarea
            {...shared}
            ref={key === 'paths' ? first : undefined}
            rows={2}
            onChange={(e) => set(key, e.target.value)}
          />
        ) : (
          <input {...shared} inputMode="numeric" onChange={(e) => set(key, e.target.value)} />
        )}
        <p className={faults[key] ? 'where-fault' : 'field-hint'} id={`${id}-${key}-hint`}>
          {faults[key] ?? hint}
        </p>
      </div>
    )
  }
  const read = readRule(text)
  return (
    <div className="rules-editor" role="group" aria-label={at === undefined ? 'A new rule' : 'Change this rule'}>
      {field(
        'paths',
        'Files',
        'One on each line: a file, a folder that ends in /, or a pattern. A * is any text, as in *.sql. Where parts share a repository, start with *. Empty is every file.',
        true,
      )}
      {field(
        'labels',
        'Labels on the issue',
        'One on each line: any one of them is enough. Empty is every change.',
        true,
      )}
      {field('lines', 'More lines than', 'Added and deleted together. Empty is any size.', false)}
      <div className="rules-field">
        <label className="field-label" htmlFor={`${id}-who`}>
          Who must approve
        </label>
        <select
          id={`${id}-who`}
          className="input"
          value={text.require}
          onChange={(e) => set('require', e.target.value)}
        >
          {(Object.keys(WHO) as ApprovalRequirement[]).map((r) => (
            <option key={r} value={r}>
              {WHO[r]}
            </option>
          ))}
        </select>
      </div>
      {text.labels.trim() && text.require !== 'Person' ? (
        <p className="field-hint">
          A label that asks for less counts only when somebody who may write to the repository put it on, not an agent.
        </p>
      ) : null}
      {'rule' in read ? (
        <p className="field-hint">
          So: {lower(forWords(read.rule))} {ASKS[read.rule.require]}.
        </p>
      ) : null}
      <div className="form-row where-buttons">
        <Button variant="secondary" size="s" onClick={onKeep}>
          {at === undefined ? 'Add this rule' : 'Keep this change'}
        </Button>
        <Button variant="ghost" size="s" onClick={onCancel}>
          Leave it
        </Button>
      </div>
    </div>
  )
}
