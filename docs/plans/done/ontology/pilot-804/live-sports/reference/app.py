"""HTTP, storage and plain bookkeeping for contract.md. What the sports allow and how
they count is in a Rules class: server.py has the real ones, naive.py a layman's."""
import json
import os
import re
import sqlite3
import threading
import uuid
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

SPORTS = ("football", "volleyball")
STATUSES = ("scheduled", "live", "finished", "forfeited")
PERIODS = ("first_half", "second_half", "extra_time", "shootout")
PLAYER_EVENTS = ("goal", "own_goal", "penalty_missed", "yellow_card", "red_card")
ENDED = ("finished", "forfeited")


class Refused(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code


def need(ok, message, code=400):
    if not ok:
        raise Refused(code, message)


def text(body, field):
    value = body.get(field)
    need(isinstance(value, str) and value.strip(), f"{field} must be a non-empty string")
    return value


def choice(body, field, options):
    value = body.get(field)
    need(isinstance(value, str) and value in options, f"{field} must be one of {', '.join(options)}")
    return value


def is_int(value):
    return isinstance(value, int) and not isinstance(value, bool)


def id_list(body, field):
    value = body.get(field)
    need(isinstance(value, list) and all(isinstance(v, str) for v in value), f"{field} must be a list of ids")
    return value


class Store:
    """Objects kept in memory and written through to SQLite."""

    def __init__(self, folder):
        os.makedirs(folder, exist_ok=True)
        self.db = sqlite3.connect(os.path.join(folder, "data.db"), check_same_thread=False)
        self.db.execute("PRAGMA journal_mode=WAL")
        self.db.execute("PRAGMA synchronous=NORMAL")
        self.db.execute("CREATE TABLE IF NOT EXISTS docs (kind TEXT, id TEXT PRIMARY KEY, body TEXT)")
        self.team, self.tournament, self.match = {}, {}, {}
        for kind, key, body in self.db.execute("SELECT kind, id, body FROM docs ORDER BY rowid"):
            getattr(self, kind)[key] = json.loads(body)

    def save(self, kind, doc):
        with self.db:
            self.db.execute("INSERT INTO docs VALUES (?, ?, ?) ON CONFLICT(id) DO UPDATE SET body = excluded.body",
                            (kind, doc["id"], json.dumps(doc)))
        getattr(self, kind)[doc["id"]] = doc


class App:
    def __init__(self, store, rules):
        self.store, self.rules = store, rules
        rules.store = store

    def find(self, kind, key, code=404):
        doc = getattr(self.store, kind).get(key) if isinstance(key, str) else None
        need(doc, f"no such {kind}", code)
        return doc

    def view(self, m):
        out = {k: m[k] for k in ("id", "tournamentId", "sport", "stage", "homeTeamId", "awayTeamId", "startsAt", "status")}
        return {**out, **self.rules.outcome(m)}

    def add_team(self, body):
        players = body.get("players")
        team = {"id": uuid.uuid4().hex, "name": text(body, "name"), "sport": choice(body, "sport", SPORTS), "players": []}
        need(isinstance(players, list), "players must be a list")
        for p in players:
            need(isinstance(p, dict) and is_int(p.get("number")), "a player needs a name and a number")
            team["players"].append({"id": uuid.uuid4().hex, "name": text(p, "name"), "number": p["number"]})
        self.store.save("team", team)
        return 201, team

    def add_tournament(self, body):
        cup = {"id": uuid.uuid4().hex, "name": text(body, "name"), "sport": choice(body, "sport", SPORTS),
               "teamIds": id_list(body, "teamIds")}
        need(len(set(cup["teamIds"])) == len(cup["teamIds"]), "a team is listed twice")
        for key in cup["teamIds"]:
            need(self.find("team", key, 400)["sport"] == cup["sport"], "a team plays another sport")
        self.store.save("tournament", cup)
        return 201, cup

    def add_match(self, body):
        cup = self.find("tournament", body.get("tournamentId"), 400)
        home, away = text(body, "homeTeamId"), text(body, "awayTeamId")
        need(home != away, "a team can't play itself")
        need(home in cup["teamIds"] and away in cup["teamIds"], "a team isn't in the tournament")
        starts = text(body, "startsAt")
        try:
            datetime.strptime(starts, "%Y-%m-%dT%H:%M:%SZ")
        except ValueError:
            raise Refused(400, "startsAt must look like 2026-05-01T18:00:00Z") from None
        m = {"id": uuid.uuid4().hex, "tournamentId": cup["id"], "sport": cup["sport"],
             "stage": choice(body, "stage", ("group", "knockout")), "homeTeamId": home, "awayTeamId": away,
             "startsAt": starts, "status": "scheduled", "lineups": {}, "events": [], "seq": 0, "forfeitedBy": None}
        self.store.save("match", m)
        return 201, self.view(m)

    def list_matches(self, query):
        status = query.get("status")
        need(status is None or status in STATUSES, "unknown status")
        found = [m for m in self.store.match.values()
                 if query.get("tournamentId") in (None, m["tournamentId"]) and status in (None, m["status"])]
        return 200, {"matches": [self.view(m) for m in sorted(found, key=lambda m: m["startsAt"])]}

    def set_lineup(self, m, team_id, body):
        need(team_id in (m["homeTeamId"], m["awayTeamId"]), "that team doesn't play in this match", 404)
        lineup = {"starting": id_list(body, "starting"), "bench": id_list(body, "bench")}
        named = lineup["starting"] + lineup["bench"]
        squad = {p["id"] for p in self.store.team[team_id]["players"]}
        need(set(named) <= squad, "a player isn't in the team")
        need(len(set(named)) == len(named), "a player is named twice")
        need(m["status"] == "scheduled", "the match has started", 409)
        self.rules.check_lineup(m, team_id, lineup)
        self.store.save("match", {**m, "lineups": {**m["lineups"], team_id: lineup}})
        return 200, lineup

    def set_status(self, m, body):
        status = choice(body, "status", STATUSES)
        need((m["status"], status) in (("scheduled", "live"), ("live", "finished"), ("scheduled", "forfeited"),
                                       ("live", "forfeited")) or status == "forfeited",
             f"a match can't go from {m['status']} to {status}", 409)
        changed = {**m, "status": status}
        if status == "forfeited":
            changed["forfeitedBy"] = text(body, "teamId")
            need(changed["forfeitedBy"] in (m["homeTeamId"], m["awayTeamId"]), "that team doesn't play in this match")
            need(m["status"] not in ENDED, "the match has ended", 409)
        if status == "finished":
            self.rules.check_finish(m)
        self.store.save("match", changed)
        return 200, self.view(changed)

    def add_event(self, m, body):
        event = {"type": choice(body, "type", ("point",) if m["sport"] == "volleyball" else PLAYER_EVENTS + ("substitution",)),
                 "teamId": text(body, "teamId")}
        need(event["teamId"] in (m["homeTeamId"], m["awayTeamId"]), "that team doesn't play in this match")
        if m["sport"] == "football":
            event["period"] = choice(body, "period", PERIODS)
            if event["period"] != "shootout":
                need(is_int(body.get("minute")) and body["minute"] >= 0, "minute must be an integer, 0 or more")
                event["minute"] = body["minute"]
            squad = {p["id"] for p in self.store.team[event["teamId"]]["players"]}
            for field in ("playerOutId", "playerInId") if event["type"] == "substitution" else ("playerId",):
                event[field] = text(body, field)
                need(event[field] in squad, f"{field} isn't in the team")
        need(m["status"] == "live", "the match isn't live", 409)
        self.rules.check_event(m, event)
        event = {"id": uuid.uuid4().hex, "seq": m["seq"] + 1, **event}
        self.store.save("match", {**m, "events": m["events"] + [event], "seq": event["seq"]})
        return 201, event

    def list_events(self, m, query):
        after = query.get("after", "0")
        need(re.fullmatch(r"-?\d+", after), "after must be an integer")
        return 200, {"events": [e for e in m["events"] if e["seq"] > int(after)]}

    def delete_event(self, m, key):
        need(any(e["id"] == key for e in m["events"]), "no such event", 404)
        need(m["status"] == "live", "the match isn't live", 409)
        self.store.save("match", {**m, "events": [e for e in m["events"] if e["id"] != key]})
        return 204, None

    def standings(self, cup):
        rows = {t: dict(teamId=t, rank=0, played=0, won=0, drawn=0, lost=0, scored=0, conceded=0, points=0,
                        pointsScored=0, pointsConceded=0) for t in cup["teamIds"]}
        for m in self.store.match.values():
            if m["tournamentId"] != cup["id"] or m["stage"] != "group" or m["status"] not in ENDED:
                continue
            out = self.rules.outcome(m)
            for side, other in (("home", "away"), ("away", "home")):
                row = rows[m[side + "TeamId"]]
                mine, theirs = out["score"][side], out["score"][other]
                result = "won" if mine > theirs else "lost" if mine < theirs else "drawn"
                row["played"] += 1
                row[result] += 1
                row["scored"] += mine
                row["conceded"] += theirs
                row["pointsScored"] += sum(s[side] for s in out["sets"])
                row["pointsConceded"] += sum(s[other] for s in out["sets"])
                row["points"] += self.rules.table_points(m, result, mine, theirs)
        table = sorted(rows.values(), key=lambda r: self.rules.table_key(cup["sport"], r), reverse=True)
        for n, row in enumerate(table, 1):
            row["rank"] = n
        return 200, {"rows": table}

    def route(self, method, target, body):
        url = urlsplit(target)
        query = {k: v[-1] for k, v in parse_qs(url.query).items()}
        match (method, *[p for p in url.path.split("/") if p]):
            case ("GET", "healthz"):
                return 200, {"status": "ok"}
            case ("POST", "teams"):
                return self.add_team(body())
            case ("POST", "tournaments"):
                return self.add_tournament(body())
            case ("GET", "tournaments", key, "standings"):
                return self.standings(self.find("tournament", key))
            case ("POST", "matches"):
                return self.add_match(body())
            case ("GET", "matches"):
                return self.list_matches(query)
            case ("GET", "matches", key):
                return 200, self.view(self.find("match", key))
            case ("PUT", "matches", key, "lineups", team):
                return self.set_lineup(self.find("match", key), team, body())
            case ("POST", "matches", key, "status"):
                return self.set_status(self.find("match", key), body())
            case ("POST", "matches", key, "events"):
                return self.add_event(self.find("match", key), body())
            case ("GET", "matches", key, "events"):
                return self.list_events(self.find("match", key), query)
            case ("DELETE", "matches", key, "events", event):
                return self.delete_event(self.find("match", key), event)
        raise Refused(404, "no such path")


def serve(rules):
    app, lock = App(Store(os.environ["DATA_DIR"]), rules), threading.Lock()

    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"
        wbufsize = -1

        def answer(self):
            raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))

            def body():
                try:
                    parsed = json.loads(raw)
                except ValueError:
                    raise Refused(400, "the body isn't JSON") from None
                need(isinstance(parsed, dict), "the body must be an object")
                return parsed

            try:
                with lock:
                    code, result = app.route(self.command, self.path, body)
            except Refused as err:
                code, result = err.code, {"error": str(err)}
            data = b"" if result is None else json.dumps(result).encode()
            self.send_response(code)
            if code != 204:
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        do_GET = do_POST = do_PUT = do_DELETE = answer

        def log_message(self, *args):
            pass

    ThreadingHTTPServer(("127.0.0.1", int(os.environ["PORT"])), Handler).serve_forever()
