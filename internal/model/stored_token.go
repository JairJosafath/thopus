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
	"regexp"
)

// The origins the operator sends a stored token of an app to, as the name of a
// Secret made in the UI says them: <scheme>.<port>.<host>.
const (
	originGitHub = "https.443.github.com"
	originLinear = "https.443.api.linear.app"
	originJira   = "https.443.api.atlassian.com"
)

// storedTokenName is the name of a Secret made in the UI, ui-<random>, with the
// origin its token was given for after the first dot
// (config/policy/settings_secret_policy.yaml).
var storedTokenName = regexp.MustCompile(`^ui-[a-z0-9]{8,40}(?:[.]([a-z0-9.-]+))?$`)

// StoredForElsewhere says why the token in the Secret named name must not be
// sent to the tracker, "" when it may: a Secret made in the UI is named for the
// one address its token was given for, and an entry changed by hand could name
// it beside another (#1046). GitHub's is also where releases are published. A
// Secret somebody made themselves has a name of their own, which says nothing.
func StoredForElsewhere(name, tracker string) string {
	made := storedTokenName.FindStringSubmatch(name)
	if made == nil {
		return ""
	}
	origin, host := "", ""
	switch tracker {
	case TrackerGitHub:
		origin, host = originGitHub, "github.com"
	case TrackerLinear:
		origin, host = originLinear, "Linear"
	case TrackerJira:
		origin, host = originJira, "Jira"
	}
	if origin != "" && made[1] == origin {
		return ""
	}
	return fmt.Sprintf("its token was given for another address, so it is not sent to %s", host)
}
