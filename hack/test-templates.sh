#!/usr/bin/env bash
# make test-templates: renders template combinations (rows of templateCombos
# in internal/scaffold/templates_test.go: the webshop's, the go cli, the
# vscode extension, the godot game and every AWS one) the way the operator
# scaffolds them, commits each in a new git repository and runs its own
# `make check`; then what its Deployment does: `kustomize build deploy/k8s`
# for k8s-manifests, and for gitea-release `make dist` at the scaffold's
# version, failing unless dist/ holds the files the release workflow attaches.
# The AWS combos' make check synthesizes with CDK Nag and runs cfn-lint;
# nothing calls AWS. No cluster, no Docker; uv, npm and go fetch what the
# renders' lock files pin, and the game's tools/godot.sh the Godot it pins. make check doesn't run it; the
# Templates workflow runs ROWS=frameworks on a change to what a render is made
# of, and every row each week (#673).
# The shared rows render several of them into folders of one repository.
# hack/test-templates-operator.sh does the same for the operator combo.
#
#   KUSTOMIZE      the kustomize binary of this repository (the Makefile passes it)
#   GOLANGCI_LINT  this repository's golangci-lint, which the Go renders' make
#                  check runs as golangci-lint on PATH (the Makefile passes it)
#   COMBO          run only the combo of this name (one of the names below)
#   ROWS           frameworks: one combo per Framework, and the shared rows
#   JOBS           how many combos run at once (default 1)
#   KEEP           non-empty: keep the rendered repositories and print where
#
# It runs every combo and ends naming each combo and target that failed.
set -euo pipefail

: "${KUSTOMIZE:?}" "${GOLANGCI_LINT:?}"

ROOT=$(cd "$(dirname "$0")/.." && pwd)
JOBS=${JOBS:-1}
[[ $JOBS =~ ^[1-9][0-9]*$ ]] || { echo "JOBS=$JOBS: want a number from 1" >&2; exit 2; }
runs=()

