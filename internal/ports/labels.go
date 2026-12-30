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

package ports

import (
	"context"
	"time"
)

// LabelChange is a label put on an issue or taken off it, as the Git host
// recorded it: which, whether it was taken off, the login of the account
// that did, and when. By is empty when the host doesn't say who.
type LabelChange struct {
	Label   string
	Removed bool
	By      string
	At      time.Time
}

// IssueLabelHistory is an optional part of Issues: who put which label on an
// issue and who took it off, by the host's record. A label the issue lost
// because it was deleted from the repository may have no change that says
// so, or none at all. Asked for by interface.
type IssueLabelHistory interface {
	// IssueLabelChanges returns the label changes of an issue, oldest first,
	// every one of them however many there are; ErrIssueNotFound when there
	// is no such issue.
	IssueLabelChanges(ctx context.Context, repo Repository, number int) ([]LabelChange, error)
}
