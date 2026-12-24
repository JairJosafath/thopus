#!/usr/bin/env bash
# title: Who Slack can't invite, and edits without blocks
# minutes: 15
# needs: a free Slack workspace of your own, where you may install an app
# needs: the app: the preflight prints a link that fills in its scopes; its bot token (xoxb-...)
# needs: your member ID: your profile, More, Copy member ID
# needs: for one check, optional: the member ID of a member you deactivated
# check: invites | #254 | What conversations.invite answers for a member, the bot, an unknown ID and an unknown channel | Invite or refusedInviteCodes in internal/adapters/slack/slack.go sorts a code wrong, and slacktest's invite answers it wrong; the log above says which
# check: deactivated | #254 | That a deactivated member is refused alone | refusedInviteCodes in internal/adapters/slack/slack.go lacks the code in the log, so one deactivated member stops the whole Chat
# check: update | #368 | An edit with blocks: [] and one with a long text leave nothing of the earlier blocks | the blocks: [] or cutText in Edit (internal/adapters/slack/slack.go) is wrong
# check: update-omitted | #368 | An edit with blocks left out leaves nothing of them either, as Slack's page says | no code is wrong: Edit must go on sending blocks: [], and its comment says so
#
# The adapter itself makes the calls (internal/adapters/slack/slack_sitting_test.go).
#
# Not here, because one person with a free workspace can't bring them about,
# and Slack's page on conversations.invite (read on 2026-12-24) says enough:
#   user_is_restricted, ura_max_channels       a guest: a paid plan
#   no_external_invite_permission              Slack Connect: a paid plan
#   org_user_not_in_team, invitee_cant_see_channel   an Enterprise organization
#   cant_invite, no_permission                 no documented way to bring them about; the page
#     says "that specific user". Were no_permission a rule for everyone, the Chat would stay
#     Ready and its condition Invited would name each person with the code: nothing is hidden.
#   app_cannot_join_channel                    another app that Slack keeps out of channels
. "${BASH_SOURCE[0]%/*}/../lib/manual-go.sh"

SLACK_API=https://slack.com/api
# What the guide's app has (docs/guides/matrix.md, "Approve in Slack").
SLACK_MANIFEST='{"display_information":{"name":"thopus-manual"},"features":{"bot_user":{"display_name":"thopus-manual"}},"oauth_config":{"scopes":{"bot":["groups:write","groups:read","groups:history","chat:write","reactions:write"]}}}'

preflight() {
  local scope
  tool curl "install curl"
  tool jq "install jq"
  command -v jq >/dev/null || return 0
  cleaning || go_tool
  if [ -z "${SLACK_TOKEN:-}" ] && ! cleaning; then
    printf '\nNo app yet? Open this, choose your workspace, Create, then Install to Workspace:\n%s\nIts token is under OAuth & Permissions.\n\n' \
      "https://api.slack.com/apps?new_app=1&manifest_json=$(jq -rn --arg m "$SLACK_MANIFEST" '$m | @uri')"
  fi
  secret SLACK_TOKEN "The app's bot token, xoxb-..."
  [ -n "$SLACK_TOKEN" ] || return 0
  slack_auth
  if [ "$(answered .ok)" != true ]; then
    missing "the token" "Slack answers $(answered .error)"
    return 0
  fi
  if [ -z "$(answered .bot_id)" ]; then missing "a bot token" "this is a person's; take the one that starts with xoxb-"; fi
  SLACK_URL=$(answered .url)
  have "the token, for $SLACK_URL"
  for scope in groups:write groups:read groups:history chat:write; do
    case ",$SLACK_SCOPES," in
      *",$scope,"*) have "scope $scope" ;;
      *) missing "scope $scope" "add it under OAuth & Permissions, Bot Token Scopes, then reinstall the app" ;;
    esac
  done
  cleaning || member SLACK_PERSON "Your member ID, U..."
  if wanted deactivated; then
    member SLACK_DEACTIVATED "A deactivated member's ID" -
    if [ -z "${SLACK_DEACTIVATED:-}" ]; then
      without "a deactivated member" "to have one, invite a second address of yours, join with it, copy its member ID, then deactivate it under Manage members"
    fi
  fi
}
versions() { echo "slack: $SLACK_URL"; }

# member NAME QUESTION [-]: setting, for a member ID. A wrong one is asked again next time.
member() {
  setting "$@"
  [ -n "${!1:-}" ] || return 0
  case ${!1} in
    [UW]*[!A-Z0-9]* | [!UW]* | ? | ?? | ??? | ????)
      missing "$1" "${!1} is no member ID, which starts with U or W"
      remember "$1" ''
      ;;
  esac
}

