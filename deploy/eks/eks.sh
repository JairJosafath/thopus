#!/usr/bin/env bash
# thopus on an EKS cluster of its own, one step at a time
# (docs/plans/eks-first-run.md; README.md says what each step should show).
# A person runs it, from a checkout that has this folder, in AWS CloudShell or
# on a computer signed in to AWS.
#
#   deploy/eks/eks.sh render [DIR]   write the filled-in files to DIR; asks AWS nothing
#   deploy/eks/eks.sh tools          install the pinned eksctl and helm into ~/bin
#   deploy/eks/eks.sh check          read only: who you are, quotas, what exists
#   deploy/eks/eks.sh budget         the cost alerts; asks for an email address
#   deploy/eks/eks.sh up             make the cluster (costs money from here on)
#   deploy/eks/eks.sh install        thopus, Argo CD, the ECR login, the image runner
#   deploy/eks/eks.sh status         read only: is each piece there, no secret shown
#   deploy/eks/eks.sh repositories   an ECR repository for each image the app has
#   deploy/eks/eks.sh chat           the Slack channels (SLACK_ID=U...)
#   deploy/eks/eks.sh expose PART    the load balancer (ALLOW_FROM=your address/32)
#   deploy/eks/eks.sh down           delete the cluster and its data
#   deploy/eks/eks.sh leftovers      read only: what a delete left behind
#
# budget, up, install, expose and down ask you to type the cluster's name first.
# Every step but up can be run again. Settings, from the environment:
#
#   CLUSTER    the cluster's name, and the tag on everything (thopus-trial)
#   NODES      m6a.xlarge nodes (2)
#   PROJECT    the project's namespace (factcheck)
#   VERSION    the thopus release (0.34.1)
#   REGION, ZONE, ZONE2     eu-west-1, eu-west-1a for the nodes, eu-west-1b
#   TIER       development, or production: each version waits for your yes
#   UNFENCED   hold, or run: agents start though the fence isn't proven
#   DAILY_USD, MONTHLY_USD  the account's cost alerts (20, 150)
#
# It needs aws, kubectl, git and curl, and eksctl and helm (tools). No setting is
# a secret; it never reads a credential's value but the runner's token, which it
# copies from one Secret to another without showing it.
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
export PATH=$HOME/bin:$PATH
CLUSTER=${CLUSTER:-thopus-trial}
NODES=${NODES:-2}
PROJECT=${PROJECT:-factcheck}
VERSION=${VERSION:-0.34.1}
REGION=${REGION:-eu-west-1}
ZONE=${ZONE:-${REGION}a}
ZONE2=${ZONE2:-${REGION}b}
TIER=${TIER:-development}
UNFENCED=${UNFENCED:-hold}
DAILY_USD=${DAILY_USD:-20}
MONTHLY_USD=${MONTHLY_USD:-150}
SLACK_ID=${SLACK_ID:-}
ALLOW_FROM=${ALLOW_FROM:-}
PART=
ACCOUNT=
KUBE_USER=
export AWS_REGION=$REGION AWS_PAGER=

EKSCTL_VERSION=0.234.0
EKSCTL_SHA256=d79a3fb8f60031685b685718d4fcf7ca11cc55f1eb35e441c95a8f4c57c8dae2
HELM_VERSION=3.19.0
HELM_SHA256=a7f81ce08007091b86d8bd696eb4d86b8d0f2e1b9f6c714be62f82f96a594496
SANDBOX=https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
CHART=oci://ghcr.io/jairjosafath/thopus/charts/thopus

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

say() { printf '\n==> %s\n' "$*"; }
die() {
  printf 'eks: %s\n' "$*" >&2
  exit 1
}

# valid NAME PATTERN: a setting goes into YAML and names, so only what fits.
valid() { [[ ${!1} =~ ^($2)$ ]] || die "$1 is \"${!1}\", which doesn't fit $2"; }
valid CLUSTER '[a-z][a-z0-9-]{1,38}[a-z0-9]'
valid PROJECT '[a-z][a-z0-9-]{0,38}[a-z0-9]'
valid NODES '[1-9]'
valid VERSION '[0-9]+\.[0-9]+\.[0-9]+'
valid REGION '[a-z]+-[a-z]+-[0-9]'
valid ZONE "${REGION}[a-z]"
valid ZONE2 "${REGION}[a-z]"
valid TIER 'development|production'
valid UNFENCED 'hold|run'
valid DAILY_USD '[1-9][0-9]*'
valid MONTHLY_USD '[1-9][0-9]*'

