"""Rules of the two sports that contract.md leaves to the builder. Sources: rules.md."""
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from helpers import REFUSED, Case, call  # noqa: E402


class Football(Case):
    def test_second_yellow_card_sends_the_player_off(self):
        _, match, home, _ = self.live_football()
        self.event(match, "yellow_card", home, 4, 10)
        self.event(match, "yellow_card", home, 5, 15)
        self.assertEqual(self.get(match)["sentOff"], [], "one yellow card each sends nobody off")
        self.event(match, "yellow_card", home, 4, 40)
        self.assertEqual(self.get(match)["sentOff"], [home["players"][4]["id"]])

    def test_sent_off_player_misses_the_next_match(self):
        cup, match, home, away = self.live_football()
        self.event(match, "red_card", home, 4, 30)
        self.status(match, "finished")
        path = f"/matches/{self.match(cup, away, home, day=8)['id']}/lineups/{home['id']}"
        body = self.lineup_body(home)
        self.assertIn(call("PUT", path, body)[0], REFUSED, "the player sent off a match ago is suspended")
        ids = [p["id"] for p in home["players"]]
        body = {"starting": [i for i in ids[:12] if i != ids[4]], "bench": ids[12:]}
        self.ok("PUT", path, body)

    def test_sent_off_player_cannot_be_replaced(self):
        _, match, home, _ = self.live_football()
        self.event(match, "red_card", home, 4, 30)
        path = f"/matches/{match['id']}/events"
        self.assertIn(call("POST", path, self.sub_body(home, 4, 11, 50))[0], REFUSED,
                      "the team plays on with ten")
        self.ok("POST", path, self.sub_body(home, 5, 11, 50), 201)

    def test_substituted_player_cannot_come_back(self):
        _, match, home, _ = self.live_football()
        path = f"/matches/{match['id']}/events"
        self.ok("POST", path, self.sub_body(home, 5, 11, 50), 201)
        self.assertIn(call("POST", path, self.sub_body(home, 6, 5, 60))[0], REFUSED,
                      "a player taken off takes no further part")
        self.ok("POST", path, self.sub_body(home, 6, 12, 60), 201)

    def test_shootout_kicks_are_not_in_the_score(self):
        _, match, home, away = self.live_football(stage="knockout")
        self.event(match, "goal", home, 8, 20)
        self.event(match, "goal", away, 9, 75, period="second_half")
        self.event(match, "yellow_card", home, 5, 100, period="extra_time")  # some cups play it first, some don't
        for i in range(3):  # home leads 3-0 after three kicks each, so away cannot catch up
            self.event(match, "goal", home, 6 + i, None, period="shootout")
            self.event(match, "penalty_missed", away, 6 + i, None, period="shootout")
        self.status(match, "finished")
        self.assertEqual(self.get(match)["score"], {"home": 1, "away": 1})

    def test_no_show_loses_three_nil(self):
        home, away = self.team(), self.team()
        match = self.match(self.tournament("football", [home, away]), home, away)
        self.status(match, "forfeited", teamId=home["id"])
        self.assertEqual(self.get(match)["score"], {"home": 0, "away": 3})

    def test_team_needs_seven_players_to_start(self):
        home, away = self.team(), self.team()
        match = self.match(self.tournament("football", [home, away]), home, away)
        path = f"/matches/{match['id']}/lineups/{home['id']}"
        ids = [p["id"] for p in home["players"]]
        self.assertIn(call("PUT", path, {"starting": ids[:6], "bench": []})[0], REFUSED, "six are too few")
        self.ok("PUT", path, {"starting": ids[:7], "bench": []})  # short-handed, but allowed


class Volleyball(Case):
    def test_set_needs_a_lead_of_two_points(self):
        home, away = self.team("volleyball"), self.team("volleyball")
        match = self.match(self.tournament("volleyball", [home, away]), home, away)
        self.status(match, "live")
        self.points(match, home, 24)
        self.points(match, away, 24)
        self.points(match, home, 1)
        self.assertEqual(self.get(match)["score"], {"home": 0, "away": 0}, "25-24 does not win a set")
        self.points(match, home, 1)
        got = self.get(match)
        self.assertEqual((got["score"], got["sets"]), ({"home": 1, "away": 0}, [{"home": 26, "away": 24}]))

    def test_five_set_match_shares_the_table_points(self):
        home, away = self.team("volleyball"), self.team("volleyball")
        cup = self.tournament("volleyball", [home, away])
        match = self.match(cup, home, away)
        self.status(match, "live")
        for team in (home, home, away, away):
            self.points(match, team, 25)
        for _ in range(25):  # play the fifth set until the service calls it won, whatever length it uses
            self.points(match, home, 1)
            if self.get(match)["score"]["home"] == 3:
                break
        self.status(match, "finished")
        rows = self.rows(cup)
        self.assertEqual((rows[home["id"]]["points"], rows[away["id"]]["points"]), (2, 1))

    def test_level_teams_are_ranked_by_set_ratio(self):
        # Both have two wins from three matches and as many table points, without a five-set match.
        # few: sets 6-3 (ratio 2.00). many: sets 7-4 (ratio 1.75), the same difference,
        # more sets won, and by far the better rally points.
        many, few, x, y, z = [self.team("volleyball") for _ in range(5)]
        cup = self.tournament("volleyball", [many, few, x, y, z])
        self.play_volleyball(cup, many, x, [(25, 0)] * 3, day=1)
        self.play_volleyball(cup, many, y, [(25, 0), (23, 25), (25, 0), (25, 0)], day=2)
        self.play_volleyball(cup, many, z, [(25, 0), (23, 25), (23, 25), (23, 25)], day=3)
        self.play_volleyball(cup, few, y, [(25, 10)] * 3, day=1)
        self.play_volleyball(cup, few, z, [(25, 10)] * 3, day=2)
        self.play_volleyball(cup, few, x, [(0, 25)] * 3, day=3)
        rows = self.rows(cup)
        a, b = rows[few["id"]], rows[many["id"]]
        self.assertEqual([(r["won"], r["scored"], r["conceded"]) for r in (a, b)], [(2, 6, 3), (2, 7, 4)])
        self.assertLess(a["rank"], b["rank"], "6-3 in sets ranks above 7-4")


if __name__ == "__main__":
    unittest.main()
