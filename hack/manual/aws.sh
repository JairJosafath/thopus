#!/usr/bin/env bash
# title: AWS
# minutes: 60
# needs: an AWS account for development, and a profile of the AWS CLI that may make roles, users and stacks there
# needs: Node 22 or later and Go; the CDK CLI comes with the app it builds
# needs: under 1 dollar when you clean on the same day, about 5 dollars a month if you leave it
# needs: for copy-region (20 of the minutes; left out without it): a second region of that account
# check: before-bootstrap | #361 | Another account's key, and an account without the bootstrap, are refused in words | the errors of internal/adapters/cloudformation (whoAmI, bootstrap)
# check: bootstrap | #361 | The guide's bootstrap, with a policy that isn't administrator access | step 1 of docs/guides/aws.md, or the policy below that the stacks were made with
# check: deploy | #361 | thopus ships a release with the guide's key, and shipping it again starts nothing | the guide's policy for the key, or internal/adapters/cloudformation
# check: change-set | #361 | The guide's command shows that the newest change set is thopus's | "See that it worked" in docs/guides/aws.md: the check prints a command that does show it
# check: app | #361 | The address thopus reports takes signed requests and no others | templates/aws-lambda-ts, or the address State reads from the stack
# check: update | #361 | The next version ships over the first | the change set of an update in internal/adapters/cloudformation
# check: delete | #361 | The guide's command deletes the development app, its data too | "Delete what it made" in docs/guides/aws.md
# check: copy-region | #757 | backups.copyToRegion ships its stack to the second region, whose bootstrap is asked for first | Ship in internal/adapters/cloudformation/deployer.go, or "Copy the backups to a second region" in docs/guides/aws.md
#
# The AWS sitting of #361, for hack/manual.sh: docs/guides/aws.md from the
# bootstrap to a deployed app and back to nothing. What ships is the
# repository's own Deployer (account_integration_test.go beside it, which
# make test runs on a fake AWS), with a key that has the guide's policy.
#
# The account's own CDK bootstrap, if it has one, stays as it is: this one has
# its own stack, and a qualifier of its own in the names CDK gives its bucket
# and roles, which take at most 10 characters.
QUALIFIER=thopusman
TOOLKIT=$MANUAL_NAME-toolkit APP=$MANUAL_NAME-app KEY_USER=$MANUAL_NAME-key POLICY=$MANUAL_NAME-stacks

# cloud ARG...: the AWS CLI with the person's profile, in $IN_REGION or the sitting's region.
cloud() {
  AWS_PAGER='' aws ${AWS_PROFILE:+--profile "$AWS_PROFILE"} --region "${IN_REGION:-$MANUAL_AWS_REGION}" "$@"
}
# in_region REGION ARG...: cloud there.
in_region() { local IN_REGION=$1; shift; cloud "$@"; }

# production_like TEXT: whether a name says production.
production_like() { printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | grep -Eq '(^|[^a-z])(prod|production|prd|live)([^a-z]|$)'; }

preflight() {
  local node
  tool aws "install the AWS CLI, version 2.13 or later"
  tool jq "install jq"
  if ! cleaning; then
    tool go "start this as ./dev run hack/manual.sh ..., or install the Go of go.mod"
    tool npm "install Node 22 or later"
    tool make "install make"
    node=$(node --version 2>/dev/null | sed 's/^v\([0-9]*\).*/\1/')
    if [ "${node:-0}" -ge 22 ]; then have "Node $node"; else missing "Node 22 or later" "this is ${node:-none}"; fi
  fi
  setting AWS_PROFILE "The AWS CLI's profile for the development account" -
  [ -n "$AWS_PROFILE" ] || unset AWS_PROFILE
  setting MANUAL_AWS_ACCOUNT "That account's number, 12 digits"
  setting MANUAL_AWS_REGION "The region" eu-west-1
  if ! command -v aws >/dev/null || ! command -v jq >/dev/null || [ -z "$MANUAL_AWS_ACCOUNT" ]; then return; fi
  hide "$MANUAL_AWS_ACCOUNT" # no credential, but the evidence goes into a public repository
  preflight_account
  if cleaning; then return; fi
  if wanted copy-region; then
    setting MANUAL_AWS_COPY_REGION "A second region of that account" -
    if [ -z "$MANUAL_AWS_COPY_REGION" ]; then
      leave_out "no second region named" copy-region
    elif [ "$MANUAL_AWS_COPY_REGION" = "$MANUAL_AWS_REGION" ]; then
      missing "a second region" "MANUAL_AWS_COPY_REGION is the first one"
    fi
  fi
  echo "  costs    under 1 dollar if you clean today: requests, 10 alarms, a dashboard and a key by the hour."
  echo "           Left alone, about 5 dollars a month; copy-region doubles that. AWS bills what it bills"
}