# name|type|container|display name|layers, the layers as hack/render takes them,
# after its flags: the functions on AWS a Unit in a cluster calls, and the
# callers a function on AWS lets in (#817).
combos=(
	"fastapi service with postgres|service|orders|Orders|-aws-function price-fn -aws-function stock-fn Framework=python-fastapi Standard=python-standard Compute=small Deployment=k8s-manifests Connector=postgres Domain=webshop-domain"
	"python cli|cli|shop-admin|Shop Admin|Framework=python-cli Standard=python-standard Deployment=gitea-release"
	"python job on kubernetes|job|nightly-report|Nightly Report|-aws-function price-fn Framework=python-cli Standard=python-standard Compute=small Deployment=k8s-manifests"
	"react web app on kubernetes|static-site|storefront|Storefront|Framework=react-vite Standard=ts-standard Compute=small Deployment=k8s-manifests"
	"node cli|cli|shop-tool|Shop Tool|Framework=node-cli Standard=ts-standard Deployment=gitea-release"
	"go cli|cli|shop-ctl|Shop Ctl|Framework=go-cli Standard=go-standard Deployment=gitea-release"
	"vscode extension|extension|shop-helper|Shop Helper|Framework=vscode-extension Standard=ts-standard Deployment=gitea-release"
	"browser extension|extension|fact-lens|Fact Lens|Framework=react-vite Standard=ts-standard Deployment=gitea-release"
	"godot game on kubernetes|static-site|star-dodger|Star Dodger|Framework=godot-web Standard=godot-standard Compute=small Deployment=k8s-manifests"
	"godot game|static-site|star-catcher|Star Catcher|Framework=godot-web Standard=godot-standard Deployment=gitea-release"
	"aws lambda function|function|price-fn|Price Fn|-caller web,development,https://oidc.example.com/id/dev,shop-dev,web -caller web,production,https://oidc.example.com/id/prod,shop,web Framework=aws-lambda-ts Standard=aws-standard Deployment=gitea-release"
	"aws lambda function with dynamodb|function|cart-fn|Cart Fn|Framework=aws-lambda-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws lambda function with rds|function|ledger-fn|Ledger Fn|Framework=aws-lambda-ts Standard=aws-standard Deployment=gitea-release Connector=rds"
	"aws lambda function with dynamodb and rds|function|refund-fn|Refund Fn|Framework=aws-lambda-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb Connector=rds"
	"aws lambda function in go|function|stock-fn|Stock Fn|-caller web,development,https://oidc.example.com/id/dev,shop-dev,web -caller web,production,https://oidc.example.com/id/prod,shop,web Framework=aws-lambda-go Standard=aws-standard Deployment=gitea-release"
	"aws lambda function in go with dynamodb|function|orders-fn|Orders Fn|Framework=aws-lambda-go Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws lambda function in go with rds|function|payout-fn|Payout Fn|Framework=aws-lambda-go Standard=aws-standard Deployment=gitea-release Connector=rds"
	"aws lambda function in go with dynamodb and rds|function|billing-fn|Billing Fn|Framework=aws-lambda-go Standard=aws-standard Deployment=gitea-release Connector=dynamodb Connector=rds"
	"aws python lambda function|function|tax-fn|Tax Fn|-caller web,development,https://oidc.example.com/id/dev,shop-dev,web -caller web,production,https://oidc.example.com/id/prod,shop,web Framework=aws-lambda-py Standard=aws-standard Deployment=gitea-release"
	"aws python lambda function with dynamodb|function|invoice-fn|Invoice Fn|Framework=aws-lambda-py Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws python lambda function with rds|function|receipt-fn|Receipt Fn|Framework=aws-lambda-py Standard=aws-standard Deployment=gitea-release Connector=rds"
	"aws python lambda function with dynamodb and rds|function|quote-fn|Quote Fn|Framework=aws-lambda-py Standard=aws-standard Deployment=gitea-release Connector=dynamodb Connector=rds"
	"aws ec2 service|service|search|Search|Framework=aws-ec2-ts Standard=aws-standard Deployment=gitea-release"
	"aws fargate service|service|checkout|Checkout|Framework=aws-fargate-ts Standard=aws-standard Deployment=gitea-release"
	"aws ec2 service with dynamodb|service|catalog|Catalog|Framework=aws-ec2-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws fargate service with dynamodb|service|basket|Basket|Framework=aws-fargate-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws ec2 service with rds|service|inventory|Inventory|Framework=aws-ec2-ts Standard=aws-standard Deployment=gitea-release Connector=rds"
	"aws ec2 service with dynamodb and rds|service|shipping|Shipping|Framework=aws-ec2-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb Connector=rds"
	"aws fargate service with rds|service|accounts|Accounts|Framework=aws-fargate-ts Standard=aws-standard Deployment=gitea-release Connector=rds"
	"aws fargate service with dynamodb and rds|service|returns|Returns|Framework=aws-fargate-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb Connector=rds"
	"aws queue consumer|worker|mailer|Mailer|Framework=aws-queue-ts Standard=aws-standard Deployment=gitea-release"
	"aws scheduled job|job|nightly-report|Nightly Report|Framework=aws-schedule-ts Standard=aws-standard Deployment=gitea-release"
	"aws event consumer|worker|audit|Audit|Framework=aws-event-ts Standard=aws-standard Deployment=gitea-release"
	"aws queue consumer with dynamodb|worker|notifier|Notifier|Framework=aws-queue-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws scheduled job with dynamodb|job|cleanup|Cleanup|Framework=aws-schedule-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws event consumer with dynamodb|worker|ledger|Ledger|Framework=aws-event-ts Standard=aws-standard Deployment=gitea-release Connector=dynamodb"
	"aws static site|static-site|landing|Landing|Framework=aws-static-site-ts Standard=aws-standard Deployment=gitea-release"
)