# fill FILE: FILE with its ${...} filled in; fails on one that is empty.
fill() {
  local text name
  text=$(cat "$HERE/$1")
  for name in CLUSTER REGION ZONE ZONE2 NODES PROJECT VERSION TIER ACCOUNT SLACK_ID KUBE_USER PART ALLOW_FROM; do
    [[ $text == *"\${$name}"* ]] || continue
    [ -n "${!name}" ] || die "$1 needs $name"
    text=${text//"\${$name}"/"${!name}"}
  done
  printf '%s\n' "$text"
}

# confirm WHAT: a person types the cluster's name, or nothing happens.
confirm() {
  local answer
  printf '\n%s\nType the name %s to go on: ' "$1" "$CLUSTER"
  read -r answer || true
  [ "$answer" = "$CLUSTER" ] || die "nothing was done"
}

account() {
  ACCOUNT=$(aws sts get-caller-identity --query Account --output text)
  valid ACCOUNT '[0-9]{12}'
}

# on_cluster: kubectl and helm talk to $CLUSTER, whatever the current context is.
on_cluster() {
  export KUBECONFIG=$WORK/kubeconfig
  aws eks update-kubeconfig --name "$CLUSTER" --region "$REGION" >/dev/null
}

render() {
  local dir=${1:-rendered} f
  # What AWS and you would give, made up.
  ACCOUNT=${ACCOUNT:-000000000000} SLACK_ID=${SLACK_ID:-U00000000}
  KUBE_USER=${KUBE_USER:-you} PART=${PART:-factcheck-api} ALLOW_FROM=${ALLOW_FROM:-192.0.2.1/32}
  mkdir -p "$dir"
  for f in "$HERE"/*.yaml; do
    f=${f##*/}
    fill "$f" >"$dir/$f"
  done
  echo "Wrote $dir with a made-up account, Slack ID and address"
}

# fetch URL SHA256 FILE, refused when the file isn't the pinned one.
fetch() {
  curl -fsSL "$1" -o "$3"
  echo "$2  $3" | sha256sum -c - >/dev/null || die "$1 isn't the file that was pinned"
}

tools() {
  local tmp=$WORK
  mkdir -p "$HOME/bin"
  fetch "https://github.com/eksctl-io/eksctl/releases/download/v$EKSCTL_VERSION/eksctl_Linux_amd64.tar.gz" \
    "$EKSCTL_SHA256" "$tmp/eksctl.tgz"
  fetch "https://get.helm.sh/helm-v$HELM_VERSION-linux-amd64.tar.gz" "$HELM_SHA256" "$tmp/helm.tgz"
  tar -xzf "$tmp/eksctl.tgz" -C "$HOME/bin" eksctl
  tar -xzf "$tmp/helm.tgz" -C "$HOME/bin" --strip-components=1 linux-amd64/helm
  "$HOME/bin/eksctl" version
  "$HOME/bin/helm" version --short
}

quota() { # quota SERVICE CODE NEEDED WHAT
  local has
  has=$(aws service-quotas get-service-quota --service-code "$1" --quota-code "$2" \
    --query Quota.Value --output text 2>/dev/null ||
    aws service-quotas get-aws-default-service-quota --service-code "$1" --quota-code "$2" \
      --query Quota.Value --output text 2>/dev/null || echo "?")
  printf '%-48s limit %-8s this adds %s\n' "$4" "$has" "$3"
}

# look TITLE COMMAND...: a read that may be refused, without ending the check.
look() {
  say "$1"
  shift
  "$@" 2>&1 || echo "(couldn't be read)"
}

check() {
  say "Who you are (use an IAM user or role, not the root user)"
  aws sts get-caller-identity --output table
  say "Quotas in $REGION"
  quota ec2 L-1216C47A "$((NODES * 4))" "vCPUs of standard on-demand instances"
  quota vpc L-F678F1CE 1 "VPCs"
  quota ec2 L-0263D0A3 1 "Elastic IP addresses"
  quota vpc L-FE5A380F 1 "NAT gateways per zone"
  quota elasticloadbalancing L-69A177A2 1 "Network Load Balancers"
  quota eks L-1194D53C 1 "EKS clusters"
  look "Kubernetes 1.37 on EKS" aws eks describe-cluster-versions --cluster-versions 1.37 \
    --query 'clusterVersions[].[clusterVersion,versionStatus,endOfStandardSupportDate]' --output text
  look "m6a.xlarge in $ZONE" aws ec2 describe-instance-type-offerings --location-type availability-zone \
    --filters Name=instance-type,Values=m6a.xlarge "Name=location,Values=$ZONE" \
    --query 'InstanceTypeOfferings[].Location' --output text
  exists
}

