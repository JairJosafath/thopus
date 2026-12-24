#!/usr/bin/env bash
# title: Errors, moved items and requests of Linear and Jira
# minutes: 30
# needs: either tracker alone will do: press Enter at the other's token, and its checks are skipped
# needs: Linear: a free workspace of your own with one team (the free plan has room for two), you as its admin, and an API key with full access
# needs: Linear, for one check, optional: a second key with Read alone, limited to the team that is there
# needs: Jira: a free Jira Cloud site with a project made for this, and an API token with scopes read:jira-work, write:jira-work and read:jira-user
# needs: Jira, for one check, optional: a second token with read:jira-work alone
# check: linear-errors | #227 | What Linear answers to a wrong key, for an unknown team and for an unknown item | failure in internal/adapters/linear/graphql.go maps a code or a status wrong, and so does lineartest
# check: linear-requests | #370, #227 | Requests with a label that holds &: listed, deleted, closed as done and as not planned | the filter, IssueOpen or closedTypes in internal/adapters/linear/linear.go is wrong; the log says which
# check: linear-marker | #227 | A comment's <!-- --> markers come back unchanged | FindComment in internal/adapters/linear/linear.go never finds an answer, so a request is answered twice: MarkersLast in internal/model/problem_request.go needs a form that Linear keeps
# check: linear-moved | #227 | An item that moved to another team is left alone | own in internal/adapters/linear/linear.go is wrong, or a call goes around it
# check: linear-restricted | #227 | What Linear answers to a key that may only read, or may not see the team | failure in internal/adapters/linear/graphql.go is wrong, and so is Restricted in lineartest
# check: linear-renamed | #227 | A team whose key was changed is not found by the old one | teamField and openPages in internal/adapters/linear/linear.go must compare the key that Linear returns
# check: jira-errors | #227 | What Jira answers to a wrong token, for an unknown project and for an unknown item | failure in internal/adapters/jira/api.go maps a status or Jira's words wrong, and so does jiratest
# check: jira-requests | #370, #227 | Requests with a label that holds &: listed, deleted, closed as done and as not planned | jql or IssueOpen in internal/adapters/jira/jira.go, or pick in close.go, is wrong; the log says which
# check: jira-marker | #227 | A comment's markers come back unchanged | adfDocument or FlattenADF in internal/adapters/jira/adf.go changes them, so a request is answered twice
# check: jira-scopes | #227 | What Jira answers to a token that lacks a scope | the 401 that says "scope" in failure (internal/adapters/jira/api.go) is wrong
#
# The adapters themselves make the calls that count (linear_sitting_test.go
# and jira_sitting_test.go); this script files the items they call for.
#
# Not here: an item that moved to another Jira project. Atlassian's reference
# for "Get issue" says what happens, and TestMovedItem holds the adapter to it.
# Accept and Decline in the UI (#370) need a cluster: this sitting leaves two
# open requests for that, and says their numbers.
#
# shellcheck disable=SC2016,SC2154 # GraphQL's variables; http_status and http_body are the kit's
. "${BASH_SOURCE[0]%/*}/../lib/manual-go.sh"

LINEAR_API=https://api.linear.app/graphql
LINEAR_LABEL="$MANUAL_NAME R&D"
JIRA_LABEL="$MANUAL_NAME-R&D"

preflight() {
  tool curl "install curl"
  tool jq "install jq"
  command -v jq >/dev/null || return 0
  cleaning || go_tool
  LINEAR_KEY=${LINEAR_KEY:-} JIRA_TOKEN=${JIRA_TOKEN:-}
  if cleaning || wanted linear-errors linear-requests linear-marker linear-moved linear-restricted linear-renamed; then
    secret LINEAR_KEY "Linear's API key (Settings, Security & access, New API key), lin_api_..." -
    if [ -n "$LINEAR_KEY" ]; then linear_preflight; else without "Linear" "its checks are skipped"; fi
  fi
  if cleaning || wanted jira-errors jira-requests jira-marker jira-scopes; then
    secret JIRA_TOKEN "Jira's API token with scopes (id.atlassian.com, Security, API tokens)" -
    if [ -n "$JIRA_TOKEN" ]; then jira_preflight; else without "Jira" "its checks are skipped"; fi
  fi
  [ -n "$LINEAR_KEY$JIRA_TOKEN" ] || missing "a tracker" "give Linear's key, Jira's token or both"
}
versions() {
  [ -z "$LINEAR_KEY" ] || echo "linear: $LINEAR_ORG"
  [ -z "$JIRA_TOKEN" ] || echo "jira: $JIRA_SITE, project $JIRA_PROJECT"
}

