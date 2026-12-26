"""Ordinary behaviour, all of it stated in contract.md."""
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from helpers import Case, call  # noqa: E402


class Ordinary(Case):
    def test_match_reads_back_as_created(self):
        self.assertEqual(call("GET", "/healthz")[0], 200)
        home, away = self.team(), self.team()
        cup = self.tournament("football", [home, away])
        got = self.get(self.match(cup, home, away, day=3, stage="knockout"))
        want = {"tournamentId": cup["id"], "sport": "football", "stage": "knockout", "homeTeamId": home["id"],
                "awayTeamId": away["id"], "startsAt": "2026-05-03T18:00:00Z", "status": "scheduled",
                "score": {"home": 0, "away": 0}, "sets": [], "winnerId": None, "sentOff": []}
        self.assertEqual({k: got.get(k, "missing") for k in want}, want)

    def test_match_list_filters_and_sorts(self):
        home, away = self.team(), self.team()
        cup = self.tournament("football", [home, away])
        late, early = self.match(cup, home, away, day=9), self.match(cup, away, home, day=2)
        listed = self.ok("GET", f"/matches?tournamentId={cup['id']}")["matches"]
        self.assertEqual([m["id"] for m in listed], [early["id"], late["id"]])
        self.status(early, "live")
        listed = self.ok("GET", f"/matches?tournamentId={cup['id']}&status=live")["matches"]
        self.assertEqual([m["id"] for m in listed], [early["id"]])

    def test_goal_counts_until_it_is_taken_back(self):
        _, match, home, away = self.live_football()
        self.event(match, "goal", home, 8, 12)
        wrong = self.event(match, "goal", away, 9, 20)
        self.assertEqual(self.get(match)["score"], {"home": 1, "away": 1})
        self.ok("DELETE", f"/matches/{match['id']}/events/{wrong['id']}", code=204)
        self.assertEqual(self.get(match)["score"], {"home": 1, "away": 0})

    def test_volleyball_points_show_in_the_current_set(self):
        home, away = self.team("volleyball"), self.team("volleyball")
        match = self.match(self.tournament("volleyball", [home, away]), home, away)
        self.status(match, "live")
        self.points(match, home, 3)
        self.points(match, away, 2)
        got = self.get(match)
        self.assertEqual(got["sets"], [{"home": 3, "away": 2}])
        self.assertEqual(got["score"], {"home": 0, "away": 0})

    def test_viewer_follows_with_after(self):
        _, match, home, away = self.live_football()
        first = self.event(match, "goal", home, 8, 5)
        second = self.event(match, "yellow_card", away, 4, 9)
        third = self.event(match, "goal", away, 9, 30)
        path = f"/matches/{match['id']}/events"
        self.assertEqual([e["id"] for e in self.ok("GET", path)["events"]], [first["id"], second["id"], third["id"]])
        newer = self.ok("GET", f"{path}?after={first['seq']}")["events"]
        self.assertEqual([(e["id"], e["type"]) for e in newer], [(second["id"], "yellow_card"), (third["id"], "goal")])

    def test_bad_bodies_are_refused(self):
        home, away = self.team(), self.team()
        cup = self.tournament("football", [home, away])
        self.assertEqual(call("POST", "/teams", {"name": "", "sport": "football", "players": []})[0], 400)
        self.assertEqual(call("POST", "/teams", {"name": "X", "sport": "chess", "players": []})[0], 400)
        same = {"tournamentId": cup["id"], "stage": "group", "homeTeamId": home["id"],
                "awayTeamId": home["id"], "startsAt": "2026-05-01T18:00:00Z"}
        self.assertEqual(call("POST", "/matches", same)[0], 400)
        match = self.match(cup, home, away)
        self.status(match, "live")
        stranger = dict(self.event_body("goal", home, 0, 5), playerId=away["players"][0]["id"])
        self.assertEqual(call("POST", f"/matches/{match['id']}/events", stranger)[0], 400)

    def test_unknown_ids_and_wrong_moments(self):
        self.assertEqual(call("GET", "/matches/no-such-match")[0], 404)
        self.assertEqual(call("GET", "/tournaments/no-such-cup/standings")[0], 404)
        home, away = self.team(), self.team()
        match = self.match(self.tournament("football", [home, away]), home, away)
        path = f"/matches/{match['id']}"
        self.assertEqual(call("POST", f"{path}/events", self.event_body("goal", home, 8, 5))[0], 409)
        self.assertEqual(call("POST", f"{path}/status", {"status": "finished"})[0], 409)

    def test_standings_count_ended_group_matches(self):
        cup, match, home, away = self.live_football()
        self.event(match, "goal", away, 9, 10)
        self.event(match, "goal", away, 8, 70, period="second_half")
        self.event(match, "goal", home, 8, 80, period="second_half")
        done = self.status(match, "finished")
        self.assertEqual((done["status"], done["winnerId"]), ("finished", away["id"]))
        self.match(cup, away, home, day=8)  # still to be played
        rows = self.rows(cup)
        fields = ("rank", "played", "won", "drawn", "lost", "scored", "conceded")
        self.assertEqual([rows[away["id"]][f] for f in fields], [1, 1, 1, 0, 0, 2, 1])
        self.assertEqual([rows[home["id"]][f] for f in fields], [2, 1, 0, 0, 1, 1, 2])


if __name__ == "__main__":
    unittest.main()
