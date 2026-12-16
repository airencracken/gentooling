"""Observe child make.defaults substitutions in an isolated profile stack."""
import argparse
import json
from pathlib import Path
import re
import sys
import tempfile


def fixture(root, api, args):
	def write(path, data):
		path.parent.mkdir(parents=True, exist_ok=True)
		path.write_text(data + "\n", encoding="utf-8")

	name = r"[a-zA-Z][a-zA-Z0-9_]*"
	if (api not in ("7", "8", "9") or len(args) < 3 or args[0] not in ("tokens", "literal")
			or not re.fullmatch(name, args[1])):
		raise ValueError("invalid profile input")
	repo = root / "repo"
	write(repo / "profiles/repo_name", "gentoo")
	write(repo / "profiles/arch.list", "amd64")
	write(repo / "metadata/layout.conf", "masters =\nprofile-formats = portage-2")
	write(root / "etc/portage/repos.conf",
		f"[DEFAULT]\nmain-repo = gentoo\n[gentoo]\nlocation = {repo}\nauto-sync = no")
	for index, layer in enumerate(args[2:]):
		node = repo / "profiles" / f"layer{index}"
		if index:
			write(node / "parent", f"../layer{index - 1}")
		write(node / "eapi", api)
		key, value = layer.split("=", 1)
		if not re.fullmatch(name, key) or not re.fullmatch(r"[-a-zA-Z0-9_$*{}/ \t]*", value):
			raise ValueError("unsupported assignment in profile fixture")
		content = [f'{key}="{value}"']
		if index == 0:
			content.insert(0, 'ARCH="amd64"')
		if index == len(args) - 3:
			content.append(f'OBSERVED="${args[1]}"')
		write(node / "make.defaults", "\n".join(content))
	(root / "etc/portage/make.profile").symlink_to(node)
	return node


def observe(manager, case):
	if case["op"] != "profile-stack":
		raise ValueError("select -op profile-stack")
	with tempfile.TemporaryDirectory() as work:
		node = fixture(Path(work), case["eapi"], case["args"])
		if manager == "portage":
			import portage

			config = portage.config(config_root=work, target_root=work, env={})
			value = config.configdict["defaults"]["OBSERVED"]
		else:
			from pkgcore.ebuild.profiles import ProfileStack

			value = ProfileStack(str(node)).default_env["OBSERVED"]
	if case["args"][0] == "tokens":
		value = " ".join(sorted(value.split()))
	return "value=" + value


if __name__ == "__main__":
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("manager", choices=("portage", "pkgcore"))
	manager = parser.parse_args().manager
	for line in sys.stdin:
		case = json.loads(line)
		print(json.dumps({"id": case["id"], "got": observe(manager, case)}))
