#!/usr/bin/env bash
# Tests for hack/manual/aws.sh, the AWS sitting (#361), against an account
# that is a fake aws with files for stacks, users and what they leave, and a
# fake go, npm, make and cdk. What the Go tests it names do on AWS is tested
# on the fake AWS of make test (TestAccountHarness361).
# Run: hack/manual/aws_test.sh
T=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "${T:?}"' EXIT
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SH=${MANUAL_BASH:-bash} # another bash to run the sitting with, such as macOS's 3.2
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/bin" "$T/acct/eu-west-1/stacks" "$T/acct/eu-west-1/left" "$T/acct/eu-central-1/stacks" "$T/acct/eu-central-1/left" "$T/acct/iam" "$T/acct/buckets"
export T ROOT

# The fake aws answers what --query would pick, in text.
cat >"$T/bin/aws" <<'AWS'
#!/usr/bin/env bash
echo "aws $*" >>"$T/calls"
[ "$1" != --version ] || { echo aws-cli/fake; exit 0; }
[ "$1 $2 $3" = "--profile dev-profile --region" ] || { echo "no profile or region: $*" >&2; exit 1; }
region=$4; shift 4
A=$T/acct R=$T/acct/$region
# arg NAME: the value after --NAME.
all=("$@")
arg() { local i; for ((i = 0; i < ${#all[@]}; i++)); do [ "${all[i]}" != "--$1" ] || { printf '%s' "${all[i + 1]}"; return; }; done; }
name=$(arg stack-name)
no() { echo "An error occurred ($1)" >&2; exit 254; }
names() { ls "$1" | tr '\n' '\t'; }
case "$1 $2" in
  "sts get-caller-identity") [ -z "${AWS_OUT:-}" ] || no ExpiredToken; echo '{"Account": "'"$ACCOUNT"'", "Arn": "arn:aws:iam::'"$ACCOUNT"':user/ada"}' ;;
  "iam list-account-aliases") echo "${AWS_ALIAS:-None}" ;;
  "organizations describe-account") [ -n "${AWS_NAME:-}" ] && echo "$AWS_NAME" || no AccessDenied ;;
  "configure export-credentials") jq -n --arg k "$PERSON_KEY" '{AccessKeyId: "person", SecretAccessKey: $k}' ;;
  "cloudformation describe-stacks")
    if [ -z "$name" ]; then
      case $(arg query) in *"Value=='production'"*) echo "${AWS_THEIRS:-}" ;; *"'thopus-manual-app'"*) ls "$R/stacks" | grep "^thopus-manual-app" ;; *) ls "$R/stacks" | grep "^thopus-manual-" ;; esac
      exit 0
    fi
    [ -f "$R/stacks/$name" ] || no ValidationError
    case $(arg query) in
      *StackStatus,*) echo "their own" ;;
      *StackStatus*) echo CREATE_COMPLETE ;;
      *Protection*) cat "$R/stacks/$name" ;;
      *Tags*) echo v0.0.2 ;;
      *ChangeSetId*) echo "arn:aws:cloudformation:$region:$ACCOUNT:changeSet/thopus-v0-2e0-2e1/1" ;;
    esac ;;
  "cloudformation list-change-sets") echo "${AWS_CHANGE_SETS-thopus-v0-2e0-2e1}" ;;
  "cloudformation update-termination-protection") echo False >"$R/stacks/$name" ;;
  "cloudformation delete-stack")
    [ "$(cat "$R/stacks/$name")" != True ] || no ValidationError
    rm "${R:?}/stacks/${name:?}"
    [ "$name" != thopus-manual-app ] || touch "$R/left/table" "$R/left/vault" "$R/left/key" ;;
  "cloudformation wait") [ ! -f "$R/stacks/$name" ] ;;
  "resourcegroupstaggingapi get-resources")
    for f in "$R/left"/*; do
      case ${f##*/} in
        table) echo "arn:aws:dynamodb:$region:$ACCOUNT:table/thopus-manual-app-Items" ;;
        vault) echo "arn:aws:backup:$region:$ACCOUNT:backup-vault:thopus-manual-app-v" ;;
        key*) echo "arn:aws:kms:$region:$ACCOUNT:key/1-2" ;;
      esac
    done ;;
  "dynamodb describe-table") [ -f "$R/left/table" ] ;;
  "dynamodb update-table") echo off >"$R/left/table" ;;
  "dynamodb delete-table") [ -s "$R/left/table" ] || no ValidationException; rm "${R:?}/left/table" ;;
  "dynamodb wait") ;;
  "backup describe-backup-vault") [ -f "$R/left/vault" ] ;;
  "backup list-recovery-points-by-backup-vault") [ -s "$R/left/vault" ] || echo arn:point ;;
  "backup delete-recovery-point") echo empty >"$R/left/vault" ;;
  "backup delete-backup-vault") [ -s "$R/left/vault" ] || no InvalidRequest; rm "${R:?}/left/vault" ;;
  "kms describe-key") if [ -s "$R/left/key" ]; then echo PendingDeletion; else echo Enabled; fi ;;
  "kms schedule-key-deletion") echo waits >"$R/left/key" ;;
  "iam get-user") [ -d "$A/iam/user" ] || no NoSuchEntity ;;
  "iam create-user") mkdir "$A/iam/user" ;;
  "iam put-user-policy") arg policy-document | jq . >"$A/iam/user/$(arg policy-name)" ;;
  "iam list-access-keys") cat "$A/iam/key" 2>/dev/null ;;
  "iam create-access-key") [ ! -f "$A/iam/key" ] || no LimitExceeded; echo AKID1 >"$A/iam/key"; printf 'AKID1\t%s\n' "$SHIP_KEY" ;;
  "iam delete-access-key") rm "${A:?}/iam/key" ;;
  "iam list-user-policies") names "$A/iam/user" ;;
  "iam delete-user-policy") rm "${A:?}/iam/user/$(arg policy-name)" ;;
  "iam delete-user") [ ! -f "$A/iam/key" ] && rmdir "$A/iam/user" ;;
  "iam list-users") [ ! -d "$A/iam/user" ] || printf 'ada\tthopus-manual-key\n' ;;
  "iam get-policy") [ -f "$A/iam/policy" ] || no NoSuchEntity ;;
  "iam create-policy") arg policy-document >"$A/iam/policy" ;;
  "iam list-policies") [ ! -f "$A/iam/policy" ] || echo thopus-manual-stacks ;;
  "iam delete-policy") ! ls "$A"/*/stacks/thopus-manual-toolkit >/dev/null 2>&1 && rm "${A:?}/iam/policy" ;;
  "iam list-attached-role-policies") echo "${AWS_ATTACHED:-arn:aws:iam::$ACCOUNT:policy/thopus-manual-stacks}" ;;
  "s3api list-buckets") printf 'real-work\t%s\n' "$(names "$A/buckets")" ;;
  "s3api head-bucket") [ -f "$A/buckets/$(arg bucket)" ] ;;
  "s3api list-object-versions")
    if [ -s "$A/buckets/$(arg bucket)" ]; then echo '{"Versions": [{"Key": "a", "VersionId": "1", "Size": 3}], "DeleteMarkers": [{"Key": "a", "VersionId": "2"}]}'; fi ;;
  "s3api delete-objects")
    [ "$(arg delete | jq -c '.Objects')" = '[{"Key":"a","VersionId":"1"},{"Key":"a","VersionId":"2"}]' ] || no MalformedXML
    : >"$A/buckets/$(arg bucket)" ;;
  "s3api delete-bucket") f=$A/buckets/$(arg bucket); [ ! -s "$f" ] || no BucketNotEmpty; rm "${f:?}" ;;
  *) echo "the fake aws has no $1 $2" >&2; exit 252 ;;
esac
AWS

cat >"$T/bin/go" <<'GO'
#!/usr/bin/env bash
echo "go $*" >>"$T/calls"
case "$1 $2" in
  "run ./hack/render")
    while [ $# -gt 0 ]; do
      case $1 in -out) out=$2 ;; [A-Z]*=*) [ -d "$ROOT/templates/${1#*=}" ] || { echo "no template $1"; exit 1; } ;; esac
      shift
    done
    mkdir -p "$out"; echo '{"context": {"a": true}}' >"$out/cdk.json" ;;
  "test "*)
    name=$(printf '%s\n' "$@" | sed -n 's/^^\(.*\)\$$/\1/p')
    grep -q "^func $name(" "$ROOT/internal/adapters/cloudformation/account_integration_test.go" || { echo "no test $name"; exit 1; }
    who=nobody
    [ "$THOPUS_AWS_SECRET_ACCESS_KEY" != "$SHIP_KEY" ] || who=key
    [ "$THOPUS_AWS_SECRET_ACCESS_KEY" != "$PERSON_KEY" ] || who=person
    echo "$name by=$who tier=${THOPUS_AWS_TIER:-} version=${THOPUS_AWS_VERSION:-} copy=${THOPUS_AWS_COPY_REGION:-} dist=$(ls "$THOPUS_AWS_DIST")" >>"$T/tests"
    echo "    said by the test: $THOPUS_AWS_SECRET_ACCESS_KEY of $THOPUS_AWS_ACCOUNT"
    case $name in
      TestAccountShipIntegration) echo False >"$T/acct/$THOPUS_AWS_REGION/stacks/thopus-manual-app-development" ;;
      TestAccountCopyIntegration)
        echo True >"$T/acct/$THOPUS_AWS_REGION/stacks/thopus-manual-app"
        echo False >"$T/acct/$THOPUS_AWS_COPY_REGION/stacks/thopus-manual-app-backup-copy" ;;
    esac
    echo "--- ${GO_RESULT:-PASS}: $name (0.00s)" ;;
  *) echo "go version fake" ;;
esac
GO
cat >"$T/bin/npm" <<'NPM'
#!/usr/bin/env bash
mkdir -p node_modules/.bin
cat >node_modules/.bin/cdk <<'CDK'
#!/usr/bin/env bash
echo "cdk $*" >>"$T/calls"
region=${2##*/}
echo False >"$T/acct/$region/stacks/thopus-manual-toolkit"
echo files >"$T/acct/buckets/cdk-thopusman-assets-$ACCOUNT-$region"
CDK
chmod +x node_modules/.bin/cdk
NPM
cat >"$T/bin/make" <<'MAKE'
#!/usr/bin/env bash
[ -z "${MAKE_FAILS:-}" ] || { echo "synth failed"; exit 2; }
mkdir -p dist && jq -r '.context["@aws-cdk/core:bootstrapQualifier"]' cdk.json >"dist/$(basename "$PWD").manifest.json"
MAKE
printf '#!/usr/bin/env bash\necho v24.1.0\n' >"$T/bin/node"
chmod +x "$T/bin/"*

