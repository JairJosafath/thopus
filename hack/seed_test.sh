#!/usr/bin/env bash
# Tests for hack/seed/seed.sh's file mode (CREDENTIALS_DIR, what make seed-local
# uses): credentials go to a file, not a Secret, with no kubectl. A stand-in curl
# plays the Gitea API from a state directory; versions.txt lists no templates,
# so no git push happens. Run: hack/seed_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HACK="$(cd "$(dirname "$0")" && pwd)"
SEED=$HACK/seed/seed.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# The stand-in Gitea: $T/gitea/orgs/NAME, an organization as Gitea shows it with its
# owners, $T/gitea/people/NAME, an account that isn't the admin's, both with an ID from
# one row; $T/gitea/renamed/NAME, the name an organization has now;
# $T/gitea/tokens/NAME holding the token, $T/gitea/token-times/NAME when it was made;
# $T/gitea/variables/NAME, the admin's own; $T/gitea/calls one line per API call.
mkdir -p "$T/bin" "$T/gitea/orgs" "$T/gitea/people" "$T/gitea/renamed" "$T/gitea/tokens" \
  "$T/gitea/token-times" "$T/gitea/variables" "$T/templates"
echo 1 >"$T/gitea/last-id"
: >"$T/templates/versions.txt"
cat >"$T/bin/curl" <<'CURL'
#!/usr/bin/env bash
G=$GITEA_STATE out=/dev/stdout fmt="" method=GET data="" auth="" fail=false url="" follow=false
while (($#)); do
  case $1 in
  -o) out=$2; shift ;;
  -w) fmt=$2; shift ;;
  -X) method=$2; shift ;;
  --data) data=$2; shift ;;
  -H)
    case $2 in
    @-) auth=$(cat) ;;
    @*) auth=$(cat "${2#@}") ;;
    Authorization:*) auth=$2 ;;
    esac
    shift ;;
  -L) follow=true ;;
  -*f*) [[ $1 != --* ]] && fail=true ;;
  http*) url=$1 ;;
  esac
  shift
done
path=${url#*/api}
code=200 body='{}'
next_id() { local id=$(($(cat "$G/last-id") + 1)); echo $id >"$G/last-id"; echo $id; }
now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
# list DIR: page 1 has every entry, the others none.
list() { if [[ $path == *page=1 ]]; then cat /dev/null "$G/$1"/* 2>/dev/null | jq -sc .; else echo '[]'; fi; }
name=${path##*/}
authed=false
case $auth in
"Authorization: Basic $(printf 'admin:%s' "$GITEA_PASSWORD" | base64 | tr -d '\n')") authed=true ;;
"Authorization: token "*) grep -qxF -- "${auth#Authorization: token }" "$G"/tokens/* 2>/dev/null && authed=true ;;
esac
[[ $path == /healthz ]] || echo "$method $path" >>"$G/calls"
case "$method $path" in
"GET /healthz") ;;
"GET /v1/version") body='{"version":"test"}' ;;
"GET /v1/user") $authed || code=401 ;;
"GET /v1/orgs/"*"/teams?"*)
  name=${path#/v1/orgs/} name=${name%/teams*} body='[]'
  [[ $path != *page=1 ]] || body=$(jq -c '[{id, name: "Owners"}]' "$G/orgs/$name") ;;
"GET /v1/teams/"*/members/*)
  id=${path#/v1/teams/} id=${id%%/*}
  jq -se --argjson id "$id" --arg n "$name" 'any(.[]; .id == $id and any(.owners[]; . == $n))' "$G/orgs/"* >/dev/null || code=404 ;;
"GET /v1/orgs/"*)
  if [[ -e $G/orgs/$name ]]; then body=$(cat "$G/orgs/$name")
  elif [[ ! -e $G/renamed/$name ]]; then code=404
  elif $follow; then body=$(cat "$G/orgs/$(cat "$G/renamed/$name")")
  else code=307; fi ;;
"POST /v1/orgs")
  name=$(jq -r .username <<<"$data")
  if [[ -e $G/people/$name ]]; then
    code=422 body='{"message":"user already exists"}'
  else
    body=$(jq -c --argjson id "$(next_id)" --arg t "$(now)" \
      '. + {id: $id, name: .username, created: $t, owners: ["admin"]}' <<<"$data")
    echo "$body" >"$G/orgs/$name"; code=201
    # The answer that gets lost: the seed ends between making it and noting it.
    [[ ! -e $G/lose-answer ]] || code=500
  fi ;;
"PATCH /v1/orgs/"*)
  body=$(jq -c --argjson d "$data" '. + $d' "$G/orgs/$name")
  echo "$body" >"$G/orgs/$name" ;;
"GET /v1/users/admin/tokens?"*)
  if [[ $path == *page=1 ]]; then
    for f in "$G/tokens/"*; do
      [[ ! -e $f ]] || jq -nc --arg n "${f##*/}" --arg t "$(cat "$G/token-times/${f##*/}")" '{name: $n, created_at: $t}'
    done | jq -sc . >"$G/body"
    body=$(cat "$G/body")
  else body='[]'; fi ;;