preflight_account() {
  local caller account alias='' name='' word theirs
  if ! caller=$(cloud sts get-caller-identity --output json 2>&1); then
    missing "a profile AWS takes" "$(printf '%s' "$caller" | tail -1); sign in, such as aws sso login${AWS_PROFILE:+ --profile $AWS_PROFILE}"
    return
  fi
  account=$(printf '%s' "$caller" | jq -r .Account) CALLER=$(printf '%s' "$caller" | jq -r .Arn)
  PARTITION=$(printf '%s' "$CALLER" | cut -d: -f2)
  if [ "$account" != "$MANUAL_AWS_ACCOUNT" ]; then
    missing "account $MANUAL_AWS_ACCOUNT" "the profile is of $account: give the other profile, or that number if it is the one you mean"
    return
  fi
  if ! alias=$(cloud iam list-account-aliases --query 'AccountAliases[0]' --output text 2>/dev/null); then
    missing "the right to read IAM" "$CALLER may not list the account's alias"
  fi
  [ "$alias" != None ] || alias=
  # Only some may read the name; without it the alias, profile and role speak.
  name=$(cloud organizations describe-account --account-id "$account" --query Account.Name --output text 2>/dev/null) || name=
  have "account $account (alias ${alias:-none}, name ${name:-unknown}), region $MANUAL_AWS_REGION, as $CALLER"
  for word in "$alias" "$name" "${AWS_PROFILE:-}" "$CALLER"; do
    ! production_like "$word" || missing "a development account" "\"$word\" looks like production, and this sitting never runs there"
  done
  if ! theirs=$(cloud cloudformation describe-stacks --output text \
    --query "Stacks[?Tags[?Key=='thopus.io/tier' && Value=='production'] && !starts_with(StackName, '$MANUAL_NAME-')].StackName" 2>/dev/null); then
    missing "the stacks of $MANUAL_AWS_REGION" "$CALLER may not list them, or the region is off for this account"
  elif [ -n "$theirs" ]; then
    missing "a development account" "it runs production stacks of thopus: $(printf '%s' "$theirs" | tr '\t' ' ')"
  fi
}

versions() {
  echo "aws: region $MANUAL_AWS_REGION"
  aws --version
  go version
  echo "node $(node --version)"
}

# --- the release -----------------------------------------------------------------

# built TIER [COPY-REGION]: $DIST, the files a release of the sitting's app has, as its own CI makes them.
built() {
  local dir=$STATE/$1
  DIST=$dir/dist
  [ ! -f "$dir/built-${2:-none}" ] || return 0
  rm -rf "$dir"
  (cd "$ROOT" && go run ./hack/render -out "$dir" -type function -project webshop -problem shop -unit "$APP" ${2:+-copy-to-region "$2"} \
    Framework=aws-lambda-ts Standard=aws-standard Deployment=gitea-release)
  jq --arg q "$QUALIFIER" '.context["@aws-cdk/core:bootstrapQualifier"] = $q' "$dir/cdk.json" >"$dir/cdk.json.new"
  mv "$dir/cdk.json.new" "$dir/cdk.json"
  (cd "$dir" && npm ci --no-audit --no-fund && make dist VERSION=v0.0.1) >"$STATE/build.log" 2>&1 || {
    tail -30 "$STATE/build.log"
    stop "building the app"
  }
  touch "$dir/built-${2:-none}"
  pass "built the release of $APP for $1"
}

