import unittest
from pathlib import Path

import check


class CheckTest(unittest.TestCase):
    def test_path_filters_follow_github(self):
        self.assertTrue(check.matches("docs/handbook/v1/deals.md", "docs/**"))
        self.assertTrue(check.matches("a/build/workspace.css", "a/build/workspace.*"))
        self.assertFalse(check.matches("a/build/old/workspace.css", "a/build/*"))
        self.assertFalse(check.matches("docs-old/page.md", "docs/**"))

    def test_only_affected_jobs_are_chosen(self):
        chosen = {job["id"] for job in check.affected(check.load_jobs(), ["docs/handbook/README.md"])}
        self.assertEqual(chosen, {"handbook/check", "onboarding-tests/onboarding"})

    def test_every_job_waits_for_a_public_repository(self):
        for job in check.load_jobs():
            self.assertIn("!github.event.repository.private", job.get("if", ""), job["id"])

    def test_steps_provided_by_this_machine_still_exist(self):
        names = {step.get("name") for job in check.load_jobs() for step in job["steps"]}
        self.assertLessEqual(set(check.PROVIDED_BY), names)

    def test_every_step_can_be_translated(self):
        for spec in check.load_jobs():
            job = check.Job.__new__(check.Job)
            job.tree, job.scratch, job.port = Path("/work/tree"), Path("/work/tmp"), "6000"
            for step in spec["steps"]:
                values = [step.get("run", ""), *map(str, step.get("env", {}).values())] if "run" in step else []
                for text in map(job.local, values):
                    self.assertNotIn("${{", text)
                    self.assertNotIn("5432", text)


if __name__ == "__main__":
    unittest.main()