# name|combo|combo...: the combos named, each in its folder of one repository
# they share, as a Problem's monorepo layout, the default, places its Units
# (#659). Every Framework above is in one, most beside another Framework of
# its Standard (hack/test-templates_test.sh).
shared=(
	"shared python|fastapi service with postgres|python cli"
	"shared typescript|node cli|vscode extension"
	"shared web app|react web app on kubernetes"
	"shared go|go cli"
	"shared game|godot game"
	"shared aws|aws lambda function|aws lambda function in go"
	"shared aws python|aws python lambda function with dynamodb"
	"shared aws services|aws ec2 service|aws fargate service"
	"shared aws workers|aws queue consumer|aws scheduled job|aws event consumer"
	"shared aws static site|aws static site"
)

# combo prints the row of combos named $1.
combo() {
	local c
	for c in "${combos[@]}"; do
		[ "${c%%|*}" != "$1" ] || { echo "$c"; return 0; }
	done
	echo "no combo named $1" >&2
	return 1
}

# ROWS=frameworks: the first combo of each Framework, not each Connector's.
if [ "${ROWS:-}" = frameworks ]; then
	seen=" "
	for c in "${combos[@]}"; do
		f=${c#*Framework=}
		f=${f%% *}
		case $seen in *" $f "*) continue ;; esac
		seen="$seen$f "
		runs+=("$c")
	done
else
	runs=("${combos[@]}")
fi
runs+=("${shared[@]}")
if [ -n "${COMBO:-}" ]; then
	found=
	for c in "${runs[@]}"; do
		[ "${c%%|*}" = "$COMBO" ] && found=$c
	done
	if [ -z "$found" ]; then
		echo "COMBO=$COMBO: no such combo; one of:" >&2
		for c in "${runs[@]}"; do echo "  ${c%%|*}" >&2; done
		exit 2
	fi
	runs=("$found")
fi

T=$(mktemp -d)
if [ -n "${KEEP:-}" ]; then
	trap 'echo "Kept $T"' EXIT
else
	trap 'rm -rf "$T"' EXIT
fi
# golangci-lint under the name the rendered Makefile looks for on PATH, as in
# the toolchain image.
mkdir -p "$T/bin"
ln -s "$GOLANGCI_LINT" "$T/bin/golangci-lint"
unset GOLANGCI_LINT
export PATH="$T/bin:$PATH"
# The rendered repos' make is their own, not a sub-make of this repository's.
unset MAKEFLAGS MFLAGS MAKELEVEL MAKEOVERRIDES THOPUS_HEAVY_SLOT

git() { command git -c user.name="test-templates" -c user.email="test@thopus.local" \
	-c core.hooksPath=/dev/null -c commit.gpgsign=false "$@"; }
step() { echo; echo "\$ $*"; "$@"; }

# dist_files checks what gitea-release attaches: every file in dist/, here
# the ones the combo's Framework packs for version $1.
dist_files() {
	local version=${1#v} want=()
	case $framework in
	python-cli) want=("dist/${container//-/_}-$version-py3-none-any.whl" "dist/${container//-/_}-$version.tar.gz") ;;
	# npm packs the scoped package @thopus/<container> (hack/render's default
	# scope) as thopus-<container>-<version>.tgz (#1695).
	node-cli) want=("dist/thopus-$container-$version.tgz") ;;
	vscode-extension) want=("dist/$container-$version.vsix") ;;
	# What a person unpacks and loads in Chrome (#929).
	react-vite) want=("dist/$container-$version.zip") ;;
	# The site, packed whole.
	godot-web) want=("dist/$container-$version.tar.gz") ;;
	# aws-standard's flat cloud assembly, both tiers (#1607).
	aws-*) want=(dist/production.manifest.json dist/development.manifest.json) ;;
	go-cli)
		want=(dist/SHA256SUMS)
		for p in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64.exe windows_arm64.exe; do
			want+=("dist/${container}_$p")
		done
		;;
	*) echo "no release files known for $framework" >&2; return 1 ;;
	esac
	for f in "${want[@]}"; do
		[ -s "$f" ] || { echo "make dist didn't write $f" >&2; return 1; }
	done
	if [ -n "$(git status --porcelain)" ]; then
		echo "make dist changed the working tree:" >&2
		git status --porcelain >&2
		return 1
	fi
}

