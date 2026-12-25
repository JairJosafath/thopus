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

package ontology

import (
	"cmp"
	"fmt"
	"strconv"
	"time"
)

// moment is when something was seen: a step in a story, or a date.
type moment struct {
	dated bool
	step  int
	time  time.Time
}

func parseMoment(s string) (moment, error) {
	if n, err := strconv.Atoi(s); err == nil {
		return moment{step: n}, nil
	}
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return moment{dated: true, time: t}, nil
		}
	}
	return moment{}, fmt.Errorf("%q is no moment; use a step (3) or a date (2026-12-25 or 2026-12-25T10:00:00Z)", s)
}

func (m moment) compare(o moment) int {
	return cmp.Or(cmp.Compare(m.step, o.step), m.time.Compare(o.time))
}
