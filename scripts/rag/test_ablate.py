"""独立对照中只能变动参考栏。"""

import unittest

import rag_ablate as study
from language_pairs import fingerprint, payload


class FixedContextTest(unittest.TestCase):
    def test_control_and_pairing(self):
        tasks = study.design({f"{job['key']}-zh.1": [] for job in study.base_jobs()})
        self.assertEqual(len(tasks), 60)
        self.assertEqual(sum(x["arm"] == "old" for x in tasks[::2]), 15)
        for left, right in zip(tasks[::2], tasks[1::2], strict=True):
            self.assertEqual(left["question"], right["question"])
            self.assertEqual(left["key"], right["key"])
            self.assertNotEqual(left["arm"], right["arm"])
            self.assertEqual(
                fingerprint(dict(left, note="")), fingerprint(dict(right, note=""))
            )
            self.assertNotIn(left["arm"] + "-zh", str(payload(left)))

    def test_remote_model_does_not_receive_identity_or_ratings(self):
        task = {
            "question": "怎样检查版本？",
            "note": "Read the version.",
            "key": "H10",
            "arm": "new",
        }
        req = study.payload(task)
        self.assertEqual(req["model"], "gpt-6.1-terra")
        self.assertNotIn("H10", str(req))
        self.assertNotIn("old", str(req))
        self.assertEqual(
            study.fingerprint(task), study.fingerprint(dict(task, arm="old"))
        )

    def test_join_preserves_group_boundaries(self):
        docs = [
            {"group": 1, "quote": "foo"},
            {"group": 1, "quote": "bar"},
            {"group": 2, "quote": "baz"},
        ]
        self.assertEqual(study.material(docs), "foo\nbar\n\nbaz")
        self.assertEqual(study.material([]), "")
