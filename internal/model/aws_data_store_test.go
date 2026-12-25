/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package model

import (
	"fmt"
	"strings"
	"testing"
)

// dynamodbConnector is the dynamodb Connector that the planner names on an
// AWS Unit that keeps data (plans/aws-data-stores.md, step 5, #1743), as
// the last line of a plan whose last document is the Unit.
func dynamodbConnector(problem, unit string) string {
	return dataStoreOn("dynamodb", problem, unit)
}

// dataStoreOn is connector in the connectorRefs of the plan's last Unit.
func dataStoreOn(connector, _, _ string) string {
	return fmt.Sprintf("  connectorRefs: [%s]\n", connector)
}

// Step 5 of plans/aws-data-stores.md (#1743): once every AWS Framework with a
// Lambda or a task wires the dynamodb Connector, the planner names the Connector
// on it for an AWS Unit that keeps data, and still none for a static site.
func TestPlannerGuidePlansADynamoDBConnectorForAnAWSUnit(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, rule := range []string{
		"An AWS Unit that keeps data (orders, notes, anything it reads back later) names the `dynamodb` Connector in its `connectorRefs`",
		"named in `DYNAMODB_TABLE_NAME`, one per Unit",
		"The `dynamodb` Connector goes only on the `aws-*` Frameworks (`aws-lambda-ts`, `aws-lambda-py`, `aws-lambda-go`, `aws-fargate-ts`, `aws-ec2-ts`, `aws-queue-ts`, `aws-event-ts` and `aws-schedule-ts`)",
		"a Framework that doesn't wire it fails the Unit",
		"name no Connector for a `static-site` on `aws-static-site-ts`",
	} {
		if !strings.Contains(guide, rule) {
			t.Errorf("PLANNER.md doesn't say %q", rule)
		}
	}
	for _, stale := range []string{"the table are in its CDK app"} {
		if strings.Contains(guide, stale) {
			t.Errorf("PLANNER.md still says %q, which told the planner to name no Connector for an AWS Unit", stale)
		}
	}
}

// awsConnectorPlans are a plan per AWS Framework with a Lambda or a task, by
// Framework, and its system and Unit.
var awsConnectorPlans = map[string]struct {
	plan, namespace, unit string
}{
	"aws-lambda-ts":   {functionPlan, "notes", "notes-api"},
	"aws-lambda-go":   {strings.Replace(functionPlan, "aws-lambda-ts", "aws-lambda-go", 1), "notes", "notes-api"},
	"aws-lambda-py":   {strings.Replace(functionPlan, "aws-lambda-ts", "aws-lambda-py", 1), "notes", "notes-api"},
	"aws-ec2-ts":      {ec2Plan, "notes", "notes-api"},
	"aws-fargate-ts":  {fargatePlan, "shop", "orders-api"},
	"aws-queue-ts":    {queuePlan, "shop", "stock-updates"},
	"aws-event-ts":    {eventPlan, "shop", "order-events"},
	"aws-schedule-ts": {schedulePlan, "shop", "nightly-report"},
}

// checkConnectorPlan returns the plan check's refusals of model, a Problem
// plan in namespace, against the chart's catalog.
func checkConnectorPlan(t *testing.T, namespace, model string) []Refusal {
	t.Helper()
	current := CurrentModel{Namespace: namespace, Problem: namespace, Catalog: chartCatalog(t), GitProvider: "gitea", AWSAccount: true}
	plan, err := ParsePlan(map[string]string{
		PlanModelFile:   model,
		PlanChoicesFile: "- the Unit keeps its data through a Connector\n",
		PlanSummaryFile: "Planned a Unit with a data store.\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	return CheckPlan(plan, current)
}

// A Problem plan with an AWS Unit and a dynamodb Connector validates on
// every AWS Framework the Connector supports, and not on aws-static-site-ts,
// whose type the Connector doesn't support (#1743).
func TestAWSPlansWithADynamoDBConnectorValidate(t *testing.T) {
	t.Parallel()

	for name, tc := range awsConnectorPlans {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			model := tc.plan + dynamodbConnector(tc.namespace, tc.unit)
			if got := checkConnectorPlan(t, tc.namespace, model); got != nil {
				t.Errorf("the %s plan with a dynamodb Connector is refused: %v", name, got)
			}
		})
	}
	t.Run("aws-static-site-ts", func(t *testing.T) {
		t.Parallel()
		got := checkConnectorPlan(t, "bakery", staticSitePlan+dynamodbConnector("bakery", "bakery-site"))
		found := false
		for _, r := range got {
			found = found || strings.Contains(r.Reason, "connectorRefs names dynamodb, which does not support static-site")
		}
		if !found {
			t.Errorf("the static site plan with a dynamodb Connector is not refused for the type: %v", got)
		}
	})
}

// Step 7 of plans/aws-rds.md (#1927): relational data goes on rds on the
// aws-* Frameworks and on postgres in the cluster, one Connector on the one
// the Unit's Framework takes.
func TestPlannerGuidePlansARelationalConnectorOnTheOneItsFrameworkTakes(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, rule := range []string{
		"goes on `rds` instead of `dynamodb` on the `aws-*` Frameworks and on `postgres` in the cluster",
		"a Unit that keeps relational data names the one its Framework takes, never both",
		"`RDS_CLUSTER_ARN`, `RDS_SECRET_ARN` and `RDS_DATABASE`",
		"`postgres` on an `aws-*` Framework fails the Unit",
	} {
		if !strings.Contains(guide, rule) {
			t.Errorf("PLANNER.md doesn't say %q", rule)
		}
	}
}

// A Problem plan with a relational Connector validates on rds for every AWS
// Framework with a Lambda or a task, and on postgres in the cluster; rds on a
// cluster Framework is refused, since nothing there wires it (#1927).
func TestPlansWithARelationalConnectorValidate(t *testing.T) {
	t.Parallel()
	for name, tc := range awsConnectorPlans {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			model := tc.plan + dataStoreOn("rds", tc.namespace, tc.unit)
			if got := checkConnectorPlan(t, tc.namespace, model); got != nil {
				t.Errorf("the %s plan with an rds Connector is refused: %v", name, got)
			}
		})
	}
	t.Run("python-cli with postgres", func(t *testing.T) {
		t.Parallel()
		model := pythonJobPlan + dataStoreOn("postgres", "shop", "nightly-report")
		if got := checkConnectorPlan(t, "shop", model); got != nil {
			t.Errorf("the cluster job with a postgres Connector is refused: %v", got)
		}
	})
	t.Run("python-cli with rds", func(t *testing.T) {
		t.Parallel()
		got := checkConnectorPlan(t, "shop", pythonJobPlan+dataStoreOn("rds", "shop", "nightly-report"))
		found := false
		for _, r := range got {
			found = found || strings.Contains(r.Reason, "Connector rds is not wired by python-cli")
		}
		if !found {
			t.Errorf("the cluster job with an rds Connector is not refused as not wired: %v", got)
		}
	})
}
