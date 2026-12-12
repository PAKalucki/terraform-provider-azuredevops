"""Offline tests for the lifecycle runner. All plan values here are synthetic."""

import unittest
from unittest.mock import Mock

from run import SHARE, Terraform, check_plan


def change(*actions):
    return {"address": SHARE, "mode": "managed",
            "change": {"actions": list(actions), "before": "private-before", "after": "private-after"}}


class PlanTests(unittest.TestCase):
    def test_apply_always_replans(self):
        for destroy in (False, True):
            with self.subTest(destroy=destroy):
                runner = Mock(spec=Terraform)
                runner.plan.side_effect = RuntimeError("drift")
                with self.assertRaisesRegex(RuntimeError, "drift"):
                    Terraform.apply(runner, destroy=destroy)
                runner.cli.assert_called_once()
                self.assertEqual(runner.cli.call_args.args[0], "apply")
                runner.plan.assert_called_once_with(destroy=destroy)

    def test_noop_rejects_changes_without_dumping_values(self):
        for unexpected in (
            {"resource_changes": [change("update")]},
            {"resource_changes": [change("delete", "create")]},
            {"resource_changes": [change("no-op")], "resource_drift": [change("update")]},
            {"output_changes": {"result": change("update")["change"]}},
            {"complete": False},
            {"errored": True},
            {"deferred_changes": [change("update")]},
        ):
            with self.subTest(fields=list(unexpected)):
                with self.assertRaises(RuntimeError) as error:
                    check_plan({"complete": True, **unexpected}, "target")
                self.assertNotIn("private-", str(error.exception))

    def test_share_repair_requires_exact_change_then_clean_plan(self):
        repair = {"complete": True, "resource_drift": [change("update")],
                  "resource_changes": [change("update")]}
        check_plan(repair, "target", "update", {SHARE})
        with self.assertRaises(RuntimeError):
            check_plan(repair, "target", "create", {SHARE})
        check_plan({"complete": True, "resource_changes": [change("no-op")]}, "target")
        # Terraform omits resource_changes on a second empty destroy.
        check_plan({"complete": True}, "target")
