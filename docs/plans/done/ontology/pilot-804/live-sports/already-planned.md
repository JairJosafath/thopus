# Which tested rules today's plan already holds

Both ways get the plan (issues and slice). Written before the freeze, from the plan as it stands.
Slice: `plans/live-sports/slices/service`. Issues: `plans/live-sports/plan/plan/issues/`.

| Test | In the plan? | Where |
| --- | --- | --- |
| `test_second_yellow_card_sends_the_player_off` | in the plan | Slice: "A second yellow card in a match sends the player off, as does a red card." 03-service.md:21 |
| `test_sent_off_player_misses_the_next_match` | not | No word on suspension, or on an earlier match touching a lineup |
| `test_sent_off_player_cannot_be_replaced` | in the plan | Slice: "A player sent off [...] can take no further event (no goal, card, substitution or kick)". 03-service.md:21 |
| `test_substituted_player_cannot_come_back` | in the plan | Slice: "A player who went off never comes back." 03-service.md:22 |
| `test_shootout_kicks_are_not_in_the_score` | in the plan | Slice: "Shootout kicks are not goals of the match score". 04-service.md:14 |
| `test_no_show_loses_three_nil` | in the plan | Slice: "the team that forfeits loses 3-0". 06-service.md:14 |
| `test_team_needs_seven_players_to_start` | not, and the plan says otherwise | Slice: "Lineup: exactly 11 different starters"; 02-service.md:23: "a wrong number of starters [...] is a `409`". The test wants 6 refused and 7 accepted |
| `test_set_needs_a_lead_of_two_points` | in the plan | Slice: "a set is won only with a lead of 2". 05-service.md:14: "so 25-24 goes on" |
| `test_five_set_match_shares_the_table_points` | in the plan | Slice: "3-2 win 2, 2-3 loss 1". 07-service.md:15 |
| `test_level_teams_are_ranked_by_set_ratio` | in the plan | Slice: "Ranked by matches won, then points, then set ratio". 07-service.md:17 |

In the plan: 8. Partly: 0. Not: 2. If builders follow the plan, the room to gain is 2 of 10 tests, 20 points,
and one of the two asks a builder to follow the sheet against the plan.
