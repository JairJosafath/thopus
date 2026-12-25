"""Behaviour a reader of contract.md can work out."""
import os
import sys
import unittest
import uuid

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from helpers import ServiceTest, call  # noqa: E402


class Ordinary(ServiceTest):
    def test_colony_is_stored_and_read_back(self):
        self.ok(200, "GET", "/healthz")
        apiary, name = self.apiary(), "Hive " + uuid.uuid4().hex
        colony = self.colony(apiary, name)
        got = self.ok(200, "GET", f"/colonies/{colony}")
        self.assertEqual((got["id"], got["apiaryId"], got["name"]),
                         (colony, apiary, name))

    def test_inspection_is_stored_with_every_field(self):
        colony = self.colony()
        sent = self.inspection("2025-06-10", 2, 310, honeySupers=1,
                               signs=["wax_moth_webbing"])
        made = self.ok(201, "POST", f"/colonies/{colony}/inspections", sent)
        [got] = self.ok(200, "GET", f"/colonies/{colony}/inspections")["inspections"]
        self.assertEqual(got["id"], made["id"])
        self.assertEqual(got["colonyId"], colony)
        self.assertEqual({k: got.get(k) for k in sent}, sent)

    def test_inspections_are_listed_oldest_first(self):
        colony, other = self.colony(), self.colony()
        for date in ("2025-06-10", "2025-04-12", "2025-05-11"):
            self.inspect(colony, date)
        self.inspect(other, "2025-05-01")
        got = self.ok(200, "GET", f"/colonies/{colony}/inspections")["inspections"]
        self.assertEqual([i["date"] for i in got],
                         ["2025-04-12", "2025-05-11", "2025-06-10"])

    def test_treatment_is_stored_then_ended(self):
        colony = self.colony()
        made = self.ok(201, "POST", f"/colonies/{colony}/treatments",
                       {"product": "apiguard", "startDate": "2025-08-20"})
        self.assertIsNone(made["endDate"])
        done = self.ok(200, "PATCH", f"/treatments/{made['id']}",
                       {"endDate": "2025-09-17"})
        self.assertEqual(done["endDate"], "2025-09-17")
        [got] = self.ok(200, "GET", f"/colonies/{colony}/treatments")["treatments"]
        self.assertEqual(
            (got["id"], got["colonyId"], got["product"], got["startDate"], got["endDate"]),
            (made["id"], colony, "apiguard", "2025-08-20", "2025-09-17"))

    def test_bad_values_are_refused_and_not_stored(self):
        colony = self.colony()
        inspections = f"/colonies/{colony}/inspections"
        good = self.inspection("2025-06-10", 2)
        for change in ({"date": "2025-02-30"}, {"date": None}, {"queenSeen": "yes"},
                       {"cappedBroodFrames": -1}, {"signs": ["no_such_sign"]},
                       {"miteCount": {"mites": 3, "bees": 0}},
                       {"miteCount": {"mites": -3, "bees": 300}}):
            with self.subTest(change=change):
                self.assertEqual(call("POST", inspections, {**good, **change})[0], 400)
        self.assertEqual(self.ok(200, "GET", inspections)["inspections"], [])
        for body in ({"product": "no_such_product", "startDate": "2025-08-20"},
                     {"product": "apiguard"},
                     {"product": "apiguard", "startDate": "2025-08-20",
                      "endDate": "2025-08-19"}):
            with self.subTest(body=body):
                self.assertEqual(
                    call("POST", f"/colonies/{colony}/treatments", body)[0], 400)
        self.assertEqual(call("POST", "/apiaries", {"name": ""})[0], 400)

    def test_missing_query_parameters_are_refused(self):
        apiary = self.apiary()
        colony = self.colony(apiary)
        self.inspect(colony, "2025-06-10", 2)
        for path in (f"/colonies/{colony}/status",
                     f"/colonies/{colony}/status?asOf=June",
                     f"/apiaries/{apiary}/attention",
                     f"/colonies/{colony}/treatment-options?asOf=2025-06-10",
                     f"/colonies/{colony}/treatment-options?highF=70"):
            with self.subTest(path=path):
                self.assertEqual(call("GET", path)[0], 400)

    def test_unknown_ids_are_not_found(self):
        nope = "no-such-" + uuid.uuid4().hex
        for method, path, body in (
                ("GET", f"/colonies/{nope}", None),
                ("GET", f"/colonies/{nope}/inspections", None),
                ("POST", f"/colonies/{nope}/inspections", self.inspection("2025-06-10")),
                ("GET", f"/colonies/{nope}/status?asOf=2025-06-10", None),
                ("GET", f"/apiaries/{nope}/attention?asOf=2025-06-10", None),
                ("PATCH", f"/treatments/{nope}", {"endDate": "2025-06-10"}),
                ("POST", "/colonies", {"apiaryId": nope, "name": "Hive"})):
            with self.subTest(method=method, path=path):
                self.assertEqual(call(method, path, body)[0], 404)

    def test_advice_covers_the_apiary_and_ignores_later_records(self):
        apiary = self.apiary()
        mine = {self.colony(apiary) for _ in range(3)}
        self.colony()  # in another apiary
        first = sorted(mine)[0]
        self.inspect(first, "2025-08-01")
        self.inspect(first, "2025-08-20", 30)
        listed = self.attention(apiary, "2025-08-10")
        self.assertEqual(len(listed), 3)
        self.assertEqual(set(listed), mine)
        got = self.status(first, "2025-08-10")
        self.assertEqual(got["asOf"], "2025-08-10")
        self.assertEqual(got["decision"], "sample")  # no count made by then


if __name__ == "__main__":
    unittest.main()