# answered FILTER: a field of the last answer, empty for none.
answered() { printf '%s' "$http_body" | jq -r "$1 // empty" 2>/dev/null; }
# whole WHAT: stops unless the last answer is one, not an error.
whole() {
  [ "$http_status" = 200 ] && [ -z "$(answered '.errors[0].message')" ] ||
    stop "$1: Linear answers $http_status $(printf '%s' "$http_body" | head -c 600)"
}

# --- Linear ----------------------------------------------------------------------

# linear QUERY [VARIABLES]: one GraphQL call. The key goes as it is, with no Bearer.
linear() {
  http LINEAR_KEY=Authorization POST "$LINEAR_API" \
    "$(jq -cn --arg q "$1" --argjson v "${2:-null}" '{query: $q, variables: $v}')"
}
# vars NAME VALUE...: them as a JSON object.
vars() { jq -cn '$ARGS.positional as $a | [range(0; $a | length; 2) | {($a[.]): $a[. + 1]}] | add' --args "$@"; }

linear_preflight() {
  local teams
  linear 'query { viewer { admin } organization { name urlKey subscription { id } } teams(first: 100) { nodes { key name } } }'
  if [ "$http_status" != 200 ] || [ -z "$(answered .data.organization.urlKey)" ]; then
    missing "Linear's key" "Linear answers $http_status $(answered '.errors[0].message')"
    return 0
  fi
  LINEAR_ORG=$(answered .data.organization.urlKey)
  have "Linear's key, for the workspace $LINEAR_ORG"
  if [ "$(answered .data.viewer.admin)" = true ]; then have "you are an admin there"; else
    missing "an admin's key" "only an admin deletes the team that this makes"
  fi
  cleaning && return 0
  teams=$(printf '%s' "$http_body" | jq -r --arg n "$MANUAL_NAME" '.data.teams.nodes[] | select(.name | startswith($n) | not) | .key')
  if [ -z "$teams" ]; then
    missing "a team of your own" "make one, for an item to move to"
    return 0
  fi
  if [ -z "$(answered .data.organization.subscription.id)" ] && [ "$(printf '%s\n' "$teams" | wc -l)" -gt 1 ] &&
    [ "$(answered '.data.teams.nodes | length')" = "$(printf '%s\n' "$teams" | wc -l | tr -d ' ')" ]; then
    missing "room for a team" "the free plan has two, and you have two: use another workspace"
  fi
  # Deleting nothing says whether the key may write.
  linear 'mutation { issueDelete(id: "00000000-0000-4000-8000-000000000000") { success } }'
  case $(answered '.errors[0].extensions | "\(.type) \(.code)"' | tr '[:upper:]' '[:lower:]') in
    *forbidden*) missing "Linear's key may write" "make one with full access" ;;
    *) have "the key may write" ;;
  esac
  if wanted linear-moved linear-restricted; then
    setting LINEAR_OTHER_TEAM "The key of the team that an item moves to" "$(printf '%s\n' "$teams" | head -n 1)"
    if ! printf '%s\n' "$teams" | grep -qx -- "$LINEAR_OTHER_TEAM"; then
      missing "LINEAR_OTHER_TEAM" "there is no team $LINEAR_OTHER_TEAM; there are: $(printf '%s' "$teams" | tr '\n' ' ')"
      remember LINEAR_OTHER_TEAM ''
    fi
  fi
  if wanted linear-restricted; then
    secret LINEAR_RESTRICTED_KEY "A second key with the permission Read alone, limited to the team $LINEAR_OTHER_TEAM" -
    [ -n "$LINEAR_RESTRICTED_KEY" ] || without "a restricted key" "linear-restricted is skipped"
  fi
}

