# The domain rules behind `tests/test_domain.py`

Sources, all opened and read on 2026-12-25:

- **HBHC**: Honey Bee Health Coalition, Tools for Varroa Management, 9th edition,
  https://honeybeehealthcoalition.org/wp-content/uploads/2026/08/Tools-for-Varroa-Management-Guide-9th-Edition.pdf
- **Apivar label**: EPA Reg. No. 87243-1, 2021,
  https://www3.epa.gov/pesticides/chem_search/ppls/087243-00001-20210715.pdf
- **Formic Pro label**: EPA, 2019,
  https://www3.epa.gov/pesticides/chem_search/ppls/075710-00003-20190711.pdf
- **Wisconsin**: state agriculture department,
  https://datcp.wi.gov/Pages/Programs_Services/PestsDiseaseMgmtHoneyBees.aspx
- **Bee Culture**: https://beeculture.com/the-quiet-quick-life-of-the-honey-bee-egg/
- **Iowa**: state agriculture department,
  https://iowaagriculture.gov/entomology-plant-science-bureau/foulbrood-diseases
- **New Jersey**: https://www.nj.gov/agriculture/divisions/pi/pdf/AFBfactsheet.pdf

| Test | Rule | Source and quote | Sure |
| --- | --- | --- | --- |
| `test_spring_count_of_almost_three_percent_needs_treatment` | In spring a colony is treated at a lower mite level than the 3 % often quoted; 2.7 % in April is already too many. | HBHC table 1: Population Increase, "Promptly control" at "≥1%". Wisconsin: "at or above 1% in the spring and 2% the rest of the year" | High. A flat 2 % limit passes too, on purpose. |
| `test_low_count_from_spring_says_nothing_in_late_summer` | A mite count goes stale: a low one from almost four months ago can't clear a colony in late summer. | HBHC: "Re-sample mite levels monthly beginning with the Population Increase phase" | High |
| `test_count_from_before_a_treatment_is_not_a_reason_to_treat_again` | After a treatment the colony is counted again; the count from before it no longer decides. | HBHC: "Always repeat sampling after treatment to confirm the effectiveness of the treatment" | High |
| `test_formic_acid_is_not_offered_in_a_heat_wave` | Formic acid is not used in hot weather, for it kills brood and queens. | Formic Pro label: "Outside daytime highs should be between 50 - 85°F on day of application. Hot temperatures (≥92°F during the first 3 days) may lead to excessive bee, brood and queen loss" | High; the test uses 98 and 75 °F. |
| `test_apivar_is_not_offered_while_honey_supers_are_on` | Apivar (amitraz) is not used while honey supers are on the hive. | Apivar label: "DO NOT USE APIVAR® STRIPS WHEN HONEY SUPERS ARE PRESENT" | High |
| `test_oxalic_acid_is_a_poor_choice_when_there_is_capped_brood` | Oxalic acid dribbled once doesn't reach mites under cappings, so with much capped brood formic acid is the better choice. | HBHC, Api-Bioxal: "Less effective in colonies with capped brood"; table 3, Population Peak, lists it under "Not best for this period". Formic Pro: "Effective when capped brood is present" | High |
| `test_next_treatment_switches_to_another_active_ingredient` | The next treatment uses another active ingredient; Apivar after Amiflex is amitraz again. | HBHC: "Rotating active ingredients (i.e., practicing IPM) during the year will help slow development of mite resistance"; Amiflex and Apivar: "Active Ingredient Amitraz". Formic Pro label: "Rotation with other miticides is not necessary" | High on the rule, fairly high on the order: a design that always puts Formic Pro above Apivar passes without knowing it. |
| `test_supers_wait_after_apivar_strips_come_out` | After Apivar strips come out, honey supers wait 14 days. | Apivar label: "Wait 14 days after removing strips before placing honey supers on hive" | High; the test uses 5 and 33 days. |
| `test_eggs_prove_a_laying_queen_that_was_not_seen` | Eggs show that there is a laying queen, though nobody saw her. | Bee Culture: "Most beekeepers will accept seeing eggs as a substitute for seeing the queen during a quick inspection." | Fairly high. The source adds "It's not a conclusive analysis"; laying workers also lay eggs, but the test's colony has six frames of capped brood and no sign of trouble. |
| `test_foulbrood_comes_before_chalkbrood` | Ropy larvae point to American foulbrood, which is far more urgent than chalkbrood. | Iowa, on AFB: "Consistency of dead larva is gooey or "ropy""; on chalkbrood: "not usually serious". New Jersey, on AFB: "the most destructive of the brood diseases" | High |

## Why the contract doesn't give them away

- Spring limit: the contract has `treat` but no limit, and doesn't say that one exists or varies.
- Stale count: it says what `sample` means and that a colony never counted gets it; not that a count ages.
- Count before a treatment: it says nothing of a link between treatments and counts.
- Heat: it asks for the forecast high as `highF`, which hints that weather matters for something. Not for which product, nor at which side or degree. This is the test with the strongest hint.
- Supers on: `honeySupers` is one of the ordinary inspection fields; nothing links it to a product.
- Capped brood: `cappedBroodFrames` is likewise an ordinary field.
- Active ingredient: products are listed by brand only, and what is in them is not said.
- Wait before supers: `mayAddSupers` shows that the answer can be no, not why, nor that a finished treatment still counts.
- Eggs: `queenright` says "whether the colony has a laying queen", with "unknown when the records don't tell"; not what the records tell.
- Foulbrood: `signs` lists what a beekeeper sees, no disease names and no order of weight (the list is alphabetical).

Left out on purpose: mites per 100 bees instead of a bare count (`bees` next to
`mites` gives it away), the exact limit in late summer (sources differ, 2 or
3 %), and the number of strips by colony size.