"GET /v1/users/"*) if [[ -e $G/orgs/$name ]]; then body=$(cat "$G/orgs/$name"); else code=404; fi ;;
"GET /v1/admin/orgs?"*) body=$(list orgs) ;;
"GET /v1/admin/users?"*)
  body=$(list people)
  [[ $path != *page=1 ]] || body=$(jq -c '. + [{id: 1, login: "admin", is_admin: true}]' <<<"$body") ;;
"GET /v1/user/actions/variables/"*)
  if [[ -e $G/variables/$name ]]; then body=$(jq -nc --arg d "$(cat "$G/variables/$name")" '{data: $d}'); else code=404; fi ;;
"POST /v1/user/actions/variables/"*)
  if [[ -e $G/variables/$name ]]; then code=409; else jq -r .value <<<"$data" >"$G/variables/$name"; code=201; fi ;;
"PUT /v1/user/actions/variables/"*)
  if [[ -e $G/variables/$name ]]; then jq -r .value <<<"$data" >"$G/variables/$name"; code=204; else code=404; fi ;;
"DELETE /v1/users/admin/tokens/"*)
  f=$G/tokens/${path##*/}
  if [[ -e $f ]]; then rm "$f"; code=204; else code=404; fi ;;
"POST /v1/users/admin/tokens")
  tok=tok-$RANDOM$RANDOM
  echo "$tok" >"$G/tokens/$(jq -r .name <<<"$data")"
  now >"$G/token-times/$(jq -r .name <<<"$data")"
  body=$(jq -nc --arg t "$tok" '{sha1: $t}') code=201 ;;
# Gitea hands out the organization's token it has until it is reset.
"POST /v1/orgs/templates/actions/runners/registration-token")
  [[ -e $G/runner-token ]] || head -c 18 /dev/urandom | base64 >"$G/runner-token"
  body=$(jq -nc --arg t "$(cat "$G/runner-token")" '{token: $t}') ;;
*) code=500 ;;
esac
if [[ $path != /healthz && $path != /v1/version && $authed != true ]]; then code=401; fi
[[ $path == /healthz ]] && code=200
printf '%s' "$body" >"$out"
[[ -n $fmt ]] && printf '%s' "$code"
$fail && ((code >= 400)) && exit 22
exit 0
CURL
# kubectl logs its calls; get finds no Secret, label reads nothing, the rest
# pass their input on.
cat >"$T/bin/kubectl" <<'KUBECTL'
#!/usr/bin/env bash
echo "kubectl $*" >>"$GITEA_STATE/kubectl"
# The catalog: read from OBJECTS, or the file a filter made; what is applied is kept.
if [[ " $* " == *" -o json -f "* && " $* " == *" create "* ]]; then
  file=${*: -1}; if grep -q '"items"' "$file"; then cat "$file"; else cat "$OBJECTS"; fi; exit 0
