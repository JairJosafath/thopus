"""The reference: the rules of football and volleyball. Sources: ../rules.md."""
from app import Refused, need, serve

NONE = {"sets": [], "winnerId": None, "sentOff": []}


def sent_off(m):
    """Straight red cards and second yellow cards, each player once."""
    out, yellow = [], set()
    for e in m["events"]:
        player = e.get("playerId")
        if e["type"] == "red_card" or (e["type"] == "yellow_card" and player in yellow):
            if player not in out:
                out.append(player)
        if e["type"] == "yellow_card":
            yellow.add(player)
    return out


def play_sets(m):
    """The sets so far, and the sets won, by side."""
    sets, won, open_set = [], {"home": 0, "away": 0}, False
    for e in m["events"]:
        side, other = ("home", "away") if e["teamId"] == m["homeTeamId"] else ("away", "home")
        if not open_set:
            sets.append({"home": 0, "away": 0})
        now = sets[-1]
        now[side] += 1
        open_set = not (now[side] >= (15 if len(sets) == 5 else 25) and now[side] - now[other] >= 2)
        if not open_set:
            won[side] += 1
    return sets, won


def goals(m, shootout):
    score = {"home": 0, "away": 0}
    for e in m["events"]:
        if e["type"] in ("goal", "own_goal") and (e["period"] == "shootout") == shootout:
            score["home" if (e["teamId"] == m["homeTeamId"]) == (e["type"] == "goal") else "away"] += 1
    return score


def leader(m, score):
    if score["home"] == score["away"]:
        return None
    return m["homeTeamId" if score["home"] > score["away"] else "awayTeamId"]


class Rules:
    store = None

    def outcome(self, m):
        ended = m["status"] in ("finished", "forfeited")
        loser = m["forfeitedBy"]
        good, bad = ("away", "home") if loser == m["homeTeamId"] else ("home", "away")
        if m["sport"] == "volleyball":
            sets, score = play_sets(m)
            if loser:
                sets, score = [{good: 25, bad: 0} for _ in range(3)], {good: 3, bad: 0}
            return {**NONE, "score": score, "sets": sets, "winnerId": leader(m, score) if ended else None}
        score = goals(m, shootout=False)
        if loser and score[good] - score[bad] < 3:  # a worse result on the pitch stands
            score = {good: 3, bad: 0}
        winner = (leader(m, score) or leader(m, goals(m, shootout=True))) if ended else None
        return {**NONE, "score": score, "winnerId": winner, "sentOff": sent_off(m)}

    def check_lineup(self, m, team, lineup):
        if m["sport"] == "volleyball":
            need(len(lineup["starting"]) == 6, "six players start", 409)
            return
        need(7 <= len(lineup["starting"]) <= 11, "between seven and eleven players start", 409)
        earlier = [o for o in self.store.match.values()
                   if o["tournamentId"] == m["tournamentId"] and o["startsAt"] < m["startsAt"]
                   and team in (o["homeTeamId"], o["awayTeamId"])]
        if earlier:
            banned = set(sent_off(max(earlier, key=lambda o: o["startsAt"])))
            need(not banned & set(lineup["starting"] + lineup["bench"]), "a player is suspended", 409)

    def check_event(self, m, e):
        if m["sport"] == "volleyball":
            need(3 not in play_sets(m)[1].values(), "the match is decided", 409)
            return
        lineup, off = m["lineups"].get(e["teamId"]), sent_off(m)
        subs = [s for s in m["events"] if s["type"] == "substitution" and s["teamId"] == e["teamId"]]
        came_on, went_off = {s["playerInId"] for s in subs}, {s["playerOutId"] for s in subs}
        involved = [e[f] for f in ("playerId", "playerOutId", "playerInId") if f in e]
        need(not set(involved) & set(off), "the player was sent off", 409)
        if e["type"].endswith("_card"):
            return  # players on the bench can be shown a card as well
        on_pitch = lambda p: p not in went_off and (not lineup or p in lineup["starting"] or p in came_on)  # noqa: E731
        need(on_pitch(involved[0]), "the player isn't on the pitch", 409)
        if e["type"] == "substitution":
            need(len(subs) < (6 if e["period"] == "extra_time" else 5), "no substitutions left", 409)
            new = e["playerInId"]
            need(new not in went_off, "a player taken off can't come back", 409)
            need(new not in came_on and new != e["playerOutId"], "the player is already on", 409)
            need(not lineup or new in lineup["bench"], "the player isn't on the bench", 409)

    def check_finish(self, m):
        if m["sport"] == "volleyball":
            need(3 in play_sets(m)[1].values(), "nobody has won three sets", 409)
        elif m["stage"] == "knockout" and not leader(m, goals(m, False)) and not leader(m, goals(m, True)):
            raise Refused(409, "a knockout match needs a winner")

    def table_points(self, m, result, mine, theirs):
        if m["sport"] == "football":
            return {"won": 3, "drawn": 1, "lost": 0}[result]
        if result == "won":
            return 2 if theirs == 2 else 3
        return 1 if mine == 2 else 0

    def table_key(self, sport, r):
        if sport == "football":
            return r["points"], r["scored"] - r["conceded"], r["scored"]
        ratio = lambda a, b: a / b if b else float("inf") if a else 0.0  # noqa: E731
        return (r["won"], r["points"], ratio(r["scored"], r["conceded"]),
                ratio(r["pointsScored"], r["pointsConceded"]))


if __name__ == "__main__":
    serve(Rules())
