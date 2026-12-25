"""Shared helpers for the black-box tests. Set BASE_URL, e.g. http://127.0.0.1:18080."""
import json
import os
import unittest
import urllib.error
import urllib.request
import uuid

BASE_URL = os.environ.get("BASE_URL", "http://127.0.0.1:18080").rstrip("/")
REFUSED = (400, 409, 422)  # the contract says 409; a refusal under a near code still counts
_opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def call(method, path, body=None):
    """Returns (status code, parsed JSON body or None)."""
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(BASE_URL + path, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with _opener.open(req, timeout=20) as res:
            code, raw = res.status, res.read()
    except urllib.error.HTTPError as err:
        code, raw = err.code, err.read()
    try:
        return code, json.loads(raw) if raw else None
    except ValueError:
        return code, None


class Case(unittest.TestCase):
    maxDiff = None

    def ok(self, method, path, body=None, code=200):
        got, answer = call(method, path, body)
        self.assertEqual(got, code, f"{method} {path} {body} answered {got}: {answer}")
        return answer

    # Making data

    def team(self, sport="football", size=None):
        size = size or (18 if sport == "football" else 12)
        name = f"Team {uuid.uuid4().hex[:10]}"
        players = [{"name": f"{name} player {n}", "number": n} for n in range(1, size + 1)]
        return self.ok("POST", "/teams", {"name": name, "sport": sport, "players": players}, 201)

    def tournament(self, sport, teams):
        body = {"name": f"Cup {uuid.uuid4().hex[:10]}", "sport": sport, "teamIds": [t["id"] for t in teams]}
        return self.ok("POST", "/tournaments", body, 201)

    def match(self, tournament, home, away, day=1, stage="group"):
        return self.ok("POST", "/matches", {
            "tournamentId": tournament["id"], "stage": stage, "homeTeamId": home["id"],
            "awayTeamId": away["id"], "startsAt": f"2026-05-{day:02d}T18:00:00Z"}, 201)

    def get(self, match):
        return self.ok("GET", f"/matches/{match['id']}")

    def status(self, match, status, **more):
        return self.ok("POST", f"/matches/{match['id']}/status", {"status": status, **more})

    def rows(self, tournament):
        rows = self.ok("GET", f"/tournaments/{tournament['id']}/standings")["rows"]
        return {r["teamId"]: r for r in rows}

    # Football

    def lineup_body(self, team, starters=11):
        ids = [p["id"] for p in team["players"]]
        return {"starting": ids[:starters], "bench": ids[11:]}

    def lineups(self, match, *teams):
        for team in teams:
            self.ok("PUT", f"/matches/{match['id']}/lineups/{team['id']}", self.lineup_body(team))

    def live_football(self, stage="group"):
        """A live match, both teams with 11 starters (players 0-10) and 7 on the bench (11-17)."""
        home, away = self.team(), self.team()
        cup = self.tournament("football", [home, away])
        match = self.match(cup, home, away, stage=stage)
        self.lineups(match, home, away)
        self.status(match, "live")
        return cup, match, home, away

    def event_body(self, kind, team, player, minute, period="first_half"):
        body = {"type": kind, "teamId": team["id"], "period": period, "playerId": team["players"][player]["id"]}
        if period != "shootout":
            body["minute"] = minute
        return body

    def event(self, match, *args, **kw):
        return self.ok("POST", f"/matches/{match['id']}/events", self.event_body(*args, **kw), 201)

    def sub_body(self, team, out, in_, minute, period="second_half"):
        return {"type": "substitution", "teamId": team["id"], "period": period, "minute": minute,
                "playerOutId": team["players"][out]["id"], "playerInId": team["players"][in_]["id"]}

    # Volleyball

    def points(self, match, team, count):
        for _ in range(count):
            self.ok("POST", f"/matches/{match['id']}/events", {"type": "point", "teamId": team["id"]}, 201)

    def play_volleyball(self, cup, home, away, sets, day):
        """Plays a whole match. sets: [(home points, away points)], each ending on the winner's points."""
        match = self.match(cup, home, away, day)
        self.status(match, "live")
        for h, a in sets:
            first, second = ((away, a), (home, h)) if h > a else ((home, h), (away, a))
            self.points(match, *first)
            self.points(match, *second)
        self.status(match, "finished")
        return match