random() { head -c 60 /dev/urandom | base64 | tr -dc A-Za-z0-9 | head -c 40; }
SHIP_KEY=$(random) PERSON_KEY=$(random) ACCOUNT=$(printf '1%05d%06d' $RANDOM $RANDOM)
export SHIP_KEY PERSON_KEY ACCOUNT
export MANUAL_EVIDENCE=$T/evidence MANUAL_STATE=$T/state MANUAL_TTY=$T/tty MANUAL_POLL=0 PATH="$T/bin:$PATH"
# sit ANSWERS ARG...: the sitting's output in $out, its exit code in $rc. Every setting comes from the environment.
sit() {
  printf '%b' "$1" >"$T/tty"
  shift
  out=$(AWS_PROFILE=${PROFILE-dev-profile} MANUAL_AWS_ACCOUNT=${GIVEN-$ACCOUNT} MANUAL_AWS_REGION=eu-west-1 MANUAL_AWS_COPY_REGION=${COPY-} \
    "$SH" "$ROOT/hack/manual.sh" "$@" 2>&1)
  rc=$?
}
told() { sed -n "s/^result: //p" "$T/evidence/aws/$1.txt" 2>/dev/null; }

GIVEN=123 sit '' preflight aws
check "another account than the one named is refused" "$rc" 1
holds "  in words" "$out" "the profile is of $ACCOUNT"
AWS_OUT=1 sit '' preflight aws
holds "a profile AWS refuses" "$out" "aws sso login --profile dev-profile"
for name in acme-prod Production "ACME PRD 2" live; do
  AWS_NAME=$name sit '' preflight aws
  holds "an account named $name is refused" "$out" "MISSING  a development account: \"$name\" looks like production"