# slack_auth: auth.test into $http_body, and the token's scopes, which are a
# header, into $SLACK_SCOPES. The kit's http gives no headers.
slack_auth() {
  local out=$STATE/auth.json
  SLACK_SCOPES=$(printf 'header = %s\n' "$(curl_quote "Authorization: Bearer $SLACK_TOKEN")" |
    curl -sS -K - -D - -o "$out" --max-time 60 -X POST "$SLACK_API/auth.test" |
    tr -d '\r' | sed -n 's/^[Xx]-[Oo][Aa]uth-[Ss]copes: *//p' | tr -d ' ')
  http_body=$(cat "$out" 2>/dev/null)
  rm -f "$out"
}
# answered FILTER: a field of the last answer, empty for none.
answered() { printf '%s' "$http_body" | jq -r "$1 // empty" 2>/dev/null; }

# channels: ID<TAB>NAME of each channel of ours that isn't archived.
channels() {
  local cursor=
  while :; do
    http SLACK_TOKEN GET "$SLACK_API/users.conversations?types=private_channel&exclude_archived=true&limit=200&cursor=$cursor"
    [ "$(answered .ok)" = true ] || return 1
    printf '%s' "$http_body" | jq -r --arg n "$MANUAL_NAME-" '.channels[] | select(.name | startswith($n)) | "\(.id)\t\(.name)"'
    cursor=$(printf '%s' "$http_body" | jq -r '.response_metadata.next_cursor // "" | @uri')
    [ -n "$cursor" ] || return 0
  done
}
# room: the sitting's channel into $ROOM. An archived channel keeps its name, so a new one has the time in it.
room() {
  local all
  all=$(channels) || stop "Slack doesn't list the bot's channels: $(answered .error)"
  ROOM=$(printf '%s\n' "$all" | head -n 1 | cut -f2)
  [ -z "$ROOM" ] || return 0
  ROOM=$MANUAL_NAME-$(date +%s)
  will_make "the private channel #$ROOM on $SLACK_URL, with you in it, and some messages there"
}

check_invites() {
  room
  THOPUS_SITTING_SLACK_TOKEN=$SLACK_TOKEN THOPUS_SITTING_ROOM=$ROOM THOPUS_SITTING_PERSON=$SLACK_PERSON \
    go_sitting slack TestSittingInvites
}
check_deactivated() {
  [ -n "${SLACK_DEACTIVATED:-}" ] || skip "no deactivated member was given"
  room
  THOPUS_SITTING_SLACK_TOKEN=$SLACK_TOKEN THOPUS_SITTING_ROOM=$ROOM THOPUS_SITTING_DEACTIVATED=$SLACK_DEACTIVATED \
    go_sitting slack TestSittingDeactivated
}
check_update() {
  room
  THOPUS_SITTING_SLACK_TOKEN=$SLACK_TOKEN THOPUS_SITTING_ROOM=$ROOM go_sitting slack TestSittingUpdate
  look empty 'edited with blocks: []'
}
check_update_omitted() {
  room
  THOPUS_SITTING_SLACK_TOKEN=$SLACK_TOKEN THOPUS_SITTING_ROOM=$ROOM go_sitting slack TestSittingUpdateOmitted
  look omitted 'edited with blocks left out'
}
# look NAME TEXT: a person looks at the message the test kept as NAME.
look() {
  local ts channel
  ts=$(go_kept "$1") channel=$(go_kept room)
  [ -n "$ts" ] || stop "there is no edited message to look at"
  # You see a private channel only as a member; you may be one already.
  http SLACK_TOKEN POST "$SLACK_API/conversations.invite" "{\"channel\": \"$channel\", \"users\": \"$SLACK_PERSON\"}"
  eyes "Open the message" "${SLACK_URL}archives/$channel/p$(printf '%s' "$ts" | tr -d .)" "\"$2\", and no bold OLD BLOCK in that message"
}

made() {
  local all
  all=$(channels) || return 1
  [ -z "$all" ] || printf '%s\n' "$all" | awk -F'\t' '{ print $1 "\tchannel #" $2 " (Slack lets an app archive it, not delete it)" }'
}
unmake() {
  http SLACK_TOKEN POST "$SLACK_API/conversations.archive" "{\"channel\": \"$1\"}"
  [ "$(answered .ok)" = true ] || { answered .error; return 1; }
}
