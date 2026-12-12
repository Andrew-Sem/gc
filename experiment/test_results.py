import json
import pathlib
import subprocess
import sys
import tempfile
import unittest


class ResultsTest(unittest.TestCase):
    def test_package_failure_after_passing_scenario(self):
        package = "example.com/gc/specs"
        events = [
            {"Action": "run", "Package": package, "Test": "TestFeature/scenario"},
            {"Action": "pass", "Package": package, "Test": "TestFeature/scenario"},
            {"Action": "fail", "Package": package, "Test": "TestFeature"},
            {"Action": "fail", "Package": package},
        ]
        with tempfile.TemporaryDirectory() as directory:
            result = subprocess.run(
                [
                    sys.executable,
                    "-I",
                    str(pathlib.Path(__file__).with_name("results.py")),
                    str(pathlib.Path(directory) / "test.log"),
                ],
                input="".join(json.dumps(event) + "\n" for event in events),
                capture_output=True,
                text=True,
                check=False,
            )
        self.assertIn("scenarios: 1 passed, 0 failed, 0 skipped", result.stdout)
        self.assertIn(f"package failed: {package}", result.stdout)
        self.assertEqual(result.returncode, 1, result.stderr)


if __name__ == "__main__":
    unittest.main()
