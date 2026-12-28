"""复核独立函数交付时，测试导入、调用与审核摘要的约束。"""

import unittest

import function_review as review
from compare import sha


class SafeFunctions(unittest.TestCase):
    def test_type_annotations_and_counts(self):
        self.assertTrue(
            review.suitable(
                "from typing import List\n"
                "from collections import Counter\n"
                "def solve(x: List[int]):\n    return dict(Counter(x))\n"
            )
        )
        self.assertTrue(
            review.suitable(
                "def solve(x):\n"
                "    def second(s):\n        return int(s.split()[1])\n"
                "    return sorted(x, key=second)\n"
            )
        )

    def test_only_reviewed_syntax(self):
        for bad in (
            "class X: pass",
            "def solve(x): return x\nprint(1)",
            "def solve(x): return x.__class__",
            "def solve(x): return input()",
            "def solve(x): return print(x)",
            "def solve(x): return x.read()",
            "from typing import *\ndef solve(x): return x",
            "from typing import Dict as D\ndef solve(x): return x",
            "from .typing import List\ndef solve(x): return x",
            "import math\ndef solve(x): return x",
            "from pathlib import Path\ndef solve(x): return x",
            "@list\ndef solve(x): return x",
            "def solve(x=1): return x",
            "def solve(x): return (lambda t:t)(x)",
            "def solve(x):\n    global a\n    return x",
            "def solve(x):\n    while x:\n        pass",
            "def solve(x):\n    return",
        ):
            with self.subTest(source=bad):
                self.assertFalse(review.suitable(bad))

    def test_both_reviews_required(self):
        src = "def solve(x): return x"
        identity = sha(src)
        self.assertTrue(review.permitted(src, identity, identity))
        self.assertFalse(review.permitted(src, identity, None))
        self.assertFalse(review.permitted(src, None, identity))
        self.assertFalse(review.permitted(src + "\n", identity, identity))
        self.assertFalse(review.permitted("", None, None))
        src = "def solve(x): print(x)"
        self.assertFalse(review.permitted(src, sha(src), sha(src)))
