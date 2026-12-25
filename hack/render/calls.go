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

package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// functionFlags is every -aws-function: the names of the functions on AWS the
// Unit calls, sorted and each once, as the operator renders them.
type functionFlags []string

func (f *functionFlags) String() string { return strings.Join(*f, ",") }

func (f *functionFlags) Set(value string) error {
	if reason := model.CheckDNSLabel(value); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	*f = append(*f, value)
	slices.Sort(*f)
	*f = slices.Compact(*f)
	return nil
}

// callerForm is how a -caller is written.
const callerForm = "unit,tier,issuer,namespace,serviceaccount"

// callerFlags is every -caller: the Units in a cluster that may call the Unit.
type callerFlags []model.Caller

func (f *callerFlags) String() string {
	units := make([]string, 0, len(*f))
	for _, c := range *f {
		units = append(units, c.Unit)
	}
	return strings.Join(units, " ")
}

func (f *callerFlags) Set(value string) error {
	parts := strings.Split(value, ",")
	if len(parts) != 5 || slices.Contains(parts, "") {
		return fmt.Errorf("want %s", callerForm)
	}
	if parts[1] != model.DeployTierProduction && parts[1] != model.DeployTierDevelopment {
		return fmt.Errorf("tier %q: want %s or %s", parts[1], model.DeployTierProduction, model.DeployTierDevelopment)
	}
	*f = append(*f, model.Caller{Unit: parts[0], Tier: parts[1], Issuer: parts[2],
		Namespace: parts[3], ServiceAccount: parts[4]})
	return nil
}
