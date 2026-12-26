"""The same service by someone careful who read the contract but doesn't know the sports.

He keeps the books straight (who is on the pitch, who belongs to which team), counts every
goal, plays volleyball sets to 25, gives 3 points for a win and 1 for a draw, and breaks
ties by the difference."""
from app import need, serve


def play_sets(m):
    sets, won, open_set = [], {"home": 0, "away": 0}, False
    for e in m["events"]:
        side = "home" if e["teamId"] == m["homeTeamId"] else "away"
        if not open_set:
            sets.append({"home": 0, "away": 0})
        sets[-1][side] += 1
        open_set = sets[-1][side] < 25
        if not open_set:
            won[side] += 1
    return sets, won


class Rules:
    store = None

    def outcome(self, m):
        sets, sent_off = [], []
        if m["sport"] == "volleyball":
            sets, score = play_sets(m)
        else:
            score = {"home": 0, "away": 0}
            for e in m["events"]:
                mine, theirs = ("home", "away") if e["teamId"] == m["homeTeamId"] else ("away", "home")
                if e["type"] == "goal":
                    score[mine] += 1
                elif e["type"] == "own_goal":
                    score[theirs] += 1
                elif e["type"] == "red_card" and e["playerId"] not in sent_off:
                    sent_off.append(e["playerId"])
        winner = None
        if m["status"] == "forfeited":
            winner = m["awayTeamId"] if m["forfeitedBy"] == m["homeTeamId"] else m["homeTeamId"]
        elif m["status"] == "finished" and score["home"] != score["away"]:
            winner = m["homeTeamId"] if score["home"] > score["away"] else m["awayTeamId"]
        return {"score": score, "sets": sets, "winnerId": winner, "sentOff": sent_off}

    def check_lineup(self, m, team, lineup):
        need(lineup["starting"], "nobody starts", 409)

    def check_event(self, m, e):
        lineup = m["lineups"].get(e["teamId"])
        if e["type"] != "substitution" or not lineup:
            return
        on = set(lineup["starting"])
        for s in m["events"]:
            if s["type"] == "substitution" and s["teamId"] == e["teamId"]:
                on = on - {s["playerOutId"]} | {s["playerInId"]}
        need(e["playerOutId"] in on, "the player going off isn't playing", 409)
        need(e["playerInId"] not in on, "the player coming on is already playing", 409)

    def check_finish(self, m):
        pass

    def table_points(self, m, result, mine, theirs):
        return {"won": 3, "drawn": 1, "lost": 0}[result]

    def table_key(self, sport, r):
        return r["points"], r["scored"] - r["conceded"], r["scored"]


if __name__ == "__main__":
    serve(Rules())
