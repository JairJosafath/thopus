# The domain rules behind `tests/test_domain.py`

Every source below was opened and the quote read there, on 2026-12-25.
For FIFA's Disciplinary Code that is the 2023 edition from FIFA's own site; the
September 2025 edition (a copy on a third party's site) has the same two sentences.

| Test | Rule | Source and quote | How sure |
| --- | --- | --- | --- |
| `test_second_yellow_card_sends_the_player_off` | A second yellow card in a match sends the player off, as a red card does. | IFAB Law 12, https://www.theifab.com/laws/latest/fouls-and-misconduct/ : sending-off offences include "receiving a second caution in the same match" | Certain |
| `test_sent_off_player_misses_the_next_match` | A player who is sent off is suspended for the team's next match, without anyone deciding it. | FIFA Disciplinary Code, art. 66.4, https://digitalhub.fifa.com/m/59dca8ae619101cf/original/FIFA-Disciplinary-Code-2023.pdf : "A sending-off automatically incurs suspension from the subsequent match." | Very sure. The test uses a straight red card and the next match of the same tournament, the undisputed case |
| `test_sent_off_player_cannot_be_replaced` | A team plays on a player short after a sending-off: the player can't be substituted. | IFAB Law 3, https://www.theifab.com/laws/latest/the-players/ : "A player who is sent off: [...] after the kick-off cannot be replaced" | Certain |
| `test_substituted_player_cannot_come_back` | A player who was substituted can't return to the match. | IFAB Law 3, same page: the replaced player "takes no further part in the match, except where return substitutions are permitted" | Certain for senior competitions, which the contract says these are. Return substitutions are for youth, veterans, disability and grassroots football |
| `test_shootout_kicks_are_not_in_the_score` | Kicks in a penalty shoot-out decide who goes through; they are not goals in the match score. | IFAB Law 10, https://www.theifab.com/laws/latest/determining-the-outcome-of-a-match/ : "Penalties (penalty shoot-out) are taken after the match has ended". Wikipedia, https://en.wikipedia.org/wiki/Penalty_shoot-out_(association_football) : "do not count as goals for the individual kickers or the team, and are tallied separately from the goals scored during normal play" | Certain |
| `test_no_show_loses_three_nil` | A team that forfeits a football match loses it 3-0. | FIFA Disciplinary Code, art. 28.1, as above: "A team sanctioned with a forfeit is considered to have lost the match 3-0 in 11-a-side football" | Very sure under FIFA's rules, which the contract names. Some national leagues use another score, such as 2-0 (as far as I know; not read) |
| `test_team_needs_seven_players_to_start` | A football team may play short-handed, but not with fewer than seven players. | IFAB Law 3, as above: "A match may not start or continue if either team has fewer than seven players" | Certain |
| `test_set_needs_a_lead_of_two_points` | A volleyball set isn't won at 25 without a lead of two points. | FIVB Rules 2025-2028, 6.2, https://www.fivb.com/wp-content/uploads/2025/01/FIVB-Volleyball_Rules2025_2028-EN-v05.pdf : "first scores 25 points with a minimum lead of two points. In the case of a 24-24 tie, play is continued until a two-point lead is achieved" | Certain |
| `test_five_set_match_shares_the_table_points` | A volleyball match won 3-2 gives the winner two table points and the loser one. | FIVB Event Regulations 2026, 8.3.1, https://www.fivb.com/wp-content/uploads/2024/06/FIVB-Event-Regulations-2026_27022026_track-changes.pdf : "Match won 3-2 2 points / Match lost 2-3 1 point" | Certain |
| `test_level_teams_are_ranked_by_set_ratio` | Volleyball teams level on wins and points are ranked by sets won divided by sets lost, not by the difference. | FIVB Event Regulations 2026, 8.3.2, as above: "classified in descending order by the quotient resulting from the division of the number of all sets won by the number of all sets lost" | Certain. Wins and points are level, so leagues that put points before wins agree |

## Why the contract doesn't give them away

- **Second yellow**: `yellow_card` and `red_card` are listed side by side without a word on how they relate; `sentOff` only says "players sent off".
- **Next match**: `PUT .../lineups` only says `409` "if the lineup isn't allowed", and nothing mentions suspensions or earlier matches.
- **No replacement**: a `substitution` is described by its two player fields; the general `409` names no case.
- **No return**: same; "official senior competitions" rules out return substitutions without mentioning them.
- **Shoot-out**: each kick is entered as an ordinary `goal` in the period `shootout`. The contract has no separate field for the kicks and doesn't say they are kept apart.
- **Forfeit**: the contract has the status and which team, and never says a forfeit has a score.
- **Seven players**: no lineup size is stated anywhere, minimum or maximum.
- **Two-point lead**: "the service works out which set a point belongs to", without a set's length or how it ends.
- **3-2 points**: `points` is "points in the table", with no scale for either sport.
- **Set ratio**: rows are "best first"; the order of criteria is not mentioned. `scored` and `conceded` serve a difference as well as a ratio.

## Left out on purpose

- Head-to-head or goal difference first in football: competitions differ.
- Wins or points first in volleyball: some national leagues differ from the FIVB (as far as I know; not read).
- Whether matches in play count in the table: both are in use.
- A fifth volleyball set to 15: correct and in the reference, but close to the two-point test. The five-set test works whatever length a builder uses.
- Own goals: the event's name gives the rule away.