# exists: everything of the kinds this setup makes, whoever made it.
exists() {
  look "EKS clusters" aws eks list-clusters --query clusters --output text
  look "CloudFormation stacks of eksctl" aws cloudformation list-stacks \
    --query "StackSummaries[?starts_with(StackName,'eksctl-') && StackStatus!='DELETE_COMPLETE'].[StackName,StackStatus]" --output text
  look "Instances that aren't terminated" aws ec2 describe-instances \
    --filters Name=instance-state-name,Values=pending,running,stopping,stopped \
    --query 'Reservations[].Instances[].[InstanceId,InstanceType,State.Name]' --output text
  # shellcheck disable=SC2016 # The backquotes are the query's.
  look "Volumes" aws ec2 describe-volumes \
    --query 'Volumes[].[VolumeId,Size,State,Tags[?Key==`thopus-cluster`]|[0].Value]' --output text
  look "NAT gateways" aws ec2 describe-nat-gateways \
    --filter Name=state,Values=pending,available --query 'NatGateways[].NatGatewayId' --output text
  look "Elastic IP addresses" aws ec2 describe-addresses --query 'Addresses[].AllocationId' --output text
  look "Load balancers" aws elbv2 describe-load-balancers \
    --query 'LoadBalancers[].[LoadBalancerName,Type]' --output text
  look "Classic load balancers" aws elb describe-load-balancers \
    --query 'LoadBalancerDescriptions[].LoadBalancerName' --output text
  look "VPCs that aren't the default" aws ec2 describe-vpcs --filters Name=is-default,Values=false \
    --query 'Vpcs[].[VpcId,CidrBlock]' --output text
  look "ECR repositories" aws ecr describe-repositories --query 'repositories[].repositoryName' --output text
  look "Log groups of EKS" aws logs describe-log-groups --log-group-name-prefix /aws/eks/ \
    --query 'logGroups[].[logGroupName,storedBytes]' --output text
}

