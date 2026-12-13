"""Exercise the hosted preview checks without a pipeline or credentials."""

import unittest
from unittest.mock import Mock, call

from run import DevOps


class PreviewTests(unittest.TestCase):
    def test_require_paused_and_no_builds(self):
        for status, builds in [("paused", []), ("enabled", []), ("paused", [{"id": 13}])]:
            with self.subTest(status=status, builds=len(builds)):
                api = Mock(base="project/_apis/")
                api.get.side_effect = [{"queueStatus": status}, {"value": builds}]
                resources = {"azuredevops_build_definition.preview": {"id": "42"}}
                if status != "paused" or builds:
                    with self.assertRaises(RuntimeError):
                        DevOps.verify_preview(api, resources)
                else:
                    DevOps.verify_preview(api, resources)
                    self.assertEqual(api.get.call_args_list, [
                        call("project/_apis/build/definitions/42"),
                        call("project/_apis/build/builds?definitions=42"),
                    ])
