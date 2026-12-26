# Which tested rules the shared plan already held

Written before the first build. Both ways get this plan. "Line" quotes `plans/vuln-response/slices/service`.

| Domain test | In the plan | Line |
| --- | --- | --- |
| `test_local_flaw_is_less_urgent_than_remote_one_on_an_exposed_asset` | in the plan | threat-ranking, Exposure: "A vulnerability with attack vector `N` matters most when exposed; `L`/`P` vectors depend little on exposure" |
| `test_impact_counts_where_the_asset_needs_it` | in the plan | threat-ranking, Impact: "Weigh the vector's C/I/A impacts by the asset's `needs`" |
| `test_known_attacks_outweigh_a_low_epss` | in the plan | threat-ranking, Likelihood: "Known exploitation (`exploited: true`) weighs most; then EPSS" |
| `test_unscored_flaw_is_not_treated_as_harmless` | in the plan | threat-ranking, Likelihood: "Missing values (null score, vector or EPSS) take a cautious middle value, never zero" |
| `test_exposure_passes_through_another_asset` | in the plan | threat-ranking, Exposure: "one reachable from the internet through other assets (follow `inbound` transitively [...]) is exposed a step less" |
| `test_unknown_network_is_not_treated_as_isolated` | in the plan | threat-ranking, Exposure: "An asset with no network record is unknown: treat it as internal, not isolated" (weaker than the rule, enough for the test) |
| `test_fix_backported_by_the_distribution_is_no_open_threat` | in the plan | threat-status: "affected when it lies in one of the vulnerability's `affected` ranges for the same ecosystem and package" (the mechanism, without the reason) |
| `test_scan_without_login_does_not_close_what_a_login_found` | in the plan | threat-status: "an unauthenticated scan that misses something an authenticated scan found does not close it" |
| `test_other_scanners_silence_does_not_close_a_threat` | not | threat-status says the opposite: "gone when a scan of the asset newer than the last scan that reported it no longer reports it", whichever scanner made it |
| `test_upgrade_does_not_land_on_another_known_flaw` | partly | upgrade-plan: the target "lies in none of the ranges of any of those vulnerabilities", but "those" are only the package's open ones |

In the plan 8, partly 1, not 1.
