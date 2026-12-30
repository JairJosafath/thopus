#!/usr/bin/env bash
# Seeds the test Gitea. `make seed` runs it as Job gitea/seed (see job.yaml):
#   1. waits for the Gitea API and checks the admin credentials;
#   2. creates the organizations for the templates and for each project. It uses only
#      those it made (take_org): a project whose name another organization has is
#      left out of every step below, and the seed fails at its end, saying how to go on;
#   3. pushes and tags each template in versions.txt that is not tagged yet;
#   4. stores an admin access token as Secret gitea-credentials in each project's
#      namespace;
#   5. stores the templates organization's runner registration token as Secret
#      gitea/gitea-runner for the shared CI runners, unless RUNNER_SECRET is
#      empty;
#   6. with PROJECT_OBJECTS=true (the Helm chart), creates Project PROJECT in
#      each project's namespace when it has none, so the UI can take a Problem
#      there; it never changes or deletes one;
#   7. with SHARE_SECRETS=true (the Helm chart), labels each project's namespace
#      factory.thopus.io/shared-secrets=true, which opts it in to the Secrets the
#      operator shares (claude-credentials, the pull Secrets).
#   8. with TEAM_MAP set (the chart's gitea.auth.oidc.groupTeamMap), creates
#      each team it names that its organization lacks, so Gitea's OpenID
#      Connect sign-in has a team to put a group's people in (#613); it never
#      changes a team that exists;
#   9. with CATALOG set (the Helm chart), applies that file's GitProviders,
#      catalog and Agents in place (catalog.sh), last, once the templates are
#      tagged and the credentials stored.
# With STARTER=true (starter.sh) it sets up one project beside a seed that did or does
# all of this: only PROJECTS' organization, credentials and CATALOG. It waits for the
# templates instead of pushing them, takes no organization that it
# didn't make for this project, and leaves in STARTER_WHY a word for why it failed.
# With CREDENTIALS_DIR set (`make seed-local`), step 4 writes each project's
# token to CREDENTIALS_DIR/PROJECT.env instead, step 5 is skipped, and the
# script needs no kubectl.
# Every step looks before it acts, so a second run changes nothing.
set -euo pipefail

