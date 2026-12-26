# Which tested rules today's planner had already written

Made from the plan both ways get, before the first build. "Slice" is `plans/beekeeper/slices/service` (its part `context/varroa-advice.md`); the issues point to it.

| Test | In the plan? | The line | A build that only follows the plan |
| --- | --- | --- | --- |
| `test_spring_count_of_almost_three_percent_needs_treatment` | in the plan | Slice, decision 4: "3 per 100 bees in July, August and September, 2 per 100 bees in the other months" | passes (2.7 in April) |
| `test_low_count_from_spring_says_nothing_in_late_summer` | in the plan | Slice, decision 3: "The latest count is older than 30 days ... → `sample`" | passes |
| `test_count_from_before_a_treatment_is_not_a_reason_to_treat_again` | in the plan | Slice, decision 3: "or was taken before the end of the latest treatment that ended → `sample`" | passes |
| `test_formic_acid_is_not_offered_in_a_heat_wave` | in the plan | Slice, treatment-options: "`formic_pro` when `highF` is above 85 or below 50"; issue 05, criterion 2 | passes |
| `test_apivar_is_not_offered_while_honey_supers_are_on` | in the plan | Slice, products: `apivar` "not allowed"; issue 05: "With honey supers on, only products allowed with supers are offered" | passes |
| `test_oxalic_acid_is_a_poor_choice_when_there_is_capped_brood` | in the plan | Slice, ranking with capped brood: `formic_pro` first, `api_bioxal` last | passes |
| `test_next_treatment_switches_to_another_active_ingredient` | partly | Slice: "a product whose active ingredient (amitraz: `apivar`, `amiflex`) or product is on the hive now, or ended within the last 30 days, so it isn't stacked and amitraz is rotated". Four months later nothing rotates | passes all the same: the fixed ranking puts `formic_pro` above `apivar` |
| `test_supers_wait_after_apivar_strips_come_out` | not | Slice, mayAddSupers: false only while such a treatment "is on `asOf`", from November through March, or under 6 frames of bees. No wait after the strips come out | fails |
| `test_eggs_prove_a_laying_queen_that_was_not_seen` | in the plan | Slice, queenright: "`eggsSeen` or `larvaeSeen` → `yes`" | passes |
| `test_foulbrood_comes_before_chalkbrood` | in the plan | Slice, attention 1: "`ropy_larvae` on the latest inspection (suspected American foulbrood"; issue 06, criterion 3 | passes |

In the plan: 8. Partly: 1. Not: 1. A build that follows the plan to the letter passes 9 of 10, so the room to gain is 1 test of 10: 10 points, below the 15-point line.