budget() {
  local email name limit unit
  account
  confirm "This makes two cost alerts for the whole AWS account: \$$DAILY_USD a day, \$$MONTHLY_USD a month."
  printf 'Email address for the alerts: '
  read -r email
  [[ $email =~ ^[^[:space:]\"\\]+@[^[:space:]\"\\]+$ ]] || die "that isn't an email address"
  for unit in DAILY MONTHLY; do
    limit=${unit}_USD
    name=$CLUSTER-${unit,,}
    if aws budgets describe-budget --account-id "$ACCOUNT" --budget-name "$name" >/dev/null 2>&1; then
      echo "$name is there already"
      continue
    fi
    # The whole account, not a tag: a forgotten disk without a tag counts too.
    (umask 077 && {
      printf '{"AccountId":"%s","Budget":{"BudgetName":"%s","BudgetType":"COST","TimeUnit":"%s",' "$ACCOUNT" "$name" "$unit"
      printf '"BudgetLimit":{"Amount":"%s","Unit":"USD"}},"NotificationsWithSubscribers":[' "${!limit}"
      notify ACTUAL 100 "$email"
      if [ "$unit" = MONTHLY ]; then # AWS forecasts no daily budget
        printf ','; notify ACTUAL 50 "$email"
        printf ','; notify FORECASTED 100 "$email"
      fi
      printf ']}'
    } >"$WORK/budget.json")
    aws budgets create-budget --cli-input-json "file://$WORK/budget.json"
    echo "Made $name"
  done
}

notify() { # notify TYPE PERCENT EMAIL
  printf '{"Notification":{"NotificationType":"%s","ComparisonOperator":"GREATER_THAN","Threshold":%s,"ThresholdType":"PERCENTAGE"},"Subscribers":[{"SubscriptionType":"EMAIL","Address":"%s"}]}' "$1" "$2" "$3"
}

up() {
  account
  confirm "This makes the cluster $CLUSTER with $NODES nodes in AWS account $ACCOUNT, $REGION. It costs money until eks.sh down."
  fill cluster.yaml >"$WORK/cluster.yaml"
  eksctl create cluster -f "$WORK/cluster.yaml" --kubeconfig "$WORK/eksctl-kubeconfig"
  on_cluster
  kubectl apply -f "$HERE/storageclass.yaml"
  kubectl get nodes -L topology.kubernetes.io/zone
}

install() {
  local ns
  account
  confirm "This installs thopus $VERSION on cluster $CLUSTER."
  on_cluster
  kubectl apply -f "$HERE/storageclass.yaml"

  say "Agent Sandbox and Argo CD"
  kubectl apply -f "$SANDBOX"
  kubectl -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json \
    -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
  kubectl apply --server-side -k "$ROOT/config/argocd"
  kubectl -n argocd rollout status deployment --timeout=300s
  kubectl -n argocd rollout status statefulset --timeout=300s

  say "thopus $VERSION"
  for ns in thopus-system gitea; do
    kubectl create namespace "$ns" --dry-run=client -o yaml | kubectl apply -f -
  done
  helm upgrade --install thopus "$CHART" --version "$VERSION" -n thopus-system \
    -f "$HERE/values.yaml" --set "gitea.projects={$PROJECT}" \
    --set "fenceCheck.unfencedAgents=$UNFENCED" --wait --timeout 15m

  say "The login to ECR"
  fill ecr-login.yaml | kubectl apply -f -
  ecr_login

  say "The image runner"
  # Gitea's token for the project's runners, from one Secret to another, once
  # thopus has made it.
  kubectl -n "$PROJECT" wait secret/c4-ci-runner-gitea --for=create --timeout=5m
  kubectl -n gitea get secret image-runner >/dev/null 2>&1 ||
    kubectl -n "$PROJECT" get secret c4-ci-runner-gitea -o go-template='{{.data.token | base64decode}}' |
    kubectl -n gitea create secret generic image-runner --from-file=token=/dev/stdin
  fill image-runner.yaml | kubectl apply -f -
  kubectl -n gitea rollout status deployment/image-runner --timeout=300s

  say "Where the app goes"
  fill deploy-target.yaml | kubectl apply -f -
  status
}

# ecr_login runs the refresh once, now.
ecr_login() {
  kubectl -n ecr-login delete job first --ignore-not-found
  kubectl -n ecr-login create job first --from=cronjob/ecr-login
  kubectl -n ecr-login wait job/first --for=condition=Complete --timeout=5m
}

# lengths NAMESPACE SECRET: its keys and how long each value is, never a value.
lengths() {
  # shellcheck disable=SC2016 # The template's own variables.
  kubectl -n "$1" get secret "$2" \
    -o go-template='{{.metadata.name}}:{{range $k, $v := .data}} {{$k}} ({{len $v}}){{end}}{{"\n"}}' 2>/dev/null ||
    echo "$2: missing in $1"
}

status() {
  on_cluster
  say "Pods that aren't running"
  kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
  say "Secrets: each key and the length of its value"
  lengths thopus-system claude-credentials
  lengths "$PROJECT" ecr-push
  lengths "$PROJECT" slack-bot
  say "The fence, the project and where the app goes"
  kubectl -n "$PROJECT" get projects.factory.thopus.io \
    -o jsonpath='{range .items[*].status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
  kubectl -n "$PROJECT" get deploytargets.factory.thopus.io,chats.factory.thopus.io
  say "Disks and load balancers"
  kubectl get pvc -A
  kubectl get services -A --field-selector=spec.type=LoadBalancer
}

repositories() {
  local image name
  on_cluster
  # ECR takes an image only into a repository that exists. thopus tries again
  # by itself once it does.
  kubectl -n "$PROJECT" get units.factory.thopus.io \
    -o jsonpath='{range .items[*]}{.status.image.repository}{"\n"}{end}' | sort -u |
    while read -r image; do
      [ -n "$image" ] || continue
      name=$CLUSTER/${image#*/}
      if aws ecr describe-repositories --repository-names "$name" >/dev/null 2>&1; then
        echo "$name is there already"
        continue
      fi
      aws ecr create-repository --repository-name "$name" --image-tag-mutability IMMUTABLE \
        --image-scanning-configuration scanOnPush=true \
        --tags Key=project,Value=thopus "Key=thopus-cluster,Value=$CLUSTER" \
        --query repository.repositoryName --output text </dev/null
    done
}

chat() {
  valid SLACK_ID '[UW][A-Z0-9]+'
  on_cluster
  kubectl -n "$PROJECT" get secret slack-bot -o name >/dev/null ||
    die "make Secret slack-bot first (README.md, Slack)"
  KUBE_USER=$(kubectl auth whoami -o jsonpath='{.status.userInfo.username}')
  valid KUBE_USER '[A-Za-z0-9:/_+=,.@-]+'
  fill chat.yaml | kubectl apply -f -
  kubectl -n "$PROJECT" get chat "$PROJECT"
}

expose() {
  PART=${1:-}
  valid PART '[a-z][a-z0-9-]*[a-z0-9]'
  valid ALLOW_FROM '[0-9.]+/[0-9]+'
  confirm "This opens part $PART to $ALLOW_FROM through a load balancer, about \$0.85 a day."
  on_cluster
  fill load-balancer.yaml | kubectl apply -f -
  kubectl -n "$PROJECT-apps" wait "service/$PART-public" \
    --for=jsonpath='{.status.loadBalancer.ingress[0].hostname}' --timeout=5m
  kubectl -n "$PROJECT-apps" get service "$PART-public"
}

# try COMMAND...: one step of a cleanup; the next goes on when it fails.
try() { "$@" </dev/null || echo "(that failed; going on)"; }

down() {
  local name clusters
  account
  confirm "This deletes cluster $CLUSTER in AWS account $ACCOUNT with every repository, issue, image and database in it. Only a backup brings them back."
  clusters=$(aws eks list-clusters --query clusters --output text)
  if [[ " ${clusters//$'\t'/ } " == *" $CLUSTER "* ]]; then
    on_cluster
    empty
    say "The cluster"
    eksctl delete cluster --name "$CLUSTER" --region "$REGION" --wait --disable-nodegroup-eviction
  else
    echo "There is no cluster $CLUSTER, so only what is outside it is left."
  fi
  say "The images in ECR"
  aws ecr describe-repositories \
    --query "repositories[?starts_with(repositoryName,'$CLUSTER/')].[repositoryName]" --output text |
    while read -r name; do
      [ -n "$name" ] || continue
      aws ecr delete-repository --repository-name "$name" --force --query repository.repositoryName --output text </dev/null
    done
  leftovers
}

# empty deletes what the cluster made in AWS, its load balancers and disks,
# while something is left in it to do that. It stops the delete of the
# cluster when one stays, as nothing would then remember it.
empty() {
  local ns svc i
  say "Load balancers"
  balancers | while read -r ns svc; do try kubectl -n "$ns" delete service "$svc" --timeout=10m; done
  say "The app and its disks"
  try kubectl -n argocd delete applications.argoproj.io --all --timeout=5m
  try kubectl delete namespace "$PROJECT-apps" --ignore-not-found --timeout=10m
  say "The project, while thopus still runs"
  try kubectl -n "$PROJECT" delete --all --timeout=15m \
    problems.factory.thopus.io,units.factory.thopus.io,testenvironments.factory.thopus.io
  try kubectl delete namespace "$PROJECT" --ignore-not-found --timeout=15m
  say "thopus and its disks"
  try helm -n thopus-system uninstall thopus --ignore-not-found --wait --timeout 10m
  try kubectl delete namespace gitea thopus-system ecr-login --ignore-not-found --timeout=10m
  for ((i = 0; i < 30; i++)); do
    [ -n "$(kubectl get persistentvolumes -o name)$(balancers)" ] || return 0
    sleep "${WAIT:-10}"
  done
  kubectl get persistentvolumes
  balancers
  die "these disks or load balancers are still there, so the cluster stays: delete what uses them, then run this again"
}

# balancers: the namespace and name of each load balancer the cluster made.
balancers() {
  kubectl get services -A \
    -o jsonpath='{range .items[?(@.spec.type=="LoadBalancer")]}{.metadata.namespace}{" "}{.metadata.name}{"\n"}{end}'
}

leftovers() {
  say "What is still tagged thopus-cluster=$CLUSTER (deleted things can stay listed for a while)"
  aws resourcegroupstaggingapi get-resources --tag-filters "Key=thopus-cluster,Values=$CLUSTER" \
    --query 'ResourceTagMappingList[].[ResourceARN]' --output text
  exists
  echo
  echo "The cost alerts stay until you delete $CLUSTER-daily and $CLUSTER-monthly under AWS Budgets."
}

step=${1:-}
[ $# -eq 0 ] || shift
case $step in
render | tools | check | budget | up | install | status | repositories | chat | expose | down | leftovers) "$step" "$@" ;;
*)
  sed -n '2,/^set -euo/{/^set -euo/d;s/^# \{0,1\}//;p;}' "$0"
  exit 2
  ;;
esac
