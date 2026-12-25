#!/usr/bin/env bash
# A throwaway GitLab of its own, with a runner, in Docker (#369): the real
# thing the GitLab sitting (hack/manual/gitlab.sh) needs, with no account and
# no key of anybody's. .github/workflows/gitlab.yml runs the sitting on it.
#
#   hack/gitlab-local.sh start          start GitLab and its runner, and make the accounts
#   hack/gitlab-local.sh token          print a new token of the groups' owner
#   hack/gitlab-local.sh env            print what a sitting reads, all but the token
#   hack/gitlab-local.sh image IMAGE    run the rendered repositories' jobs in this
#                                       machine's IMAGE, a build of hack/toolchain-go
#   hack/gitlab-local.sh logs           what GitLab's own services said last
#   hack/gitlab-local.sh stop           remove both, with all they hold
#
# GitLab is Community Edition, pinned by digest, on http://203.0.113.1:443:
# the gateway of a Docker network, so this machine, CI's jobs and a Kind
# cluster's pods all reach it at the one address. The address is one that
# RFC 5737 keeps for documentation, so it is nobody's, and the port is
# HTTPS's: the agents' fence lets them out to port 443 of addresses that
# aren't private (docs/concepts/fence.md), so it stays as it is. The scheme is
# http, as no certificate of ours is one that the agents trust.
#
# What it makes: the accounts thopus, which owns the groups and is no
# administrator, and outsider, which is in none; the groups thopus-test, and
# thopus-refused, whose setting "users can create project access tokens" is
# off, as gitlab.com refuses them on its free tier. Every password is random
# and kept nowhere, and a token is printed once, by token. The runner starts
# each job as a container of this machine's Docker, privileged, since
# build-image runs Docker in Docker: give it only jobs you trust.
#
# It takes about 5 GB of memory, 6 GB of disk and 5 minutes to start.
set -euo pipefail

GITLAB_IMAGE=gitlab/gitlab-ce:19.7.0-ce.0@sha256:ee679d1bf127f7494bf39b8028193b4fab2dc71705856c19fc6f78ef94fc3716
RUNNER_IMAGE=gitlab/gitlab-runner:v19.7.0@sha256:38e4920459df37a1ead36c8d02116c876e584134ce99bfe7dea2e50e7d81afdf
NAME=thopus-gitlab
ADDRESS=203.0.113.1
URL=http://$ADDRESS:443
REGISTRY=$ADDRESS:5050
OWNER=thopus OUTSIDER=outsider GROUP=thopus-test REFUSED=thopus-refused
# Seconds to wait for GitLab to answer after starting it.
GITLAB_WAIT=${GITLAB_WAIT:-900}

cd "$(dirname "$0")/.."
DIR=$PWD/.gitlab-local # the runner's settings for its jobs; no secret
# GitLab is on this machine: no proxy is asked for it.
export NO_PROXY="$ADDRESS${NO_PROXY:+,$NO_PROXY}"
export no_proxy=$NO_PROXY

log() { printf 'gitlab-local: %s\n' "$*" >&2; }
die() { log "ERROR: $*"; exit 1; }

# api TOKEN METHOD PATH [BODY]: a call to the API; prints the answer. The
# token goes to curl on stdin, never on its command line.
api() {
  printf 'header = "PRIVATE-TOKEN: %s"\n' "$1" |
    curl -sS --fail-with-body --retry 3 -K - -X "$2" -H 'Content-Type: application/json' ${4:+--data "$4"} "$URL/api/v4$3" ||
    die "$2 $3 failed"
}

# rails: Ruby from stdin, inside GitLab.
rails() { docker exec -i "$NAME" gitlab-rails runner -; }

# admin_token: a token of the administrator, for a day; only GitLab's own
# console can make the first.
admin_token() {
  rails <<'RUBY' | tail -n 1
t = User.find_by_username("root").personal_access_tokens.create!(
  name: "gitlab-local", scopes: %w[api sudo create_runner], expires_at: 1.day.from_now)
puts t.token
RUBY
}

answers() { [ "$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$URL/api/v4/version")" = 401 ]; }

start() {
  local tool admin end owner group refused runner
  for tool in docker curl jq; do command -v "$tool" >/dev/null || die "$tool is not on PATH"; done
  stop
  docker network create --subnet 203.0.113.0/24 --gateway "$ADDRESS" "$NAME" >/dev/null
  log "starting ${GITLAB_IMAGE%@*} on $URL"
  docker run -d --name "$NAME" --hostname "$NAME" --network "$NAME" --shm-size 256m \
    -p "$ADDRESS:443:443" -p "$ADDRESS:5050:5050" -e GITLAB_OMNIBUS_CONFIG="
      external_url '$URL'
      registry_external_url 'http://$REGISTRY'
      gitlab_rails['usage_ping_enabled'] = false
      puma['worker_processes'] = 2
      sidekiq['concurrency'] = 10
      prometheus_monitoring['enable'] = false
      gitlab_kas['enable'] = false" "$GITLAB_IMAGE" >/dev/null
  end=$((SECONDS + GITLAB_WAIT))
  until answers; do
    [ "$SECONDS" -lt "$end" ] || { logs; die "GitLab doesn't answer after $GITLAB_WAIT seconds"; }
    [ "$(docker inspect -f '{{.State.Running}}' "$NAME")" = true ] || { logs; die "GitLab stopped"; }
    sleep 5
  done
  log "GitLab answers after $SECONDS seconds"

  admin=$(admin_token)
  [ -n "$admin" ] || die "GitLab's console made no token"
  # Its webhooks may reach this machine, where the Events suite listens.
  api "$admin" PUT /application/settings '{"allow_local_requests_from_web_hooks_and_services": true,
    "signup_enabled": false}' >/dev/null
  owner=$(account "$admin" "$OWNER")
  account "$admin" "$OUTSIDER" >/dev/null
  group=$(group "$admin" "$GROUP")
  refused=$(group "$admin" "$REFUSED")
  for id in "$group" "$refused"; do
    api "$admin" POST "/groups/$id/members" "{\"user_id\": $owner, \"access_level\": 50}" >/dev/null
  done
  # The API has no way to this setting of a group.
  printf 'Group.find(%d).namespace_settings.update!(resource_access_token_creation_allowed: false)\n' "$refused" | rails
  runner=$(api "$admin" POST /user/runners '{"runner_type": "instance_type", "run_untagged": true, "description": "thopus"}' |
    jq -r .token)
  start_runner "$runner"
  api "$admin" DELETE /personal_access_tokens/self
  log "ready after $SECONDS seconds: groups $GROUP and $REFUSED of $OWNER on $URL"
}

