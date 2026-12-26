# Live sports: the HTTP contract

A backend for live match entry, matches and tournament standings. People at the
match enter what happens; viewers read it. News, articles and logins are out of scope.

Two sports: `football` (association football) and `volleyball` (indoor). All
tournaments are official senior competitions. They follow the international
rules: IFAB's Laws of the Game and FIFA's regulations for football, FIVB's for volleyball.

This contract fixes names and shapes only. How the sports work, and so what the
outcome fields hold and what gets refused, is yours to get right.

## General

- Listen on `127.0.0.1:$PORT`. Keep all data under `$DATA_DIR`. No login, no network.
- Bodies are JSON objects, in and out. Ids are strings the service makes.
- Every field below is required unless marked optional. You may add fields to answers.
- Times are UTC strings like `2026-05-01T18:00:00Z`. Never use the clock for a decision.
- `400`: malformed body, missing field, wrong type, unknown enum value, or a body
  that names a team, player or tournament that doesn't exist or doesn't fit
  (a player who isn't in the team, a team of another sport).
- `404`: the id in the path doesn't exist.
- `409`: the request is well formed, but the match's state or the rules of the
  sport don't allow it.
- A refused request changes nothing. Error bodies are `{"error": string}`, free text.

## Endpoints

### `GET /healthz`
`200`.

### `POST /teams`
`{"name": string, "sport": "football"|"volleyball", "players": [{"name": string, "number": integer}]}`
`201` with the team: the same fields plus `id`, and an `id` in each player.
The players come back in the order sent. An empty `name` is a `400`.

### `POST /tournaments`
`{"name": string, "sport": ..., "teamIds": [string]}`. `201` with the same fields plus `id`.

### `POST /matches`
`{"tournamentId", "stage": "group"|"knockout", "homeTeamId", "awayTeamId", "startsAt"}`
Both teams are in the tournament and differ, else `400`. `201` with the match (below).

### `GET /matches?tournamentId=&status=`
Both parameters optional. `200` with `{"matches": [match]}`, by `startsAt`, earliest first.

### `GET /matches/{id}`
`200` with the match, always up to date with the events entered so far:

| field | type | meaning |
| --- | --- | --- |
| `id`, `tournamentId`, `stage`, `homeTeamId`, `awayTeamId`, `startsAt` | string | as created |
| `sport` | string | the tournament's |
| `status` | string | `scheduled`, `live`, `finished` or `forfeited` |
| `score` | `{"home": integer, "away": integer}` | the match score: goals in football, sets won in volleyball. 0 and 0 while `scheduled` |
| `sets` | `[{"home": integer, "away": integer}]` | volleyball: the points in each set, in order, the current set last; a set shows up with its first point. Football: `[]` |
| `winnerId` | string or null | the winning team once the match has ended, null if none |
| `sentOff` | `[string]` | football: ids of the players sent off in this match, each once. Volleyball: `[]` |

### `PUT /matches/{id}/lineups/{teamId}`
`{"starting": [playerId], "bench": [playerId]}`: who starts, and who can come on.
Only while the match is `scheduled`; a later one replaces the earlier. `200` with the same fields.
`404` if the team doesn't play in this match. `409` if the lineup isn't allowed.
Lineups are optional: a match can go live without them, and then any player
of the team can be named in an event.

### `POST /matches/{id}/status`
`{"status": "live"}`: a scheduled match starts.
`{"status": "finished"}`: a live match has ended. The person at the match sends
this in both sports; the service never ends a match by itself.
`{"status": "forfeited", "teamId": string}`: that team doesn't turn up or gives
up; from `scheduled` or `live`.
`200` with the match. Any other step is a `409`.

### `POST /matches/{id}/events`
Only while the match is `live`, else `409`. `201` with the event: the fields sent, plus
`id` (string) and `seq` (integer, higher for each later event of the match).

Football: `{"type", "teamId", "period", "minute", ...}`
- `period`: `first_half`, `second_half`, `extra_time` or `shootout`.
- `minute`: integer, 0 or more, the match minute. Left out in the period `shootout`.
- `type`, with the fields it needs:
  - `goal`, `own_goal`, `penalty_missed`, `yellow_card`, `red_card`: `playerId`,
    the player who did it or was shown the card. `teamId` is that player's own team.
  - `substitution`: `playerOutId` and `playerInId`.
- In a shootout each kick is one event, `goal` or `penalty_missed`.

Volleyball: `{"type": "point", "teamId"}`: that team wins the rally. There is no
event for the end of a set: the service works out which set a point belongs to.

### `GET /matches/{id}/events?after=`
`200` with `{"events": [event]}` by `seq`, lowest first. With the optional
`after` (integer), only events with a higher `seq`: how viewers follow along.

### `DELETE /matches/{id}/events/{eventId}`
Takes back a mistaken entry, while the match is `live`. `204`. The match is then
as if the event was never entered, and the event is gone from the list.

### `GET /tournaments/{id}/standings`
The table over the tournament's `group` matches that have ended. `200` with
`{"rows": [row]}`, one for each team of the tournament, best first:

| field | type | meaning |
| --- | --- | --- |
| `teamId` | string | |
| `rank` | integer | 1 is the best; no two rows share a rank |
| `played`, `won`, `drawn`, `lost` | integer | matches |
| `scored`, `conceded` | integer | goals in football, sets in volleyball |
| `points` | integer | points in the table |
