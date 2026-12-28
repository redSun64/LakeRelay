"""Run with python -m unittest test_sync_recovery in the Dagster image."""
import unittest
from unittest.mock import Mock, patch

import dagster as dg
import requests

import factory


class SyncRecoveryTest(unittest.TestCase):
    def test_disconnect_retries_same_exec_key(self):
        defs = factory.build_definitions({
            "workspaceId": "default",
            "releaseId": "rel1",
            "tasks": [{"taskId": "orders", "name": "orders", "kind": "sync",
                       "frequency": "manual", "maxRetries": 0}],
        })
        response = Mock(status_code=200)
        response.json.return_value = {"ok": True, "rowCount": 50003}
        with patch.object(factory.requests, "post", side_effect=[
            requests.ConnectionError("connection reset by peer"), response
        ]) as post:
            result = dg.materialize(list(defs.assets))
        self.assertTrue(result.success)
        calls = [call.kwargs["json"] for call in post.call_args_list]
        self.assertEqual([c["attempt"] for c in calls], [1, 2])
        self.assertEqual(calls[0]["execKey"], calls[1]["execKey"])
