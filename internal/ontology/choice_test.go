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
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// file is a context file with these keys, on lines of their own.
func file(name, text string, keys ...string) string {
	return "---\nkind: Note\nname: " + name + "\n" + strings.Join(keys, "\n") + "\n---\n" + text + "\n"
}

var twoParts = []Unit{{Name: "game", Uses: []string{"scores"}}, {Name: "scores"}}

// choices are a game and its scores: one question, one route that rests on it,
// and the data that rests on that route.
func choices() Files {
	return Files{
		"players.md": file("players", "How many people play at the same moment?",
			"core: question", "about: [scores]", "tells: people", "assume: 50"),
		"ten-best.md": file("ten-best", "Only the ten best scores are kept.",
			"core: rule", "about: [scores]", "ok: ten rows", "no: eleven rows"),
		"scores-route.md": file("scores-route", "The scores run in the cluster.",
			"core: rule", "decides: [route scores]", "picks: kubernetes", `over: ["aws: nobody has an account"]`,
			"because: [ten-best]", "assumes: [players]", "units: [scores]"),
		"scores-data.md": file("scores-data", "One file holds them.",
			"core: rule", "decides: [data scores]", "picks: SQLite", `over: ["postgres: ten rows need no server"]`,
			"because: [scores-route]", "units: [scores]"),
		"game-route.md": file("game-route", "The page runs in the cluster.",
			"core: rule", "decides: [route game]", "picks: kubernetes", `over: ["aws: one place is simpler"]`,
			"because: [ten-best]", "units: [game]"),
	}
}

func TestChoices(t *testing.T) {
	t.Parallel()
	g, wrong := OpenTexts(choices(), twoParts...)
	if len(wrong) > 0 {
		t.Fatal(wrong)
	}
	route, ok := g.Chosen(DecidesRoute, "scores")
	if !ok || route.Picks != RouteKubernetes || !slices.Equal(route.OnAssumption, []string{"players"}) {
		t.Errorf("the route of scores is %+v", route)
	}
	// What rests on a choice that rests on an assumption rests on it too.
	if data, _ := g.Chosen(DecidesData, "scores"); !slices.Equal(data.OnAssumption, []string{"players"}) {
		t.Errorf("the data of scores rests on the assumptions %v", data.OnAssumption)
	}
	for on, want := range map[string][]string{
		"scores-route": {"scores-data"},
		"players":      {"scores-data", "scores-route"},
		"scores-data":  nil,
		"ten-best":     {"game-route", "scores-data", "scores-route"},
	} {
		got := g.RestOn(on)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("on %s rest %v, want %v", on, got, want)
		}
	}
	if told := g.Told()[TellsPeople]; told != (Told{By: "players", Value: "50", Assumed: true}) {
		t.Errorf("told of the people: %+v", told)
	}
}

func openGaps(t *testing.T, files Files) []string {
	t.Helper()
	g, wrong := OpenTexts(files, twoParts...)
	if len(wrong) > 0 {
		t.Fatal(wrong)
	}
	gaps := g.OpenGaps(View{})
	out := make([]string, 0, len(gaps))
	for _, gap := range gaps {
		out = append(out, gap.About+" "+gap.Key)
	}
	return out
}

func TestAnAnswerAsksForAnotherLook(t *testing.T) {
	t.Parallel()
	const again = "scores-route look-again players"
	files := choices()
	if slices.Contains(openGaps(t, files), again) {
		t.Error("nothing has an answer yet")
	}
	files["players.md"] = strings.Replace(files["players.md"], "assume: 50", "assume: 50\nanswer: 1000000", 1)
	if got := openGaps(t, files); !slices.Contains(got, again) {
		t.Errorf("the answer came, and the gaps are %v", got)
	}
	files["scores-route.md"] = strings.Replace(strings.Replace(files["scores-route.md"], "because: [ten-best]", "because: [players]", 1),
		"assumes: [players]\n", "", 1)
	if got := openGaps(t, files); slices.Contains(got, again) {
		t.Errorf("it was looked at again, and the gaps are %v", got)
	}
}

func TestPartsSayWhatTheySendEachOther(t *testing.T) {
	t.Parallel()
	const gap = "game/uses/scores messages"
	files := choices()
	if got := openGaps(t, files); !slices.Contains(got, gap) {
		t.Errorf("the gaps are %v", got)
	}
	asked := maps.Clone(files)
	asked["what-is-sent.md"] = file("what-is-sent", "What does the game send?", "core: question", "about: [game/uses/scores]",
		"closes: [messages]", "assume: a name and a score")
	files["send-score.md"] = file("send-score", "The game sends POST /scores with a name and a score.", "core: rule",
		"about: [game/uses/scores]", `ok: '{"name": "ANN", "score": 12} gives 201'`, `no: '{"name": ""} gives 201'`)
	for _, one := range []Files{files, asked} {
		if got := openGaps(t, one); slices.Contains(got, gap) {
			t.Errorf("it is said or asked, and the gaps are %v", got)
		}
	}
	// Choices alone make no gaps, so a small idea with one stays small.
	alone := Files{"game-route.md": file("game-route", "The page runs in the cluster.", "core: rule", "decides: [route game]",
		"picks: kubernetes", `over: ["aws: it costs money"]`, "said: in our cluster", "units: [game]")}
	if got := openGaps(t, alone); len(got) > 0 {
		t.Errorf("a choice alone has the gaps %v", got)
	}
}