# account ADMIN NAME: makes it and prints its ID.
account() {
  api "$1" POST /users "{\"username\": \"$2\", \"name\": \"$2\", \"email\": \"$2@example.com\",
    \"force_random_password\": true, \"skip_confirmation\": true}" | jq -r .id
}
group() { api "$1" POST /groups "{\"name\": \"$2\", \"path\": \"$2\", \"visibility\": \"private\"}" | jq -r .id; }

# start_runner TOKEN: the runner, and what its jobs need to know of a registry
# without TLS: the Docker service of build-image, and BuildKit in it.
start_runner() {
  mkdir -p "$DIR"
  printf '{"insecure-registries": ["%s"]}\n' "$REGISTRY" >"$DIR/daemon.json"
  printf '[registry."%s"]\n  http = true\n' "$REGISTRY" >"$DIR/buildkitd.default.toml"
  docker create --name "$NAME-runner" -v /var/run/docker.sock:/var/run/docker.sock "$RUNNER_IMAGE" >/dev/null
  docker start "$NAME-runner" >/dev/null
  # On stdin: the token is on no command line, and in the container's file alone.
  docker exec -i "$NAME-runner" sh -c 'umask 077; cat >/etc/gitlab-runner/config.toml' <<TOML
concurrent = 2
check_interval = 3
[[runners]]
  name = "thopus"
  url = "$URL"
  token = "$1"
  executor = "docker"
  [runners.docker]
    image = "busybox:1.37"
    privileged = true
    pull_policy = ["if-not-present"]
    volumes = ["/certs/client", "/cache", "$DIR/daemon.json:/etc/docker/daemon.json:ro",
      "$DIR/buildkitd.default.toml:/root/.docker/buildx/buildkitd.default.toml:ro"]
TOML
}

token() {
  local admin id
  admin=$(admin_token)
  id=$(api "$admin" GET "/users?username=$OWNER" | jq -r '.[0].id')
  api "$admin" POST "/users/$id/personal_access_tokens" "$(jq -n --arg until "$(date -u -d '+2 days' +%F)" \
    '{name: "sitting", scopes: ["api", "write_registry"], expires_at: $until}')" | jq -r .token
  api "$admin" DELETE /personal_access_tokens/self
}

# image IMAGE: THOPUS_CI_IMAGE_GO of both groups, as a user names a toolchain
# image of their own. A checkout's templates can need a newer Go than the last
# release's image has, which is the one they name by themselves.
image() {
  local admin group
  [ -n "${1:-}" ] || die "image needs an image"
  docker image inspect "$1" >/dev/null || die "this machine has no image $1"
  admin=$(admin_token)
  for group in "$GROUP" "$REFUSED"; do
    api "$admin" POST "/groups/$group/variables" "{\"key\": \"THOPUS_CI_IMAGE_GO\", \"value\": \"$1\"}" >/dev/null
  done
  api "$admin" DELETE /personal_access_tokens/self
}

# env: two addresses of this machine that GitLab reaches, for the Events suite.
env_of() {
  local bridge
  bridge=$(docker network inspect -f '{{(index .IPAM.Config 0).Gateway}}' bridge)
  cat <<END
THOPUS_GITLAB_URL=$URL
THOPUS_GITLAB_GROUP=$GROUP
THOPUS_GITLAB_OUTSIDE_LOGIN=$OUTSIDER
THOPUS_GITLAB_HOOK_PORT=18369
THOPUS_GITLAB_HOOK_BASES=http://$ADDRESS:18369 http://$bridge:18369
NO_PROXY=$NO_PROXY
END
}

logs() {
  docker logs --tail 60 "$NAME" 2>&1 || true
  docker logs --tail 60 "$NAME-runner" 2>&1 || true
}

stop() {
  docker rm -fv "$NAME-runner" "$NAME" >/dev/null 2>&1 || true
  docker network rm "$NAME" >/dev/null 2>&1 || true
  rm -rf "$DIR"
}

case ${1:-} in
  start | token | logs | stop) "$1" ;;
  image) image "${2:-}" ;;
  env) env_of ;;
  *) echo "usage: hack/gitlab-local.sh start | token | env | image IMAGE | logs | stop" >&2; exit 2 ;;
esac