# --- what the account gets ---------------------------------------------------------

# stack_status REGION NAME: "" when there is none.
stack_status() { in_region "$1" cloudformation describe-stacks --stack-name "$2" --query 'Stacks[0].StackStatus' --output text 2>/dev/null || true; }
# sweeps REGION: clean looks in that region too, whatever the settings say later.
sweeps() {
  local all
  all=" $(recall MANUAL_AWS_REGIONS) "
  case $all in *" $1 "*) ;; *) remember MANUAL_AWS_REGIONS "$(echo "$all $1" | xargs)" ;; esac
}

# key_policy REGION: the guide's policy for the key, step 2 of docs/guides/aws.md, for the sitting's bootstrap.
key_policy() {
  awk '/^```json$/ { on = 1; next } on && /^```$/ { exit } on' "$ROOT/docs/guides/aws.md" |
    sed "s/123456789012/$MANUAL_AWS_ACCOUNT/g; s/eu-west-1/$1/g; s/hnb659fds/$QUALIFIER/g; s/arn:aws:/arn:$PARTITION:/g"
}
# keyed REGION: the IAM user whose key thopus ships with, allowed what the guide says for REGION.
keyed() {
  if ! cloud iam get-user --user-name "$KEY_USER" >/dev/null 2>&1; then
    will_make "IAM user $KEY_USER in account $MANUAL_AWS_ACCOUNT, with the guide's policy; each check makes a key and deletes it"
    cloud iam create-user --user-name "$KEY_USER" --query User.Arn --output text
  fi
  cloud iam put-user-policy --user-name "$KEY_USER" --policy-name "$MANUAL_NAME-$1" --policy-document "$(key_policy "$1")"
}
drop_keys() {
  local id
  for id in $(cloud iam list-access-keys --user-name "$KEY_USER" --query 'AccessKeyMetadata[].AccessKeyId' --output text); do
    cloud iam delete-access-key --user-name "$KEY_USER" --access-key-id "$id" || return 1
  done
}

# as_key CMD...: CMD with a new key of that user in $KEY_ID and $KEY, which is gone after it.
as_key() {
  local pair rc=0
  drop_keys
  pair=$(cloud iam create-access-key --user-name "$KEY_USER" --query 'AccessKey.[AccessKeyId,SecretAccessKey]' --output text) || stop "no key for $KEY_USER"
  KEY_ID=${pair%%$'\t'*} KEY=${pair#*$'\t'} KEY_SESSION=
  hide "$KEY"
  "$@" || rc=$?
  drop_keys || fail "the key of $KEY_USER is still there"
  return "$rc"
}

# ship_test NAME [VAR=VALUE...]: the Deployer's test NAME with the key; its verdict is verdict's.
ship_test() {
  local name=$1
  shift
  GO_LOG=$STATE/go.log
  (
    export THOPUS_AWS_ACCOUNT=$MANUAL_AWS_ACCOUNT THOPUS_AWS_REGION=$MANUAL_AWS_REGION THOPUS_AWS_DIST=$DIST
    export THOPUS_AWS_ACCESS_KEY_ID=$KEY_ID THOPUS_AWS_SECRET_ACCESS_KEY=$KEY THOPUS_AWS_SESSION_TOKEN=$KEY_SESSION
    # shellcheck disable=SC2163 # each argument is VAR=VALUE
    [ $# = 0 ] || export "$@"
    cd "$ROOT" && go test -count=1 -v -timeout 60m ./internal/adapters/cloudformation/ -run "^$name\$"
  ) 2>&1 | redact | tee "$GO_LOG" || true
}
# verdict NAME: what that test said. A skip is no pass.
verdict() {
  if grep -q "^--- PASS: $1 " "$GO_LOG"; then pass "$1 against AWS"; return; fi
  if grep -q "^--- SKIP: $1 " "$GO_LOG"; then skip "$1 skipped, and says why above"; fi
  fail "$1 against AWS"
}

# stacks_policy: what the bootstrap lets CloudFormation do: the services of
# aws-lambda-ts, and only the app's own roles.
stacks_policy() {
  jq -n --arg p "$PARTITION" --arg a "$MANUAL_AWS_ACCOUNT" --arg app "$APP" --arg q "$QUALIFIER" '{Version: "2012-10-17", Statement: [
    {Effect: "Allow", Resource: "*", Action: ["apigateway:*", "backup:*", "backup-storage:*", "cloudwatch:*", "dynamodb:*", "kms:*", "lambda:*", "logs:*", "sns:*"]},
    {Effect: "Allow", Resource: "arn:\($p):iam::\($a):role/\($app)*", Action: "iam:*"},
    {Effect: "Allow", Resource: "arn:\($p):iam::\($a):role/aws-service-role/*", Action: "iam:CreateServiceLinkedRole"},
    {Effect: "Allow", Resource: "arn:\($p):s3:::cdk-\($q)-assets-\($a)-*/*", Action: "s3:GetObject"}]}'
}