# run_combo renders one combo into $dir, a directory of its own, and runs its
# targets, leaving in $failed the target it was on when it failed. Two combos
# may name the same container (python job on kubernetes and aws scheduled job
# are both nightly-report); a shared $T/$container rendered the second over
# the first's leftovers, .venv and all.
run_combo() {
	local type=$1 layers=$2 repo=$dir/$container
	failed="render"
	# shellcheck disable=SC2086 # the layers are words
	(cd "$ROOT" && go run ./hack/render -out "$repo" -type "$type" -unit "$container" -display-name "$display" $layers) || return 1
	cd "$repo"
	git init -q -b main && git add -A && git commit -q -m "Scaffold $container" || return 1

	failed="make check"
	step make check || return 1
	keeps_mypy_cache || return 1
	check_mistakes || return 1
	run_deployment make
}

# keeps_mypy_cache fails when make check, run as a person runs it, left no
# mypy cache: python-standard turns it off in its check workflow alone (#967).
keeps_mypy_cache() {
	case " $layers " in
	*" Standard=python-standard "*)
		failed="mypy's cache after make check"
		[ -d .mypy_cache ] || { echo "make check left no .mypy_cache" >&2; return 1; }
		;;
	esac
}

# check_mistakes plants each mistake the combo's Framework has a row for,
# file|what|sed script, and fails when make check passes with it (#815).
check_mistakes() {
	local rows=() planted= row file what script
	case " $layers " in
	*" Framework=godot-web "*)
		rows=(
			"src/game.gd|a wrong rule|s/score += 1\$/score += 2/"
			"src/main.gd|a misspelled call|s/game\.step(/game.stpe(/"
			"src/unused.gd|a script no scene names that doesn't compile|s/-> int/-> String/"
		)
		planted=src/unused.gd
		printf 'extends RefCounted\n\n\nfunc health() -> int:\n\treturn 10\n' > "$planted"
		git add -A && git commit -q -m "A script no scene names" || return 1
		;;
	esac
	for row in ${rows[@]+"${rows[@]}"}; do
		IFS='|' read -r file what script <<<"$row"
		failed="make check with $what"
		sed -i.orig "$script" "$file" && rm "$file.orig"
		if git diff --quiet; then
			echo "$file has nothing to plant $what in" >&2
			return 1
		fi
		echo
		echo "\$ make check, with $what in $file"
		if MISTAKE=$what make check >"$dir/mistake.log" 2>&1; then
			echo "make check passes with $what in $file" >&2
			return 1
		fi
		grep -m 3 -E 'FAIL|Error:' "$dir/mistake.log" || true
		git checkout -q -- "$file"
	done
	# The planted script goes, with the .uid file Godot wrote beside it, so
	# that dist_files finds only what make dist changed (#896).
	[ -z "$planted" ] || { git rm -q "$planted" && rm -f "$planted.uid" && git commit -q -m "Without the planted script"; }
}

