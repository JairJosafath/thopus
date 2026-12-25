# Hive inspections and varroa: the interface

An HTTP/JSON backend for beekeepers. The country is the **United States**; the
colonies stand in its northern states. No user interface, login or network.

## General

- Listens on `127.0.0.1:$PORT`; keeps its data under `$DATA_DIR`, where it
  survives a restart.
- Bodies are JSON objects, in both directions, with `Content-Type: application/json`.
- Ids are strings made by the service. Dates are strings, `YYYY-MM-DD`.
- `asOf` is the day a question is about. It is a required query parameter where
  listed. Never use the clock. Anything dated after `asOf` is ignored: an
  inspection made later, a treatment started later, an end that lies later.
- Status codes: `201` for a `POST` that stores, `200` for every other success,
  `400` for a missing, mistyped or impossible value (body or query), `404` for an
  unknown id in the path or for an unknown `apiaryId` in a body. Nothing is stored on an error. Error body:
  `{"error": "<text>"}`.
- Extra fields in answers are allowed. `note` fields hold free text for the
  beekeeper, or are left out.
- This page says where each outcome goes. What the outcome should be is beekeeping,
  and getting that right is up to you.

## Records

`GET /healthz` answers `200` with any JSON object.

`POST /apiaries` with `{"name": string, not empty}` answers `{"id", "name"}`.

`POST /colonies` with `{"apiaryId": string, "name": string, not empty}` answers
`{"id", "apiaryId", "name"}`. `GET /colonies/{id}` answers the same object.

`POST /colonies/{id}/inspections` stores one opening of the hive and answers it
with its `id` and `colonyId`. All fields are required unless a default is given:

| Field | Type | Meaning |
| --- | --- | --- |
| `date` | date | the day of the inspection |
| `queenSeen` | boolean | the queen herself was seen |
| `eggsSeen` | boolean | eggs were seen |
| `larvaeSeen` | boolean | larvae were seen |
| `cappedBroodFrames` | integer, 0 or more | frames with capped brood |
| `framesOfBees` | integer, 0 or more | frames covered with bees |
| `honeySupers` | integer, 0 or more | honey supers on the hive when it was closed again |
| `signs` | array of strings, default `[]` | what was noticed, see below |
| `miteCount` | object or `null`, default `null` | `{"mites": integer, 0 or more, "bees": integer, 1 or more}`: varroa mites washed off, and bees in the sample, of an alcohol wash taken that day |

`signs` values: `chalk_mummies`, `chewed_cappings`, `deformed_wings`,
`dysentery_streaks`, `ropy_larvae`, `wax_moth_webbing`.

`GET /colonies/{id}/inspections` answers `{"inspections": [...]}`, oldest `date` first.

`POST /colonies/{id}/treatments` with `{"product": string, "startDate": date,
"endDate": date or null, default null}` stores a varroa treatment that was given
and answers it with its `id` and `colonyId`. `endDate` is the day it was over and
anything left of it was taken out of the hive; `null` means it is still on. An
`endDate` before `startDate` is a `400`. This is a record of what happened, so
no treatment is refused for being unwise.

`product` values:

| Value | Product |
| --- | --- |
| `amiflex` | Amiflex 2.0 |
| `api_bioxal` | Api-Bioxal powder, dribbled once in sugar syrup |
| `apiguard` | Apiguard |
| `apistan` | Apistan |
| `apivar` | Apivar, the original strip (not Apivar 2.0) |
| `formic_pro` | Formic Pro |
| `hopguard` | HopGuard 3 |

`PATCH /treatments/{id}` with `{"endDate": date}` sets the end and answers the
whole treatment.

`GET /colonies/{id}/treatments` answers `{"treatments": [...]}`, oldest
`startDate` first.

## Advice

The latest inspection on or before `asOf` describes the hive as it is on `asOf`,
except that mites are only known from inspections that have a `miteCount`.

`GET /colonies/{id}/status?asOf=` answers:

| Field | Type | Meaning |
| --- | --- | --- |
| `asOf` | date | as asked |
| `decision` | string | `treat`: start a varroa treatment now. `sample`: a mite count has to be taken before that can be decided; also the answer for a colony that never had one. `none`: neither is needed now |
| `queenright` | string | whether the colony has a laying queen: `yes`, `no`, or `unknown` when the records don't tell |
| `mayAddSupers` | boolean | whether honey supers may be put on the hive that day |
| `note` | string | optional |

`GET /colonies/{id}/treatment-options?asOf=&highF=` answers which product to use if
the beekeeper decides to treat on that day, whatever `decision` says. `highF` is
required: a number, the highest outdoor temperature forecast for that day and
each of the following days, in °F.

`{"options": [{"product": string, "note": string, optional}, ...]}`, the best choice
first. Each product is listed at most once. A product that should not be put on
this hive then is left out.

`GET /apiaries/{id}/attention?asOf=` answers every colony of that apiary once, the one
the beekeeper has to act on most urgently first:
`{"colonies": [{"colonyId": string, "name": string, "note": string, optional}, ...]}`.