func TestWrongChoices(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, old, new, want string }{
		"no pick":            {"game-route", "picks: kubernetes\n", "", "says what it picks"},
		"no other way":       {"game-route", `over: ["aws: one place is simpler"]` + "\n", "", "chosen over"},
		"no reason":          {"game-route", "because: [ten-best]\n", "", "rests on nothing"},
		"unknown subject":    {"game-route", "route game", "rout game", `did you mean "route"`},
		"unknown Unit":       {"game-route", "route game", "route gam", `did you mean "game"`},
		"unknown route":      {"game-route", "picks: kubernetes", "picks: kubernets", `did you mean "kubernetes"`},
		"builders not told":  {"game-route", "units: [game]", "units: [scores]", "units has to name game"},
		"decided twice":      {"game-route", "route game", "route scores", "decides already"},
		"open question":      {"game-route", "[ten-best]", "[players]", "name it in assumes"},
		"answer as question": {"game-route", "because: [ten-best]", "assumes: [ten-best]", "which is no question"},
		"sure on a guess":    {"scores-route", "assumes: [players]", "assumes: [players]\nstanding: stated", "its standing isn't stated"},
		"a circle":           {"scores-route", "because: [ten-best]", "because: [scores-data]", "rests on itself"},
		"no word for it":     {"game-route", "[route game]", "[software game]", "start with one of: used <its name>, built on <its name>, built anew"},
		"not a choice":       {"ten-best", "ok: ten rows", "ok: ten rows\npicks: ten", "only a choice"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := choices()
			was := files[c.file+".md"]
			files[c.file+".md"] = strings.Replace(was, c.old, c.new, 1)
			if files[c.file+".md"] == was {
				t.Fatal("the case changes nothing")
			}
			if _, wrong := OpenTexts(files, twoParts...); !strings.Contains(wrong.Error(), c.want) {
				t.Errorf("got %q, want it to say %q", wrong.Error(), c.want)
			}
		})
	}
}

// #925: a choice says of software that exists that it is used, built on or
// that the part is built anew, and names what it uses.
func TestAChoiceAboutSoftware(t *testing.T) {
	t.Parallel()
	for picks, right := range map[string]bool{
		"used DefectDojo": true,
		"built on DefectDojo: it imports the scans": true,
		"built anew":                           true,
		"built anew. nothing keeps ten scores": true,
		"used":                                 false,
		"built on :":                           false,
		"built anewish":                        false,
		"DefectDojo":                           false,
	} {
		files := choices()
		files["scores-software.md"] = file("scores-software", "Who keeps the scores.", "core: rule",
			"decides: [software scores, software game]", "picks: "+strconv.Quote(picks), `over: ["a list we write: more to keep"]`,
			"assumes: [is-there-one]", "units: [scores, game]")
		files["is-there-one.md"] = file("is-there-one", "Which software keeps scores?", "core: question", "ask: world",
			"about: [scores]", "whole: true", "assume: there is none")
		g, wrong := OpenTexts(files, twoParts...)
		if (len(wrong) == 0) != right {
			t.Errorf("picks %q: wrong is %q", picks, wrong.Error())
			continue
		}
		if !right {
			continue
		}
		if one, ok := g.Chosen(DecidesSoftware, "game"); !ok || one.ID != "scores-software" || one.Picks != picks {
			t.Errorf("the software of game is %+v", one)
		}
		i := slices.IndexFunc(g.Questions(), func(q Question) bool { return q.ID == "is-there-one" })
		if i < 0 || !g.Questions()[i].Whole || g.Modelled() != 0 {
			t.Errorf("the questions are %+v, and Modelled() is %d", g.Questions(), g.Modelled())
		}
	}
	modelled := choices()
	modelled["score.md"] = file("score", "A name and points.", "core: thing")
	if g, _ := OpenTexts(modelled, twoParts...); g.Modelled() != 1 {
		t.Errorf("a thing is written, and Modelled() is %d", g.Modelled())
	}
}

// #812: a choice whose ground a person changed asks for another look, and what
// it rests on is known by what it says and not by how it is written.
func TestAChangeUnderAChoice(t *testing.T) {
	t.Parallel()
	files := Files{
		"alone.md": "---\nkind: Choice\ncore: rule\nname: alone\ndecides: [unit web]\npicks: a part\nover: [\"none: there has to be one\"]\nsaid: a page\nunits: [web]\n---\nThere is a page.\n",
		"route.md": "---\nkind: Choice\ncore: rule\nname: route\ndecides: [route web]\npicks: aws\nover: [\"kubernetes: no cluster\"]\nbecause: [alone]\nagain: [alone]\nunits: [web]\n---\nIt runs on AWS.\n",
	}
	g, errs := OpenFiles(files, []Unit{{Name: "web"}})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if got := g.Says("route"); got != "aws" {
		t.Errorf("Says(route) = %q, want what it picks", got)
	}
	gaps := g.OpenGaps(View{})
	if len(gaps) != 1 || gaps[0].About != "route" || gaps[0].Key != "look-again alone" {
		t.Errorf("OpenGaps() = %v, want one look-again of route", gaps)
	}
}
