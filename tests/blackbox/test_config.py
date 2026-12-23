"""Port ticket #36: `config validate` and `config show`, exit codes 0 and 4."""

import json

from .harness import BlackBoxTest, slice_config


class ConfigTest(BlackBoxTest):
    def config(self, *args):
        return self.factory("--repo", str(self.repo), "config", *args)

    def test_validate_ok(self):
        self.project(slice_config())
        result = self.config("validate")
        self.assertExit(result, 0)
        self.assertIn("ok:", result.out)

    def test_validate_names_the_key_path(self):
        cfg = slice_config()
        cfg["gates"]["plan_approvers"] = "everyone"
        self.project(cfg)
        result = self.config("validate")
        self.assertExit(result, 4)
        self.assertIn("gates.plan_approvers:", result.out)

    def test_validate_json(self):
        cfg = slice_config()
        cfg["surprise"] = True
        self.project(cfg)
        result = self.config("validate", "--json")
        self.assertExit(result, 4)
        data = json.loads(result.out)
        self.assertEqual(set(data), {"ok", "problems", "nulls"})
        self.assertFalse(data["ok"])
        self.assertEqual(data["problems"][0]["path"], "surprise")

    def test_missing_config(self):
        self.project()
        self.assertExit(self.config("validate"), 4)

    def test_duplicate_key(self):
        self.project(raw='{"version": 1, "version": 1}')
        result = self.config("validate")
        self.assertExit(result, 4)
        self.assertIn("duplicate key", result.err)

    def test_show_json(self):
        self.project(slice_config())
        result = self.config("show", "--json")
        self.assertExit(result, 0)
        self.assertEqual(json.loads(result.out), slice_config())