done
AWS_ALIAS=acme-prod sit '' preflight aws
check "  and one with such an alias" "$rc" 1
AWS_THEIRS=shop sit '' preflight aws
holds "  and one that runs production stacks of thopus" "$out" "it runs production stacks of thopus: shop"
AWS_ALIAS=acme-dev AWS_NAME="Product delivery" sit '\n' preflight aws
check "a development account passes" "$rc" 0
holds "  shown with its region" "$out" "account $ACCOUNT (alias acme-dev, name Product delivery), region eu-west-1, as arn:aws:iam::$ACCOUNT:user/ada"
holds "  and what it costs" "$out" "under 1 dollar if you clean today"
holds "  without a second region" "$out" "left out copy-region"
COPY=eu-west-1 sit '' preflight aws
check "  which is another one" "$rc" 1

MAKE_FAILS=1 sit '' run aws before-bootstrap
holds "an app that doesn't build says why" "$out" "synth failed"
sit 'n\n' run aws before-bootstrap
check "nothing is made on a no" "$(told before-bootstrap) $(ls "$T/acct/iam")" "skipped "
sit 'y\n' run aws before-bootstrap
check "before-bootstrap runs its test with the key" "$(told before-bootstrap) $(tail -1 "$T/tests")" \
  "pass TestAccountRefusalsIntegration by=key tier= version= copy= dist=development.manifest.json"
