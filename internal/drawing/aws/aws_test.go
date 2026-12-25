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

package aws

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// sum is of all the icons' names and bytes: a changed icon breaks the licence,
// CC BY-ND 2.0 (#811). Give it a new value only with files taken anew, as
// files/README.md says.
const sum = "d8a34925ad8946035150fe54e873f5818b550d76dc8c2e0176b7224e13e6f8ed"

func TestBundledIcons(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile("files/README.md")
	if err != nil {
		t.Fatal(err)
	}
	all, err := files.ReadDir("files")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	for _, f := range all {
		b, err := files.ReadFile("files/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		h.Write([]byte(f.Name()))
		h.Write(b)
		if !strings.Contains(string(readme), "| "+f.Name()+" | aws-") {
			t.Errorf("files/README.md doesn't say where %s is from", f.Name())
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		t.Errorf("the icons aren't the ones that were taken: their sum is %s", got)
	}
	if n := strings.Count(string(readme), "| CC BY-ND 2.0 |"); n != len(all) {
		t.Errorf("files/README.md lists %d icons, and there are %d", n, len(all))
	}
	// What the Frameworks and Connectors bring.
	for _, s := range []string{
		"Amazon API Gateway", "Amazon Aurora", "Amazon CloudFront", "Amazon CloudWatch", "Amazon Cognito", "Amazon DynamoDB", "Amazon EC2",
		"Amazon Elastic Container Registry", "Amazon ECS", "Amazon EventBridge", "Amazon EventBridge Scheduler", "Amazon RDS", "Amazon S3", "Amazon SES",
		"Amazon SNS", "Amazon SQS", "AWS Backup", "AWS Fargate", "AWS Identity and Access Management", "AWS Key Management Service", "AWS Lambda",
		"AWS Secrets Manager", "AWS Security Token Service", "AWS Systems Manager", "AWS WAF", loadBalancer, "NAT gateway", "Internet gateway",
	} {
		if icon, _ := bundled().service(s); icon == nil {
			t.Errorf("%s has no icon", s)
		}
	}
	for place, file := range corners {
		if bundled().find(file, "_32", "_32_Dark") == nil {
			t.Errorf("the group %s has no icon", place)
		}
	}
}