GITEA_URL=${GITEA_URL:-http://gitea.gitea.svc.cluster.local:3000}
# Seconds to wait for Gitea to answer: on a fresh Helm install its image may
# still be pulling when the seed starts.
GITEA_WAIT=${GITEA_WAIT:-120}
# The admin credentials come from Secret gitea-admin (see job.yaml).
for var in GITEA_USERNAME GITEA_PASSWORD; do
  [ -n "${!var:-}" ] || { echo "set $var (from Secret gitea-admin)" >&2; exit 1; }
done
TEMPLATES_DIR=${TEMPLATES_DIR:-/templates}
TEMPLATE_ORG=${TEMPLATE_ORG:-templates}
# The projects, space-separated: each one's organization holds its Unit
# repositories, and its namespace (same name) gets the credentials Secret.
# PROJECTS="" seeds only the templates, with no kubectl (hack/gitea-local.sh).
PROJECTS=${PROJECTS-${PROJECT:-webshop}}
CREDENTIALS_SECRET=${CREDENTIALS_SECRET:-gitea-credentials}
# Where a starter keeps which organization it made for the project.
ORG_SECRET=gitea-organization
# Enough to create repositories in an organization and push to them over HTTP;
# read:user lets the operator (and this script) check the token with GET /user;
# write:admin lets the operator make each Unit's agent bot user; write:issue
# lets it label, comment on and close issues, and comment on pull requests;
# write:package lets it publish a released Unit's Go module.
TOKEN_SCOPES=${TOKEN_SCOPES:-write:admin,write:issue,write:organization,write:package,write:repository,read:user}
# File mode: each project's credentials go to CREDENTIALS_DIR/PROJECT.env (mode
# 0600) as THOPUS_GITEA_URL, THOPUS_GITEA_USERNAME, THOPUS_GITEA_TOKEN and
# THOPUS_GITEA_TOKEN_SCOPES, not to a Secret; there is no runner to register.
CREDENTIALS_DIR=${CREDENTIALS_DIR:-}
RUNNER_SECRET=${RUNNER_SECRET-gitea-runner}
STARTER=${STARTER:-false}
STARTER_WHY=${STARTER_WHY:-}
if [[ -n $CREDENTIALS_DIR ]]; then RUNNER_SECRET=""; fi
RUNNER_NAMESPACE=${RUNNER_NAMESPACE:-gitea}
PROJECT_OBJECTS=${PROJECT_OBJECTS:-false}
if [[ -n $CREDENTIALS_DIR ]]; then PROJECT_OBJECTS=false; fi
SHARE_SECRETS=${SHARE_SECRETS:-false}
if [[ -n $CREDENTIALS_DIR ]]; then SHARE_SECRETS=false; fi
SHARED_LABEL=factory.thopus.io/shared-secrets
# The groups' teams, JSON {group: {organization: [team, ...]}}; empty: none.
TEAM_MAP=${TEAM_MAP:-}
# The chart's ConfigMap thopus-catalog, mounted; empty: none.
CATALOG=${CATALOG:-}
if [[ -n $CREDENTIALS_DIR ]]; then CATALOG=""; fi

export GIT_AUTHOR_NAME="thopus seed" GIT_AUTHOR_EMAIL="seed@factory.thopus.io"
export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"
export GIT_TERMINAL_PROMPT=0

log() { printf '%s seed: %s\n' "$(date -u +%H:%M:%S)" "$*"; }
die() { log "ERROR: $*" >&2; exit 1; }
# die_as WHY WORDS: dies, with WHY for the operator (internal/model/starter.go).
die_as() {
  if [[ -n $STARTER_WHY ]]; then printf '%s' "$1" >"$STARTER_WHY" || true; fi
  die "$2"
}

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# Admin basic auth, kept off the command line: curl reads the header from a
# file and git from environment config.
basic=$(printf '%s:%s' "$GITEA_USERNAME" "$GITEA_PASSWORD" | base64 | tr -d '\n')
(umask 077 && printf 'Authorization: Basic %s\n' "$basic" > "$WORK/auth")
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=http.extraHeader
export GIT_CONFIG_VALUE_0="Authorization: Basic $basic"

# api METHOD PATH [JSON]: calls the Gitea API as the admin; sets STATUS and BODY.
# With FOLLOW set it follows a redirect, as from the old name of an organization.
api() {
  local method=$1 path=$2 data=${3:-}
  local args=(-sS -o "$WORK/body" -w '%{http_code}' -X "$method"
    -H @"$WORK/auth" -H 'Accept: application/json' ${FOLLOW:+-L})
  if [[ -n $data ]]; then
    args+=(-H 'Content-Type: application/json' --data "$data")
  fi
  STATUS=$(curl "${args[@]}" "$GITEA_URL/api/v1$path")
  BODY=$(cat "$WORK/body")
}

# expect WHAT CODE...: stops unless the last call returned one of the codes.
expect() {
  local what=$1 code
  shift
  for code; do [[ $STATUS == "$code" ]] && return 0; done
  die "$what: HTTP $STATUS: $BODY"
}

wait_for_gitea() {
  log "Waiting for Gitea at $GITEA_URL"
  local deadline=$((SECONDS + GITEA_WAIT))
  while ((SECONDS < deadline)); do
    if curl -fs -o /dev/null "$GITEA_URL/api/healthz"; then
      api GET /user
      expect "Signing in as $GITEA_USERNAME" 200
      log "Gitea $(curl -fsS "$GITEA_URL/api/v1/version" | jq -r .version) is up; signed in as $GITEA_USERNAME"
      return
    fi
    sleep 2
  done
  die_as git-host-down "Gitea did not become healthy within ${GITEA_WAIT}s"
}

# project_org_description PROJECT: what its organization says of itself.
project_org_description() { echo "Unit repositories of project $1"; }

# every_page PATH: every entry of a list of the API, as one JSON array in BODY.
every_page() {
  local page=1 all="$WORK/pages"
  : >"$all"
  while true; do
    api GET "$1?limit=50&page=$page"
    expect "Listing $1" 200
    [[ $(jq length <<<"$BODY") != 0 ]] || break
    printf '%s\n' "$BODY" >>"$all"
    page=$((page + 1))
  done
  BODY=$(jq -sc 'add // []' "$all")
}

# org_variable ORG: the Actions variable of the admin's own account that says which
# organization the seed uses under this name.
org_variable() { printf 'THOPUS_ORG_%s' "$1" | tr '[:lower:]' '[:upper:]' | tr -c 'A-Z0-9_' _; }

# org_record ORG: what is noted of the organization that was made under this name, as
# ORG_ID, Gitea's ID of it, or before there is one ORG_MARK. Both empty: none was made.
#   The seed notes it in Gitea, where nobody but the admin can: in a variable of the admin's
#     account. So it goes along with Gitea's database, whose IDs these are, into a backup.
#   A starter notes it in Secret ORG_SECRET of the project's namespace, or in file
#     mode in CREDENTIALS_DIR/PROJECT.org.
org_record() {
  local record="" file="$CREDENTIALS_DIR/$1.org"
  ORG_MARK="" ORG_ID=""
  if [[ $STARTER != true ]]; then
    api GET "/user/actions/variables/$(org_variable "$1")"
    expect "Reading variable $(org_variable "$1")" 200 404
    [[ $STATUS != 200 ]] || record=$(jq -r '.data | gsub("\\s"; "")' <<<"$BODY")
    if [[ $record =~ ^[0-9]+$ ]]; then ORG_ID=$record; else ORG_MARK=${record#making-}; fi
    return
  fi
  if [[ -z $CREDENTIALS_DIR ]]; then
    record=$(kubectl -n "$1" get --ignore-not-found secret "$ORG_SECRET" -o json) ||
      die "Could not read Secret $1/$ORG_SECRET"
    [[ -z $record ]] || record=$(jq -r '[.data.mark, .data.id] | map(. // "" | @base64d) | join(" ")' <<<"$record")
  elif [[ -f $file ]]; then
    record=$(cat "$file")
  fi
  ORG_MARK=${record%% *} ORG_ID=${record#* }
}

# keep_org_record ORG MARK [ID]
keep_org_record() {
  if [[ $STARTER != true ]]; then
    local value variable
    variable=$(org_variable "$1")
    value=$(jq -nc --arg v "${3:-making-$2}" '{value: $v}')
    api PUT "/user/actions/variables/$variable" "$value"
    [[ $STATUS != 404 ]] || api POST "/user/actions/variables/$variable" "$value"
    expect "Writing variable $variable" 201 204
    return
  fi
  if [[ -n $CREDENTIALS_DIR ]]; then
    mkdir -p "$CREDENTIALS_DIR"
    (umask 077 && printf '%s %s' "$2" "${3:-}" >"$CREDENTIALS_DIR/$1.org")
    return
  fi
  jq -n --arg name "$ORG_SECRET" --arg mark "$2" --arg id "${3:-}" '
    {apiVersion: "v1", kind: "Secret", metadata: {name: $name}, stringData: {mark: $mark, id: $id}}' |
    kubectl -n "$1" apply --server-side --field-manager=thopus-seed --force-conflicts -f - >/dev/null
}

# made_by_earlier_release ORG ID NAME: whether the seed of a release that noted nothing made
# the organization ORG, which has the name NAME now. Its owners, members and description don't tell, since an owner
# writes them. Two things do, which no owner can write:
#   - Gitea counts people and organizations in one row and gives no ID twice. When every
#     ID before this one is an organization's or an administrator's, nobody else had an
#     account yet to make it with. So it is with what the first seed made.
#   - The admin's account has the token that the seed made for the project, after it had the
#     organization: any project's token, for the templates. An organization younger than the
#     token came later. And one that the seed made has the admin among its owners.
made_by_earlier_release() {
  local org=$1 id=$2 name=$3 orgs token created owners
  every_page /admin/orgs
  orgs=$BODY
  every_page /admin/users
  if jq -e --argjson orgs "$orgs" --argjson id "$id" '
      ([$orgs[], (.[] | select(.is_admin))] | map({key: "\(.id)", value: true}) | from_entries) as $known
      | all(range(1; $id); $known["\(.)"] == true)' <<<"$BODY" >/dev/null; then
    return 0
  fi
  api GET "/users/$name"
  expect "Looking up when organization $org was made" 200
  created=$(jq -r .created <<<"$BODY")
  token=thopus-$org
  [[ $org != "$TEMPLATE_ORG" ]] || token=""
  every_page "/users/$GITEA_USERNAME/tokens"
  jq -e --arg token "$token" --arg created "$created" '
    def seconds: capture("^(?<at>.{19})(\\.[0-9]+)?(Z|(?<sign>[+-])(?<h>[0-9]{2}):(?<m>[0-9]{2}))$")
      | (.at + "Z" | fromdateiso8601)
        - (if .sign == null then 0 else ((.h | tonumber) * 3600 + (.m | tonumber) * 60) * (if .sign == "-" then -1 else 1 end) end);
    any(.[]; (if $token == "" then .name | startswith("thopus-") else .name == $token end)
      and (.created_at | seconds) >= ($created | seconds))' <<<"$BODY" >/dev/null || return 1
  every_page "/orgs/$name/teams"
  owners=$(jq -r '[.[] | select(.name == "Owners") | .id][0] // empty' <<<"$BODY")
  [[ -n $owners ]] || return 1
  api GET "/teams/$owners/members/$GITEA_USERNAME"
  expect "Looking up the owners of organization $org" 200 404
  [[ $STATUS == 200 ]]
}

# take_org ORG DESCRIPTION: makes the organization, or takes the one that is there when it was
# made here. The name is a person's choice, and where people sign in to Gitea any
# of them may have made an organization of that name before, with any description and
# members, and webhooks or keys that stay. So one that is there is taken only by what no
# owner of an organization can write: Gitea's ID of it, on record (org_record). A
# first run that ended between making it and keeping the ID knows it by a random mark,
# which was on record before the organization was there, and nowhere else.
# Else it changes nothing and sets REFUSAL to the reason, REFUSAL_WHY to its word, and
# REFUSAL_ID to the ID of an organization that whoever runs the install may let it use.
take_org() {
  local org=$1 description=$2 id="" name="" ours=false
  REFUSAL="" REFUSAL_WHY=name-taken REFUSAL_ID=""
  org_record "$org"
  FOLLOW=1 api GET "/orgs/$org"
  expect "Looking up organization $org" 200 404
  if [[ $STATUS == 200 ]]; then
    id=$(jq -r .id <<<"$BODY")
    name=$(jq -r .name <<<"$BODY")
    [[ $id =~ ^[1-9][0-9]*$ ]] || die "Gitea gives organization $org no ID: $id"
    if [[ -n $ORG_ID ]]; then
      if [[ $id == "$ORG_ID" ]]; then ours=true; fi
    elif [[ -n $ORG_MARK ]]; then
      if [[ $(jq -r .description <<<"$BODY") == "$description ($ORG_MARK)" ]]; then ours=true; fi
    elif [[ $STARTER != true ]] && made_by_earlier_release "$org" "$id" "$name"; then
      ours=true
    fi
    if [[ ${name,,} != "${org,,}" ]]; then
      # Gitea leads from an organization's old name to its new one until another has the old.
      if [[ $ours == true ]]; then
        REFUSAL="Organization $org has the name $name in Gitea now; give it its old name back"
        return
      fi
      id=""
    elif [[ $ours != true ]]; then
      REFUSAL="Organization $org is there and the seed didn't make it" REFUSAL_ID=$id
      return
    elif [[ -z $ORG_MARK || -n $ORG_ID ]]; then
      log "Organization $org exists"
      [[ -n $ORG_ID ]] || keep_org_record "$org" "" "$id"
      return
    else
      log "Organization $org is there from a run that ended early"
    fi
  fi
  if [[ -z $id ]]; then
    ORG_MARK=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
    keep_org_record "$org" "$ORG_MARK"
    api POST /orgs "$(jq -nc --arg u "$org" --arg d "$description ($ORG_MARK)" \
      '{username: $u, description: $d, visibility: "public"}')"
    if [[ $STATUS == 422 ]]; then
      REFUSAL="Gitea refuses an organization named $org: $BODY" REFUSAL_WHY=name-refused
      return
    fi
    expect "Creating organization $org" 201
    id=$(jq -r .id <<<"$BODY")
    [[ $id =~ ^[1-9][0-9]*$ ]] || die "Gitea gives organization $org no ID: $id"
    log "Created organization $org"
  fi
  keep_org_record "$org" "$ORG_MARK" "$id"
  # The mark has done its work; the description is for people.
  api PATCH "/orgs/$org" "$(jq -nc --arg d "$description" '{description: $d, visibility: "public"}')"
  expect "Describing organization $org" 200
}

# how_to_use ORG ID: how whoever runs the install lets the seed use the organization
# that is there.
how_to_use() {
  printf '%s' "To use it as it is, first look at its owners, webhooks, deploy keys, secrets and variables, which all stay." \
    " Then sign in to Gitea as $GITEA_USERNAME, open Settings, Actions, Variables, and add a variable $(org_variable "$1")" \
    " with the value $2, or change the one there. Then run the upgrade again"
}

# ensure_own_org PROJECT: its organization, for a starter.
ensure_own_org() {
  [[ $1 != "$TEMPLATE_ORG" ]] || die_as name-taken "Organization $1 holds the templates"
  take_org "$1" "$(project_org_description "$1")"
  [[ -z $REFUSAL ]] || die_as "$REFUSAL_WHY" "$REFUSAL"
}

# ensure_orgs: the templates' organization, without which nothing goes on, and each project's.
# READY gets the projects that have theirs, REFUSED the others.
ensure_orgs() {
  local project
  take_org "$TEMPLATE_ORG" "Template repositories for the thopus catalog"
  if [[ -n $REFUSAL ]]; then
    die "$REFUSAL${REFUSAL_ID:+. $(how_to_use "$TEMPLATE_ORG" "$REFUSAL_ID")}"
  fi
  READY="" REFUSED=""
  for project in $PROJECTS; do
    take_org "$project" "$(project_org_description "$project")"
    if [[ -z $REFUSAL ]]; then READY+="${READY:+ }$project"; continue; fi
    REFUSED+="${REFUSED:+ }$project"
    REFUSAL+=", so project $project is not set up"
    if [[ -n $REFUSAL_ID ]]; then
      REFUSAL+=". Give the project another name in gitea.projects, or have the organization renamed or deleted in Gitea. $(how_to_use "$project" "$REFUSAL_ID")"
    fi
    log "ERROR: $REFUSAL" >&2
  done
}

# wait_for_templates: until every template of versions.txt has its tag, which the
# chart's own seed pushes.
wait_for_templates() {
  local name version _ deadline=$((SECONDS + GITEA_WAIT))
  while read -r name version _ <&3; do
    [[ -z $name || $name == \#* ]] && continue
    while true; do
      api GET "/repos/$TEMPLATE_ORG/$name/tags/$version"
      expect "Looking up tag $version of $TEMPLATE_ORG/$name" 200 404
      [[ $STATUS != 200 ]] || break
      ((SECONDS < deadline)) || die_as templates-missing "$TEMPLATE_ORG/$name has no tag $version after ${GITEA_WAIT}s"
      sleep 2
    done
  done 3<"$TEMPLATES_DIR/versions.txt"
  log "Every template is tagged"
}

# same_project PROJECT: dies unless the Project is still the one of PROJECT_UID. One
# that was deleted and made again has a Job of its own, and of two that make
# the same token the first would store one that no longer works.
same_project() {
  local uid try
  for try in 1 2 3 4 5; do
    if uid=$(kubectl -n "$1" get --ignore-not-found projects.factory.thopus.io "$1" -o jsonpath='{.metadata.uid}'); then
      [[ $uid == "${PROJECT_UID:-}" ]] || die_as project-gone "Project $1 is not the one this Job is for"
      return
    fi
    # The operator's RoleBinding may be a moment old.
    ((try == 5)) || sleep 2
  done
  die "Could not read Project $1"
}

# check_tag NAME VERSION: warns when templates/NAME no longer matches its
# published tag, since the seed never moves a tag.
check_tag() {
  local name=$1 version=$2 repo="$TEMPLATE_ORG/$1" tmp
  tmp=$(mktemp -d -p "$WORK")
  git init -q "$tmp"
  cp -R "$TEMPLATES_DIR/$name/." "$tmp/"
  git -C "$tmp" add --all --force
  git -C "$tmp" fetch -q --depth 1 "$GITEA_URL/$repo.git" "refs/tags/$version"
  if git -C "$tmp" diff --cached --quiet 'FETCH_HEAD^{commit}'; then
    log "Template $repo $version is already tagged and matches templates/$name"
  else
    log "WARNING: templates/$name differs from tag $version of $repo; bump its version in templates/versions.txt to publish the change:"
    git -C "$tmp" diff --cached --stat 'FETCH_HEAD^{commit}' | sed 's/^/    /'
  fi
}

# seed_template NAME VERSION: a public repo templates/NAME whose main holds the
# folder's files, tagged VERSION. Tags never move: a changed template needs a
# new version in versions.txt.
seed_template() {
  local name=$1 version=$2
  local dir="$TEMPLATES_DIR/$name" repo="$TEMPLATE_ORG/$name"
  [[ -d $dir ]] || die "versions.txt lists $name, but $dir does not exist"

  api GET "/repos/$repo"
  if [[ $STATUS == 404 ]]; then
    api POST "/orgs/$TEMPLATE_ORG/repos" "$(jq -nc --arg n "$name" \
      '{name: $n, description: "thopus template \($n)", private: false, default_branch: "main"}')"
    expect "Creating repository $repo" 201
    log "Created repository $repo"
  else
    expect "Looking up repository $repo" 200
  fi
  local empty
  empty=$(jq -r .empty <<<"$BODY")
  # A template's workflows are for the Units scaffolded from it, not for the
  # template repository itself.
  if [[ $(jq -r .has_actions <<<"$BODY") != false ]]; then
    api PATCH "/repos/$repo" '{"has_actions": false}'
    expect "Turning off Actions in $repo" 200
    log "Turned off Actions in $repo"
  fi

  api GET "/repos/$repo/tags/$version"
  if [[ $STATUS == 200 ]]; then
    check_tag "$name" "$version"
    return
  fi
  expect "Looking up tag $version of $repo" 404

  local src="$WORK/$name"
  if [[ $empty == true ]]; then
    git init -q -b main "$src"
    git -C "$src" remote add origin "$GITEA_URL/$repo.git"
  else
    # A new version on top of the previous one: replace all files, keep history.
    git clone -q --branch main "$GITEA_URL/$repo.git" "$src"
    find "$src" -mindepth 1 -maxdepth 1 ! -name .git -exec rm -rf {} +
  fi
  cp -R "$dir/." "$src/"
  # --force: a template's own .gitignore must not drop any of its files.
  git -C "$src" add --all --force
  if [[ $empty != true ]] && git -C "$src" diff --cached --quiet; then
    log "Template $repo has no file changes for $version; tagging the current main"
  else
    git -C "$src" commit -q -m "$name $version"
  fi
  git -C "$src" tag -a "$version" -m "$name $version"
  git -C "$src" push -q origin main "refs/tags/$version"
  log "Pushed template $repo $version (commit $(git -C "$src" rev-parse --short HEAD))"
}

# token_works TOKEN: whether Gitea accepts TOKEN.
token_works() {
  [[ $(printf 'Authorization: token %s\n' "$1" |
    curl -s -o /dev/null -w '%{http_code}' -H @- "$GITEA_URL/api/v1/user") == 200 ]]
}

# new_token PROJECT FILE: a new admin token thopus-PROJECT with TOKEN_SCOPES,
# written to FILE (mode 0600), replacing the previous one.
new_token() {
  local token_name="thopus-$1" file=$2
  # Token names are unique per user, so drop our previous token first.
  api DELETE "/users/$GITEA_USERNAME/tokens/$token_name"
  expect "Deleting old token $token_name" 204 404
  if [[ $STATUS == 204 ]]; then log "Deleted old token $token_name"; fi
  api POST "/users/$GITEA_USERNAME/tokens" "$(jq -nc --arg n "$token_name" --arg s "$TOKEN_SCOPES" \
    '{name: $n, scopes: ($s | split(","))}')"
  expect "Creating token $token_name" 201
  log "Created token $token_name with scopes $TOKEN_SCOPES"
  (umask 077 && jq -j .sha1 <<<"$BODY" > "$file")
}

# ensure_credentials_file PROJECT: CREDENTIALS_DIR/PROJECT.env with the URL,
# username and token, for scripts and tests to source. A token that still works
# and has the scopes asked for (recorded in the file) is kept.
ensure_credentials_file() {
  local project=$1 file="$CREDENTIALS_DIR/$1.env" token="" scopes=""
  if [[ -f $file ]]; then
    token=$(sed -n 's/^THOPUS_GITEA_TOKEN=//p' "$file")
    scopes=$(sed -n 's/^THOPUS_GITEA_TOKEN_SCOPES=//p' "$file")
    if [[ -z $token ]]; then
      log "$file holds no token; replacing it"
    elif [[ $scopes != "$TOKEN_SCOPES" ]]; then
      log "$file holds a token with scopes '${scopes:-unknown}'; replacing it"
    elif token_works "$token"; then
      log "$file holds a working token; keeping it"
      return
    else
      log "$file holds a token Gitea rejects; replacing it"
    fi
  fi
  new_token "$project" "$WORK/token-$project"
  mkdir -p "$CREDENTIALS_DIR"
  # Written next to the file and moved, so a reader never sees half of it.
  (umask 077 && {
    printf 'THOPUS_GITEA_URL=%s\n' "$GITEA_URL"
    printf 'THOPUS_GITEA_USERNAME=%s\n' "$GITEA_USERNAME"
    printf 'THOPUS_GITEA_TOKEN=%s\n' "$(cat "$WORK/token-$project")"
    printf 'THOPUS_GITEA_TOKEN_SCOPES=%s\n' "$TOKEN_SCOPES"
  } > "$file.tmp")
  mv "$file.tmp" "$file"
  log "Stored the token in $file"
}

# ensure_credentials PROJECT: Secret CREDENTIALS_SECRET in namespace PROJECT with
# keys username and token. A token that still works and has the scopes asked for
# (recorded on the Secret) is kept.
ensure_credentials() {
  local ns=$1 secret=$CREDENTIALS_SECRET token="" scopes=""
  if token=$(kubectl -n "$ns" get secret "$secret" -o jsonpath='{.data.token}' 2>/dev/null | base64 -d) &&
    [[ -n $token ]]; then
    scopes=$(kubectl -n "$ns" get secret "$secret" -o jsonpath='{.metadata.annotations.factory\.thopus\.io/token-scopes}')
    if [[ $scopes != "$TOKEN_SCOPES" ]]; then
      log "Secret $ns/$secret holds a token with scopes '${scopes:-unknown}'; replacing it"
    elif token_works "$token"; then
      log "Secret $ns/$secret holds a working token; keeping it"
      return
    else
      log "Secret $ns/$secret holds a token Gitea rejects; replacing it"
    fi
  fi

  # Secret values come from files, so the token never shows up in argv.
  local creds="$WORK/credentials-$ns"
  (umask 077 && mkdir "$creds" && printf '%s' "$GITEA_USERNAME" > "$creds/username")
  new_token "$ns" "$creds/token"
  # Server-side apply: no last-applied annotation carrying the token around.
  kubectl -n "$ns" create secret generic "$secret" --from-file="$creds" \
    --dry-run=client -o yaml |
    kubectl annotate --local -f - "factory.thopus.io/token-scopes=$TOKEN_SCOPES" -o yaml |
    kubectl apply --server-side --field-manager=thopus-seed --force-conflicts -f - >/dev/null
  log "Stored the token as Secret $ns/$secret (keys username, token)"
}

# ensure_runner_token: Secret RUNNER_SECRET in RUNNER_NAMESPACE with the
# templates organization's runner registration token, for the shared CI
# runners (config/runner, the chart's runners.yaml). Registered to that
# organization, they serve the templates' checks and nothing else: a
# project's checks run on the operator's per-project pool of single-job
# runners (docs/plans/done/ci-runner-isolation.md). Gitea hands out the token it
# has until it is reset, so a Secret holding it is kept (the upgrade check
# sees it unchanged); the annotation factory.thopus.io/token-owner says whose
# token it is, and a Secret without it, an instance token an older seed or
# chart stored, is replaced.
ensure_runner_token() {
  local ns=$RUNNER_NAMESPACE secret=$RUNNER_SECRET owner="org/$TEMPLATE_ORG"
  api POST "/orgs/$TEMPLATE_ORG/actions/runners/registration-token"
  expect "Getting the runner registration token of organization $TEMPLATE_ORG" 200 201
  local file="$WORK/runner-token"
  (umask 077 && jq -j .token <<<"$BODY" > "$file")
  local held_owner held
  held_owner=$(kubectl -n "$ns" get secret "$secret" \
    -o jsonpath='{.metadata.annotations.factory\.thopus\.io/token-owner}' 2>/dev/null || true)
  held=$(kubectl -n "$ns" get secret "$secret" -o jsonpath='{.data.token}' 2>/dev/null | base64 -d || true)
  if [[ $held_owner == "$owner" && -n $held && $held == "$(cat "$file")" ]]; then
    log "Secret $ns/$secret holds organization $TEMPLATE_ORG's runner registration token; keeping it"
    return
  fi
  kubectl -n "$ns" create secret generic "$secret" --from-file=token="$file" \
    --dry-run=client -o yaml |
    kubectl annotate --local -f - "factory.thopus.io/token-owner=$owner" -o yaml |
    kubectl apply --server-side --field-manager=thopus-seed --force-conflicts -f - >/dev/null
  log "Stored organization $TEMPLATE_ORG's runner registration token as Secret $ns/$secret"
}

# ensure_project PROJECT: Project PROJECT in namespace PROJECT, named after it
# (the admission policy's rule), unless the namespace has one. Created, never
# applied: a Project someone wrote, or a Problem's planner described, stays as is.
ensure_project() {
  local ns=$1
  if kubectl -n "$ns" get projects.factory.thopus.io "$ns" >/dev/null 2>&1; then
    log "Project $ns/$ns exists; keeping it"
    return
  fi
  kubectl create -f - >/dev/null <<EOF
apiVersion: factory.thopus.io/v1beta1
kind: Project
metadata:
  name: $ns
  namespace: $ns
spec:
  displayName: $ns
EOF
  log "Created Project $ns/$ns"
}

# ensure_shared_label PROJECT: label namespace PROJECT to receive the shared
# Secrets. The chart's Namespaces have the label; one made by hand gets it here.
ensure_shared_label() {
  local ns=$1
  if [[ $(kubectl get namespace "$ns" -o jsonpath='{.metadata.labels.factory\.thopus\.io/shared-secrets}') == true ]]; then
    log "Namespace $ns has $SHARED_LABEL=true"
    return
  fi
  kubectl label namespace "$ns" "$SHARED_LABEL=true" --overwrite >/dev/null
  log "Labeled namespace $ns $SHARED_LABEL=true"
}

# ensure_team ORG TEAM: team TEAM in organization ORG, which must exist. A
# team made here writes to every repository of the organization, as the
# people who review the agents' pull requests and file issues need; one that
# exists, Owners among them, is kept as it is.
ensure_team() {
  local org=$1 team=$2
  api GET "/orgs/$org"
  [[ $STATUS == 200 ]] || die "gitea.auth.oidc.groupTeamMap names organization $org, which Gitea doesn't have (HTTP $STATUS); add it to gitea.projects or make it"
  api GET "/orgs/$org/teams/search?q=$(jq -rn --arg q "$team" '$q|@uri')"
  expect "Looking up team $team of $org" 200
  if jq -e --arg t "$team" '.data[] | select(.name == $t)' <<<"$BODY" >/dev/null; then
    log "Team $org/$team exists"
    return
  fi
  api POST "/orgs/$org/teams" "$(jq -nc --arg n "$team" '{
    name: $n,
    description: "Signed-in people of the groups gitea.auth.oidc.groupTeamMap maps here",
    permission: "write",
    includes_all_repositories: true,
    can_create_org_repo: false,
    units_map: {"repo.code": "write", "repo.issues": "write", "repo.pulls": "write",
      "repo.releases": "write", "repo.wiki": "write", "repo.packages": "read",
      "repo.actions": "read", "repo.projects": "write", "repo.ext_issues": "none",
      "repo.ext_wiki": "none"}
  }')"
  expect "Creating team $team of $org" 201
  log "Created team $org/$team"
}

# ensure_teams: every organization's team TEAM_MAP names.
ensure_teams() {
  local org team
  jq -e 'type == "object" and all(.[]; type == "object" and all(.[]; type == "array"))' \
    <<<"$TEAM_MAP" >/dev/null || die "TEAM_MAP is not {group: {organization: [team, ...]}}: $TEAM_MAP"
  while IFS=$'\t' read -r org team; do
    # Not into an organization that the seed doesn't use.
    [[ " $REFUSED " != *" $org "* ]] || continue
    ensure_team "$org" "$team"
  done < <(jq -r '[.[] | to_entries[] | .key as $o | .value[] | [$o, .]] | unique[] | @tsv' <<<"$TEAM_MAP")
}

# ready_catalog: makes CATALOG a file without the objects of the projects in REFUSED.
ready_catalog() {
  [[ -n $REFUSED ]] || return 0
  kubectl create --dry-run=client --validate=false -o json -f "$CATALOG" |
    jq -s --arg refused "$REFUSED" '($refused | split(" ")) as $out
      | {apiVersion: "v1", kind: "List", items: [.[] | if .kind == "List" then .items[] else . end
        | select(.metadata.namespace as $ns | $out | index([$ns]) | not)]}
      | if .items == [] then empty else . end' >"$WORK/catalog.json"
  CATALOG=$WORK/catalog.json
}

# starter: one project beside the chart's own seed.
starter() {
  local project=$PROJECTS
  if [[ -z $CREDENTIALS_DIR ]]; then same_project "$project"; fi
  ensure_own_org "$project"
  wait_for_templates
  if [[ -n $CREDENTIALS_DIR ]]; then
    ensure_credentials_file "$project"
  else
    same_project "$project"
    ensure_credentials "$project"
  fi
  if [[ -n $CATALOG ]]; then "$(dirname "$0")/catalog.sh" "$CATALOG"; fi
  log "Done: project $project is set up"
}

main() {
  wait_for_gitea
  if [[ $STARTER == true ]]; then
    starter
    return
  fi
  local project
  ensure_orgs

  local name version _
  while read -r name version _ <&3; do
    [[ -z $name || $name == \#* ]] && continue
    [[ -n $version ]] || die "versions.txt: no version for $name"
    seed_template "$name" "$version"
  done 3<"$TEMPLATES_DIR/versions.txt"

  for project in $READY; do
    if [[ -n $CREDENTIALS_DIR ]]; then
      ensure_credentials_file "$project"
    else
      ensure_credentials "$project"
    fi
    if [[ $PROJECT_OBJECTS == true ]]; then ensure_project "$project"; fi
    if [[ $SHARE_SECRETS == true ]]; then ensure_shared_label "$project"; fi
  done
  if [[ -n $RUNNER_SECRET ]]; then ensure_runner_token; fi
  if [[ -n $TEAM_MAP && $TEAM_MAP != "{}" ]]; then ensure_teams; fi
  if [[ -n $CATALOG ]]; then
    log "Applying the GitProviders, catalog and Agents in $CATALOG"
    ready_catalog
    "$(dirname "$0")/catalog.sh" "$CATALOG"
  fi
  [[ -z $REFUSED ]] || die "Not set up: $REFUSED. The reasons are above; everything else is done"
  if [[ -n $PROJECTS ]]; then
    log "Done: organizations $TEMPLATE_ORG and $PROJECTS, templates tagged, credentials${RUNNER_SECRET:+ and runner token} stored"
  else
    log "Done: organization $TEMPLATE_ORG, templates tagged${RUNNER_SECRET:+, runner token stored}"
  fi
}

main "$@"