# linear_team: the sitting's team into $TEAM and $TEAM_ID, and its label into $LABEL_ID.
linear_team() {
  [ -n "$LINEAR_KEY" ] || skip "no Linear key was given"
  linear 'query($n: String!) { teams(filter: {name: {startsWith: $n}}, first: 1) { nodes { id key } } }' "$(vars n "$MANUAL_NAME")"
  whole "finding the team"
  TEAM_ID=$(answered '.data.teams.nodes[0].id') TEAM=$(answered '.data.teams.nodes[0].key')
  if [ -z "$TEAM_ID" ]; then
    will_make "team $MANUAL_NAME in the Linear workspace $LINEAR_ORG, with some issues and the label $LINEAR_LABEL" \
      "for the checks of a moved item: the issue $MANUAL_NAME moved, which ends in your team ${LINEAR_OTHER_TEAM:-}"
    linear 'mutation($n: String!, $k: String!) { teamCreate(input: {name: $n, key: $k}) { team { id key } } }' \
      "$(vars n "$MANUAL_NAME" k "$(new_key)")"
    whole "making the team"
    TEAM_ID=$(answered .data.teamCreate.team.id) TEAM=$(answered .data.teamCreate.team.key)
  fi
  linear 'query($n: String!, $t: ID!) { issueLabels(filter: {name: {eq: $n}, team: {id: {eq: $t}}}, first: 1) { nodes { id } } }' \
    "$(vars n "$LINEAR_LABEL" t "$TEAM_ID")"
  whole "finding the label"
  LABEL_ID=$(answered '.data.issueLabels.nodes[0].id')
  [ -z "$LABEL_ID" ] || return 0
  linear 'mutation($n: String!, $t: String!) { issueLabelCreate(input: {name: $n, teamId: $t}) { issueLabel { id } } }' \
    "$(vars n "$LINEAR_LABEL" t "$TEAM_ID")"
  whole "making the label"
  LABEL_ID=$(answered .data.issueLabelCreate.issueLabel.id)
}
# new_key: a team key that is hardly taken.
new_key() { printf 'TM%04d' $((RANDOM % 10000)); }