fi
[[ " $* " == *" get --ignore-not-found --show-managed-fields "* ]] && { echo '{"kind":"List","items":[]}'; exit 0; }
[[ " $* " == *" --field-manager=thopus-chart -f "* ]] && { cp "${*: -1}" "$GITEA_STATE/applied"; exit 0; }
[[ " $* " == *" get "* ]] && exit 1
[[ " $* " == *" create "* ]] && { echo "kind: Secret"; exit 0; }
[[ " $* " == *" label "* ]] && exit 0
cat
KUBECTL
chmod +x "$T/bin/curl" "$T/bin/kubectl"

export PATH="$T/bin:$PATH" GITEA_STATE=$T/gitea
export GITEA_URL=http://gitea.test GITEA_USERNAME=admin GITEA_WAIT=5
GITEA_PASSWORD=$(head -c 18 /dev/urandom | base64 | tr -d '\n/+=')
export GITEA_PASSWORD
export TEMPLATES_DIR=$T/templates PROJECTS=webshop
CREDS=$T/creds
SCOPES=write:admin,write:issue,write:organization,write:package,write:repository,read:user
seed() { CREDENTIALS_DIR=$CREDS "$SEED" >"$T/out" 2>&1; }
token() { sed -n 's/^THOPUS_GITEA_TOKEN=//p' "$CREDS/webshop.env"; }

# First run: the file holds a working token; no kubectl, no runner token.
seed; check "file mode: seed succeeds" $? 0
check "file mode: credentials file is mode 0600" "$(stat -c %a "$CREDS/webshop.env" 2>&1)" 600
check "file mode: file names the URL" "$(sed -n 's/^THOPUS_GITEA_URL=//p' "$CREDS/webshop.env")" "$GITEA_URL"
check "file mode: file names the username" "$(sed -n 's/^THOPUS_GITEA_USERNAME=//p' "$CREDS/webshop.env")" admin
check "file mode: file holds the token Gitea made" "$(token)" "$(cat "$T/gitea/tokens/thopus-webshop")"
check "file mode: file records the scopes" "$(sed -n 's/^THOPUS_GITEA_TOKEN_SCOPES=//p' "$CREDS/webshop.env")" "$SCOPES"
check "file mode: no kubectl" "$(test -e "$T/gitea/kubectl" && echo called)" ""
check "file mode: no runner token" "$(grep -c runners "$T/gitea/calls")" 0
check "file mode: templates and webshop organizations" "$(ls "$T/gitea/orgs" | tr '\n' ' ')" "templates webshop "
# Public, so a node's image pull and Argo CD's clone need no Secret (#1589).
check "file mode: both organizations are public" "$(jq -r .visibility "$T/gitea/orgs/templates" "$T/gitea/orgs/webshop" | tr '\n' ' ')" "public public "
grep -qF -- "$(token)" "$T/out"; check "file mode: the token is never printed" $? 1
grep -q "Stored the token in $CREDS/webshop.env" "$T/out"; check "file mode: says where it stored the token" $? 0
first=$(token)

# Second run: the working token stays.
seed; check "second run: succeeds" $? 0
check "second run: keeps the token" "$(token)" "$first"
grep -q "holds a working token; keeping it" "$T/out"; check "second run: says it keeps it" $? 0

# A token Gitea no longer accepts is replaced.
rm "$T/gitea/tokens/thopus-webshop"
seed; check "revoked token: succeeds" $? 0
grep -q "holds a token Gitea rejects; replacing it" "$T/out"; check "revoked token: says it replaces it" $? 0
check "revoked token: file holds the new token" "$(token)" "$(cat "$T/gitea/tokens/thopus-webshop")"
[ "$(token)" != "$first" ]; check "revoked token: the token changed" $? 0

# A token with other scopes is replaced, and the old one deleted.
second=$(token)
TOKEN_SCOPES=read:user CREDENTIALS_DIR=$CREDS "$SEED" >"$T/out" 2>&1; check "new scopes: succeeds" $? 0
seed; check "scopes back: succeeds" $? 0
grep -q "holds a token with scopes 'read:user'; replacing it" "$T/out"; check "other scopes: says it replaces it" $? 0
[ "$(token)" != "$second" ]; check "other scopes: the token changed" $? 0
check "other scopes: one token in Gitea" "$(ls "$T/gitea/tokens" | wc -l)" 1