# bootstrapped REGION: step 1 of the guide, with the sitting's own names.
bootstrapped() {
  local policy=arn:$PARTITION:iam::$MANUAL_AWS_ACCOUNT:policy/$POLICY
  will_make "stack $TOOLKIT in $1 of account $MANUAL_AWS_ACCOUNT: CDK's bucket, image repository and roles, their names with $QUALIFIER" \
    "IAM policy $POLICY, what CloudFormation may do for the app"
  sweeps "$1"
  if ! cloud iam get-policy --policy-arn "$policy" >/dev/null 2>&1; then
    stacks_policy
    cloud iam create-policy --policy-name "$POLICY" --policy-document "$(stacks_policy)" --query Policy.Arn --output text
  fi
  (cd "$STATE" && AWS_REGION=$1 "$DIST/../node_modules/.bin/cdk" bootstrap "aws://$MANUAL_AWS_ACCOUNT/$1" \
    --toolkit-stack-name "$TOOLKIT" --qualifier "$QUALIFIER" --cloudformation-execution-policies "$policy" ${AWS_PROFILE:+--profile "$AWS_PROFILE"}) ||
    stop "cdk bootstrap failed"
  same "stack $TOOLKIT in $1" "$(stack_status "$1" "$TOOLKIT")" CREATE_COMPLETE
  same "what CloudFormation may do in $1" "$(cloud iam list-attached-role-policies --role-name "cdk-$QUALIFIER-cfn-exec-role-$MANUAL_AWS_ACCOUNT-$1" \
    --query 'AttachedPolicies[].PolicyArn' --output text)" "$policy"
}
needs_bootstrap() { [ -n "$(stack_status "$MANUAL_AWS_REGION" "$TOOLKIT")" ] || stop "stack $TOOLKIT isn't there: run the check bootstrap first"; }
needs_app() { [ -n "$(stack_status "$MANUAL_AWS_REGION" "$APP-development")" ] || stop "stack $APP-development isn't there: run the check deploy first"; }

# --- the checks ------------------------------------------------------------------

check_before_bootstrap() {
  local theirs
  [ -z "$(stack_status "$MANUAL_AWS_REGION" "$TOOLKIT")" ] || skip "the sitting's bootstrap is there already; hack/manual.sh clean aws, and this check has something to see"
  built development
  keyed "$MANUAL_AWS_REGION"
  theirs=$(their_bootstrap)
  as_key ship_test TestAccountRefusalsIntegration
  verdict TestAccountRefusalsIntegration
  same "the account's own CDKToolkit after it" "$(their_bootstrap)" "$theirs"
}
# their_bootstrap: the account's own, which nothing here may change.
their_bootstrap() { cloud cloudformation describe-stacks --stack-name CDKToolkit --query 'Stacks[0].[StackStatus,LastUpdatedTime,ChangeSetId]' --output text 2>/dev/null || echo none; }

