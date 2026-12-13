"""Checks for the protected identity read job using synthetic Go test events."""

import json
import unittest
from unittest.mock import patch

from run import identity_reads


class IdentityTests(unittest.TestCase):
    project = "00000000-0000-0000-0000-000000000001"
    test = "TestAccProviderIdentityReads"

    @patch("run.subprocess.run")
    @patch("builtins.print")
    def test_require_both_checks(self, _print, execute):
        for action in ("pass", "skip", "fail"):
            with self.subTest(action=action):
                execute.return_value.returncode = 0
                events = [{"Test": self.test + "/GitPermissions", "Action": "pass"},
                          {"Test": self.test + "/ProjectFeatures", "Action": action, "Output": "private"},
                          {"Test": self.test, "Action": "pass"}]
                execute.return_value.stdout = "\n".join(map(json.dumps, events)).encode()
                if action == "pass":
                    identity_reads({"ARM_USE_OIDC": "true"}, self.project)
                    self.assertEqual(execute.call_args.kwargs["env"], {
                        "ARM_USE_OIDC": "true", "TF_ACC": "1", "AZDO_E2E_READ_PROJECT_ID": self.project})
                    self.assertIn("^" + self.test + "$", execute.call_args.args[0])
                else:
                    with self.assertRaisesRegex(RuntimeError, "ProjectFeatures") as err:
                        identity_reads({}, self.project)
                    self.assertNotIn("private", str(err.exception))
