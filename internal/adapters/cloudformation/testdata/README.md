# CloudFormation adapter fixtures

Each folder is the `make dist VERSION=v0.1.0` of one AWS Framework on
`aws-standard` (#1607), both tiers, as `KEEP=1 COMBO="<combo>" make
test-templates` renders it: `aws lambda function` (aws-lambda-ts), `aws lambda
function in go`, `aws python lambda function`, `aws ec2 service` and `aws
fargate service` (its image ships through the Registry, so it has no `asset.*`). The
manifests, templates and assets.json files are whole; each `asset.*` file is a
one-line stand-in. Regenerate them the same way after a change to
`aws-standard`'s `dist` or to one of these Frameworks' stacks.

`aws-lambda-ts-copy` is the production tier of the same Unit with
`backups.copyToRegion: eu-central-1` (#757), so it has two stacks in two
regions: `go run ./hack/render -out <dir> -type function -unit price-fn
-display-name "Price Fn" -copy-to-region eu-central-1 Framework=aws-lambda-ts
Standard=aws-standard Deployment=gitea-release`, then `make dist
VERSION=v0.1.0` there.