[ $fail = 0 ] || printf '%s\n' "$out"
check "  which is gone after it" "$(ls "$T/acct/iam")" user
check "  and could what the guide says, for the sitting's bootstrap" "$(jq -r '.Statement[] | .Resource' "$T/acct/iam/user/thopus-manual-eu-west-1" | tr '\n' ' ')" \
  "arn:aws:iam::$ACCOUNT:role/cdk-thopusman-*-role-$ACCOUNT-eu-west-1 * arn:aws:ssm:eu-west-1:$ACCOUNT:parameter/cdk-bootstrap/* "
check "  the release is for that bootstrap" "$(cat "$T/state/aws/development/dist/development.manifest.json")" thopusman
sit '' run aws deploy
holds "deploy needs the bootstrap" "$out" "run the check bootstrap first"
sit 'y\n' run aws bootstrap
check "bootstrap passes" "$(told bootstrap)" pass
[ "$(told bootstrap)" = pass ] || printf '%s\n' "$out"
holds "  beside the account's own" "$(grep ^cdk "$T/calls")" \
  "cdk bootstrap aws://$ACCOUNT/eu-west-1 --toolkit-stack-name thopus-manual-toolkit --qualifier thopusman --cloudformation-execution-policies arn:aws:iam::$ACCOUNT:policy/thopus-manual-stacks --profile dev-profile"
lacks "  without administrator access" "$(cat "$T/acct/iam/policy")" Administrator
sit '' run aws bootstrap before-bootstrap
check "  and has nothing to see twice" "$(told bootstrap) $(told before-bootstrap)" "skipped skipped"

GO_RESULT=FAIL sit 'y\n' run aws deploy
check "a deploy that fails fails" "$(told deploy) $(ls "$T/acct/iam" | tr '\n' ' ')" "fail policy user "
sit 'y\n' run aws deploy change-set app update
check "the app's checks pass" "$(told deploy) $(told change-set) $(told app) $(told update)" "pass pass pass pass"
[ $fail = 0 ] || printf '%s\n' "$out"
holds "  the app is called by the person" "$(cat "$T/tests")" "TestAccountAppIntegration by=person"
holds "  the update by the key" "$(tail -1 "$T/tests")" "TestAccountShipIntegration by=key tier= version=v0.0.2"
AWS_CHANGE_SETS='' sit '' run aws change-set
check "a guide's command that shows nothing fails" "$(told change-set)" fail
holds "  with one that does" "$out" "--query 'Stacks[0].ChangeSetId' names: arn:aws:cloudformation"
sit '' run aws delete
check "delete leaves no stack" "$(told delete) $(ls "$T/acct/eu-west-1/stacks")" "pass thopus-manual-toolkit"

export COPY=eu-central-1
GO_RESULT=SKIP sit '' run aws copy-region
check "copy-region is skipped while the Deployer refuses it" "$(told copy-region) $(ls "$T/acct/eu-central-1/stacks")" "skipped "
sit 'y\ny\n' run aws copy-region
check "  and passes once it ships" "$(told copy-region) $(ls "$T/acct/eu-central-1/stacks" | tr '\n' ' ')" "pass thopus-manual-app-backup-copy thopus-manual-toolkit "
[ "$(told copy-region)" = pass ] || printf '%s\n' "$out"
holds "  as production" "$(tail -1 "$T/tests")" "TestAccountCopyIntegration by=key tier=production version= copy=eu-central-1 dist=production.manifest.json"

leaked=$(grep -rlF -e "$SHIP_KEY" -e "$PERSON_KEY" "$T/evidence" "$T/state" "$T/calls")
check "no key in the evidence, the state or a command line" "$leaked" ""
check "  and no account number in the evidence" "$(grep -rlF "$ACCOUNT" "$T/evidence")" ""

echo False >"$T/acct/eu-west-1/stacks/CDKToolkit"; echo True >"$T/acct/eu-west-1/stacks/shop"
export COPY=''
sit 'n\n' clean aws
check "clean asks first" "$rc" 1
sit 'y\n' clean aws
check "clean leaves only what isn't the sitting's, in both regions" "$rc $(cd "$T/acct" && find . -type f -o -name user | LC_ALL=C sort | tr '\n' ' ')" \
  "0 ./eu-west-1/left/key ./eu-west-1/stacks/CDKToolkit ./eu-west-1/stacks/shop "
[ "$rc" = 0 ] || printf '%s\n' "$out"
holds "  and says what the key does" "$out" "in 7 days"
sit '' clean aws
holds "clean again finds nothing" "$out" "Nothing of aws is left."
exit $fail