# linear_item WHAT: the open issue "thopus-manual WHAT" of the team, found or filed, into $ID and $NUMBER.
linear_item() {
  linear 'query($n: String!, $t: ID!) { issues(filter: {title: {eq: $n}, team: {id: {eq: $t}},
    state: {type: {nin: ["completed", "canceled", "duplicate"]}}}, first: 1) { nodes { id number } } }' \
    "$(vars n "$MANUAL_NAME $1" t "$TEAM_ID")"
  whole "finding an issue"
  ID=$(answered '.data.issues.nodes[0].id') NUMBER=$(answered '.data.issues.nodes[0].number')
  [ -z "$ID" ] || return 0
  linear 'mutation($n: String!, $t: String!, $l: String!) { issueCreate(input: {title: $n, teamId: $t, labelIds: [$l]}) { issue { id number } } }' \
    "$(vars n "$MANUAL_NAME $1" t "$TEAM_ID" l "$LABEL_ID")"
  whole "filing an issue"
  ID=$(answered .data.issueCreate.issue.id) NUMBER=$(answered .data.issueCreate.issue.number)
}
# linear_moved: an issue that was filed in the team and moved away: the
# number it had into $MOVED, and the one it has in the other team into $OTHER.
linear_moved() {
  local other
  linear 'query($n: String!, $k: String!) { issues(filter: {title: {eq: $n}, team: {key: {eq: $k}}}, first: 50) { nodes { number previousIdentifiers } } }' \
    "$(vars n "$MANUAL_NAME moved" k "$LINEAR_OTHER_TEAM")"
  whole "finding the moved issue"
  other=$(printf '%s' "$http_body" | jq -r --arg t "$TEAM-" '[.data.issues.nodes[] | .number as $n |
    .previousIdentifiers[] | select(startswith($t)) | "\($n) \(ltrimstr($t))"][0] // empty')
  if [ -n "$other" ]; then OTHER=${other% *} MOVED=${other#* }; return 0; fi
  linear 'query($k: String!) { teams(filter: {key: {eq: $k}}, first: 1) { nodes { id } } }' "$(vars k "$LINEAR_OTHER_TEAM")"
  whole "finding the other team"
  other=$(answered '.data.teams.nodes[0].id')
  linear_item moved
  MOVED=$NUMBER
  linear 'mutation($i: String!, $t: String!) { issueUpdate(id: $i, input: {teamId: $t}) { issue { number identifier previousIdentifiers } } }' \
    "$(vars i "$ID" t "$other")"
  whole "moving the issue"
  OTHER=$(answered .data.issueUpdate.issue.number)
  note "$TEAM-$MOVED is $(answered .data.issueUpdate.issue.identifier) now"
}
# linear_go TEST: with the key, the team and the label.
linear_go() {
  THOPUS_SITTING_LINEAR_KEY=$LINEAR_KEY THOPUS_SITTING_TEAM=$TEAM THOPUS_SITTING_LABEL=$LINEAR_LABEL go_sitting linear "$1"
}
# linear_for_ui: the two requests that wait for #370.
linear_for_ui() {
  local accept
  linear_item "accept me"
  accept=$NUMBER
  linear_item "decline me"
  note "For Accept and Decline in the UI on a cluster (#370), the source is"
  note "  linear: {team: $TEAM, label: \"$LINEAR_LABEL\"}, accept $accept and decline $NUMBER"
}

check_linear_errors() {
  linear_team
  linear_go TestSittingErrors
}
check_linear_requests() {
  local open deleted complete
  linear_team
  linear_item "to delete"
  deleted=$NUMBER
  linear 'mutation($i: String!) { issueDelete(id: $i) { success } }' "$(vars i "$ID")"
  whole "deleting an issue"
  linear_item "to complete"
  complete=$NUMBER
  linear_item open
  open=$NUMBER
  linear_item "to turn down"
  THOPUS_SITTING_OPEN=$open THOPUS_SITTING_DELETED=$deleted THOPUS_SITTING_COMPLETE=$complete THOPUS_SITTING_DECLINE=$NUMBER \
    linear_go TestSittingRequests
  linear_for_ui
}
check_linear_marker() {
  linear_team
  linear_item open
  THOPUS_SITTING_OPEN=$NUMBER linear_go TestSittingMarker
}
check_linear_moved() {
  linear_team
  linear_moved
  THOPUS_SITTING_MOVED=$MOVED linear_go TestSittingMoved
}
check_linear_restricted() {
  [ -n "${LINEAR_RESTRICTED_KEY:-}" ] || skip "no restricted key was given"
  linear_team
  linear_moved
  THOPUS_SITTING_RESTRICTED_KEY=$LINEAR_RESTRICTED_KEY THOPUS_SITTING_TEAM=$TEAM THOPUS_SITTING_LABEL=$LINEAR_LABEL \
    THOPUS_SITTING_OTHER_TEAM=$LINEAR_OTHER_TEAM THOPUS_SITTING_OTHER=$OTHER go_sitting linear TestSittingRestricted
}
check_linear_renamed() {
  local old
  linear_team
  linear_item open
  old=$TEAM TEAM=$(new_key)
  linear 'mutation($i: String!, $k: String!) { teamUpdate(id: $i, input: {key: $k}) { team { key } } }' "$(vars i "$TEAM_ID" k "$TEAM")"
  whole "changing the team's key"
  note "the team's key was $old and is $TEAM"
  THOPUS_SITTING_OLD_TEAM=$old THOPUS_SITTING_OPEN=$NUMBER linear_go TestSittingRenamed
  linear_for_ui
}

# --- Jira ------------------------------------------------------------------------

# jira METHOD PATH [BODY]: one call of the REST API, as the adapter makes it.
jira() { http JIRA_BASIC=Authorization "$1" "https://api.atlassian.com/ex/jira/$JIRA_CLOUD_ID/rest/api/3$2" "${3:-}"; }
jira_said() { printf '%s' "$http_body" | jq -r '[.errorMessages[]?, .errors[]?, .message?] | map(select(. != null)) | join(" ")' 2>/dev/null; }

jira_preflight() {
  local permission scope
  setting JIRA_SITE "Your Jira site, https://<your-site>.atlassian.net"
  [ -n "$JIRA_SITE" ] || return 0
  JIRA_SITE=${JIRA_SITE%/}
  http "" GET "$JIRA_SITE/_edge/tenant_info"
  JIRA_CLOUD_ID=$(answered .cloudId)
  if [ -z "$JIRA_CLOUD_ID" ]; then
    missing "a Jira Cloud site" "$JIRA_SITE/_edge/tenant_info answers $http_status, and no cloud ID"
    remember JIRA_SITE ''
    return 0
  fi
  have "the site, with the cloud ID $JIRA_CLOUD_ID"
  setting JIRA_EMAIL "The e-mail address of the token's account"
  setting JIRA_PROJECT "The key of the project made for this, such as TM"
  [ -n "$JIRA_EMAIL" ] && [ -n "$JIRA_PROJECT" ] || return 0
  hide "$JIRA_EMAIL"
  JIRA_BASIC="Basic $(printf '%s' "$JIRA_EMAIL:$JIRA_TOKEN" | base64 | tr -d '\n')"
  hide "$JIRA_BASIC"
  hide "${JIRA_BASIC#Basic }"

  jira GET /myself
  jira_scope read:jira-user
  scope=$MISSING
  jira GET "/mypermissions?projectKey=$JIRA_PROJECT&permissions=BROWSE_PROJECTS,CREATE_ISSUES,ADD_COMMENTS,TRANSITION_ISSUES,DELETE_ISSUES"
  if [ "$http_status" = 404 ]; then
    missing "the project $JIRA_PROJECT" "$(jira_said)"
    remember JIRA_PROJECT ''
  else
    jira_scope read:jira-work
    if [ "$http_status" = 200 ]; then
      for permission in BROWSE_PROJECTS CREATE_ISSUES ADD_COMMENTS TRANSITION_ISSUES DELETE_ISSUES; do
        [ "$(answered ".permissions.$permission.havePermission")" = true ] ||
          missing "the permission $permission in $JIRA_PROJECT" "give it to the account under Project settings"
      done
      [ "$MISSING" != "$scope" ] || have "the permissions in $JIRA_PROJECT"
    fi
  fi
  # An issue with no fields is refused with a 400, once the scope is there.
  jira POST /issue '{"fields": {}}'
  jira_scope write:jira-work
  if wanted jira-scopes; then
    secret JIRA_READ_TOKEN "A second token of the account, with the scope read:jira-work alone" -
    [ -n "$JIRA_READ_TOKEN" ] || without "a token without write:jira-work" "jira-scopes is skipped"
  fi
}
# jira_scope SCOPE: whether the last call, which needs it, got through.
jira_scope() {
  case $http_status in
    200 | 400) have "the token's scope $1" ;;
    *) missing "the token's scope $1" "Jira answers $http_status $(jira_said); make a token with the three scopes" ;;
  esac
}

