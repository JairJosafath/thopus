#!/usr/bin/env bash
# Gitea's OpenID Connect sign-in (gitea.auth.oidc, docs/plans/hosted-dedicated.md
# decision 4): adds the sign-in source OIDC_NAME for the issuer, or updates it
# to these settings when it exists. Gitea has no API for sign-in sources, so
# this runs with Gitea's own CLI where Gitea's database is: the chart's Gitea
# pod runs it in its setup container on every start (templates/gitea/deployment.yaml),
# and hack/gitea-local.sh oidc runs it against the local Gitea for make test-gitea.
# The settings that sign a person up on first sign-in and turn password
# sign-up off are Gitea's app.ini ([service], [oauth2_client]), which the
# chart sets beside it (templates/gitea/configmap.yaml).
#
# Environment:
#   GITEA_CMD           the Gitea CLI, word-split (default: gitea)
#   OIDC_NAME           the source's name, in the redirect URL
#                       <ROOT_URL>user/oauth2/<OIDC_NAME>/callback (required)
#   OIDC_ISSUER_URL     the issuer; discovery is at its /.well-known/openid-configuration (required)
#   OIDC_CLIENT_ID      Gitea's client at the issuer (required)
#   OIDC_CLIENT_SECRET  its secret (required; from a Secret, never from values)
#   OIDC_SCOPES         space-separated scopes besides openid (optional)
#   OIDC_GROUPS_CLAIM   the claim that lists a person's groups (optional)
#   OIDC_GROUP_TEAM_MAP JSON {group: {organization: [team, ...]}} (optional)
#   OIDC_ADMIN_GROUP    the group whose people are Gitea admins (optional)
#
# The client secret is passed to the CLI as an argument, which only processes
# in the same container can see: the CLI takes it no other way.
# A second run with the same settings adds nothing and leaves one source.
set -euo pipefail

read -r -a GITEA_CMD <<<"${GITEA_CMD:-gitea}"
for var in OIDC_NAME OIDC_ISSUER_URL OIDC_CLIENT_ID OIDC_CLIENT_SECRET; do
  [[ -n ${!var:-} ]] || { echo "gitea-oidc: set $var" >&2; exit 1; }
done

log() { printf 'gitea-oidc: %s\n' "$*"; }

# source_id NAME: the ID of the sign-in source named NAME, empty if none.
# `gitea admin auth list` prints ID, Name, Type and Enabled, tab-separated.
source_id() {
  local list
  list=$("${GITEA_CMD[@]}" admin auth list)
  awk -F '\t' -v name="$1" 'NR > 1 && $2 == name { print $1; exit }' <<<"$list"
}

args=(
  --name "$OIDC_NAME"
  --provider openidConnect
  --key "$OIDC_CLIENT_ID"
  --secret "$OIDC_CLIENT_SECRET"
  --auto-discover-url "${OIDC_ISSUER_URL%/}/.well-known/openid-configuration"
  --skip-local-2fa
)
for scope in ${OIDC_SCOPES:-}; do
  # Gitea asks for openid itself.
  [[ $scope == openid ]] || args+=(--scopes "$scope")
done
# Every setting is passed, empty or false when unset, so an update clears
# what the values no longer set.
map=${OIDC_GROUP_TEAM_MAP:-}
if [[ $map == "{}" ]]; then map=""; fi
args+=(
  --group-claim-name "${OIDC_GROUPS_CLAIM:-}"
  --admin-group "${OIDC_ADMIN_GROUP:-}"
  --group-team-map "$map"
  # Membership follows the provider: a person taken out of a group leaves
  # its teams at their next sign-in.
  "--group-team-map-removal=$([[ -n $map ]] && echo true || echo false)"
)

id=$(source_id "$OIDC_NAME")
if [[ -z $id ]]; then
  "${GITEA_CMD[@]}" admin auth add-oauth "${args[@]}"
  log "Added sign-in $OIDC_NAME (source $(source_id "$OIDC_NAME")) for $OIDC_ISSUER_URL"
else
  # Gitea reads the issuer's discovery to update a source too. An issuer that
  # doesn't answer now keeps the source as it was rather than stopping Gitea,
  # which the agents and CI need: a first install fails instead (above), so
  # whoever installs sees a wrong issuer.
  if ! "${GITEA_CMD[@]}" admin auth update-oauth --id "$id" "${args[@]}"; then
    log "WARNING: could not update sign-in $OIDC_NAME (source $id) for $OIDC_ISSUER_URL; it keeps its last settings" >&2
    exit 0
  fi
  log "Sign-in $OIDC_NAME (source $id) set for $OIDC_ISSUER_URL"
fi
