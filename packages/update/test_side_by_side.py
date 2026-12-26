import contextlib
import io
from pathlib import Path
import tempfile
import unittest

import side_by_side


def run(*commands):
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        status = side_by_side.main(commands)
    return status, out.getvalue()


class SideBySide(unittest.TestCase):
    def test_a_failure_fails_the_run_and_the_others_still_finish(self):
        status, output = run("sh -c 'echo broken >&2; exit 3'", "sh -c 'sleep 0.1; echo finished'")
        self.assertEqual(status, 1)
        self.assertIn("broken", output)
        self.assertIn("finished", output)
        self.assertIn("FAIL  sh -c 'echo broken", output)
        self.assertIn("PASS  sh -c 'sleep", output)

    def test_commands_run_at_the_same_time(self):
        with tempfile.TemporaryDirectory() as folder:
            pipe = Path(folder, "pipe")
            # Opening a named pipe waits for its other end, so neither ends alone.
            status, output = run(f"sh -c 'mkfifo {pipe}.x; mv {pipe}.x {pipe}; echo met > {pipe}'",
                                 f"sh -c 'until [ -p {pipe} ]; do sleep 0.01; done; cat {pipe}'")
        self.assertEqual(status, 0)
        self.assertIn("met", output)

    def test_no_command_is_a_mistake(self):
        self.assertEqual(run()[0], 1)


if __name__ == "__main__":
    unittest.main()