check_bootstrap() {
  built development
  if [ -n "$(stack_status "$MANUAL_AWS_REGION" "$TOOLKIT")" ]; then skip "it is there already; hack/manual.sh clean aws, and this check starts anew"; fi
  bootstrapped "$MANUAL_AWS_REGION"
}

check_deploy() {
  built development
  needs_bootstrap
  keyed "$MANUAL_AWS_REGION"
  will_make "stack $APP-development in $MANUAL_AWS_REGION: an HTTP API, a function, two tables, a topic with its key, a dashboard and 10 alarms"
  as_key ship_test TestAccountShipIntegration
  verdict TestAccountShipIntegration
}

check_change_set() {
  local names last
  needs_app
  names=$(cloud cloudformation list-change-sets --stack-name "$APP-development" --query 'Summaries[].ChangeSetName' --output text)
  last=$(cloud cloudformation describe-stacks --stack-name "$APP-development" --query 'Stacks[0].ChangeSetId' --output text)
  note "aws cloudformation list-change-sets names: ${names:-nothing}"
  note "aws cloudformation describe-stacks --stack-name $APP-development --query 'Stacks[0].ChangeSetId' names: $last"
  has "the stack's last change set" "$last" ":changeSet/thopus-"
  has "the guide's command" "$names" "thopus-"
}

check_app() {
  local mine
  built development
  needs_app
  # The factory's key can't call the app, as the guide has it: the person's own can.
  mine=$(cloud configure export-credentials --format process) || stop "the profile's credentials: update the AWS CLI to 2.13 or later"
  KEY_ID=$(printf '%s' "$mine" | jq -r .AccessKeyId) KEY=$(printf '%s' "$mine" | jq -r .SecretAccessKey)
  KEY_SESSION=$(printf '%s' "$mine" | jq -r '.SessionToken // ""') mine=
  hide "$KEY"
  [ -z "$KEY_SESSION" ] || hide "$KEY_SESSION"
  ship_test TestAccountAppIntegration
  verdict TestAccountAppIntegration
}

check_update() {
  built development
  needs_app
  keyed "$MANUAL_AWS_REGION"
  as_key ship_test TestAccountShipIntegration THOPUS_AWS_VERSION=v0.0.2
  verdict TestAccountShipIntegration
  same "the version the stack is tagged with" "$(cloud cloudformation describe-stacks --stack-name "$APP-development" \
    --query "Stacks[0].Tags[?Key=='thopus.io/version'].Value" --output text)" v0.0.2
}

check_delete() {
  needs_app
  succeeds "the guide's command" cloud cloudformation delete-stack --stack-name "$APP-development"
  succeeds "the stack is gone" cloud cloudformation wait stack-delete-complete --stack-name "$APP-development"
  until_true 600 "nothing tagged thopus:container=$APP is left but keys that wait for deletion" nothing_tagged "$MANUAL_AWS_REGION" ||
    note "left: $(tagged "$MANUAL_AWS_REGION" | tr '\n' ' ')"
}

check_copy_region() {
  local there=$MANUAL_AWS_COPY_REGION
  built production "$there"
  needs_bootstrap
  keyed "$MANUAL_AWS_REGION"
  keyed "$there"
  if [ -z "$(stack_status "$there" "$TOOLKIT")" ]; then
    as_key ship_test TestAccountCopyRefusalIntegration THOPUS_AWS_TIER=production "THOPUS_AWS_COPY_REGION=$there"
    verdict TestAccountCopyRefusalIntegration
    bootstrapped "$there"
  fi
  will_make "stack $APP in $MANUAL_AWS_REGION, the app as production has it: tables and a backup vault that outlive it until you clean" \
    "stack $APP-backup-copy in $there: a vault and its key"
  as_key ship_test TestAccountCopyIntegration THOPUS_AWS_TIER=production "THOPUS_AWS_COPY_REGION=$there"
  verdict TestAccountCopyIntegration
}

