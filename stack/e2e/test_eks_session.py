import datetime as dt
import importlib.util
import json
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("eks_session", Path(__file__).with_name("eks-session.py"))
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

class SessionTests(unittest.TestCase):
    def setUp(self):
        self.session = "test-123"
        self.account = "123456789012"
        self.region = "us-east-1"
        self.args = (self.session, self.account, self.region)
        self.end = (dt.datetime.now(dt.timezone.utc) + dt.timedelta(hours=2)).isoformat()
        self.subnets = {"us-east-1a": {"id":"subnet-01234567"}, "us-east-1b":{"id":"subnet-01234568"}}
        self.config = m.config(*self.args, self.subnets, self.end)
        self.tags = self.config["metadata"]["tags"]
    def test_private_config(self):
        self.assertEqual(self.config["metadata"]["name"], "mcp-test-123")
        self.assertFalse(self.config["vpc"]["clusterEndpoints"]["publicAccess"])
        self.assertTrue(self.config["managedNodeGroups"][0]["privateNetworking"])
        self.assertEqual(self.config["managedNodeGroups"][0]["maxSize"], 1)
    def test_invalid_scope(self):
        for bad in ("../evil", "UPPER", "abc;rm"):
            with self.assertRaises(ValueError): m.scope(bad, self.account, self.region)
        with self.assertRaises(ValueError): m.scope(self.session, "wrong", self.region)
        with self.assertRaises(ValueError): m.config(*self.args, {"bad": {"id":"subnet-01234567"}}, self.end)
        with self.assertRaises(ValueError): m.config(*self.args, self.subnets, "2020-01-01T00:00:00Z")
    def test_cluster_ownership(self):
        row = {"name":"mcp-test-123","arn":"arn:aws:eks:us-east-1:123456789012:cluster/mcp-test-123","tags":self.tags,
               "status":"ACTIVE","resourcesVpcConfig":{"endpointPrivateAccess":True,"endpointPublicAccess":False}}
        self.assertEqual(m.verify_cluster(*self.args, row, True), row["name"])
        for change in ({"arn":row["arn"].replace(self.account,"000000000000")}, {"tags":{}}, {"name":"other"}):
            with self.assertRaises(ValueError): m.verify_cluster(*self.args, {**row, **change})
        with self.assertRaises(ValueError): m.verify_cluster(*self.args, {**row, "resourcesVpcConfig":{"endpointPublicAccess":True}}, True)
    def test_partial_stack_ownership(self):
        n = "eksctl-mcp-test-123-cluster"
        row = {"StackName":n,"StackId":f"arn:aws:cloudformation:{self.region}:{self.account}:stack/{n}/1",
               "Tags":[{"Key":k,"Value":v} for k,v in self.tags.items()]}
        self.assertEqual(m.verify_stacks(*self.args, [row]), 1)
        self.assertEqual(m.verify_stacks(*self.args, []), 0)
        for bad in ({"Tags":[]},{"StackName":n+"-unrelated"}):
            with self.assertRaises(ValueError): m.verify_stacks(*self.args,[{**row, **bad}])

class FixtureTests(unittest.TestCase):
    def test_scoped_fixture(self):
        import eks_fixture
        data = eks_fixture.fixture("test-123","resources")["items"]
        self.assertTrue(all(x["metadata"]["namespace"] == "mcp-test-123" for x in data))
        roles = {x["metadata"]["name"]:x["rules"] for x in data if x["kind"]=="Role"}
        self.assertTrue(all(rule["verbs"]==["get"] and rule["resourceNames"] for rule in roles["mcp-reader"]))
        self.assertEqual(roles["mcp-operator"][-1]["resources"],["iacstackrunrequests"])
        self.assertEqual(roles["mcp-operator"][-1]["verbs"],["create"])
        self.assertTrue(all("secrets" not in rule["resources"] for rr in roles.values() for rule in rr))
        stack = eks_fixture.fixture("test-123","stack")["spec"]
        self.assertEqual(stack["reconciliation"]["mode"],"OnDemand")
        self.assertEqual(stack["allowedOverrides"],{"operation":{"enum":["verify"]}})
        workflow = next(x for x in data if x["kind"]=="WorkflowTemplate")
        scripts = [x["script"] for x in workflow["spec"]["templates"] if "script" in x]
        self.assertTrue(all("@sha256:" in script["image"] for script in scripts))
        self.assertTrue(all("kubectl " not in script["source"] and "terraform " not in script["source"] for script in scripts))
        self.assertIn("iacstack result --outcome NoChanges",scripts[-1]["source"])
        self.assertTrue(eks_fixture.fixture("test-123","values")["image"]["digest"].startswith("sha256:"))
        with self.assertRaises(ValueError): eks_fixture.fixture("../other","resources")
