"""复用连接时仍然逐请求计错，禁止自动重试掩盖问题。"""

import unittest

from rag_connections import one


class ProbeTest(unittest.TestCase):
    def test_tally_transport_error(self):
        class Failed:
            count = 0

            def request(self, *args, **kwargs):
                self.count += 1
                raise OSError(10048, "sample")

            def close(self):
                pass

        instance = Failed()
        observation = one(instance, "q", "id")
        self.assertEqual(instance.count, 1)
        self.assertEqual(observation["rank"], 0)
        self.assertEqual(observation["errno"], 10048)

    def test_repeated_id_fails(self):
        class Reply:
            status = 200

            def request(self, *args, **kwargs):
                pass

            def getresponse(self):
                return self

            def read(self, *args):
                return b'{"items":[{"id":"a"},{"id":"a"}]}'

            def close(self):
                pass

        self.assertEqual(one(Reply(), "q", "a")["error"], "ValueError")