# run_shared renders the combos of a shared row into one repository $dir/shared,
# a folder each, and runs each Unit's targets as its sandbox and its release
# do, leaving in $failed what it was on when it failed.
run_shared() {
	local repo=$dir/shared names=() rows=() row name type
	IFS='|' read -ra names <<<"$1"
	for name in "${names[@]:1}"; do
		failed="render $name"
		row=$(combo "$name") || return 1
		rows+=("$row")
		IFS='|' read -r name type container display layers <<<"$row"
		# shellcheck disable=SC2086 # the layers are words
		(cd "$ROOT" && go run ./hack/render -out "$repo" -path "$container" -type "$type" -unit "$container" \
			-display-name "$display" $layers) || return 1
	done
	cd "$repo"
	git init -q -b main && git add -A && git commit -q -m "Scaffold the Units" || return 1
	# One Unit's guides at the root would be every Unit's (#660).
	failed="the root's AGENTS.md or docs/agents is one Unit's"
	[ -e AGENTS.md ] && [ ! -e docs/agents ] && [ ! -e docs/style ] || return 1
	for row in "${rows[@]}"; do
		IFS='|' read -r name type container display layers <<<"$row"
		framework=${layers#*Framework=}
		framework=${framework%% *}
		cd "$repo"
		failed="guides of $name in its folder"
		! grep -qF "\`$container\`" AGENTS.md && grep -qF "\`$container\`" "$container/AGENTS.md" &&
			[ -e "$container/docs/agents/implementer.md" ] && [ -e "$container/docs/agents/reviewer.md" ] || return 1
		failed="make check of $name"
		step make check UNITS="$container" || return 1
		cd "$repo/$container"
		run_deployment make -f "$repo/$container/Makefile" || { failed="$failed of $name"; return 1; }
	done
	failed=
}

# run_deployment runs what the combo's Deployment does in the folder it is in,
# with $@ as make.
run_deployment() {
	case " $layers " in
	*" Deployment=k8s-manifests "*)
		failed="kustomize build deploy/k8s"
		echo
		echo "\$ kustomize build deploy/k8s"
		"$KUSTOMIZE" build deploy/k8s > "$dir/$container.yaml" || return 1
		echo "deploy/k8s builds $(grep -c '^kind:' "$dir/$container.yaml") objects"
		;;
	*" Deployment=gitea-release "*)
		# The scaffold's own version, which make dist requires the tag to match.
		local version
		case $framework in
		python-cli) version=v$(uv version --short) ;;
		# A Go module has no version of its own; the tag is the version.
		go-cli) version=v0.1.0 ;;
		# Nor does a Godot project; the tag is the version.
		godot-web) version=v0.1.0 ;;
		# Nor does an AWS app's assembly; make dist accepts any (#1607).
		aws-*) version=v0.1.0 ;;
		*) version=v$(node -p "require('./package.json').version") ;;
		esac
		failed="make dist VERSION=$version"
		step "$@" dist VERSION="$version" || return 1
		step ls dist
		dist_files "$version" || return 1
		;;
	esac
	failed=
}

# run_row runs row $2, the $1th, in a directory and with temporary files of
# its own, as golangci-lint lets no other run share its lock there. It leaves
# what failed in $T/failed/$1.
run_row() {
	local n=$1 c=$2 run
	IFS='|' read -r name type container display layers <<<"$c"
	run=(run_combo "$type" "$layers")
	case $name in "shared "*) run=(run_shared "$c") layers=${c#*|} ;; esac
	dir=$T/combos/$n
	mkdir -p "$dir" "$T/tmp/$n"
	export TMPDIR=$T/tmp/$n
	framework=${layers#*Framework=}
	framework=${framework%% *}
	echo
	echo "=== $name ($layers)"
	# A subshell, so the row's cd leaves this one alone.
	if ! ("${run[@]}" || { echo "$failed" > "$T/failed/$n"; exit 1; }); then
		echo >&2
		echo "test-templates: combo \"$name\" failed: $(cat "$T/failed/$n")" >&2
	fi
}

# worker runs every $JOBS-th row from the $1th on. With more than one worker
# a row's output waits for its end, so two rows' lines never mix.
worker() {
	local i
	for ((i = $1; i < ${#runs[@]}; i += JOBS)); do
		if [ "$JOBS" = 1 ]; then
			run_row "$i" "${runs[i]}"
		else
			run_row "$i" "${runs[i]}" >"$T/out.$i" 2>&1
			cat "$T/out.$i"
		fi
	done
}

mkdir -p "$T/failed"
for ((w = 0; w < JOBS; w++)); do worker "$w" & done
wait

failures=()
for ((i = 0; i < ${#runs[@]}; i++)); do
	[ ! -e "$T/failed/$i" ] || failures+=("${runs[i]%%|*}: $(cat "$T/failed/$i")")
done

echo
if [ ${#failures[@]} -gt 0 ]; then
	echo "test-templates: ${#failures[@]} of ${#runs[@]} combos failed:" >&2
	for f in "${failures[@]}"; do echo "  $f" >&2; done
	exit 1
fi
echo "test-templates: ${#runs[@]} combos pass their make check and their Deployment's build"