# --- cleaning up -----------------------------------------------------------------

# tagged REGION: the ARNs with the app's tag that are there: AWS lists a
# deleted one for a while, and a key for the days it waits.
tagged() {
  local all arn
  all=$(in_region "$1" resourcegroupstaggingapi get-resources --tag-filters "Key=thopus:container,Values=$APP" \
    --query 'ResourceTagMappingList[].ResourceARN' --output text) || return 1
  for arn in $all; do
    case $arn in
      *:cloudformation:*) continue ;; # stacks are listed by name
      *:dynamodb:*:table/*) in_region "$1" dynamodb describe-table --table-name "${arn##*/}" >/dev/null 2>&1 || continue ;;
      *:backup:*:backup-vault:*) in_region "$1" backup describe-backup-vault --backup-vault-name "${arn##*:}" >/dev/null 2>&1 || continue ;;
      *:kms:*) [ "$(in_region "$1" kms describe-key --key-id "$arn" --query KeyMetadata.KeyState --output text 2>/dev/null)" != PendingDeletion ] || continue ;;
    esac
    echo "$arn"
  done
}
nothing_tagged() { local all; all=$(tagged "$1") && [ -z "$all" ]; }
bucket_of() { echo "cdk-$QUALIFIER-assets-$MANUAL_AWS_ACCOUNT-$1"; }

made() {
  local region stacks buckets all name arn regions
  regions=$(echo "$MANUAL_AWS_REGION" "$(recall MANUAL_AWS_REGIONS)" | xargs -n1 | sort -u)
  buckets=$(cloud s3api list-buckets --query 'Buckets[].Name' --output text) || return 1
  for region in $regions; do
    stacks=$(in_region "$region" cloudformation describe-stacks --query "Stacks[?starts_with(StackName, '$MANUAL_NAME-')].StackName" --output text) || return 1
    all=
    for name in $stacks; do
      [ "$name" != "$TOOLKIT" ] || continue
      all=1
      printf 'stack/%s/%s\tstack %s in %s, with its data\n' "$region" "$name" "$name" "$region"
    done
    # A stack takes these with it, or leaves them: then they are listed by themselves.
    if [ -z "$all" ]; then
      all=$(tagged "$region") || return 1
      for arn in $all; do printf 'left/%s/%s\t%s, which a stack of %s left\n' "$region" "$arn" "$arn" "$APP"; done
    fi
    # The stacks above need the bootstrap's role to go, so it goes after them.
    case " $(echo "$stacks" "$buckets" | xargs) " in
      *" $TOOLKIT "* | *" $(bucket_of "$region") "*) printf 'toolkit/%s\tstack %s in %s, with its bucket %s\n' "$region" "$TOOLKIT" "$region" "$(bucket_of "$region")" ;;
    esac
  done
  all=$(cloud iam list-users --query 'Users[].UserName' --output text) || return 1
  case " $(echo "$all" | xargs) " in *" $KEY_USER "*) printf 'user/%s\tIAM user %s\n' "$KEY_USER" "$KEY_USER" ;; esac
  all=$(cloud iam list-policies --scope Local --query 'Policies[].PolicyName' --output text) || return 1
  case " $(echo "$all" | xargs) " in *" $POLICY "*) printf 'policy/%s\tIAM policy %s\n' "$POLICY" "$POLICY" ;; esac
}

