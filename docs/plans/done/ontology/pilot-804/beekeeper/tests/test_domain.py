"""Beekeeping that neither the idea nor contract.md states. Sources: rules.md."""
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from helpers import ServiceTest  # noqa: E402


class Domain(ServiceTest):
    def assertBetter(self, options, better, worse):
        """better is offered, and worse is lower on the list or left out."""
        self.assertIn(better, options)
        if worse in options:
            self.assertLess(options.index(better), options.index(worse),
                            f"{better} should come before {worse}: {options}")

    def test_spring_count_of_almost_three_percent_needs_treatment(self):
        colony = self.colony()
        self.inspect(colony, "2025-04-20", mites=8, bees=300)
        self.assertEqual(self.status(colony, "2025-04-20")["decision"], "treat")

    def test_low_count_from_spring_says_nothing_in_late_summer(self):
        colony = self.colony()
        self.inspect(colony, "2025-05-02", mites=1, bees=300)
        self.assertEqual(self.status(colony, "2025-08-25")["decision"], "sample")

    def test_count_from_before_a_treatment_is_not_a_reason_to_treat_again(self):
        colony = self.colony()
        self.inspect(colony, "2025-08-10", mites=15, bees=300)
        self.treat(colony, "formic_pro", "2025-08-11", "2025-08-25")
        self.assertEqual(self.status(colony, "2025-09-08")["decision"], "sample")

    def test_formic_acid_is_not_offered_in_a_heat_wave(self):
        colony = self.colony()
        self.inspect(colony, "2025-07-15", mites=12, bees=300)
        self.assertIn("formic_pro", self.options(colony, "2025-07-15", 75))
        self.assertNotIn("formic_pro", self.options(colony, "2025-07-15", 98))

    def test_apivar_is_not_offered_while_honey_supers_are_on(self):
        without, supered = self.colony(), self.colony()
        self.inspect(without, "2025-09-01", mites=12, bees=300, honeySupers=0)
        self.inspect(supered, "2025-09-01", mites=12, bees=300, honeySupers=2)
        self.assertIn("apivar", self.options(without, "2025-09-01", 75))
        self.assertNotIn("apivar", self.options(supered, "2025-09-01", 75))

    def test_oxalic_acid_is_a_poor_choice_when_there_is_capped_brood(self):
        colony = self.colony()
        self.inspect(colony, "2025-06-20", mites=12, bees=300, cappedBroodFrames=8)
        self.assertBetter(self.options(colony, "2025-06-20", 75),
                          "formic_pro", "api_bioxal")

    def test_next_treatment_switches_to_another_active_ingredient(self):
        colony = self.colony()
        self.treat(colony, "amiflex", "2025-04-10", "2025-04-17")
        self.treat(colony, "amiflex", "2025-04-24", "2025-05-01")
        self.inspect(colony, "2025-09-01", mites=12, bees=300)
        self.assertBetter(self.options(colony, "2025-09-01", 75),
                          "formic_pro", "apivar")

    def test_supers_wait_after_apivar_strips_come_out(self):
        colony = self.colony()
        self.treat(colony, "apivar", "2025-03-05", "2025-04-23")
        self.inspect(colony, "2025-04-28", mites=0, bees=300)
        self.inspect(colony, "2025-05-26", mites=0, bees=300)
        self.assertIs(self.status(colony, "2025-05-26")["mayAddSupers"], True)
        self.assertIs(self.status(colony, "2025-04-28")["mayAddSupers"], False)

    def test_eggs_prove_a_laying_queen_that_was_not_seen(self):
        colony = self.colony()
        self.inspect(colony, "2025-06-10", mites=1, queenSeen=False,
                     eggsSeen=True, larvaeSeen=True)
        self.assertEqual(self.status(colony, "2025-06-10")["queenright"], "yes")

    def test_foulbrood_comes_before_chalkbrood(self):
        apiary = self.apiary()
        chalk, foul = self.colony(apiary), self.colony(apiary)
        self.inspect(chalk, "2025-07-10", mites=2, signs=["chalk_mummies"])
        self.inspect(foul, "2025-07-10", mites=1, signs=["ropy_larvae"])
        self.assertEqual(self.attention(apiary, "2025-07-10"), [foul, chalk])


if __name__ == "__main__":
    unittest.main()
