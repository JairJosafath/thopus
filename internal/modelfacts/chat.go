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

package modelfacts

import (
	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// ChatPeople are chat's people on its host as model.ChatPersonFor reads them:
// spec.slack.people by member ID on Slack, spec.people by Matrix ID on
// Matrix (docs/plans/done/requests-and-chat.md, decision 10).
func ChatPeople(chat *factoryv1beta1.Chat, system model.ChatSystem) []model.ChatPerson {
	var out []model.ChatPerson
	if system.Name == model.ChatSlack {
		if chat.Spec.Slack != nil {
			for _, p := range chat.Spec.Slack.People {
				out = append(out, model.ChatPerson{ID: p.SlackID, User: p.User, Groups: p.Groups})
			}
		}
		return out
	}
	for _, p := range chat.Spec.People {
		out = append(out, model.ChatPerson{ID: p.MatrixID, User: p.User, Groups: p.Groups})
	}
	return out
}