# A file without a token is replaced.
printf 'THOPUS_GITEA_URL=x\n' >"$CREDS/webshop.env"
seed; check "file without a token: succeeds" $? 0
grep -q "holds no token; replacing it" "$T/out"; check "file without a token: says it replaces it" $? 0
check "file without a token: file holds the token" "$(token)" "$(cat "$T/gitea/tokens/thopus-webshop")"

# Without CREDENTIALS_DIR the seed stores Secrets as before, and the runner token.
"$SEED" >"$T/out" 2>&1; check "secret mode: succeeds" $? 0
grep -q "create secret generic gitea-credentials" "$T/gitea/kubectl"; check "secret mode: stores Secret gitea-credentials" $? 0
grep -q "create secret generic gitea-runner" "$T/gitea/kubectl"; check "secret mode: stores the runner token" $? 0
# The shared runners register to the templates organization, never to the
# instance (#1140): its token, annotated with its owner.
grep -q "orgs/templates/actions/runners/registration-token" "$T/gitea/calls"; check "secret mode: the templates organization's runner token" $? 0
grep -q "admin/actions/runners" "$T/gitea/calls"; check "secret mode: no instance runner token" $? 1
grep -q "factory.thopus.io/token-owner=org/templates" "$T/gitea/kubectl"; check "secret mode: the runner token names its owner" $? 0
grep -q "projects" "$T/gitea/kubectl"; check "secret mode: no Project without PROJECT_OBJECTS" $? 1

# The chart's seed (PROJECT_OBJECTS=true) creates the project's Project when
# the namespace has none; get finds none here.
: >"$T/gitea/kubectl"
PROJECT_OBJECTS=true "$SEED" >"$T/out" 2>&1; check "project objects: succeeds" $? 0
grep -q "kubectl -n webshop get projects.factory.thopus.io webshop" "$T/gitea/kubectl"; check "project objects: looks for the Project first" $? 0
grep -q "Created Project webshop/webshop" "$T/out"; check "project objects: creates Project webshop" $? 0
PROJECT_OBJECTS=true CREDENTIALS_DIR=$CREDS "$SEED" >"$T/out" 2>&1; check "project objects, file mode: succeeds" $? 0
grep -q "Project" "$T/out"; check "project objects, file mode: no Project" $? 1

# The chart's seed (SHARE_SECRETS=true) labels each project namespace to
# receive the shared Secrets; get finds no label here. Off, it never touches one.
grep -q "namespace" "$T/gitea/kubectl"; check "share secrets off: no namespace label" $? 1
: >"$T/gitea/kubectl"
SHARE_SECRETS=true "$SEED" >"$T/out" 2>&1; check "share secrets: succeeds" $? 0
grep -q "kubectl label namespace webshop factory.thopus.io/shared-secrets=true --overwrite" "$T/gitea/kubectl"
check "share secrets: labels namespace webshop" $? 0
: >"$T/gitea/kubectl"
SHARE_SECRETS=true CREDENTIALS_DIR=$CREDS "$SEED" >"$T/out" 2>&1; check "share secrets, file mode: succeeds" $? 0
grep -q "namespace" "$T/gitea/kubectl"; check "share secrets, file mode: no kubectl" $? 1