# jira_item WHAT: an open issue "thopus-manual WHAT", the one filed before or a new one, into $KEY and $NUMBER.
jira_item() {
  local kept type
  kept=JIRA_$(printf '%s' "$1" | tr ' a-z' '_A-Z')
  KEY=$(recall "$kept")
  if [ -n "$KEY" ] && [ "${KEY%-*}" = "$JIRA_PROJECT" ]; then
    jira GET "/issue/$KEY?fields=status"
    if [ "$http_status" = 200 ] && [ "$(answered .fields.status.statusCategory.key)" != "done" ]; then
      NUMBER=${KEY##*-}
      return 0
    fi
  fi
  jira GET "/issue/createmeta/$JIRA_PROJECT/issuetypes"
  type=$(printf '%s' "$http_body" | jq -r '[.issueTypes[]? | select(.subtask | not)] | (map(select(.name == "Task")) + map(select(.name != "Epic")))[0].id // empty')
  [ -n "$type" ] || stop "the project $JIRA_PROJECT has no type of issue to file: Jira answers $http_status $(jira_said)"
  jira POST /issue "$(jq -cn --arg p "$JIRA_PROJECT" --arg t "$type" --arg s "$MANUAL_NAME $1" --arg l "$JIRA_LABEL" \
    '{fields: {project: {key: $p}, issuetype: {id: $t}, summary: $s, labels: [$l]}}')"
  KEY=$(answered .key)
  [ -n "$KEY" ] || stop "filing an issue: Jira answers $http_status $(jira_said)"
  NUMBER=${KEY##*-}
  remember "$kept" "$KEY"
  remember JIRA_KEYS "$(recall JIRA_KEYS) $KEY"
}
jira_start() {
  [ -n "$JIRA_TOKEN" ] || skip "no Jira token was given"
  [ -n "$(recall JIRA_KEYS)" ] ||
    will_make "some issues that start with $MANUAL_NAME in the project $JIRA_PROJECT on $JIRA_SITE, with the label $JIRA_LABEL"
}
jira_go() {
  THOPUS_SITTING_SITE=$JIRA_SITE THOPUS_SITTING_CLOUD_ID=$JIRA_CLOUD_ID THOPUS_SITTING_PROJECT=$JIRA_PROJECT \
    THOPUS_SITTING_LABEL=$JIRA_LABEL THOPUS_SITTING_EMAIL=$JIRA_EMAIL go_sitting jira "$1"
}

check_jira_errors() {
  [ -n "$JIRA_TOKEN" ] || skip "no Jira token was given"
  THOPUS_SITTING_JIRA_TOKEN=$JIRA_TOKEN jira_go TestSittingErrors
}
check_jira_requests() {
  local open deleted complete
  jira_start
  jira_item "to delete"
  deleted=$NUMBER
  jira DELETE "/issue/$KEY"
  same "deleting $KEY" "$http_status" 204
  jira_item "to complete"
  complete=$NUMBER
  jira_item open
  open=$NUMBER
  jira_item "to turn down"
  THOPUS_SITTING_JIRA_TOKEN=$JIRA_TOKEN THOPUS_SITTING_OPEN=$open THOPUS_SITTING_DELETED=$deleted \
    THOPUS_SITTING_COMPLETE=$complete THOPUS_SITTING_DECLINE=$NUMBER jira_go TestSittingRequests
  jira_item "accept me"
  open=$NUMBER
  jira_item "decline me"
  note "For Accept and Decline in the UI on a cluster (#370), the source is"
  note "  jira: {site: $JIRA_SITE, cloudID: $JIRA_CLOUD_ID, project: $JIRA_PROJECT, label: \"$JIRA_LABEL\"}, accept $open and decline $NUMBER"
}
check_jira_marker() {
  jira_start
  jira_item open
  THOPUS_SITTING_JIRA_TOKEN=$JIRA_TOKEN THOPUS_SITTING_OPEN=$NUMBER jira_go TestSittingMarker
}
check_jira_scopes() {
  [ -n "${JIRA_READ_TOKEN:-}" ] || skip "no second token was given"
  jira_start
  jira_item open
  THOPUS_SITTING_JIRA_READ_TOKEN=$JIRA_READ_TOKEN THOPUS_SITTING_OPEN=$NUMBER jira_go TestSittingScopes
}

# --- what it made ----------------------------------------------------------------

# The issues come before their team. Jira's search lags, so each of its issues is read by itself.
made() {
  local key found
  if [ -n "$LINEAR_KEY" ]; then
    linear 'query($n: String!) { issues(filter: {title: {startsWith: $n}}, first: 250) { nodes { id identifier title } }
      issueLabels(filter: {name: {startsWith: $n}}, first: 250) { nodes { id name } }
      teams(filter: {name: {startsWith: $n}}, first: 50) { nodes { id key name } } }' "$(vars n "$MANUAL_NAME")"
    [ "$http_status" = 200 ] && [ -z "$(answered '.errors[0].message')" ] || return 1
    printf '%s' "$http_body" | jq -r '.data | (.issues.nodes[] | "issueDelete:\(.id)\tLinear issue \(.identifier) \(.title)"),
      (.issueLabels.nodes[] | "issueLabelDelete:\(.id)\tLinear label \(.name)"),
      (.teams.nodes[] | "teamDelete:\(.id)\tLinear team \(.key) \(.name)")'
  fi
  if [ -n "$JIRA_TOKEN" ]; then
    jira GET "/search/jql?maxResults=100&fields=summary&jql=$(jq -rn --arg p "$JIRA_PROJECT" --arg n "$MANUAL_NAME" \
      '"project = \"\($p)\" AND summary ~ \"\($n)\"" | @uri')"
    [ "$http_status" = 200 ] || return 1
    found=$(answered '.issues[].key')
    for key in $(printf '%s\n' "$found" "$(recall JIRA_KEYS)" | tr ' ' '\n' | sort -u); do
      jira GET "/issue/$key?fields=summary"
      case $http_status in 200) ;; 404) continue ;; *) return 1 ;; esac
      case $(answered .fields.summary) in "$MANUAL_NAME "*) printf 'jira:%s\tJira issue %s %s\n' "$key" "$key" "$(answered .fields.summary)" ;; esac
    done
  fi
}
unmake() {
  case $1 in
    jira:*) jira DELETE "/issue/${1#*:}"; [ "$http_status" = 204 ] ;;
    *)
      linear "mutation(\$i: String!) { ${1%%:*}(id: \$i) { success } }" "$(vars i "${1#*:}")"
      [ "$(answered ".data.${1%%:*}.success")" = true ] || { answered '.errors[0].message'; return 1; }
      ;;
  esac
}
