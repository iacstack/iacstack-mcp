"""Offline-rendered config and ownership checks for the dedicated Stack MCP sandbox."""
import argparse
import datetime as dt
import json
import re
import sys

PURPOSE = "iacstack-mcp-qualification"

def require(ok, message):
    if not ok:
        raise ValueError(message)

def scope(session, account, region):
    require(re.fullmatch(r"[a-z0-9][a-z0-9-]{2,22}[a-z0-9]", session), "invalid session")
    require(re.fullmatch(r"[0-9]{12}", account), "invalid account")
    require(re.fullmatch(r"[a-z]{2}(?:-gov)?-[a-z]+-[0-9]", region), "invalid region")
    return f"mcp-{session}", {"iacstack-mcp-purpose": PURPOSE, "iacstack-mcp-session": session}

def config(session, account, region, subnets, expires):
    name, tags = scope(session, account, region)
    now = dt.datetime.now(dt.timezone.utc)
    end = dt.datetime.fromisoformat(expires.replace("Z", "+00:00"))
    require(end.tzinfo is not None and now < end <= now + dt.timedelta(hours=8), "expiry must be within eight hours")
    require(isinstance(subnets, dict) and len(subnets) >= 2, "two private subnets required")
    for az, entry in subnets.items():
        require(re.fullmatch(re.escape(region) + r"[a-z]", az), "subnet AZ mismatches region")
        require(isinstance(entry, dict) and list(entry) == ["id"] and re.fullmatch(r"subnet-[0-9a-f]{8,17}", entry["id"]), "invalid subnet")
    tags["iacstack-mcp-expiry"] = expires
    return {"apiVersion": "eksctl.io/v1alpha5", "kind": "ClusterConfig",
            "metadata": {"name": name, "region": region, "version": "1.35", "tags": tags},
            "vpc": {"subnets": {"private": subnets}, "clusterEndpoints": {"privateAccess": True, "publicAccess": False}},
            "managedNodeGroups": [{"name": "mcp-lab", "instanceType": "m6i.large", "desiredCapacity": 1,
                                   "minSize": 1, "maxSize": 1, "privateNetworking": True, "volumeSize": 20}],
            "iam": {"withOIDC": False}}

def verify_cluster(session, account, region, data, checking=False):
    name, tags = scope(session, account, region)
    require(data.get("name") == name and data.get("arn") == f"arn:aws:eks:{region}:{account}:cluster/{name}", "wrong cluster")
    require(all(data.get("tags", {}).get(k) == v for k, v in tags.items()), "cluster ownership mismatch")
    if checking:
        expiration = dt.datetime.fromisoformat(data.get("tags", {}).get("iacstack-mcp-expiry", "").replace("Z", "+00:00"))
        require(expiration > dt.datetime.now(dt.timezone.utc), "expired session: down only")
        endpoint = data.get("resourcesVpcConfig", {})
        require(data.get("status") == "ACTIVE" and endpoint.get("endpointPrivateAccess") is True
                and endpoint.get("endpointPublicAccess") is False, "cluster not active/private")
    return name

def verify_stacks(session, account, region, rows):
    name, tags = scope(session, account, region)
    prefix = f"eksctl-{name}-"
    for row in rows:
        n = row.get("StackName", "")
        require(n.startswith(prefix) and n in {prefix+"cluster", prefix+"nodegroup-mcp-lab"}, "unexpected CloudFormation stack")
        observed = {t["Key"]: t["Value"] for t in row.get("Tags", [])}
        require(all(observed.get(k) == v for k, v in tags.items()), "stack ownership mismatch")
        require(row.get("StackId", "").startswith(f"arn:aws:cloudformation:{region}:{account}:stack/{n}/"), "wrong stack account/region")
    return len(rows)

def main():
    p = argparse.ArgumentParser()
    p.add_argument("mode", choices=("config", "cluster", "test", "stacks"))
    p.add_argument("session")
    p.add_argument("account")
    p.add_argument("region")
    p.add_argument("--expires")
    a = p.parse_args()
    data = json.load(sys.stdin)
    if a.mode == "config":
        print(json.dumps(config(a.session, a.account, a.region, data, a.expires)))
    elif a.mode == "stacks":
        print(verify_stacks(a.session, a.account, a.region, data))
    else:
        print(verify_cluster(a.session, a.account, a.region, data, a.mode == "test"))

if __name__ == "__main__":
    main()