# The seed uses only the organizations it made. A new Gitea for each case.
G=$T/gitea
fresh() { rm -rf "$G"/* "$CREDS"; mkdir -p "$G"/{orgs,people,renamed,tokens,token-times,variables}; echo 1 >"$G/last-id"; }
next() { local id=$(($(cat "$G/last-id") + 1)); echo $id >"$G/last-id"; echo $id; }
# person NAME: somebody signs in for the first time.
person() { jq -nc --argjson id "$(next)" --arg n "$1" '{id: $id, login: $n, is_admin: false}' >"$G/people/$1"; }
# org NAME OWNER [CREATED]: one that OWNER has. Everything in it but id and created is an owner's word.
org() {
  jq -nc --argjson id "$(next)" --arg n "$1" --arg o "$2" --arg t "${3:-2026-01-01T00:00:00Z}" '{id: $id, name: $n,
    username: $n, description: "Unit repositories of project \($n)", visibility: "public", created: $t, owners: [$o]}' >"$G/orgs/$1"
}
# token_of PROJECT CREATED: the admin's token that a seed made for the project.
token_of() { echo "tok-$RANDOM$RANDOM" >"$G/tokens/thopus-$1"; echo "$2" >"$G/token-times/thopus-$1"; }
id_of() { jq -r .id "$G/orgs/$1"; }
said() { grep -qF -- "$2" "$T/out"; check "$1" $? 0; }
two() { PROJECTS="shop webshop" CREDENTIALS_DIR=$CREDS "$SEED" >"$T/out" 2>&1; }

# Somebody made organization shop before project shop was added.
fresh; seed; person ada; org shop ada
before=$(cat "$G/orgs/shop")
two; check "somebody's organization: the seed fails" $? 1
check "somebody's organization: no credentials for its project" "$(test -e "$CREDS/shop.env" && echo made)" ""
check "somebody's organization: no token for its project" "$(test -e "$G/tokens/thopus-shop" && echo made)" ""
check "somebody's organization: left as it is" "$(cat "$G/orgs/shop")" "$before"
grep -q "Stored the token in $CREDS/webshop.env\|$CREDS/webshop.env holds a working token" "$T/out"
check "somebody's organization: the other project is seeded" $? 0
said "somebody's organization: says which" "Organization shop is there and the seed didn't make it, so project shop is not set up"
said "somebody's organization: says how to use it" "add a variable THOPUS_ORG_SHOP with the value $(id_of shop)"

# Owners and the description don't count, since an owner writes them.
org shop admin
two; check "somebody's organization, given to the admin: the seed fails" $? 1

# Whoever runs the install says it may be used, by the ID it has.
id_of shop >"$G/variables/THOPUS_ORG_SHOP"
two; check "adopted: succeeds" $? 0
check "adopted: its project has credentials" "$(test -e "$CREDS/shop.env" && echo yes)" yes
org shop ada
two; check "adopted, and another one has the name now: the seed fails" $? 1

# One the seed made is known by its ID, whatever its owners make of it.
fresh; seed; check "its own: succeeds" $? 0
check "its own: noted by ID" "$(cat "$G/variables/THOPUS_ORG_WEBSHOP")" "$(id_of webshop)"
check "its own: the description is for people" "$(jq -r .description "$G/orgs/webshop")" "Unit repositories of project webshop"
person ada; rm "$G/tokens/"*
printf '%s\n' "$(jq -c '.owners = ["ada"]' "$G/orgs/webshop")" >"$G/orgs/webshop"
seed; check "its own, with other owners: succeeds" $? 0

# A run that ended between making it and noting the ID.
fresh; org templates admin; person ada; : >"$G/lose-answer"
seed; check "a run that ended early: fails" $? 1
rm "$G/lose-answer"
seed; check "a run that ended early: the next one goes on" $? 0
check "a run that ended early: noted by ID" "$(cat "$G/variables/THOPUS_ORG_WEBSHOP")" "$(id_of webshop)"

# An install of an earlier release noted nothing. Its first organizations are older than
# anybody's account; a later project's has the token that its seed made after it.
fresh; org templates admin; org webshop admin; person ada; org shop admin 2026-02-01T00:00:00Z
token_of shop 2026-02-01T01:00:05+01:00
two; check "an earlier release's: succeeds" $? 0
check "an earlier release's: noted by ID" "$(cat "$G/variables/"* | tr '\n' ' ')" "$(id_of shop) $(id_of templates) $(id_of webshop) "
# Projects none: only templates to know.
fresh; org templates admin; person ada
PROJECTS="" CREDENTIALS_DIR=$CREDS "$SEED" >"$T/out" 2>&1; check "an earlier release's, no projects: succeeds" $? 0
# The database skipped an ID, so only the tokens tell.
fresh; next >/dev/null; org templates admin; org webshop admin; token_of webshop 2026-01-01T00:00:00Z
seed; check "an earlier release's, with a gap in the IDs: succeeds" $? 0
# The seed's organization is gone, and somebody made one of its name.
fresh; seed; rm "$G/variables/THOPUS_ORG_WEBSHOP"; person ada; org webshop admin 2099-01-01T00:00:00Z
seed; check "younger than the project's token: the seed fails" $? 1
# One the seed made has the admin among its owners.
fresh; seed; rm "$G/variables/THOPUS_ORG_WEBSHOP"; person ada; org webshop ada 2020-01-01T00:00:00Z
seed; check "the admin is no owner of it: the seed fails" $? 1
# An account that is gone leaves its ID behind.
fresh; org templates admin; next >/dev/null; org webshop admin
seed; check "made after an account that is gone: the seed fails" $? 1

# The templates' organization: nothing goes on without it.
fresh; person ada; org templates ada
seed; check "somebody's templates organization: the seed fails" $? 1
said "somebody's templates organization: says how to use it" "add a variable THOPUS_ORG_TEMPLATES with the value $(id_of templates)"
check "somebody's templates organization: makes nothing" "$(grep -vc '^GET' "$G/calls")" 0

# A person's account has the name, or an organization had it.
fresh; seed; person shop
two; check "a person's name: the seed fails" $? 1
said "a person's name: says what Gitea says" "user already exists"
said "a person's name: the other project is seeded" "$CREDS/webshop.env holds a working token"
fresh; seed; person ada; org theirs ada; echo theirs >"$G/renamed/shop"
two; check "a name an organization had before: succeeds" $? 0
check "a name an organization had before: makes one" "$(jq -r .name "$G/orgs/shop")" shop
fresh; seed; jq -c '.name = "moved"' "$G/orgs/webshop" >"$G/orgs/moved"; rm "$G/orgs/webshop"; echo moved >"$G/renamed/webshop"
seed; check "its own has another name now: the seed fails" $? 1
check "its own has another name now: makes no second one" "$(test -e "$G/orgs/webshop" && echo made)" ""

# A starter notes its own beside the project, and takes a name that another gave up too.
fresh; seed; person ada; org theirs ada; echo theirs >"$G/renamed/shop"
starter() { STARTER=true PROJECTS=shop CREDENTIALS_DIR=$CREDS "$SEED" >"$T/out" 2>&1; }
starter; check "starter, a name an organization had before: succeeds" $? 0
check "starter: noted beside the project, not in Gitea" "$(cut -d' ' -f2 "$CREDS/shop.org") $(test -e "$G/variables/THOPUS_ORG_SHOP" && echo noted)" "$(id_of shop) "
starter; check "starter, again: succeeds" $? 0
rm "$CREDS/shop.org"
starter; check "starter, an organization it has no note of: fails" $? 1

fresh; org templates admin; person ada; org moved admin; echo moved >"$G/renamed/webshop"; token_of webshop 2026-02-01T00:00:00Z
seed; check "an earlier release's has another name now: the seed fails" $? 1
check "an earlier release's has another name now: makes no second one" "$(test -e "$G/orgs/webshop" && echo made)" ""

# Nothing of a project that stopped is applied or made on the cluster, nor a team in its organization.
fresh; seed; person ada; org shop ada
printf 'kind: List\n' >"$T/catalog.yaml"
cat >"$T/objects.json" <<'JSON'
{"kind":"List","items":[{"kind":"Agent","metadata":{"name":"a","namespace":"shop"}},{"kind":"Agent","metadata":{"name":"b","namespace":"webshop"}}]}
JSON
OBJECTS=$T/objects.json CATALOG=$T/catalog.yaml PROJECT_OBJECTS=true SHARE_SECRETS=true PROJECTS="shop webshop" \
  TEAM_MAP='{"g":{"shop":["builders"]}}' "$SEED" >"$T/out" 2>&1; check "secret mode, somebody's organization: the seed fails" $? 1
grep -q -- "-n shop\|namespace shop" "$G/kubectl"; check "secret mode, somebody's organization: its namespace is left alone" $? 1
check "secret mode, somebody's organization: applies the other project's objects" "$(jq -r '.items[].metadata.namespace' "$G/applied")" webshop
grep -q "POST /v1/orgs/shop" "$G/calls"; check "secret mode, somebody's organization: no team in it" $? 1

exit $fail