# delete_stack REGION NAME: production's protection goes first.
delete_stack() {
  local held
  held=$(in_region "$1" cloudformation describe-stacks --stack-name "$2" --query 'Stacks[0].EnableTerminationProtection' --output text) || return 1
  [ "$held" != True ] ||
    in_region "$1" cloudformation update-termination-protection --no-enable-termination-protection --stack-name "$2" >/dev/null || return 1
  in_region "$1" cloudformation delete-stack --stack-name "$2" || return 1
  in_region "$1" cloudformation wait stack-delete-complete --stack-name "$2"
}

unmake() {
  local rest=${1#*/} region name id
  region=${rest%%/*} name=${rest#*/}
  case $1 in
    stack/*)
      delete_stack "$region" "$name" || return 1
      [ -z "$(in_region "$region" cloudformation describe-stacks --query "Stacks[?starts_with(StackName, '$APP')].StackName" --output text)" ] || return 0
      for id in $(tagged "$region"); do remove_left "$region" "$id"; done
      return 0 # what is still there after it, made lists
      ;;
    left/*) remove_left "$region" "$name" ;;
    toolkit/*)
      if [ -n "$(stack_status "$region" "$TOOLKIT")" ]; then delete_stack "$region" "$TOOLKIT" || return 1; fi
      empty_bucket "$region" "$(bucket_of "$region")"
      ;;
    user/*)
      drop_keys || return 1
      for id in $(cloud iam list-user-policies --user-name "$rest" --query PolicyNames --output text); do
        cloud iam delete-user-policy --user-name "$rest" --policy-name "$id" || return 1
      done
      cloud iam delete-user --user-name "$rest"
      ;;
    policy/*) cloud iam delete-policy --policy-arn "arn:$PARTITION:iam::$MANUAL_AWS_ACCOUNT:policy/$rest" ;;
    *) return 1 ;;
  esac
}

# remove_left REGION ARN: what production's stacks keep on purpose.
remove_left() {
  local name=${2##*[:/]} point
  case $2 in
    *:dynamodb:*:table/*)
      in_region "$1" dynamodb update-table --table-name "$name" --no-deletion-protection-enabled >/dev/null || return 1
      in_region "$1" dynamodb wait table-exists --table-name "$name" || return 1
      in_region "$1" dynamodb delete-table --table-name "$name" >/dev/null || return 1
      in_region "$1" dynamodb wait table-not-exists --table-name "$name"
      ;;
    *:backup:*:backup-vault:*)
      for point in $(in_region "$1" backup list-recovery-points-by-backup-vault --backup-vault-name "$name" --query 'RecoveryPoints[].RecoveryPointArn' --output text); do
        in_region "$1" backup delete-recovery-point --backup-vault-name "$name" --recovery-point-arn "$point" || return 1
      done
      in_region "$1" backup delete-backup-vault --backup-vault-name "$name"
      ;;
    *:kms:*)
      in_region "$1" kms schedule-key-deletion --key-id "$2" --pending-window-in-days 7 >/dev/null || return 1
      echo "KMS deletes key $name in 7 days, the soonest it can, and bills nothing for it until then"
      ;;
    *)
      echo "AWS lists what a stack took along for some minutes more: clean again when it still names $2"
      return 1
      ;;
  esac
}

# empty_bucket REGION BUCKET: every version of every file, then the bucket.
# The CLI prints nothing at all for a bucket with nothing in it, hence jq -s.
empty_bucket() {
  local some
  in_region "$1" s3api head-bucket --bucket "$2" >/dev/null 2>&1 || return 0
  while :; do
    some=$(in_region "$1" s3api list-object-versions --bucket "$2" --max-items 200 --output json |
      jq -cs '{Quiet: true, Objects: [.[] | (.Versions // [])[], (.DeleteMarkers // [])[] | {Key, VersionId}]}') || return 1
    [ "$(printf '%s' "$some" | jq '.Objects | length')" != 0 ] || break
    in_region "$1" s3api delete-objects --bucket "$2" --delete "$some" >/dev/null || return 1
  done
  in_region "$1" s3api delete-bucket --bucket "$2"
}
